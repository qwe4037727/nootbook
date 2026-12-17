package v2

import (
	"context"
	"database/sql"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

// v22DayRun 从当前存档构造一个可手动驱动 V2.2 机制的一天。
func v22DayRun(t *testing.T, store *Store, tick int64) (*SimState, *dayRun) {
	t.Helper()
	state, err := store.Snapshot(context.Background(), "ash-kingdom")
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	d := &dayRun{
		st: &state, tick: tick,
		actionLog:     map[string]*CharacterAction{},
		relationDirty: map[string]bool{},
		goalDirty:     map[string]bool{},
	}
	d.ensureV22Actors()
	return &state, d
}

// V2.2-1 生产规则关闭时消费必须继续（修复 settleEconomy 提前 return 的问题）。
// 注：人物仍可通过 OrganizeProduction 行动主动补粮，因此验证消费累计指标而非库存单调下降。
func TestV22ConsumptionContinuesWithoutProduction(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	if err := store.SetRuleEnabled(ctx, "ash-kingdom", "rule_resource_production", false); err != nil {
		t.Fatalf("disable production: %v", err)
	}
	runDays(t, engine, 5, "v22-no-prod")
	snap, err := store.Snapshot(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Metrics.Consumed["grain"] <= 0 || snap.Metrics.Consumed["water"] <= 0 {
		t.Fatalf("生产规则关闭后消费停止: consumed=%v（应持续消耗粮水）", snap.Metrics.Consumed)
	}
}

// V2.2-2 动态贸易：市场事实生成候选 → 校验执行 → 库存与统计真实变化 → 已用事实立即过期。
func TestV22DynamicTradeExecutes(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 10)

	beforeGive := state.amount("fac_caravan_league", "grain")
	beforeTake := state.amount("fac_northern_warlords", "horse")

	cands := d.marketCandidates("char_luo_sha")
	if len(cands) == 0 {
		t.Fatalf("罗砂持有北境粮缺+马余两条市场事实，应生成动态贸易候选")
	}
	cand := cands[0]
	if cand.Args["traderId"] != "fac_caravan_league" || cand.TargetID != "fac_northern_warlords" {
		t.Fatalf("候选对象错误: %+v", cand.Args)
	}
	rule := state.Rules["ALLOW_TRADE"]
	res := d.validateDynamicTrade(cand, rule)
	if !res.ok {
		t.Fatalf("动态贸易校验失败: %s", res.reason)
	}
	giveRes := cand.Args["giveResource"].(string)
	takeRes := cand.Args["takeResource"].(string)
	giveAmount := cand.Args["giveAmount"].(int64)
	takeAmount := cand.Args["takeAmount"].(int64)

	if got := state.amount("fac_caravan_league", giveRes); got != beforeGive-giveAmount {
		t.Fatalf("贸易方库存未减少: got=%d want=%d", got, beforeGive-giveAmount)
	}
	if got := state.amount("fac_northern_warlords", takeRes); got != beforeTake-takeAmount {
		t.Fatalf("目标方马匹未减少: got=%d want=%d", got, beforeTake-takeAmount)
	}
	if state.Metrics.Imported[takeRes] < takeAmount || state.Metrics.Exported[giveRes] < giveAmount {
		t.Fatalf("进出口统计未记录: imported=%v exported=%v", state.Metrics.Imported, state.Metrics.Exported)
	}
	// 已使用的市场事实必须立即过期，防止同一条信息重复交易
	for _, factKey := range cand.Facts {
		for _, k := range state.Knowledge["char_luo_sha"] {
			if k.FactKey == factKey && k.ExpiresTick == 0 {
				t.Fatalf("市场事实 %s 未在交易后过期", factKey)
			}
		}
	}
	// 贸易必须留下事件与行动记录
	foundTrade := false
	for _, ev := range d.events {
		if ev.Kind == "TradeExecuted" {
			foundTrade = true
			if len(ev.StateBefore) == 0 || len(ev.StateAfter) == 0 {
				t.Fatalf("TradeExecuted 缺少前后状态")
			}
		}
	}
	if !foundTrade {
		t.Fatalf("动态贸易未发出 TradeExecuted 事件")
	}
	if len(d.actionLog) == 0 {
		t.Fatalf("动态贸易未生成行动记录")
	}
	if state.Metrics.Trades < 1 {
		t.Fatalf("metrics.Trades 未增加")
	}
}

// V2.2-3 人物互动：分享信息 → 接收者获得知识 + 信任变化 + 社交记录。
func TestV22ShareInformationTransfersKnowledgeAndTrust(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 10)

	if state.hasFact("char_han_jin", "north_needs_horses", 10) {
		t.Fatalf("接收者不应预先持有该知识")
	}
	cand := candidate{
		ActorID: "char_luo_sha", Issuer: "character", Kind: "ShareInformation",
		TargetID: "char_han_jin", Args: map[string]any{"factKey": "north_needs_horses"}, Level: 1,
	}
	rule := state.Rules["ALLOW_SHARE_INFO"]
	res := d.validateShareInformation(cand, rule)
	if !res.ok {
		t.Fatalf("分享信息校验失败: %s", res.reason)
	}
	if !state.hasFact("char_han_jin", "north_needs_horses", 10) {
		t.Fatalf("接收者未获得分享的知识")
	}
	found := false
	for _, si := range state.Social {
		if si.Kind == "ShareInformation" && si.SrcID == "char_luo_sha" && si.DstID == "char_han_jin" {
			found = true
			if si.Outcome == "" {
				t.Fatalf("社交记录缺少结果")
			}
		}
	}
	if !found {
		t.Fatalf("缺少 ShareInformation 社交互动记录")
	}
	foundEvent := false
	for _, ev := range d.events {
		if ev.Kind == "SocialInteractionOccurred" && len(ev.Participants) == 2 {
			foundEvent = true
		}
	}
	if !foundEvent {
		t.Fatalf("分享信息未发出社交事件")
	}
}

