package v2

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// V2.2 的通用机制层：属性、需求、关系维度、持续影响、目标条件与决策依据。
// 所有差异均来自规则配置或实体属性，不在引擎中写死任何灰烬王国角色/城市。

func clampBP(v int64) int64 { return clampInt(v, 0, 10000) }

// sortedKeys 返回 map[string]bool 的键的稳定排序，保证候选生成与地图遍历顺序无关（可复现性）。
func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func defaultTraits() CharacterTraits {
	return CharacterTraits{
		RiskBP: 3500, SelfInterestBP: 5000, AmbitionBP: 4500,
		CooperationBP: 5500, PrincipleBP: 6000, GovernanceBP: 5000,
		CommerceBP: 5000, SocialBP: 5000, ExecutionBP: 5500,
	}
}

func defaultNeeds() CharacterNeeds {
	return CharacterNeeds{
		SurvivalBP: 2000, SecurityBP: 3000, WealthBP: 3000, SocialBP: 3000,
		ReputationBP: 3000, InfluenceBP: 3000, DutyBP: 3000, PurposeBP: 3000,
		StressBP: 1000, Wealth: 0, Reputation: 0, RecentGain: 0,
	}
}

func normalizeTraits(obj map[string]any) CharacterTraits {
	t := defaultTraits()
	applyTraitMap(&t, obj)
	return t
}

func applyTraitMap(t *CharacterTraits, obj map[string]any) {
	if obj == nil {
		return
	}
	pairs := []struct {
		key string
		dst *int64
	}{
		{"riskBp", &t.RiskBP}, {"selfInterestBp", &t.SelfInterestBP}, {"ambitionBp", &t.AmbitionBP},
		{"cooperationBp", &t.CooperationBP}, {"principleBp", &t.PrincipleBP}, {"governanceBp", &t.GovernanceBP},
		{"commerceBp", &t.CommerceBP}, {"socialBp", &t.SocialBP}, {"executionBp", &t.ExecutionBP},
	}
	for _, p := range pairs {
		if raw, ok := obj[p.key]; ok {
			*p.dst = clampBP(anyInt(raw, *p.dst))
		}
	}
}

func normalizeNeeds(obj map[string]any) CharacterNeeds {
	n := defaultNeeds()
	if obj == nil {
		return n
	}
	pairs := []struct {
		key string
		dst *int64
	}{
		{"survivalBp", &n.SurvivalBP}, {"securityBp", &n.SecurityBP}, {"wealthBp", &n.WealthBP},
		{"socialBp", &n.SocialBP}, {"reputationBp", &n.ReputationBP}, {"influenceBp", &n.InfluenceBP},
		{"dutyBp", &n.DutyBP}, {"purposeBp", &n.PurposeBP}, {"stressBp", &n.StressBP},
	}
	for _, p := range pairs {
		if raw, ok := obj[p.key]; ok {
			*p.dst = clampBP(anyInt(raw, *p.dst))
		}
	}
	if v, ok := obj["wealth"]; ok {
		n.Wealth = anyInt(v, n.Wealth)
	}
	if v, ok := obj["reputation"]; ok {
		n.Reputation = anyInt(v, n.Reputation)
	}
	if v, ok := obj["recentGain"]; ok {
		n.RecentGain = anyInt(v, n.RecentGain)
	}
	if v, ok := obj["updatedTick"]; ok {
		n.UpdatedTick = anyInt(v, n.UpdatedTick)
	}
	return n
}

// ensureV22Actors 为旧存档中的人物补默认属性与需求；已有值保持不变。
func (d *dayRun) ensureV22Actors() {
	st := d.st
	rule := st.Rules["CHARACTER_TRAITS"]
	defaults := defaultTraits()
	overrides := map[string]any{}
	if rule.Enabled {
		defaults = normalizeTraits(configMap(rule, "defaults"))
		overrides = configMap(rule, "byRole")
	}
	for _, id := range sortedActors(st) {
		cs := st.Characters[id]
		if cs == nil {
			continue
		}
		zero := true
		for _, v := range []int64{cs.Traits.RiskBP, cs.Traits.SelfInterestBP, cs.Traits.AmbitionBP, cs.Traits.CooperationBP,
			cs.Traits.PrincipleBP, cs.Traits.GovernanceBP, cs.Traits.CommerceBP, cs.Traits.SocialBP, cs.Traits.ExecutionBP} {
			if v != 0 {
				zero = false
				break
			}
		}
		if zero {
			cs.Traits = defaults
			role := st.Profiles[id].Role
			if raw, ok := overrides[role]; ok {
				applyTraitMap(&cs.Traits, asMap(raw))
			}
		}
		if cs.Needs.UpdatedTick == 0 {
			cs.Needs = defaultNeeds()
		}
		cs.TraitsJSON = mustJSON(cs.Traits)
	}
}

