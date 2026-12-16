package v2

import (
	"context"
	"strings"
	"testing"
)

// V2.1 回归：旧内核会持续产生 0→0 资源事件，并反复生成同一失败行动。
func TestV21NoNoopEventsAndNoRepeatedFailedActions(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	for i := 0; i < 30; i++ {
		if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "repro-" + string(rune('a'+i)), Mode: "step", Count: 1}); err != nil {
			t.Fatalf("run day %d: %v", i+1, err)
		}
	}
	events, err := store.Events(ctx, "ash-kingdom", 0, 200)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	// 读取全部事件（分页）。
	all := append([]Event{}, events...)
	after := int64(0)
	if len(all) > 0 {
		after = all[len(all)-1].Seq
	}
	for {
		page, err := store.Events(ctx, "ash-kingdom", after, 200)
		if err != nil {
			t.Fatalf("events page: %v", err)
		}
		if len(page) == 0 {
			break
		}
		all = append(all, page...)
		after = page[len(page)-1].Seq
	}
	noop := 0
	repeatedFail := map[string]int{}
	for _, event := range all {
		if event.Kind == "ResourceChanged" {
			before, _ := event.Payload["before"].(float64)
			afterValue, _ := event.Payload["after"].(float64)
			if before == afterValue {
				noop++
			}
		}
		if event.Kind == "ActionRejected" {
			kind, _ := event.Payload["kind"].(string)
			key := event.ActorID + "|" + kind
			repeatedFail[key]++
		}
	}
	if noop > 0 {
		t.Fatalf("found %d no-op ResourceChanged events in %d events", noop, len(all))
	}
	for key, count := range repeatedFail {
		if count > 4 {
			t.Fatalf("actor %s repeated failed action %d times without adapting", key, count)
		}
	}
}

// V2.1 回归：实体获得此前没有记录的资源时，旧内核对零行执行 UPDATE 导致库存丢失。
func TestV21TransferPersistsNewResourceStock(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	// day 3 L1 会提出交易：商队联盟付出马匹，换取北境军阀的粮食。
	if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "trade-3", Mode: "batch", Count: 3}); err != nil {
		t.Fatalf("run: %v", err)
	}
	found := false
	state, err := store.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	for _, stock := range state.Stocks {
		if stock.EntityID == "fac_caravan_league" && stock.ResourceKey == "grain" && stock.Amount > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("caravan league grain stock missing after trade: %+v", state.Stocks)
	}
}

// V2.1 停滞检测器自测：存在未解决危机且可行动主体时，连续 30 日无实质变化必须输出窗口与诊断。
func TestV21StallAnalysisDetectsInactivity(t *testing.T) {
	events := []Event{
		{Seq: 1, TickNo: 5, Kind: "FoodShortageAlert", Class: "Canon", Payload: map[string]any{"entityId": "city_a", "level": float64(4), "severity": "entered"}},
		{Seq: 2, TickNo: 5, Kind: "FoodShortageAlert", Class: "Canon", Payload: map[string]any{"entityId": "city_a", "level": float64(4), "severity": "milestone"}},
		{Seq: 3, TickNo: 40, Kind: "ActionRejected", Class: "Canon", ActorID: "char_x", Payload: map[string]any{"kind": "Trade", "reason": "RULE_REJECTED"}},
		{Seq: 4, TickNo: 41, Kind: "ActionRejected", Class: "Canon", ActorID: "char_x", Payload: map[string]any{"kind": "Trade", "reason": "RULE_REJECTED"}},
	}
	windows, maxStreak, assessments := longRunStallAnalysis(events, 45, false)
	if maxStreak < 30 {
		t.Fatalf("expected stall streak >= 30, got %d (%v)", maxStreak, windows)
	}
	if len(windows) == 0 {
		t.Fatalf("expected stall window for 30 idle days, got none (max %d)", maxStreak)
	}
	foundCrisis := false
	for _, a := range assessments {
		if strings.Contains(a, "未解决危机") {
			foundCrisis = true
		}
	}
	if !foundCrisis {
		t.Fatalf("expected unresolved-crisis assessment, got %v", assessments)
	}
	// 终局世界的窗口应被判定为合理停止而非异常停滞
	_, _, endedAssess := longRunStallAnalysis(events, 45, true)
	if len(endedAssess) == 0 || !strings.Contains(endedAssess[0], "终局") {
		t.Fatalf("expected terminal assessment, got %v", endedAssess)
	}
}