// V2.2-4 援助：接收方自主判断接受 → 真实调拨资源 + stress_relief 持续影响每日只应用一次。
func TestV22OfferHelpAcceptedEffectAppliesOncePerDay(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 10)

	// 保证接收方信任足够 → 接受援助
	state.Relations = append(state.Relations, Relation{
		ID: "rel_v22_test_trust", WorldID: "ash-kingdom", SrcID: "char_tuoba", DstID: "char_han_jin",
		Kind: "信任", Strength: 80,
	})
	beforeSrc := state.amount("city_ash_capital", "grain")
	beforeDst := state.amount("city_wasteland_fort", "grain")

	cand := candidate{
		ActorID: "char_han_jin", Issuer: "character", Kind: "OfferHelp",
		TargetID: "char_tuoba", Args: map[string]any{"resourceKey": "grain", "amount": int64(20)}, Level: 1,
	}
	rule := state.Rules["ALLOW_OFFER_HELP"]
	res := d.validateOfferHelp(cand, rule)
	if !res.ok {
		t.Fatalf("援助校验失败: %s", res.reason)
	}
	if got := state.amount("city_wasteland_fort", "grain"); got != beforeDst+20 {
		t.Fatalf("援助资源未到达目标城市: got=%d want=%d", got, beforeDst+20)
	}
	if got := state.amount("city_ash_capital", "grain"); got != beforeSrc-20 {
		t.Fatalf("援助资源未从来源城市扣减: got=%d want=%d", got, beforeSrc-20)
	}
	var effID string
	for id, eff := range state.Effects {
		if eff.Kind == "stress_relief" && eff.TargetID == "char_tuoba" {
			effID = id
		}
	}
	if effID == "" {
		t.Fatalf("援助接受后未创建 stress_relief 持续影响")
	}

	// 援助当日不生效（StartTick = tick+1）
	d2 := &dayRun{st: state, tick: 10, actionLog: map[string]*CharacterAction{}, relationDirty: map[string]bool{}, goalDirty: map[string]bool{}}
	stressBefore := state.Characters["char_tuoba"].Needs.StressBP
	d2.applyActiveEffects()
	if state.Characters["char_tuoba"].Needs.StressBP != stressBefore {
		t.Fatalf("援助当日就生效了，应从次日开始")
	}

	// 次日应用一次
	d3 := &dayRun{st: state, tick: 11, actionLog: map[string]*CharacterAction{}, relationDirty: map[string]bool{}, goalDirty: map[string]bool{}}
	d3.applyActiveEffects()
	after1 := state.Characters["char_tuoba"].Needs.StressBP
	if after1 >= stressBefore {
		t.Fatalf("stress_relief 未生效: before=%d after=%d", stressBefore, after1)
	}
	// 同一天重复应用不得再扣（防重启/重试重复套用）
	d3.applyActiveEffects()
	if state.Characters["char_tuoba"].Needs.StressBP != after1 {
		t.Fatalf("同一天重复应用了持续影响")
	}
}