// updateNeeds 由真实世界状态计算需求紧迫度（BP 越高越急迫），禁止随机增减。
func (d *dayRun) updateNeeds(actorID string) {
	st := d.st
	cs := st.Characters[actorID]
	if cs == nil {
		return
	}
	city := st.Cities[cs.LocationID]
	needsRule := st.Rules["NEEDS_MODEL"]
	criticalDays := configInt(needsRule, "criticalDays", 3)
	severeDays := configInt(needsRule, "severeDays", 10)
	crisisLevel := configInt(needsRule, "crisisSurvivalLevel", 4)
	lowStability := configInt(needsRule, "lowStabilityBp", 4000)
	n := cs.Needs
	if n.UpdatedTick > 0 {
		n.RecentGain = n.RecentGain * 9 / 10
	}
	survival, security := int64(1500), int64(2500)
	if city != nil && city.Status != "abandoned" && city.Population > 0 {
		gdl := grainDaysLeft(st, city)
		wdl := waterDaysLeft(st, city)
		if city.UnmetGrain > 0 || city.UnmetWater > 0 || city.CrisisLevel >= crisisLevel {
			survival = 9500
			security = 9000
		} else if gdl >= 0 && gdl <= criticalDays || wdl >= 0 && wdl <= criticalDays {
			survival = 8000
			security = 7800
		} else if gdl >= 0 && gdl <= severeDays || wdl >= 0 && wdl <= severeDays {
			survival = 5500
			security = 6000
		} else if city.CrisisLevel >= 2 {
			security = 6500
		}
		if city.StabilityBP < lowStability {
			security = max64(security, 7000)
		}
	}
	n.SurvivalBP = survival
	n.SecurityBP = security
	n.WealthBP = clampBP(8000 - n.Wealth*20)
	n.ReputationBP = clampBP(7000 - n.Reputation*15)
	n.InfluenceBP = clampBP(3000 + cs.Traits.AmbitionBP/2 + max64(0, 6000-n.Reputation*10)/4)
	trusts := []int64{}
	for _, rel := range st.Relations {
		if rel.SrcID != actorID || rel.DstID == actorID {
			continue
		}
		if rel.Kind == "信任" || rel.Kind == "好感" || rel.Kind == "效忠" {
			trusts = append(trusts, rel.Strength)
		}
	}
	if len(trusts) == 0 {
		n.SocialBP = 6500
	} else {
		sort.Slice(trusts, func(i, j int) bool { return trusts[i] < trusts[j] })
		n.SocialBP = clampBP(8000 - clampInt(trusts[0]*60, 0, 8000))
	}
	roleDuty := int64(2500)
	switch st.Profiles[actorID].Role {
	case "城主", "粮官":
		roleDuty = 5000
	case "祭司", "北境使者", "商队首领":
		roleDuty = 4000
	}
	if city != nil && city.CrisisLevel >= 2 {
		roleDuty += city.CrisisLevel * 500
	}
	n.DutyBP = clampBP(roleDuty)
	hasGoal := false
	for _, g := range st.Goals[actorID] {
		if g.Status == "active" {
			hasGoal = true
			break
		}
	}
	n.PurposeBP = 2500
	if !hasGoal {
		n.PurposeBP = configInt(needsRule, "idlePurposeBp", 7500)
	}
	penalty := decayedFailurePenalty(st, cs, d.tick)
	n.StressBP = clampBP(1000 + penalty*configInt(needsRule, "stressPerFailure", 40) + n.SurvivalBP/4)
	if n.StressBP > 9000 {
		n.StressBP = 9000
	}
	n.UpdatedTick = d.tick
	cs.Needs = n
	cs.NeedsJSON = mustJSON(n)
	cs.UpdatedTick = d.tick
}

