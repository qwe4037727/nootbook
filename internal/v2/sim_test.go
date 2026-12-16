package v2

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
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

func runDays(t *testing.T, engine *Engine, days int, prefix string) {
	t.Helper()
	ctx := context.Background()
	for done := 0; done < days; {
		count := 30
		if days-done < count {
			count = days - done
		}
		if _, err := engine.Run(ctx, RunCommand{
			WorldID: "ash-kingdom", IdempotencyKey: fmt.Sprintf("%s-%d", prefix, done),
			Mode: "batch", Count: count,
		}); err != nil {
			t.Fatalf("%s day %d: %v", prefix, done+count, err)
		}
		done += count
	}
}

// allEvents 分页读取世界全部事件（单页上限 200）。
func allEvents(t *testing.T, store *Store, worldID string) []Event {
	t.Helper()
	ctx := context.Background()
	out := []Event{}
	after := int64(0)
	for {
		events, err := store.Events(ctx, worldID, after, 200)
		if err != nil {
			t.Fatalf("events: %v", err)
		}
		if len(events) == 0 {
			break
		}
		out = append(out, events...)
		after = events[len(events)-1].Seq
	}
	return out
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
	if result.Executed == 0 {
		t.Fatalf("expected at least one executed action on day 1: %+v", result)
	}
	// 第 1 日：消耗存在但不会把库存瞬间清零，且不会出现负库存
	grain := stockAmount(t, store, "city_ash_capital", "grain")
	water := stockAmount(t, store, "city_ash_capital", "water")
	if grain <= 0 || grain >= 600 {
		t.Fatalf("capital grain after day 1 = %d, want (0,600)", grain)
	}
	if water <= 0 || water > 260 {
		t.Fatalf("capital water after day 1 = %d, want (0,260]", water)
	}
	events := allEvents(t, store, "ash-kingdom")
	kinds := map[string]int{}
	for _, event := range events {
		kinds[event.Kind]++
		if event.Seq <= 1 && event.Kind != "WorldCreated" {
			t.Fatalf("new event seq <= 1: %+v", event)
		}
		if event.Kind == "ResourceChanged" {
			before, _ := event.Payload["before"].(float64)
			after, _ := event.Payload["after"].(float64)
			if before == after {
				t.Fatalf("no-op ResourceChanged emitted: %+v", event)
			}
		}
	}
	for _, kind := range []string{"WorldCreated", "DailySettled", "ResourceChanged"} {
		if kinds[kind] == 0 {
			t.Fatalf("missing event %s in %v", kind, kinds)
		}
	}
	proposals, err := store.Proposals(ctx, "ash-kingdom", "")
	if err != nil || len(proposals) == 0 {
		t.Fatalf("proposals = %d, err = %v", len(proposals), err)
	}
	executed := 0
	for _, p := range proposals {
		if p.Status == "executed" {
			executed++
		}
	}
	if executed == 0 {
		t.Fatalf("no executed proposal recorded: %+v", proposals)
	}
}