// V2.2-5 目标完成条件必须由真实世界状态验证并留下事件。
func TestV22GoalCompletionByRealState(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 10)

	state.adjust("city_ash_capital", "water", 400, "桶")
	goal := Goal{
		ID: "goal_v22_test", WorldID: "ash-kingdom", OwnerID: "char_su_he", Kind: "build_reserve",
		TargetID: "city_ash_capital", Description: "储水测试目标", Priority: 80, Status: "active",
		CreatedTick: 10,
		CompletionJSON: `{"stock":{"entityId":"city_ash_capital","resource":"water","atLeast":500}}`,
	}
	goal.CompletionChecks = decodeObject(goal.CompletionJSON)
	state.Goals["char_su_he"] = []Goal{goal}

	d.updateGoalProgress()
	completed := false
	for _, g := range state.Goals["char_su_he"] {
		if g.ID == "goal_v22_test" && g.Status == "completed" {
			completed = true
		}
	}
	if !completed {
		t.Fatalf("库存达标后目标未完成")
	}
	found := false
	for _, ev := range d.events {
		if ev.Kind == "GoalUpdated" {
			found = true
			if len(ev.StateAfter) == 0 {
				t.Fatalf("GoalUpdated 缺少状态后值")
			}
		}
	}
	if !found {
		t.Fatalf("目标完成未发出 GoalUpdated 事件")
	}
}

// V2.2-6 知识过期：到期知识对决策不可见，ActorView 也不再展示。
func TestV22KnowledgeExpiry(t *testing.T) {
	store, _ := seededEngine(t)
	state, _ := v22DayRun(t, store, 10)

	k := Knowledge{
		ID: "know_v22_expiry", WorldID: "ash-kingdom", OwnerID: "char_luo_sha",
		FactKey: "market_city_ash_capital_grain_shortage", Claim: "过期测试", Class: "Hypothesis",
		ConfidenceBP: 8000, KnownTick: 5, ExpiresTick: 10,
	}
	state.Knowledge["char_luo_sha"] = append(state.Knowledge["char_luo_sha"], k)

	if state.hasFact("char_luo_sha", "market_city_ash_capital_grain_shortage", 10) {
		t.Fatalf("到期知识仍被视为有效（ExpiresTick=10, tick=10）")
	}
	if !state.hasFact("char_luo_sha", "market_city_ash_capital_grain_shortage", 9) {
		t.Fatalf("未到期时知识应有效")
	}
	// 过期事实不应进入市场候选
	state.Knowledge["char_luo_sha"] = nil
	state.Knowledge["char_luo_sha"] = []Knowledge{k}
	d2 := &dayRun{st: state, tick: 10, actionLog: map[string]*CharacterAction{}, relationDirty: map[string]bool{}, goalDirty: map[string]bool{}}
	d2.ensureV22Actors()
	facts := d2.activeMarketFacts("char_luo_sha")
	for _, f := range facts {
		if f.FactKey == "market_city_ash_capital_grain_shortage" {
			t.Fatalf("过期市场事实仍参与候选生成")
		}
	}
}

// V2.2-7 失败惩罚随时间衰减，不会永久阻止人物重新决策。
func TestV22FailurePenaltyDecays(t *testing.T) {
	store, _ := seededEngine(t)
	state, _ := v22DayRun(t, store, 10)
	cs := state.Characters["char_su_he"]
	cs.ConsecutiveFailures = 3
	cs.LastFailureTick = 100

	recent := decayedFailurePenalty(state, cs, 101)
	later := decayedFailurePenalty(state, cs, 200)
	muchLater := decayedFailurePenalty(state, cs, 400)
	if recent <= 0 {
		t.Fatalf("刚失败时应有惩罚")
	}
	if later >= recent {
		t.Fatalf("惩罚未随时间衰减: recent=%d later=%d", recent, later)
	}
	if muchLater > later {
		t.Fatalf("惩罚随时间增长: later=%d muchLater=%d", later, muchLater)
	}
	_ = cs
}

