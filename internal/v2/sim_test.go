package v2

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
)

func seededEngine(t *testing.T) (*Store, *Engine) {
	t.Helper()
	store := openTestStore(t)
	if err := store.CreateWorld(context.Background(), AshKingdomSeed()); err != nil {
		t.Fatalf("seed world: %v", err)
	}
	return store, NewEngine(store, nil)
}

func stockAmount(t *testing.T, store *Store, entityID, resource string) int64 {
	t.Helper()
	state, err := store.State(context.Background(), "ash-kingdom")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	for _, stock := range state.Stocks {
		if stock.EntityID == entityID && stock.ResourceKey == resource {
			return stock.Amount
		}
	}
	t.Fatalf("stock %s/%s not found", entityID, resource)
	return 0
}

func TestSingleTickSettlementAndProposal(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	result, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "k1", Mode: "step", Count: 1})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result.ToTick != 1 || result.FromSeq != 1 || result.ToSeq <= result.FromSeq {
		t.Fatalf("unexpected result: %+v", result)
	}
	if got := stockAmount(t, store, "city_ash_capital", "grain"); got != 410 {
		t.Fatalf("capital grain = %d, want 410", got)
	}
	if got := stockAmount(t, store, "city_ash_capital", "water"); got != 20 {
		t.Fatalf("capital water = %d, want 20", got)
	}
	events, err := store.Events(ctx, "ash-kingdom", 0, 200)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	kinds := map[string]int{}
	for _, event := range events {
		kinds[event.Kind]++
		if event.Seq <= 1 && event.Kind != "WorldCreated" {
			t.Fatalf("new event seq <= 1: %+v", event)
		}
	}
	for _, kind := range []string{"WorldCreated", "DailySettled", "ResourceChanged", "AidRequested"} {
		if kinds[kind] == 0 {
			t.Fatalf("missing event %s in %v", kind, kinds)
		}
	}
	proposals, err := store.Proposals(ctx, "ash-kingdom", "")
	if err != nil || len(proposals) == 0 {
		t.Fatalf("proposals = %d, err = %v", len(proposals), err)
	}
}

func TestRuleEngineRejectsIllegalActions(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "batch3", Mode: "batch", Count: 3}); err != nil {
		t.Fatalf("run: %v", err)
	}
	events, err := store.Events(ctx, "ash-kingdom", 0, 200)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	reasons := map[string]bool{}
	alerts := 0
	for _, event := range events {
		if event.Kind == "FoodShortageAlert" {
			alerts++
		}
		if event.Kind == "ActionRejected" {
			reason, _ := event.Payload["reason"].(string)
			reasons[reason] = true
		}
	}
	if alerts == 0 {
		t.Fatal("expected a food shortage alert")
	}
	for _, reason := range []string{"KNOWLEDGE_DENIED", "PERMISSION_DENIED"} {
		if !reasons[reason] {
			t.Fatalf("missing rejection reason %s in %v", reason, reasons)
		}
	}
}

func TestIdempotentRunAndConflict(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	cmd := RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "same-key", Mode: "step", Count: 1}
	first, err := engine.Run(ctx, cmd)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	second, err := engine.Run(ctx, cmd)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if first.RunID != second.RunID || first.ToSeq != second.ToSeq || first.ToTick != second.ToTick {
		t.Fatalf("idempotent results differ: %+v vs %+v", first, second)
	}
	if got := stockAmount(t, store, "city_ash_capital", "grain"); got != 410 {
		t.Fatalf("grain changed twice: %d", got)
	}
	if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "", Mode: "step", Count: 1}); !errors.Is(err, ErrMissingIdemKey) {
		t.Fatalf("missing key err = %v", err)
	}
	if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "bad", Mode: "step", Count: 31}); !errors.Is(err, ErrInvalidRunCount) {
		t.Fatalf("invalid count err = %v", err)
	}
}

func TestConcurrentSameKeyCommitsOnce(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make([]RunResult, 8)
	errs := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index], errs[index] = engine.Run(ctx, RunCommand{
				WorldID: "ash-kingdom", IdempotencyKey: "race-key", Mode: "step", Count: 1,
			})
		}(i)
	}
	wg.Wait()
	success := 0
	var baseline RunResult
	for i := range results {
		if errs[i] == nil {
			success++
			if success == 1 {
				baseline = results[i]
				continue
			}
			if results[i].RunID != baseline.RunID {
				t.Fatalf("successful results differ: %+v vs %+v", results[i], baseline)
			}
		} else if !errors.Is(errs[i], ErrWorldChanged) {
			t.Fatalf("unexpected error: %v", errs[i])
		}
	}
	if success == 0 {
		t.Fatal("no run succeeded")
	}
	if got := stockAmount(t, store, "city_ash_capital", "grain"); got != 410 {
		t.Fatalf("grain = %d after concurrent runs, want 410", got)
	}
}

func TestThirtyDaySimulationStaysConsistent(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	result, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "thirty-days", Mode: "batch", Count: 30})
	if err != nil {
		t.Fatalf("30-day run: %v", err)
	}
	if result.ToTick != 30 || result.ToSeq < 30 {
		t.Fatalf("unexpected 30-day result: %+v", result)
	}
	state, err := store.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if state.World.TickNo != 30 || state.World.HeadSeq != result.ToSeq {
		t.Fatalf("world head mismatch: %+v", state.World)
	}
	for _, stock := range state.Stocks {
		if stock.Amount < 0 {
			t.Fatalf("negative stock: %+v", stock)
		}
	}
	events, err := store.Events(ctx, "ash-kingdom", 0, 200)
	if err != nil || len(events) < 30 {
		t.Fatalf("events = %d, err = %v", len(events), err)
	}
}

func TestStepEqualsBatch(t *testing.T) {
	stepStore, stepEngine := seededEngine(t)
	batchStore, batchEngine := seededEngine(t)
	ctx := context.Background()
	for i := 0; i < 10; i++ {
		if _, err := stepEngine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: fmt.Sprintf("s%d", i), Mode: "step", Count: 1}); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if _, err := batchEngine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "b10", Mode: "batch", Count: 10}); err != nil {
		t.Fatalf("batch: %v", err)
	}
	stepState, _ := stepStore.State(ctx, "ash-kingdom")
	batchState, _ := batchStore.State(ctx, "ash-kingdom")
	if stepState.World.TickNo != 10 || batchState.World.TickNo != 10 {
		t.Fatalf("ticks = %d / %d", stepState.World.TickNo, batchState.World.TickNo)
	}
	if stepState.World.HeadSeq != batchState.World.HeadSeq {
		t.Fatalf("head seq = %d / %d", stepState.World.HeadSeq, batchState.World.HeadSeq)
	}
	for _, resource := range []string{"grain", "water"} {
		a := stockAmount(t, stepStore, "city_ash_capital", resource)
		b := stockAmount(t, batchStore, "city_ash_capital", resource)
		if a != b {
			t.Fatalf("%s = %d / %d", resource, a, b)
		}
	}
}