func decayedFailurePenalty(st *SimState, cs *CharacterState, tick int64) int64 {
	if cs == nil || cs.ConsecutiveFailures <= 0 {
		return 0
	}
	rule := st.Rules["ACTION_LIMIT"]
	per := configInt(rule, "failurePenaltyUtility", 120)
	if per <= 0 {
		per = 120
	}
	last := cs.LastFailureTick
	if last == 0 {
		last = cs.LastActionTick
	}
	decay := configInt(rule, "failureDecayPerTick", 8)
	if decay <= 0 {
		decay = 8
	}
	age := tick - last
	if age < 0 {
		age = 0
	}
	penalty := cs.ConsecutiveFailures*min64(40, per/3) - age*decay
	return clampInt(penalty, 0, min64(80, per/2))
}

// socialRelationKinds 列出可计算的人物关系维度。
var socialRelationKinds = []string{"信任", "好感", "利益依赖", "敌意"}

func findDirectedRelation(st *SimState, src, dst, kind string) int {
	for i := range st.Relations {
		if st.Relations[i].SrcID == src && st.Relations[i].DstID == dst && st.Relations[i].Kind == kind {
			return i
		}
	}
	return -1
}

// adjustSocialRelation 只更新/创建指定维度的有向关系，绝不复用其他语义的关系。
func (d *dayRun) adjustSocialRelation(src, dst, kind string, delta int64, reason string, causeIdx int) int64 {
	st := d.st
	rule := st.Rules["RELATION_DYNAMICS"]
	if !rule.Enabled || delta == 0 || src == dst {
		return 0
	}
	idx := findDirectedRelation(st, src, dst, kind)
	before := configInt(rule, "newRelationDefault", 20)
	relID := ""
	if idx >= 0 {
		before = st.Relations[idx].Strength
		relID = st.Relations[idx].ID
	} else {
		relID = "rel_social_" + src + "_" + dst + "_" + kind
	}
	after := clampInt(before+delta, configInt(rule, "minStrength", -100), configInt(rule, "maxStrength", 100))
	if after == before && idx >= 0 {
		return 0
	}
	if idx >= 0 {
		st.Relations[idx].Strength = after
	} else {
		st.Relations = append(st.Relations, Relation{ID: relID, WorldID: st.World.ID, SrcID: src, DstID: dst, Kind: kind, Strength: after})
		idx = len(st.Relations) - 1
	}
	d.touchRelation(relID)
	st.Metrics.RelationChanges++
	seqSeq := d.nextSeqHint()
	d.emit(eventSpec{
		TickNo: d.tick, ActorID: src, Kind: "RelationChanged", Class: "Canon", Level: "important",
		Participants: []string{src, dst}, Related: []string{relID}, Trigger: reason, CauseIdx: causeIdx,
		StateBefore: map[string]any{"strength": before}, StateAfter: map[string]any{"strength": after},
		Impact:  map[string]any{"relationKind": kind, "delta": after - before},
		Summary: fmt.Sprintf("%s 对 %s 的「%s」%d → %d（%s）", actorName(st, src), actorName(st, dst), kind, before, after, reason),
		Payload: map[string]any{
			"relationId": relID, "srcId": src, "dstId": dst, "kind": kind, "scope": "character",
			"before": before, "after": after, "delta": after - before, "reason": reason, "causeSeqHint": seqSeq,
		},
	})
	return after - before
}

func (d *dayRun) nextSeqHint() int64 {
	return d.st.World.HeadSeq + int64(len(d.events)) + 1
}

func (d *dayRun) recordSocial(kind, src, dst, motive, outcome string, causeIdx int, result map[string]any) string {
	id := "soc_" + fmt.Sprintf("%d_%s_%s_%s_%d", d.tick, src, dst, kind, d.actionSeq)
	d.actionSeq++
	rec := SocialInteraction{
		ID: id, WorldID: d.st.World.ID, TickNo: d.tick, SrcID: src, DstID: dst, Kind: kind,
		Motive: motive, Outcome: outcome, Result: result, SourceSeq: d.nextSeqHint(),
	}
	d.social = append(d.social, rec)
	d.st.Social[id] = rec
	if causeIdx >= 0 && causeIdx < len(d.events) {
		rec.SourceSeq = d.st.World.HeadSeq + int64(causeIdx) + 1
	}
	return id
}