// V2.2-8 持久化往返：决策/持续影响/社交/属性/目标新列在重启后完整恢复。
func TestV22PersistenceRoundtrip(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "v2")
	store, err := Open(dir, nil)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := store.CreateWorld(ctx, AshKingdomSeed()); err != nil {
		t.Fatalf("create: %v", err)
	}
	engine := NewEngine(store, nil)
	runDays(t, engine, 30, "v22-rt")

	// 记录运行中的决策/社交/影响数量
	snap, err := store.Snapshot(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	decisionsBefore := len(snap.Decisions)
	socialBefore := len(snap.Social)
	effectsBefore := len(snap.Effects)
	if decisionsBefore == 0 {
		t.Fatalf("30 天运行没有产生任何决策记录，可解释决策未工作")
	}
	if socialBefore == 0 {
		t.Fatalf("30 天运行没有产生任何人物互动记录")
	}
	store.Close()

	// 重开存档验证恢复
	store2, err := Open(dir, nil)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer store2.Close()
	snap2, err := store2.Snapshot(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("snapshot after reopen: %v", err)
	}
	if len(snap2.Decisions) != decisionsBefore {
		t.Fatalf("决策记录重启后不一致: before=%d after=%d", decisionsBefore, len(snap2.Decisions))
	}
	if len(snap2.Social) != socialBefore {
		t.Fatalf("社交互动重启后不一致: before=%d after=%d", socialBefore, len(snap2.Social))
	}
	if len(snap2.Effects) != effectsBefore {
		t.Fatalf("持续影响重启后不一致: before=%d after=%d", effectsBefore, len(snap2.Effects))
	}
	// 人物属性恢复
	for id := range snap.Characters {
		after := snap2.Characters[id]
		if after == nil {
			t.Fatalf("人物 %s 重启后状态丢失", id)
		}
		if after.TraitsJSON == "" {
			t.Fatalf("人物 %s 的 traits_json 未持久化", id)
		}
		if after.NeedsJSON == "" {
			t.Fatalf("人物 %s 的 needs_json 未持久化", id)
		}
		if after.Traits.RiskBP == 0 && after.Traits.CooperationBP == 0 {
			t.Fatalf("人物 %s 的属性解析为空", id)
		}
	}
	// 决策记录内容完整
	ids := make([]string, 0, len(snap.Decisions))
	for id := range snap.Decisions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	rec := snap2.Decisions[ids[0]]
	if rec.ActorID == "" || rec.TickNo <= 0 {
		t.Fatalf("决策记录字段不完整: %+v", rec)
	}
	// 目标生命周期字段恢复
	goals2, err := store2.Goals(ctx, "ash-kingdom", "char_han_jin")
	if err != nil || len(goals2) == 0 {
		t.Fatalf("目标读取失败: %v", err)
	}
}

// V2.2-9 新行动出现在人物的 AllowedActions 中。
func TestV22AllowedActionsIncludeNewBehaviors(t *testing.T) {
	store, engine := seededEngine(t)
	_ = store
	view, err := engine.ActorView(context.Background(), "ash-kingdom", "char_luo_sha")
	if err != nil {
		t.Fatalf("actor view: %v", err)
	}
	want := map[string]bool{"GatherMarketInfo": false, "ShareInformation": false, "OfferHelp": false, "Trade": false}
	for _, a := range view.AllowedActions {
		if _, ok := want[a]; ok {
			want[a] = true
		}
	}
	for action, ok := range want {
		if !ok {
			t.Fatalf("人物可执行行动缺少 %s: %v", action, view.AllowedActions)
		}
	}
	if view.Traits.RiskBP == 0 && view.Traits.CooperationBP == 0 && view.Traits.CommerceBP == 0 {
		t.Fatalf("ActorView 未暴露人物属性")
	}
	if len(view.Needs) == 0 {
		t.Fatalf("ActorView 未暴露人物需求")
	}
}

// V2.2-10 事件因果：世界事件读取接口能返回 V2.2 的因果与前后状态字段。
func TestV22EventCausalFieldsRoundtrip(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 10)
	// 触发一次动态贸易，产生带因果字段的事件
	cands := d.marketCandidates("char_luo_sha")
	if len(cands) == 0 {
		t.Skip("无动态贸易候选，跳过因果字段校验")
	}
	res := d.validateDynamicTrade(cands[0], state.Rules["ALLOW_TRADE"])
	if !res.ok {
		t.Fatalf("贸易校验失败: %s", res.reason)
	}
	if err := persistDayForTest(t, store, state, d); err != nil {
		t.Fatalf("persist: %v", err)
	}
	events, err := store.Events(context.Background(), "ash-kingdom", 0, 200)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	found := false
	for _, ev := range events {
		if ev.Kind == "TradeExecuted" {
			found = true
			if ev.Level != "important" {
				t.Fatalf("事件级别丢失: %q", ev.Level)
			}
			if len(ev.Participants) != 2 {
				t.Fatalf("参与者丢失: %v", ev.Participants)
			}
			if len(ev.StateBefore) == 0 || len(ev.StateAfter) == 0 {
				t.Fatalf("前后状态丢失: before=%v after=%v", ev.StateBefore, ev.StateAfter)
			}
			if ev.Trigger == "" {
				t.Fatalf("触发原因丢失")
			}
		}
	}
	if !found {
		t.Fatalf("持久化后未读到 TradeExecuted 事件")
	}
}

