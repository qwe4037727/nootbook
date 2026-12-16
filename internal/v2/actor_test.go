package v2

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type fakeProvider struct {
	candidate candidate
	err       error
	calls     int
}

func (f *fakeProvider) Decide(_ context.Context, _ ActorView) (candidate, error) {
	f.calls++
	if f.err != nil {
		return candidate{}, f.err
	}
	return f.candidate, nil
}

func TestActorViewFiltersPrivateKnowledge(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()

	han, err := engine.ActorView(ctx, "ash-kingdom", "char_han_jin")
	if err != nil {
		t.Fatalf("han view: %v", err)
	}
	foundCanary := false
	for _, fact := range han.Facts {
		if fact.FactKey == "canary_secret" {
			foundCanary = true
		}
	}
	if !foundCanary {
		t.Fatalf("han should see canary fact: %+v", han.Facts)
	}
	if han.City == nil || han.City.EntityID != "city_ash_capital" || han.LocationID != "city_ash_capital" {
		t.Fatalf("han view missing local city: %+v", han)
	}
	if len(han.Goals) != 1 || han.Goals[0].ID != "goal_han_survive" {
		t.Fatalf("han goals = %+v", han.Goals)
	}
	hasOpenGranary := false
	for _, action := range han.AllowedActions {
		if action == "OpenGranary" {
			hasOpenGranary = true
		}
	}
	if !hasOpenGranary {
		t.Fatalf("lord should be offered OpenGranary: %+v", han.AllowedActions)
	}

	su, err := engine.ActorView(ctx, "ash-kingdom", "char_su_he")
	if err != nil {
		t.Fatalf("su view: %v", err)
	}
	for _, fact := range su.Facts {
		if fact.FactKey == "canary_secret" || fact.FactKey == "gray_port_surplus" {
			t.Fatalf("su should not see %s", fact.FactKey)
		}
	}
	for _, action := range su.AllowedActions {
		if action == "OpenGranary" {
			t.Fatal("non-lord actor must not be offered OpenGranary")
		}
	}
	if su.City == nil || su.City.EntityID != "city_ash_capital" || len(su.City.Stocks) == 0 {
		t.Fatalf("su view missing local city slice: %+v", su.City)
	}
	if _, err := engine.ActorView(ctx, "ash-kingdom", "char_missing"); !errors.Is(err, ErrActorNotFound) {
		t.Fatalf("missing actor err = %v", err)
	}
	_ = store
}

func TestModelCandidateIsUsedWhenAvailable(t *testing.T) {
	_, engine := seededEngine(t)
	ctx := context.Background()
	provider := &fakeProvider{candidate: candidate{
		ActorID: "char_han_jin", Issuer: "agent", Kind: "RequestAid", TargetID: "city_gray_port",
		Args: map[string]any{"amount": 50}, Facts: []string{"gray_port_surplus"}, Level: 3,
	}}
	engine.SetProvider(provider)
	result, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "llm-ok", Mode: "step", Count: 1})
	if err != nil || provider.calls != 1 {
		t.Fatalf("run err = %v, calls = %d", err, provider.calls)
	}
	if result.Degraded {
		t.Fatal("successful model call must not be degraded")
	}
	events, _ := engine.store.Events(ctx, "ash-kingdom", 0, 200)
	found := false
	for _, event := range events {
		if event.Kind == "AidRequested" && strings.Contains(event.Summary, "50 石") {
			found = true
		}
	}
	if !found {
		t.Fatalf("model candidate not applied: %+v", events)
	}
	proposals, _ := engine.store.Proposals(ctx, "ash-kingdom", "executed")
	for _, proposal := range proposals {
		if proposal.Kind == "RequestAid" && proposal.Issuer == "agent" {
			return
		}
	}
	t.Fatal("agent proposal not recorded")
}

func TestModelFailureDegradesToL1(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	provider := &fakeProvider{err: errors.New("model timeout")}
	engine.SetProvider(provider)
	result, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "llm-fail", Mode: "step", Count: 1})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !result.Degraded {
		t.Fatal("expected degraded result")
	}
	events := allEvents(t, store, "ash-kingdom")
	degraded, fallback := false, false
	for _, event := range events {
		if event.Kind == "AgentDegraded" {
			degraded = true
			if event.Payload["fallback"] != "L1" || event.Payload["actorId"] != "char_han_jin" {
				t.Fatalf("unexpected degraded payload: %+v", event.Payload)
			}
		}
		if event.Kind == "ActionStarted" && event.Payload["actorId"] == "char_han_jin" && event.Payload["kind"] == "OrganizeProduction" {
			fallback = true
		}
	}
	if !degraded {
		t.Fatal("missing AgentDegraded event")
	}
	if !fallback {
		t.Fatalf("L1 fallback action not executed after model failure: %+v", events)
	}
}

type recordingProvider struct {
	views   []ActorView
	respond func(ActorView) (candidate, error)
}

func (r *recordingProvider) Decide(_ context.Context, view ActorView) (candidate, error) {
	r.views = append(r.views, view)
	if r.respond != nil {
		return r.respond(view)
	}
	return candidate{Kind: "Wait", Issuer: "agent", Level: 3}, nil
}