// recordDecision 保存可审查的依据，不保存模型内部思维过程。
func (d *dayRun) recordDecision(actorID string, choices []actorChoice, chosen candidate, reason string) string {
	id := "dec_" + fmt.Sprintf("%d_%s_%d", d.tick, actorID, len(d.decisions)+1)
	rec := DecisionRecord{
		ID: id, WorldID: d.st.World.ID, ActorID: actorID, TickNo: d.tick,
		Chosen: chosen.Kind, Waited: chosen.Kind == "", Reason: reason,
		Facts: []string{}, GoalIDs: []string{}, Result: map[string]any{},
		CauseSeq: d.nextSeqHint(), CreatedMS: time.Now().UnixMilli(),
	}
	cs := d.st.Characters[actorID]
	if cs != nil {
		rec.Needs = map[string]int64{
			"survival": cs.Needs.SurvivalBP, "security": cs.Needs.SecurityBP, "wealth": cs.Needs.WealthBP,
			"social": cs.Needs.SocialBP, "reputation": cs.Needs.ReputationBP, "influence": cs.Needs.InfluenceBP,
			"duty": cs.Needs.DutyBP, "purpose": cs.Needs.PurposeBP, "stress": cs.Needs.StressBP,
		}
	}
	for _, k := range d.st.Knowledge[actorID] {
		if k.KnownTick <= d.tick && (k.RevokedTick == 0 || k.RevokedTick > d.tick) && (k.ExpiresTick == 0 || k.ExpiresTick > d.tick) {
			rec.Facts = append(rec.Facts, k.FactKey)
		}
	}
	for _, g := range d.st.Goals[actorID] {
		if g.Status == "active" {
			rec.GoalIDs = append(rec.GoalIDs, g.ID)
		}
	}
	for _, ch := range choices {
		rec.Candidates = append(rec.Candidates, DecisionCandidate{
			Kind: ch.cand.Kind, Score: ch.utility, Reason: ch.reason,
		})
	}
	if len(rec.Candidates) > 12 {
		rec.Candidates = rec.Candidates[:12]
	}
	d.decisions = append(d.decisions, rec)
	d.st.Decisions[id] = rec
	return id
}

func (d *dayRun) finalizeDecision(cand candidate, reason string, executed bool) {
	if cand.DecisionID == "" {
		return
	}
	for i := range d.decisions {
		if d.decisions[i].ID != cand.DecisionID {
			continue
		}
		d.decisions[i].Result = map[string]any{"accepted": executed, "reason": reason}
		if !executed {
			d.decisions[i].Reason = reason
		}
		d.st.Decisions[cand.DecisionID] = d.decisions[i]
		return
	}
}

// addEffect 创建来源于具体事件的持续影响；last_applied_tick 设为起始日前一日，保证只在后续日生效一次/日。
func (d *dayRun) addEffect(kind, targetID string, magnitudeBP, durationTicks int64, payload map[string]any) {
	if durationTicks <= 0 {
		return
	}
	id := "eff_" + fmt.Sprintf("%d_%s_%s_%d", d.tick, kind, targetID, d.actionSeq)
	d.actionSeq++
	eff := ActiveEffect{
		ID: id, WorldID: d.st.World.ID, SourceSeq: d.nextSeqHint(), Kind: kind, TargetID: targetID,
		MagnitudeBP: magnitudeBP, StartTick: d.tick + 1, UntilTick: d.tick + durationTicks,
		LastAppliedTick: d.tick, Status: "active", Payload: payload,
	}
	d.effects = append(d.effects, eff)
	d.st.Effects[id] = eff
}