func TestExplicitProposalsEnforceKnowledgeAndPermission(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()
	// 韩烬没有声明未知事实 → KNOWLEDGE_DENIED
	if err := store.SaveProposal(ctx, Proposal{
		ID: "prop_test_knowledge", WorldID: "ash-kingdom", ActorID: "char_han_jin", Issuer: "author",
		Kind: "RequestAid", TargetID: "city_gray_port", ArgsJSON: `{"amount":10}`, FactsJSON: `[]`,
		Status: "ready", BaseSeq: 1, CreatedMS: now,
	}); err != nil {
		t.Fatalf("save proposal: %v", err)
	}
	// 韩烬不属于商队联盟 → PERMISSION_DENIED（不声明任何事实，跳过知识检查）
	if err := store.SaveProposal(ctx, Proposal{
		ID: "prop_test_permission", WorldID: "ash-kingdom", ActorID: "char_han_jin", Issuer: "author",
		Kind: "Trade", TargetID: "fac_northern_warlords", ArgsJSON: `{}`, FactsJSON: `[]`,
		Status: "ready", BaseSeq: 1, CreatedMS: now + 1,
	}); err != nil {
		t.Fatalf("save proposal: %v", err)
	}
	if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "explicit-reject", Mode: "step", Count: 1}); err != nil {
		t.Fatalf("run: %v", err)
	}
	events := allEvents(t, store, "ash-kingdom")
	reasons := map[string]bool{}
	for _, event := range events {
		if event.Kind == "ActionRejected" {
			reason, _ := event.Payload["reason"].(string)
			reasons[reason] = true
		}
		if event.Kind == "ResourceChanged" {
			before, _ := event.Payload["before"].(float64)
			after, _ := event.Payload["after"].(float64)
			if before == after {
				t.Fatalf("no-op ResourceChanged emitted: %+v", event)
			}
		}
	}
	for _, reason := range []string{"KNOWLEDGE_DENIED", "PERMISSION_DENIED"} {
		if !reasons[reason] {
			t.Fatalf("missing rejection reason %s in %v", reason, reasons)
		}
	}
	rejected, err := store.Proposals(ctx, "ash-kingdom", "rejected")
	if err != nil {
		t.Fatalf("rejected proposals: %v", err)
	}
	rejectedReasons := map[string]bool{}
	for _, p := range rejected {
		rejectedReasons[p.Reason] = true
	}
	for _, reason := range []string{"KNOWLEDGE_DENIED", "PERMISSION_DENIED"} {
		if !rejectedReasons[reason] {
			t.Fatalf("rejected proposal reason %s missing: %+v", reason, rejected)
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
	grainAfterFirst := stockAmount(t, store, "city_ash_capital", "grain")
	seqAfterFirst := first.ToSeq
	second, err := engine.Run(ctx, cmd)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if first.RunID != second.RunID || first.ToSeq != second.ToSeq || first.ToTick != second.ToTick {
		t.Fatalf("idempotent results differ: %+v vs %+v", first, second)
	}
	if got := stockAmount(t, store, "city_ash_capital", "grain"); got != grainAfterFirst {
		t.Fatalf("grain changed twice: %d → %d", grainAfterFirst, got)
	}
	state, _ := store.State(ctx, "ash-kingdom")
	if state.World.HeadSeq != seqAfterFirst {
		t.Fatalf("head seq changed on repeat: %d → %d", seqAfterFirst, state.World.HeadSeq)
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
	// 与一次干净的对照运行比较：只提交了一次
	refStore, refEngine := seededEngine(t)
	if _, err := refEngine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "race-key", Mode: "step", Count: 1}); err != nil {
		t.Fatalf("reference run: %v", err)
	}
	for _, resource := range []string{"grain", "water", "charcoal"} {
		got := stockAmount(t, store, "city_ash_capital", resource)
		want := stockAmount(t, refStore, "city_ash_capital", resource)
		if got != want {
			t.Fatalf("capital %s = %d after concurrent runs, want %d", resource, got, want)
		}
	}
	state, _ := store.State(ctx, "ash-kingdom")
	refState, _ := refStore.State(ctx, "ash-kingdom")
	if state.World.HeadSeq != refState.World.HeadSeq || state.World.TickNo != 1 {
		t.Fatalf("head = %+v, want tick=1 seq=%d", state.World, refState.World.HeadSeq)
	}
}

func TestThirtyDaySimulationStaysConsistent(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	runDays(t, engine, 30, "thirty")
	state, err := store.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if state.World.TickNo != 30 {
		t.Fatalf("tick = %d, want 30", state.World.TickNo)
	}
	for _, stock := range state.Stocks {
		if stock.Amount < 0 {
			t.Fatalf("negative stock: %+v", stock)
		}
	}
	events := allEvents(t, store, "ash-kingdom")
	if len(events) < 30 {
		t.Fatalf("events = %d, want >= 30", len(events))
	}
	// 不变量：没有 0→0 的库存事件；结算事件满足 before + produced - consumed - spoil = after
	for _, event := range events {
		if event.Kind != "ResourceChanged" {
			continue
		}
		before, _ := event.Payload["before"].(float64)
		after, _ := event.Payload["after"].(float64)
		if before == after {
			t.Fatalf("no-op ResourceChanged: %+v", event)
		}
		if event.Payload["reason"] == "daily_settlement" {
			produced, _ := event.Payload["produced"].(float64)
			consumed, _ := event.Payload["consumed"].(float64)
			spoil, _ := event.Payload["spoil"].(float64)
			if before+produced-consumed-spoil != after {
				t.Fatalf("conservation mismatch: %+v", event.Payload)
			}
		}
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
	for _, resource := range []string{"grain", "water", "charcoal"} {
		a := stockAmount(t, stepStore, "city_ash_capital", resource)
		b := stockAmount(t, batchStore, "city_ash_capital", resource)
		if a != b {
			t.Fatalf("%s = %d / %d", resource, a, b)
		}
	}
	if stepState.Environment.DroughtBP != batchState.Environment.DroughtBP || stepState.Environment.Season != batchState.Environment.Season {
		t.Fatalf("environment = %+v / %+v", stepState.Environment, batchState.Environment)
	}
	if len(stepState.Cities) != len(batchState.Cities) {
		t.Fatalf("cities = %d / %d", len(stepState.Cities), len(batchState.Cities))
	}
	for i := range stepState.Cities {
		a, b := stepState.Cities[i], batchState.Cities[i]
		if a.Population != b.Population || a.CrisisLevel != b.CrisisLevel || a.StabilityBP != b.StabilityBP || a.Status != b.Status {
			t.Fatalf("city %s differs: %+v vs %+v", a.EntityID, a, b)
		}
	}
	for res, a := range stepState.Metrics.Produced {
		if b := batchState.Metrics.Produced[res]; a != b {
			t.Fatalf("produced %s = %d / %d", res, a, b)
		}
	}
}