type blockingProvider struct {
	calls int
}

func (p *blockingProvider) Decide(ctx context.Context, _ ActorView) (candidate, error) {
	p.calls++
	<-ctx.Done()
	return candidate{}, ctx.Err()
}

// V2.1 阶段 6：模型调用受触发条件与冷却约束，不是每日对每个角色无条件调用。
func TestModelPolicyControlsCallsAndCooldown(t *testing.T) {
	store, engine := seededEngine(t)
	provider := &recordingProvider{}
	engine.SetProvider(provider)
	runDays(t, engine, 10, "model-policy")
	if len(provider.views) == 0 {
		t.Fatal("model was never called despite drought trigger")
	}
	if len(provider.views) > 5 {
		t.Fatalf("model called %d times in 10 days, want <= 5 (cooldown + trigger)", len(provider.views))
	}
	if provider.views[0].ActorID != "char_han_jin" || provider.views[0].TickNo != 1 {
		t.Fatalf("first model call = actor %s tick %d, want char_han_jin@1", provider.views[0].ActorID, provider.views[0].TickNo)
	}
	seenTick := map[int64]int{}
	seenActor := map[string]int64{}
	for _, view := range provider.views {
		seenTick[view.TickNo]++
		if seenTick[view.TickNo] > 1 {
			t.Fatalf("more than one model call on tick %d", view.TickNo)
		}
		if last, ok := seenActor[view.ActorID]; ok && view.TickNo-last < 15 {
			t.Fatalf("actor %s called again at tick %d within cooldown (last %d)", view.ActorID, view.TickNo, last)
		}
		seenActor[view.ActorID] = view.TickNo
		if view.City == nil {
			t.Fatalf("model view missing local city slice: %+v", view)
		}
	}
	// 等待（Wait）不应产生提案或行动事件
	events := allEvents(t, store, "ash-kingdom")
	for _, ev := range events {
		if ev.Kind == "AidRequested" {
			t.Fatalf("Wait candidate produced unexpected action event: %+v", ev)
		}
	}
	proposals, err := store.Proposals(context.Background(), "ash-kingdom", "")
	if err != nil {
		t.Fatalf("proposals: %v", err)
	}
	for _, p := range proposals {
		if p.Issuer == "agent" {
			t.Fatalf("Wait candidate should not create an agent proposal: %+v", p)
		}
	}
}

// V2.1 阶段 6：模型输出只是提案，伪造未知事实会被规则引擎拒绝。
func TestModelOutputMustPassRuleValidation(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	provider := &fakeProvider{candidate: candidate{
		Issuer: "agent", Kind: "RequestAid", TargetID: "city_gray_port",
		Args: map[string]any{"amount": 50}, Facts: []string{"forged_fact"}, Level: 3,
	}}
	engine.SetProvider(provider)
	if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "model-forged", Mode: "step", Count: 1}); err != nil {
		t.Fatalf("run: %v", err)
	}
	events := allEvents(t, store, "ash-kingdom")
	rejected := false
	for _, ev := range events {
		if ev.Kind == "AidRequested" {
			t.Fatalf("forged-fact candidate must not execute: %+v", ev)
		}
		if ev.Kind == "ActionRejected" && ev.ActorID == "char_han_jin" && ev.Payload["reason"] == "KNOWLEDGE_DENIED" {
			rejected = true
		}
	}
	if !rejected {
		t.Fatalf("missing KNOWLEDGE_DENIED rejection for forged fact: %+v", events)
	}
	proposals, _ := store.Proposals(ctx, "ash-kingdom", "rejected")
	found := false
	for _, p := range proposals {
		if p.Issuer == "agent" && p.Reason == "KNOWLEDGE_DENIED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("agent proposal rejection not recorded: %+v", proposals)
	}
}

// V2.1 阶段 6：模型超时按失败处理并降级到 L1。
func TestModelTimeoutDegradesToL1(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	rules, err := store.ListRules(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("rules: %v", err)
	}
	updated := false
	for _, rule := range rules {
		if rule.Opcode != "MODEL_POLICY" {
			continue
		}
		rule.Config["timeoutMs"] = 30
		if _, err := store.db.ExecContext(ctx, `UPDATE rule SET config_json = ? WHERE world_id = ? AND id = ?`,
			mustJSON(rule.Config), "ash-kingdom", rule.ID); err != nil {
			t.Fatalf("update model policy: %v", err)
		}
		updated = true
	}
	if !updated {
		t.Fatal("MODEL_POLICY rule not found")
	}
	provider := &blockingProvider{}
	engine.SetProvider(provider)
	start := time.Now()
	result, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "model-timeout", Mode: "step", Count: 1})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("model timeout not enforced, elapsed %v", elapsed)
	}
	if !result.Degraded || provider.calls != 1 {
		t.Fatalf("degraded = %v, calls = %d", result.Degraded, provider.calls)
	}
	events := allEvents(t, store, "ash-kingdom")
	timeoutEvent, fallback := false, false
	for _, ev := range events {
		if ev.Kind == "AgentDegraded" && ev.Payload["reason"] == "timeout" && ev.Payload["fallback"] == "L1" {
			timeoutEvent = true
		}
		if ev.Kind == "ActionStarted" && ev.Payload["actorId"] == "char_han_jin" && ev.Payload["kind"] == "OrganizeProduction" {
			fallback = true
		}
	}
	if !timeoutEvent || !fallback {
		t.Fatalf("timeout = %v, L1 fallback = %v", timeoutEvent, fallback)
	}
}