// applyActiveEffects 按日应用持续影响。每个 effect 每天最多应用一次，重启后不会重复套用。
func (d *dayRun) applyActiveEffects() {
	st := d.st
	ids := make([]string, 0, len(st.Effects))
	for id := range st.Effects {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		eff := st.Effects[id]
		if eff.Status != "active" {
			continue
		}
		if eff.UntilTick < d.tick {
			eff.Status = "expired"
			st.Effects[id] = eff
			continue
		}
		if eff.LastAppliedTick >= d.tick || d.tick < eff.StartTick {
			continue
		}
		switch eff.Kind {
		case "productivity_boost":
			if cs := st.Cities[eff.TargetID]; cs != nil && cs.Status != "abandoned" {
				cs.BoostUntilTick = max64(cs.BoostUntilTick, eff.UntilTick)
				cs.BoostBP = max64(cs.BoostBP, eff.MagnitudeBP)
				cs.ProductivityBP = cityProductivity(st, cs, d.tick)
			}
		case "stress_relief":
			if cs := st.Characters[eff.TargetID]; cs != nil {
				stress := cs.Needs.StressBP - eff.MagnitudeBP
				cs.Needs.StressBP = clampBP(stress)
				cs.Needs.UpdatedTick = d.tick
				cs.NeedsJSON = mustJSON(cs.Needs)
			}
		}
		eff.LastAppliedTick = d.tick
		st.Effects[id] = eff
	}
}

// evaluateGoalCondition 仅用真实世界状态判断目标完成/失败条件。
func evaluateGoalCondition(st *SimState, ownerID string, obj map[string]any) (bool, int64) {
	if len(obj) == 0 {
		return false, 0
	}
	if raw, ok := obj["fact"]; ok {
		key := anyString(raw, "")
		return st.hasFact(ownerID, key, st.World.TickNo+1), boolBP(st.hasFact(ownerID, key, st.World.TickNo+1))
	}
	if raw, ok := obj["stock"]; ok {
		cfg := asMap(raw)
		entityID := mapStringValue(cfg, "entityId", "")
		res := mapStringValue(cfg, "resource", "grain")
		target := mapIntValue(cfg, "atLeast", 0)
		cur := st.amount(entityID, res)
		if target <= 0 {
			return false, 0
		}
		return cur >= target, clampInt(cur*10000/target, 0, 10000)
	}
	if raw, ok := obj["relation"]; ok {
		cfg := asMap(raw)
		src := mapStringValue(cfg, "srcId", ownerID)
		dst := mapStringValue(cfg, "dstId", "")
		kind := mapStringValue(cfg, "kind", "信任")
		target := mapIntValue(cfg, "atLeast", 0)
		cur := int64(0)
		if idx := findDirectedRelation(st, src, dst, kind); idx >= 0 {
			cur = st.Relations[idx].Strength
		}
		return cur >= target, clampInt((cur+100)*5000/200, 0, 10000)
	}
	if raw, ok := obj["metric"]; ok {
		cfg := asMap(raw)
		field := mapStringValue(cfg, "field", "")
		target := mapIntValue(cfg, "atLeast", 0)
		cur := metricField(st.Metrics, field)
		return cur >= target, clampInt(cur*10000/max64(1, target), 0, 10000)
	}
	if raw, ok := obj["reputation"]; ok {
		target := anyInt(raw, 0)
		cur := int64(0)
		if cs := st.Characters[ownerID]; cs != nil {
			cur = cs.Needs.Reputation
		}
		return cur >= target, clampInt(cur*10000/max64(1, target), 0, 10000)
	}
	return false, 0
}

func boolBP(v bool) int64 {
	if v {
		return 10000
	}
	return 0
}

func metricField(m WorldMetrics, field string) int64 {
	switch field {
	case "trades":
		return m.Trades
	case "migrations":
		return m.Migrations
	case "actionsSucceeded":
		return m.ActionsSucceeded
	case "relationChanges":
		return m.RelationChanges
	case "effectiveEvents":
		return m.EffectiveEvents
	}
	return 0
}