// V2.1 回归：批量推进（一次 Run 多天）中，已就绪的作者提案只能执行一次，
// 旧内核会在批内每天重复读取 ready 提案并重复执行/重复拒绝。
func TestV21ReadyProposalExecutesOncePerBatch(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	_, head, err := store.Head(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	proposal := Proposal{
		ID: "prop_author_batch_once", WorldID: "ash-kingdom", ActorID: "char_han_jin", Issuer: "author",
		Kind: "OpenGranary", TargetID: "city_ash_capital", ArgsJSON: `{"amount":50}`, FactsJSON: `[]`,
		Status: "ready", BaseSeq: head, CreatedMS: 1,
	}
	if err := store.SaveProposal(ctx, proposal); err != nil {
		t.Fatalf("save proposal: %v", err)
	}
	if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "batch-once", Mode: "batch", Count: 10}); err != nil {
		t.Fatalf("run batch: %v", err)
	}
	events := allEvents(t, store, "ash-kingdom")
	opened, rejected := 0, 0
	for _, e := range events {
		switch e.Kind {
		case "GranaryOpened":
			if e.ActorID == "char_han_jin" {
				opened++
			}
		case "ActionRejected":
			if e.ActorID == "char_han_jin" && e.Payload["kind"] == "OpenGranary" {
				rejected++
			}
		}
	}
	if opened != 1 || rejected != 0 {
		t.Fatalf("ready proposal should execute exactly once in a batch: opened=%d rejected=%d", opened, rejected)
	}
	props, err := store.Proposals(ctx, "ash-kingdom", "")
	if err != nil {
		t.Fatalf("proposals: %v", err)
	}
	executed := 0
	for _, p := range props {
		if p.ID == proposal.ID && p.Status == "executed" {
			executed++
		}
	}
	if executed != 1 {
		t.Fatalf("author proposal status not updated to executed exactly once: %+v", props)
	}
}

// V2.1 回归：持续资源压力与旱灾必须产生真实社会后果（危机、迁移、人口变化、城市衰败/废弃），
// 而不是库存归零后一切照旧。
func TestV21DepletionHasSocialConsequences(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	runDays(t, engine, 100, "deplete")
	state, err := store.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if state.Metrics.CrisesStarted == 0 {
		t.Fatalf("no crisis occurred in 100 days: %+v", state.Metrics)
	}
	if state.Metrics.Migrations == 0 {
		t.Fatalf("no migration occurred in 100 days: %+v", state.Metrics)
	}
	socialChange := false
	for _, city := range state.Cities {
		if city.Population < city.InitialPopulation || city.Status != "active" || city.CrisisLevel > 0 {
			socialChange = true
		}
	}
	if !socialChange {
		t.Fatalf("no social consequence observed in cities: %+v", state.Cities)
	}
	// 废弃城市必须停止生产消费且不在世界仍存续时留下幽灵人口。
	for _, city := range state.Cities {
		if city.Status != "abandoned" || state.World.Status == "ended" {
			continue
		}
		if city.Population != 0 {
			t.Fatalf("abandoned city %s still has population %d", city.EntityID, city.Population)
		}
		for key, f := range city.Forecast {
			if f.DailyProduction != 0 || f.DailyConsumption != 0 {
				t.Fatalf("abandoned city %s still has flow forecast %s: %+v", city.EntityID, key, f)
			}
		}
	}
	events := allEvents(t, store, "ash-kingdom")
	consequenceKinds := map[string]int{}
	for _, event := range events {
		consequenceKinds[event.Kind]++
	}
	for _, kind := range []string{"FoodShortageAlert", "MigrationOccurred", "PopulationDied", "CityDeclining"} {
		if consequenceKinds[kind] == 0 {
			t.Fatalf("missing social consequence event %s in %v", kind, consequenceKinds)
		}
	}
}