// V2.1 阶段 6：同一轮内连续失败达到阈值后熔断，不再反复调用模型。
func TestModelCircuitBreakerAfterConsecutiveFailures(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	provider := &fakeProvider{err: errors.New("model unavailable")}
	engine.SetProvider(provider)
	result, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "model-circuit", Mode: "batch", Count: 5})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !result.Degraded {
		t.Fatal("expected degraded result")
	}
	if provider.calls != 2 {
		t.Fatalf("provider calls = %d, want 2 (circuit opens after 2 failures)", provider.calls)
	}
	events := allEvents(t, store, "ash-kingdom")
	degradedCount := 0
	circuitSeen := false
	l1Seen := false
	for _, ev := range events {
		if ev.Kind == "AgentDegraded" {
			degradedCount++
			if ev.Payload["circuitOpen"] == true {
				circuitSeen = true
			}
		}
		if ev.Kind == "ActionStarted" {
			l1Seen = true
		}
	}
	if degradedCount != 2 || !circuitSeen {
		t.Fatalf("degraded events = %d, circuitOpen = %v", degradedCount, circuitSeen)
	}
	if !l1Seen {
		t.Fatal("L1 decisions did not continue after circuit opened")
	}
}

// V2.1 阶段 6：固定模型响应下，单步 30 次与批量 30 天结果一致（真实模型存在非确定性，不在此比较）。
func TestModelFixedResponsesStepEqualsBatch(t *testing.T) {
	fixed := func(view ActorView) (candidate, error) {
		if view.ActorID == "char_han_jin" {
			return candidate{
				Issuer: "agent", Kind: "RequestAid", TargetID: "city_gray_port",
				Args: map[string]any{"amount": 50}, Facts: []string{"gray_port_surplus"}, Level: 3,
			}, nil
		}
		return candidate{Issuer: "agent", Kind: "Wait", Level: 3}, nil
	}
	ctx := context.Background()
	stepStore, stepEngine := seededEngine(t)
	stepEngine.SetProvider(&recordingProvider{respond: fixed})
	for i := 0; i < 30; i++ {
		if _, err := stepEngine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: fmt.Sprintf("ms%d", i), Mode: "step", Count: 1}); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	batchStore, batchEngine := seededEngine(t)
	batchEngine.SetProvider(&recordingProvider{respond: fixed})
	if _, err := batchEngine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "mb30", Mode: "batch", Count: 30}); err != nil {
		t.Fatalf("batch: %v", err)
	}
	stepState, _ := stepStore.State(ctx, "ash-kingdom")
	batchState, _ := batchStore.State(ctx, "ash-kingdom")
	if stepState.World.TickNo != 30 || batchState.World.TickNo != 30 {
		t.Fatalf("ticks = %d / %d", stepState.World.TickNo, batchState.World.TickNo)
	}
	if stepState.World.HeadSeq != batchState.World.HeadSeq {
		t.Fatalf("head seq = %d / %d", stepState.World.HeadSeq, batchState.World.HeadSeq)
	}
	for _, res := range []string{"grain", "water", "charcoal"} {
		a := stockAmount(t, stepStore, "city_ash_capital", res)
		b := stockAmount(t, batchStore, "city_ash_capital", res)
		if a != b {
			t.Fatalf("capital %s = %d / %d", res, a, b)
		}
	}
	if stepState.Environment.DroughtBP != batchState.Environment.DroughtBP {
		t.Fatalf("drought = %d / %d", stepState.Environment.DroughtBP, batchState.Environment.DroughtBP)
	}
	for i := range stepState.Cities {
		a, b := stepState.Cities[i], batchState.Cities[i]
		if a.Population != b.Population || a.CrisisLevel != b.CrisisLevel || a.StabilityBP != b.StabilityBP {
			t.Fatalf("city %s differs: %+v vs %+v", a.EntityID, a, b)
		}
	}
	stepEvents := allEvents(t, stepStore, "ash-kingdom")
	batchEvents := allEvents(t, batchStore, "ash-kingdom")
	if len(stepEvents) != len(batchEvents) {
		t.Fatalf("event counts = %d / %d", len(stepEvents), len(batchEvents))
	}
	for i := range stepEvents {
		if stepEvents[i].Kind != batchEvents[i].Kind || stepEvents[i].TickNo != batchEvents[i].TickNo {
			t.Fatalf("event %d differs: %+v vs %+v", i, stepEvents[i], batchEvents[i])
		}
	}
	if stepState.Metrics.ActionsTotal != batchState.Metrics.ActionsTotal || stepState.Metrics.Trades != batchState.Metrics.Trades {
		t.Fatalf("metrics differ: %+v vs %+v", stepState.Metrics, batchState.Metrics)
	}
}