// updateGoalProgress 用真实条件刷新目标进度，并在条件成立时完成/失败。
func (d *dayRun) updateGoalProgress() {
	st := d.st
	owners := make([]string, 0, len(st.Goals))
	for owner := range st.Goals {
		owners = append(owners, owner)
	}
	sort.Strings(owners)
	for _, owner := range owners {
		for i := range st.Goals[owner] {
			g := &st.Goals[owner][i]
			if g.Status != "active" {
				continue
			}
			before := g.ProgressBP
			if g.CompletionChecks != nil {
				done, progress := evaluateGoalCondition(st, owner, g.CompletionChecks)
				g.ProgressBP = max64(g.ProgressBP, progress)
				if done {
					g.Status = "completed"
					g.UpdatedTick = d.tick
					d.touchGoal(g.ID)
					d.emit(eventSpec{
						TickNo: d.tick, ActorID: owner, Kind: "GoalUpdated", Class: "Canon", Level: "important",
						GoalID: g.ID, Trigger: "completion_condition_met", CauseIdx: d.dailyIdx,
						StateBefore: map[string]any{"status": "active", "progressBp": before},
						StateAfter:  map[string]any{"status": g.Status, "progressBp": g.ProgressBP},
						Summary:     fmt.Sprintf("%s 达成目标「%s」：真实世界条件已满足", actorName(st, owner), g.Description),
						Payload:     map[string]any{"goalId": g.ID, "ownerId": owner, "status": g.Status, "reason": "completion_condition_met"},
					})
					continue
				}
			}
			if g.FailureChecks != nil {
				failed, _ := evaluateGoalCondition(st, owner, g.FailureChecks)
				if failed {
					g.Status = "failed"
					g.UpdatedTick = d.tick
					d.touchGoal(g.ID)
					d.emit(eventSpec{
						TickNo: d.tick, ActorID: owner, Kind: "GoalUpdated", Class: "Canon", Level: "important",
						GoalID: g.ID, Trigger: "failure_condition_met", CauseIdx: d.dailyIdx,
						Summary: fmt.Sprintf("%s 的目标「%s」因条件失效而放弃", actorName(st, owner), g.Description),
						Payload: map[string]any{"goalId": g.ID, "ownerId": owner, "status": "failed", "reason": "failure_condition_met"},
					})
				}
			}
			if g.ProgressBP != before {
				g.UpdatedTick = d.tick
				d.touchGoal(g.ID)
			}
		}
	}
}

// replanStalledGoals 处理长期停滞且当前环境已给出更优方向的目标。
// 只使用真实世界状态判定：deadline 临近、进度长期偏低、存在更高评分的可用模板。
// 配置缺失时 replanStalledTicks=0（直接返回），保证旧存档行为与 V2.3 完全一致。
func (d *dayRun) replanStalledGoals() {
	st := d.st
	rule, ok := st.Rules["GOAL_GENERATION"]
	if !ok || !rule.Enabled || st.World.Status == "ended" {
		return
	}
	window := configInt(rule, "replanStalledTicks", 0)
	if window <= 0 {
		return
	}
	stallBP := configInt(rule, "replanProgressBp", 3000)
	templates := configMap(rule, "templates")
	for _, actorID := range sortedActors(st) {
		cs := st.Characters[actorID]
		if cs == nil || cs.Status != "active" {
			continue
		}
		for i := range st.Goals[actorID] {
			g := &st.Goals[actorID][i]
			if g.Status != "active" || g.DeadlineTick <= 0 {
				continue
			}
			// 条件 1：deadline 进入重规划窗口，且进度长期偏低
			if g.DeadlineTick-d.tick > window || g.ProgressBP >= stallBP {
				continue
			}
			// 条件 2：当前环境确实给出了评分更高的其他方向（不为重规划而重规划）
			bestID, bestCfg, bestScore := "", map[string]any(nil), int64(-1)
			for id, raw := range templates {
				if id == g.Kind {
					continue
				}
				cfg := asMap(raw)
				if cfg == nil || !anyBool(cfg["enabled"], true) {
					continue
				}
				score := goalTemplateScore(st, actorID, st.Cities[cs.LocationID], cfg)
				if score > bestScore {
					bestID, bestCfg, bestScore = id, cfg, score
				}
			}
			if bestCfg == nil || bestScore <= mapIntValue(asMap(templates[g.Kind]), "priority", 0) {
				continue
			}
			before := g.Status
			g.Status = "replanned"
			g.UpdatedTick = d.tick
			g.Reason = "stalled_and_environment_changed"
			d.touchGoal(g.ID)
			d.emit(eventSpec{
				TickNo: d.tick, ActorID: actorID, Kind: "GoalUpdated", Class: "Canon", Level: "important",
				GoalID: g.ID, Trigger: "stalled_replan", CauseIdx: d.dailyIdx,
				StateBefore: map[string]any{"status": before, "progressBp": g.ProgressBP},
				StateAfter:  map[string]any{"status": g.Status, "progressBp": g.ProgressBP},
				Summary: fmt.Sprintf("%s 重新规划目标「%s」：进度停滞且出现更贴合当前处境的方向（%s）",
					actorName(st, actorID), g.Description, mapStringValue(bestCfg, "description", bestID)),
				Payload: map[string]any{
					"goalId": g.ID, "ownerId": actorID, "status": g.Status, "previousStatus": before,
					"reason": "stalled_replan", "progressBp": g.ProgressBP, "deadlineTick": g.DeadlineTick,
					"replacementKind": bestID,
				},
			})
		}
	}
}