// V2.2-11 势力自主行为：商队势力周期性侦察市场 → 基于情报主动组织贸易。
func TestV22FactionTraderScoutsAndTrades(t *testing.T) {
	store, _ := seededEngine(t)
	ctx := context.Background()
	snap0, err := store.Snapshot(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	horseBefore := snap0.amount("fac_caravan_league", "horse")
	grainBefore := snap0.amount("fac_caravan_league", "grain")

	state, d := v22DayRun(t, store, 100)
	// 侦察：商队与烬城/北境均有关系，tick=100 时冷却已过
	d.factionScout("fac_caravan_league")
	if len(state.Knowledge["fac_caravan_league"]) == 0 {
		t.Fatalf("商队侦察未获得任何市场情报")
	}

	// 基于情报生成贸易候选并执行
	cands := d.factionTradeCandidates("fac_caravan_league")
	if len(cands) == 0 {
		t.Fatalf("商队已获得市场情报但未生成贸易候选")
	}
	res := d.validateFactionTrade(cands[0], state.Rules["ALLOW_TRADE"])
	if !res.ok {
		t.Fatalf("势力贸易校验失败: %s", res.reason)
	}
	// 交易后势力库存真实变化：给出资源减少，换入资源增加
	giveRes := cands[0].Args["giveResource"].(string)
	takeRes := cands[0].Args["takeResource"].(string)
	giveBefore, takeBefore := mapBeforeOf(giveRes, horseBefore, grainBefore), mapBeforeOf(takeRes, horseBefore, grainBefore)
	if state.amount("fac_caravan_league", giveRes) >= giveBefore {
		t.Fatalf("势力给出资源未减少: %s before=%d after=%d", giveRes, giveBefore, state.amount("fac_caravan_league", giveRes))
	}
	if state.amount("fac_caravan_league", takeRes) <= takeBefore {
		t.Fatalf("势力未收到换入资源: %s before=%d after=%d", takeRes, takeBefore, state.amount("fac_caravan_league", takeRes))
	}
	// 使用过的情报必须过期
	for _, factKey := range cands[0].Facts {
		for _, k := range state.Knowledge["fac_caravan_league"] {
			if k.FactKey == factKey && k.ExpiresTick == 0 {
				t.Fatalf("情报 %s 未在交易后过期", factKey)
			}
		}
	}
	// 事件留痕
	foundScout := false
	for _, ev := range d.events {
		if ev.Kind == "MarketScouted" {
			foundScout = true
		}
	}
	if !foundScout {
		t.Fatalf("侦察未留下 MarketScouted 事件")
	}
}

func mapBeforeOf(res string, horse, grain int64) int64 {
	if res == "horse" {
		return horse
	}
	return grain
}

// persistDayForTest 把事件按 Run 的真实写入路径（完整列集）写入存档。
func persistDayForTest(t *testing.T, store *Store, state *SimState, d *dayRun) error {
	t.Helper()
	ctx := context.Background()
	return store.withTx(ctx, func(tx *sql.Tx) error {
		now := time.Now().UnixMilli()
		for idx, ev := range d.events {
			seq := state.World.HeadSeq + int64(idx) + 1
			if _, err := tx.ExecContext(ctx, `INSERT INTO world_event(seq,world_id,tick_no,minute,actor_id,kind,summary,class,event_level,
				participants_json,location_id,related_json,trigger,cause_seq,cause_seqs_json,goal_id,state_before_json,state_after_json,impact_json,payload_json,created_ms)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, seq, "ash-kingdom", ev.TickNo, 1440, ev.ActorID, ev.Kind, ev.Summary,
				ev.Class, ev.Level, mustJSON(ev.Participants), ev.LocationID, mustJSON(ev.Related), ev.Trigger,
				0, mustJSON(ev.CauseSeqs), ev.GoalID, mustJSON(ev.StateBefore),
				mustJSON(ev.StateAfter), mustJSON(ev.Impact), mustJSON(ev.Payload), now); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE world SET head_seq = ? WHERE id = ?`, state.World.HeadSeq+int64(len(d.events)), "ash-kingdom")
		return err
	})
}
