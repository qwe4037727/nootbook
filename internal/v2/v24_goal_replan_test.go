package v2

import (
	"context"
	"testing"
)

// V2.4-P0-1：停滞目标在 deadline 临近且环境有更优方向时，应重规划并发出可追溯事件。
// 这里直接构造一个可复现的停滞目标场景，避免依赖长周期随机演化。
func TestV24StalledGoalReplan(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 120)

	// 关闭其他模板，只保留一个明显更优的方向，避免"更高评分"依赖随机性
	r := state.Rules["GOAL_GENERATION"]
	templates := configMap(r, "templates")
	for id := range templates {
		if id != "build_reserve" {
			templates[id] = map[string]any{"enabled": false}
		}
	}
	state.Rules["GOAL_GENERATION"] = r

	actorID := "char_han_jin"
	// 隔离：清空其他人物目标，避免他们的目标先触发重规划事件
	for id := range state.Goals {
		if id != actorID {
			state.Goals[id] = nil
		}
	}
	// 构造一个长期停滞的 active 目标：deadline 临近、进度 0
	state.Goals[actorID] = []Goal{{
		ID: "goal_stall_test", WorldID: state.World.ID, OwnerID: actorID,
		Kind: "build_reputation", Description: "停滞的声望目标",
		Priority: 40, ProgressBP: 0, DeadlineTick: 130, Status: "active",
		CreatedTick: 100, CompletionJSON: `{"reputation": 999999}`,
		CompletionChecks: map[string]any{"reputation": int64(999999)},
	}}
	d.tick = 120
	d.replanStalledGoals()

	g := state.Goals[actorID][0]
	if g.Status != "replanned" {
		t.Fatalf("停滞目标应被重规划，实际 status=%s", g.Status)
	}
	if len(d.events) == 0 {
		t.Fatal("重规划应发出 GoalUpdated 事件")
	}
	ev := d.events[0]
	if ev.Kind != "GoalUpdated" || ev.Trigger != "stalled_replan" || ev.GoalID != g.ID {
		t.Fatalf("事件字段不正确: %+v", ev)
	}
	if ev.StateBefore == nil || ev.StateAfter == nil {
		t.Fatal("GoalUpdated 必须带状态前后值")
	}
	payload := ev.Payload
	if payload["reason"] != "stalled_replan" || payload["replacementKind"] != "build_reserve" {
		t.Fatalf("事件 payload 缺少重规划原因/替代方向: %v", payload)
	}
}

// V2.4-P0-2：旧存档缺 replanStalledTicks 键时，重规划必须完全不触发（V2.3 行为兼容）。
func TestV24ReplanDisabledOnLegacyConfig(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 120)

	r := state.Rules["GOAL_GENERATION"]
	delete(r.Config, "replanStalledTicks")
	state.Rules["GOAL_GENERATION"] = r

	actorID := "char_han_jin"
	state.Goals[actorID] = []Goal{{
		ID: "goal_legacy", WorldID: state.World.ID, OwnerID: actorID,
		Kind: "build_reputation", Description: "旧存档目标",
		Priority: 40, ProgressBP: 0, DeadlineTick: 130, Status: "active",
	}}
	d.tick = 120
	d.replanStalledGoals()

	if state.Goals[actorID][0].Status != "active" {
		t.Fatal("旧配置（无 replanStalledTicks）不应触发重规划")
	}
	if len(d.events) != 0 {
		t.Fatal("旧配置下不应产生重规划事件")
	}
}

// V2.4-P0-3：重规划后应能立即生成新目标（active 数归零），且新目标带真实完成条件与因果。
func TestV24ReplanThenNewGoal(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 120)

	actorID := "char_han_jin"
	for id := range state.Goals {
		if id != actorID {
			state.Goals[id] = nil
		}
	}
	state.Goals[actorID] = []Goal{{
		ID: "goal_stall_then_new", WorldID: state.World.ID, OwnerID: actorID,
		Kind: "build_reputation", Description: "停滞目标", Priority: 40,
		ProgressBP: 0, DeadlineTick: 130, Status: "active", CreatedTick: 100,
	}}
	cs := state.Characters[actorID]
	cs.LastGoalTick = 0
	cs.Needs.SecurityBP = 6000
	cs.Needs.PurposeBP = 6000
	state.Characters[actorID] = cs
	d.tick = 120
	d.replanStalledGoals()
	d.reevaluateGoals()

	active := 0
	for _, g := range state.Goals[actorID] {
		if g.Status == "active" {
			active++
			if g.CompletionJSON == "" || g.CompletionJSON == "{}" {
				t.Fatalf("新目标必须带真实完成条件: %s", g.ID)
			}
		}
	}
	if active == 0 {
		t.Fatal("重规划后应生成至少一个 active 新目标")
	}
	hasCreated := false
	for _, ev := range d.events {
		if ev.Kind == "GoalCreated" {
			hasCreated = true
			if ev.GoalID == "" || ev.Trigger == "" {
				t.Fatalf("GoalCreated 缺少 goalId/trigger: %+v", ev)
			}
		}
	}
	if !hasCreated {
		t.Fatal("应发出 GoalCreated 事件")
	}
}

// V2.4-P0-4：maxActiveGoals 上限必须生效，避免目标无限增长。
func TestV24MaxActiveGoalsCap(t *testing.T) {
	store, _ := seededEngine(t)
	state, d := v22DayRun(t, store, 120)

	actorID := "char_han_jin"
	state.Goals[actorID] = []Goal{}
	cs := state.Characters[actorID]
	cs.LastGoalTick = 0
	state.Characters[actorID] = cs
	d.tick = 200 // 远超 cooldown

	for i := 0; i < 6; i++ {
		d.reevaluateGoals()
	}
	active := 0
	for _, g := range state.Goals[actorID] {
		if g.Status == "active" {
			active++
		}
	}
	if active > 3 {
		t.Fatalf("active 目标数应受 maxActiveGoals=3 限制，实际 %d", active)
	}
}

// V2.4-P0-5：真实批量推进 30 日不应产生无效 causeSeq。
func TestV24ThirtyDayCauseSeqValid(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	if _, err := engine.Run(ctx, RunCommand{
		WorldID: "ash-kingdom", IdempotencyKey: "v24-p0-cause-30d", Mode: "batch", Count: 30,
	}); err != nil {
		t.Fatalf("run 30d: %v", err)
	}
	evs := allEvents(t, store, "ash-kingdom")
	seqs := map[int64]bool{}
	for _, ev := range evs {
		seqs[ev.Seq] = true
	}
	withCause := 0
	for _, ev := range evs {
		if ev.CauseSeq > 0 {
			withCause++
			if !seqs[ev.CauseSeq] {
				t.Fatalf("事件 #%d 的 causeSeq=%d 指向不存在的事件", ev.Seq, ev.CauseSeq)
			}
		}
	}
	if withCause == 0 {
		t.Fatal("30 日内应存在带因果的事件")
	}
}