// reevaluateGoals 在目标耗尽或需求显著变化时产生新目标。每个目标模板都带真实完成条件与冷却。
func (d *dayRun) reevaluateGoals() {
	st := d.st
	rule := st.Rules["GOAL_GENERATION"]
	if !rule.Enabled || st.World.Status == "ended" {
		return
	}
	cooldown := configInt(rule, "cooldownTicks", 14)
	if cooldown <= 0 {
		cooldown = 14
	}
	templates := configMap(rule, "templates")
	for _, actorID := range sortedActors(st) {
		cs := st.Characters[actorID]
		if cs == nil || cs.Status != "active" {
			continue
		}
		active := 0
		for _, g := range st.Goals[actorID] {
			if g.Status == "active" {
				active++
			}
		}
		maxActive := configInt(rule, "maxActiveGoals", 0)
		if active > 0 || d.tick-cs.LastGoalTick < cooldown {
			continue
		}
		// 上限只约束并行 active 目标数；历史 completed/failed 目标是记录，不应阻止新目标。
		if maxActive > 0 && int64(active) >= maxActive {
			continue
		}
		if cs.Needs.SecurityBP < 5000 && cs.Needs.SocialBP < 5000 && cs.Needs.PurposeBP < 5000 && cs.Needs.WealthBP < 5000 {
			continue
		}
		templateID, cfg := chooseGoalTemplate(st, actorID, templates)
		if cfg == nil {
			continue
		}
		kind := mapStringValue(cfg, "kind", templateID)
		desc := mapStringValue(cfg, "description", "寻找新的行动方向")
		priority := mapIntValue(cfg, "priority", 50)
		deadline := mapIntValue(cfg, "deadlineTicks", 60)
		completion := cloneAnyMap(asMap(cfg["completion"]))
		failure := cloneAnyMap(asMap(cfg["failure"]))
		completion = fillGoalCompletion(st, actorID, kind, cfg, completion)
		if len(completion) == 0 {
			continue
		}
		goalID := "goal_v22_" + fmt.Sprintf("%s_%d_%d", actorID, d.tick, len(st.Goals[actorID])+1)
		g := Goal{
			ID: goalID, WorldID: st.World.ID, OwnerID: actorID, Kind: kind,
			TargetID: mapStringValue(cfg, "targetId", ""), Description: desc, Priority: priority,
			Status: "active", CreatedTick: d.tick, UpdatedTick: d.tick,
			Reason: mapStringValue(cfg, "reason", "重新评估处境"), SourceSeq: d.nextSeqHint(),
			CompletionJSON: mustJSON(completion), FailureJSON: mustJSON(failure),
			CompletionChecks: completion, FailureChecks: failure,
			DeadlineTick: d.tick + deadline,
		}
		st.Goals[actorID] = append(st.Goals[actorID], g)
		cs.LastGoalTick = d.tick
		d.touchGoal(goalID)
		d.emit(eventSpec{
			TickNo: d.tick, ActorID: actorID, Kind: "GoalCreated", Class: "Canon", Level: "important",
			GoalID: goalID, Trigger: g.Reason, CauseIdx: d.dailyIdx,
			StateAfter: map[string]any{"goalId": goalID, "kind": kind, "priority": priority},
			Summary:    fmt.Sprintf("%s 产生新目标「%s」：%s", actorName(st, actorID), desc, g.Reason),
			Payload:    map[string]any{"goalId": goalID, "ownerId": actorID, "kind": kind, "reason": g.Reason, "completion": completion},
		})
	}
}

func chooseGoalTemplate(st *SimState, actorID string, templates map[string]any) (string, map[string]any) {
	cs := st.Characters[actorID]
	city := st.Cities[cs.LocationID]
	ids := make([]string, 0, len(templates))
	for id := range templates {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	bestID, bestCfg, bestScore := "", map[string]any(nil), int64(-1)
	for _, id := range ids {
		cfg := asMap(templates[id])
		if cfg == nil || !anyBool(cfg["enabled"], true) {
			continue
		}
		score := goalTemplateScore(st, actorID, city, cfg)
		if score > bestScore {
			bestID, bestCfg, bestScore = id, cfg, score
		}
	}
	if bestCfg == nil {
		return "", nil
	}
	return bestID, bestCfg
}

func cloneAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return map[string]any{}
	}
	return decodeObject(mustJSON(src))
}

// fillGoalCompletion 为目标模板填入当期真实基线；完成条件必须可被真实状态验证。
func fillGoalCompletion(st *SimState, actorID, kind string, cfg, completion map[string]any) map[string]any {
	if completion == nil {
		return nil
	}
	city := st.Cities[st.Characters[actorID].LocationID]
	switch kind {
	case "build_reserve":
		if city == nil || city.Status == "abandoned" {
			return nil
		}
		days := mapIntValue(cfg, "reserveDays", 10)
		amount := city.Population * 20 * days / 1000
		if stockCfg := asMap(completion["stock"]); stockCfg != nil {
			stockCfg["entityId"] = city.EntityID
			stockCfg["atLeast"] = max64(1, amount)
			completion["stock"] = stockCfg
		}
	case "find_trade":
		if metricCfg := asMap(completion["metric"]); metricCfg != nil {
			metricCfg["atLeast"] = st.Metrics.Trades + 1
			completion["metric"] = metricCfg
		}
	case "gather_market_info":
		factKey := ""
		for _, k := range st.Knowledge[actorID] {
			if k.RevokedTick > 0 && strings.HasPrefix(k.FactKey, "market_") {
				factKey = k.FactKey
				break
			}
		}
		if factKey == "" {
			return nil
		}
		completion["fact"] = factKey
	case "repair_trust":
		lowestID, lowestVal, found := "", int64(101), false
		for _, rel := range st.Relations {
			if rel.SrcID == actorID && rel.DstID != actorID && rel.Kind == "信任" && rel.Strength < lowestVal {
				lowestID, lowestVal, found = rel.DstID, rel.Strength, true
			}
		}
		if !found {
			return nil
		}
		if relCfg := asMap(completion["relation"]); relCfg != nil {
			relCfg["srcId"] = actorID
			relCfg["dstId"] = lowestID
			relCfg["atLeast"] = min64(40, lowestVal+15)
			completion["relation"] = relCfg
		}
	case "build_reputation":
		cur := int64(0)
		if cs := st.Characters[actorID]; cs != nil {
			cur = cs.Needs.Reputation
		}
		completion["reputation"] = cur + 10
	}
	return completion
}

func goalTemplateScore(st *SimState, actorID string, city *CityState, cfg map[string]any) int64 {
	cs := st.Characters[actorID]
	kind := mapStringValue(cfg, "kind", "")
	switch kind {
	case "build_reserve":
		if city == nil || city.Status == "abandoned" {
			return -1
		}
		return cs.Needs.SecurityBP + cs.Traits.GovernanceBP/4 + city.CrisisLevel*500
	case "find_trade":
		return cs.Needs.WealthBP/2 + cs.Traits.CommerceBP/2 + cs.Needs.SecurityBP/3
	case "gather_market_info":
		for _, k := range st.Knowledge[actorID] {
			if k.RevokedTick > 0 && strings.HasPrefix(k.FactKey, "market_") {
				return 9500
			}
		}
		return cs.Needs.SecurityBP/2 + cs.Traits.CommerceBP/3
	case "repair_trust":
		lowest := int64(100)
		for _, rel := range st.Relations {
			if rel.SrcID == actorID && rel.DstID != actorID && rel.Kind == "信任" {
				lowest = min64(lowest, rel.Strength)
			}
		}
		if lowest < 30 {
			return 8000 + (30-lowest)*50
		}
		return -1
	case "build_reputation":
		return cs.Needs.ReputationBP/2 + cs.Traits.AmbitionBP/2 + cs.Needs.InfluenceBP/4
	}
	return mapIntValue(cfg, "priority", 0)
}
