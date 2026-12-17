package v2

import (
	"fmt"
	"sort"
	"strings"
)

type validationResult struct {
	ok      bool
	reason  string
	primary int
	action  *CharacterAction
	rule    Rule
}

func sortedCities(state *SimState) []Entity {
	ids := []string{}
	for id, entity := range state.Entities {
		if entity.Kind == "city" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	out := make([]Entity, 0, len(ids))
	for _, id := range ids {
		out = append(out, state.Entities[id])
	}
	return out
}

func actorPriority(state *SimState, actorID string) int64 {
	priority := int64(0)
	for _, goal := range state.Goals[actorID] {
		if goal.Status == "active" && goal.Priority > priority {
			priority = goal.Priority
		}
	}
	return priority
}

func sortedActors(state *SimState) []string {
	ids := []string{}
	for id, profile := range state.Profiles {
		if profile.Role != "" {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		pi, pj := actorPriority(state, ids[i]), actorPriority(state, ids[j])
		if pi != pj {
			return pi > pj
		}
		return ids[i] < ids[j]
	})
	return ids
}

func ruleForKind(state *SimState, kind string) (Rule, bool) {
	opcode := ""
	switch kind {
	case "RequestAid":
		opcode = "ALLOW_REQUEST_AID"
	case "Trade":
		opcode = "ALLOW_TRADE"
	case "OpenGranary":
		opcode = "ALLOW_OPEN_GRANARY"
	case "Investigate":
		opcode = "ALLOW_INVESTIGATE"
	case "Rationing":
		opcode = "ALLOW_RATIONING"
	case "OrganizeProduction":
		opcode = "ALLOW_ORGANIZE_PRODUCTION"
	case "Appease":
		opcode = "ALLOW_APPEASE"
	case "FactionAid":
		opcode = "FACTION_POLICY"
	case "GatherMarketInfo":
		opcode = "ALLOW_GATHER_INFO"
	case "ShareInformation":
		opcode = "ALLOW_SHARE_INFO"
	case "OfferHelp":
		opcode = "ALLOW_OFFER_HELP"
	case "FactionTrade":
		opcode = "ALLOW_TRADE"
	default:
		return Rule{}, false
	}
	rule, ok := state.Rules[opcode]
	return rule, ok
}

func actorCityID(state *SimState, actorID string) string {
	if cs, ok := state.Characters[actorID]; ok && cs != nil && cs.LocationID != "" {
		return cs.LocationID
	}
	if entity, ok := state.Entities[actorID]; ok {
		return entity.LocationID
	}
	return ""
}

// hasAffiliation 判断行动者是否隶属于目标（通过「隶属」关系）。
// 注意：可见范围（Visibility）只表示能观察，不等于隶属，也不等于自动知道对方库存。
func hasAffiliation(state *SimState, actorID, targetID string) bool {
	if targetID == "" {
		return false
	}
	for _, rel := range state.Relations {
		if rel.SrcID == actorID && rel.DstID == targetID && rel.Kind == "隶属" {
			return true
		}
	}
	return false
}

func hasVisibility(state *SimState, actorID, entityID string) bool {
	profile := state.Profiles[actorID]
	for _, item := range strings.Split(profile.Visibility, ",") {
		if strings.TrimSpace(item) == entityID {
			return true
		}
	}
	return false
}

func (st *SimState) hasRelationEither(a, b, kind string) bool {
	for _, rel := range st.Relations {
		if rel.Kind != kind {
			continue
		}
		if (rel.SrcID == a && rel.DstID == b) || (rel.SrcID == b && rel.DstID == a) {
			return true
		}
	}
	return false
}

// pairRelationStrength 返回两个实体之间（任意方向）最强的关系强度；没有关系时返回 0。
func pairRelationStrength(st *SimState, a, b string) int64 {
	best := int64(0)
	found := false
	for _, rel := range st.Relations {
		if (rel.SrcID == a && rel.DstID == b) || (rel.SrcID == b && rel.DstID == a) {
			if !found || rel.Strength > best {
				best = rel.Strength
				found = true
			}
		}
	}
	return best
}

// adjustRelation 记录真实事件驱动的关系变化：主体、客体、前后值、原因、来源事件。
func (d *dayRun) adjustRelation(src, dst, preferKind, fallbackKind string, delta int64, reason string, causeIdx int) {
	st := d.st
	relRule, ok := st.Rules["RELATION_DYNAMICS"]
	if !ok || !relRule.Enabled || delta == 0 {
		return
	}
	minS := configInt(relRule, "minStrength", -100)
	maxS := configInt(relRule, "maxStrength", 100)
	idx := -1
	// 优先匹配指定类型，其次同向任意关系
	for i, rel := range st.Relations {
		if rel.SrcID == src && rel.DstID == dst && rel.Kind == preferKind {
			idx = i
			break
		}
	}
	if idx < 0 {
		for i, rel := range st.Relations {
			if rel.SrcID == src && rel.DstID == dst {
				idx = i
				break
			}
		}
	}
	var before, after int64
	relKind := preferKind
	relID := ""
	if idx >= 0 {
		before = st.Relations[idx].Strength
		after = clampInt(before+delta, minS, maxS)
		relKind = st.Relations[idx].Kind
		relID = st.Relations[idx].ID
		if after == before {
			return
		}
		st.Relations[idx].Strength = after
		d.touchRelation(relID)
	} else {
		if fallbackKind == "" {
			return
		}
		before = configInt(relRule, "newRelationDefault", 20)
		after = clampInt(before+delta, minS, maxS)
		if after == before {
			return
		}
		relID = "rel_dyn_" + src + "_" + dst + "_" + fallbackKind
		relKind = fallbackKind
		st.Relations = append(st.Relations, Relation{ID: relID, WorldID: st.World.ID, SrcID: src, DstID: dst, Kind: fallbackKind, Strength: after})
		d.touchRelation(relID)
	}
	st.Metrics.RelationChanges++
	d.emit(eventSpec{
		Kind: "RelationChanged", Class: "Canon", ActorID: src, CauseIdx: causeIdx,
		Summary: fmt.Sprintf("%s → %s 关系「%s」%d → %d（%s）", entityName(st, src), entityName(st, dst), relKind, before, after, reason),
		Payload: map[string]any{
			"relationId": relID, "srcId": src, "dstId": dst, "kind": relKind,
			"before": before, "after": after, "delta": after - before, "reason": reason,
		},
	})
}

func (d *dayRun) touchRelation(relID string) {
	if d.relationDirty == nil {
		d.relationDirty = map[string]bool{}
	}
	d.relationDirty[relID] = true
}

func (d *dayRun) touchGoal(goalID string) {
	if d.goalDirty == nil {
		d.goalDirty = map[string]bool{}
	}
	d.goalDirty[goalID] = true
}

// validateCandidate 依次执行知识、权限、规则、资源检查；校验通过后在临时状态中执行并发出事件。
// 任何校验失败都不会修改状态。
func (d *dayRun) validateCandidate(cand candidate) validationResult {
	st := d.st
	tick := d.tick
	// 通用：声明的事实必须确实是行动者已知的事实
	for _, factKey := range cand.Facts {
		if !st.hasFact(cand.ActorID, factKey, tick) {
			return validationResult{reason: "KNOWLEDGE_DENIED"}
		}
	}
	rule, hasRule := ruleForKind(st, cand.Kind)
	if !hasRule {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if !rule.Enabled {
		return validationResult{reason: "RULE_REJECTED"}
	}

	switch cand.Kind {
	case "RequestAid":
		return d.validateRequestAid(cand, rule)
	case "Trade":
		if _, dynamic := cand.Args["traderId"]; dynamic {
			return d.validateDynamicTrade(cand, rule)
		}
		return d.validateTrade(cand, rule)
	case "OpenGranary":
		return d.validateOpenGranary(cand, rule)
	case "Investigate":
		return d.validateInvestigate(cand, rule)
	case "Rationing":
		return d.validateRationing(cand, rule)
	case "OrganizeProduction":
		return d.validateOrganizeProduction(cand, rule)
	case "Appease":
		return d.validateAppease(cand, rule)
	case "FactionAid":
		return d.validateFactionAid(cand, rule)
	case "GatherMarketInfo":
		return d.validateGatherMarketInfo(cand, rule)
	case "ShareInformation":
		return d.validateShareInformation(cand, rule)
	case "OfferHelp":
		return d.validateOfferHelp(cand, rule)
	case "FactionTrade":
		return d.validateFactionTrade(cand, rule)
	}
	return validationResult{reason: "RULE_REJECTED"}
}

func (d *dayRun) validateRequestAid(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target, ok := st.Entities[cand.TargetID]
	if !ok || (target.Kind != "city" && target.Kind != "faction") {
		return validationResult{reason: "RULE_REJECTED"}
	}
	actorCity := actorCityID(st, cand.ActorID)
	cs := st.Cities[actorCity]
	if cs == nil || cs.Status == "abandoned" {
		return validationResult{reason: "RULE_REJECTED"}
	}
	requiredFact := configString(rule, "requiredFact", "")
	affiliated := hasAffiliation(st, cand.ActorID, cand.TargetID)
	if requiredFact != "" && !affiliated {
		if !containsString(cand.Facts, requiredFact) {
			return validationResult{reason: "KNOWLEDGE_DENIED"}
		}
	}
	blocked := configStrings(rule, "blockedRelationKinds")
	if len(blocked) == 0 {
		blocked = []string{"敌对"}
	}
	for _, kind := range blocked {
		if st.hasRelationEither(cand.TargetID, actorCity, kind) || st.hasRelationEither(cand.TargetID, cand.ActorID, kind) {
			return validationResult{reason: "RELATION_REFUSED"}
		}
	}
	amount := int64FromPayload(cand.Args, "amount")
	if amount <= 0 || st.amount(cand.TargetID, "grain") < amount {
		return validationResult{reason: "RULE_REJECTED"}
	}
	st.adjust(cand.TargetID, "grain", -amount, "石")
	st.adjust(actorCity, "grain", amount, "石")
	act := d.newCompletedAction(cand.ActorID, "RequestAid", cand.TargetID, cand.Args, map[string]any{"from": cand.TargetID, "to": actorCity, "resourceKey": "grain", "amount": amount})
	primary := d.emit(eventSpec{
		Kind: "AidRequested", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 向 %s 求援 %d 石粮食", actor.Name, target.Name, amount),
		Payload: map[string]any{
			"actorId": cand.ActorID, "targetId": cand.TargetID, "amount": amount,
			"from": cand.TargetID, "to": actorCity, "resourceKey": "grain", "actionId": act.ID,
			"level": cand.Level,
		},
	})
	relRule := st.Rules["RELATION_DYNAMICS"]
	d.adjustRelation(actorCity, cand.TargetID, "商路", "互助", configInt(relRule, "aidSuccess", 8), "求援成功，信任上升", primary)
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateTrade(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	traderID := configString(rule, "traderId", "")
	if traderID == "" {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if !hasAffiliation(st, cand.ActorID, traderID) {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target, ok := st.Entities[cand.TargetID]
	if !ok || (target.Kind != "city" && target.Kind != "faction") {
		return validationResult{reason: "RULE_REJECTED"}
	}
	requiredFact := configString(rule, "requiredFact", "")
	if requiredFact != "" && !containsString(cand.Facts, requiredFact) {
		return validationResult{reason: "KNOWLEDGE_DENIED"}
	}
	minRel := configInt(rule, "minRelation", -20)
	if pairRelationStrength(st, traderID, cand.TargetID) < minRel {
		return validationResult{reason: "RELATION_REFUSED"}
	}
	giveResource := anyString(cand.Args["giveResource"], configString(rule, "giveResource", "horse"))
	takeResource := anyString(cand.Args["takeResource"], configString(rule, "takeResource", "grain"))
	giveAmount := int64FromPayload(cand.Args, "giveAmount")
	if giveAmount <= 0 {
		giveAmount = configInt(rule, "giveAmount", 0)
	}
	takeAmount := int64FromPayload(cand.Args, "takeAmount")
	if takeAmount <= 0 {
		takeAmount = configInt(rule, "takeAmount", 0)
	}
	if giveResource == "" || takeResource == "" || giveResource == takeResource || giveAmount <= 0 || takeAmount <= 0 {
		return validationResult{reason: "RULE_REJECTED"}
	}
	minStock := configInt(rule, "minTraderStock", 0)
	if st.amount(traderID, giveResource) < giveAmount+minStock || st.amount(cand.TargetID, takeResource) < takeAmount {
		return validationResult{reason: "RULE_REJECTED"}
	}
	st.adjust(traderID, giveResource, -giveAmount, unitFor(giveResource))
	st.adjust(cand.TargetID, giveResource, giveAmount, unitFor(giveResource))
	st.adjust(cand.TargetID, takeResource, -takeAmount, unitFor(takeResource))
	st.adjust(traderID, takeResource, takeAmount, unitFor(takeResource))
	if st.Metrics.Imported == nil {
		st.Metrics.Imported = map[string]int64{}
	}
	if st.Metrics.Exported == nil {
		st.Metrics.Exported = map[string]int64{}
	}
	st.Metrics.Imported[takeResource] += takeAmount
	st.Metrics.Exported[giveResource] += giveAmount
	st.Metrics.Imported[giveResource] += giveAmount
	st.Metrics.Exported[takeResource] += takeAmount
	act := d.newCompletedAction(cand.ActorID, "Trade", cand.TargetID, cand.Args, map[string]any{
		"traderId": traderID, "giveResource": giveResource, "giveAmount": giveAmount,
		"takeResource": takeResource, "takeAmount": takeAmount,
	})
	primary := d.emit(eventSpec{
		Kind: "TradeExecuted", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 以 %d %s向 %s 换取 %d %s", actor.Name, giveAmount, resourceName(giveResource), target.Name, takeAmount, resourceName(takeResource)),
		Payload: map[string]any{
			"actorId": cand.ActorID, "traderId": traderID, "targetId": cand.TargetID,
			"giveResource": giveResource, "giveAmount": giveAmount, "takeResource": takeResource, "takeAmount": takeAmount,
			"actionId": act.ID, "level": cand.Level,
		},
	})
	st.Metrics.Trades++
	relRule := st.Rules["RELATION_DYNAMICS"]
	d.adjustRelation(traderID, cand.TargetID, "贸易", "贸易", configInt(relRule, "tradeSuccess", 5), "交易达成，往来加深", primary)
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateOpenGranary(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	if anyBool(rule.Config["requiresAuthor"], true) && cand.Issuer != "author" {
		if st.Profiles[cand.ActorID].Role != "城主" {
			return validationResult{reason: "PERMISSION_DENIED"}
		}
	}
	source := configString(rule, "sourceId", "")
	destination := configString(rule, "destinationId", "")
	if cand.TargetID != "" && st.Entities[cand.TargetID].Kind == "city" {
		destination = cand.TargetID
	}
	if source == "" || destination == "" || source == destination {
		return validationResult{reason: "RULE_REJECTED"}
	}
	amount := int64FromPayload(cand.Args, "amount")
	if amount <= 0 || st.amount(source, "grain") < amount {
		return validationResult{reason: "RULE_REJECTED"}
	}
	st.adjust(source, "grain", -amount, "石")
	st.adjust(destination, "grain", amount, "石")
	act := d.newCompletedAction(cand.ActorID, "OpenGranary", destination, cand.Args, map[string]any{"from": source, "to": destination, "resourceKey": "grain", "amount": amount})
	primary := d.emit(eventSpec{
		Kind: "GranaryOpened", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("作者开仓，向%s转运 %d 石粮食", entityName(st, destination), amount),
		Payload: map[string]any{
			"actorId": cand.ActorID, "targetId": destination, "amount": amount,
			"from": source, "to": destination, "resourceKey": "grain",
			"politicalCost": "gray_port_resentment", "actionId": act.ID, "level": cand.Level,
		},
	})
	relCost := configInt(rule, "relationCost", 6)
	if relCost > 0 {
		d.adjustRelation(source, destination, "商路", "商路", -relCost, "开仓转运引发不满", primary)
	}
	if srcCity := st.Cities[source]; srcCity != nil {
		srcCity.StabilityBP = clampInt(srcCity.StabilityBP-configInt(rule, "stabilityCostBp", 250), 0, 10000)
	}
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateInvestigate(cand candidate, rule Rule) validationResult {
	st := d.st
	tick := d.tick
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target := cand.TargetID
	actorCity := actorCityID(st, cand.ActorID)
	if target == "" {
		target = actorCity
	}
	if st.Entities[target].Kind != "city" {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if cand.Issuer != "author" && actorCity != target {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	if cs, ok := st.Characters[cand.ActorID]; ok && cs != nil && cs.CurrentActionID != "" && st.Actions[cs.CurrentActionID] != nil {
		return validationResult{reason: "RULE_REJECTED"}
	}
	requiredFact := configString(rule, "requiredFact", "")
	if requiredFact != "" && !containsString(cand.Facts, requiredFact) {
		return validationResult{reason: "KNOWLEDGE_DENIED"}
	}
	resultFact := configString(rule, "resultFact", "granary_audited")
	if resultFact != "" && st.hasFact(cand.ActorID, resultFact, tick) {
		return validationResult{reason: "RULE_REJECTED"}
	}
	duration := configInt(rule, "durationTicks", 3)
	if duration < 1 {
		duration = 1
	}
	act := d.newActiveAction(cand.ActorID, "Investigate", target, cand.Args, tick, tick+duration)
	primary := d.emit(eventSpec{
		Kind: "ActionStarted", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 开始调查%s粮仓（需 %d 日）", actor.Name, entityName(st, target), duration),
		Payload: map[string]any{
			"actionId": act.ID, "actorId": cand.ActorID, "kind": "Investigate", "targetId": target,
			"durationTicks": duration, "dueTick": act.DueTick, "level": cand.Level,
		},
	})
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateRationing(cand candidate, rule Rule) validationResult {
	st := d.st
	tick := d.tick
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	roles := configStrings(rule, "roles")
	if len(roles) > 0 && !containsString(roles, st.Profiles[cand.ActorID].Role) {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target := actorCityID(st, cand.ActorID)
	cs := st.Cities[target]
	if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if cs.RationingUntilTick >= tick {
		return validationResult{reason: "RULE_REJECTED"}
	}
	duration := configInt(rule, "durationTicks", 5)
	if duration < 1 {
		duration = 1
	}
	reduction := configInt(rule, "reductionBp", 1500)
	cs.RationingUntilTick = tick + duration
	cs.RationingReduction = reduction
	cs.StabilityBP = clampInt(cs.StabilityBP-configInt(rule, "stabilityCostBp", 250), 0, 10000)
	act := d.newActiveAction(cand.ActorID, "Rationing", target, cand.Args, tick, tick+duration)
	primary := d.emit(eventSpec{
		Kind: "ActionStarted", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 在%s推行节粮（消耗降低 %d%%，持续 %d 日）", actor.Name, entityName(st, target), reduction/100, duration),
		Payload: map[string]any{
			"actionId": act.ID, "actorId": cand.ActorID, "kind": "Rationing", "targetId": target,
			"durationTicks": duration, "reductionBp": reduction, "dueTick": act.DueTick, "level": cand.Level,
		},
	})
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateOrganizeProduction(cand candidate, rule Rule) validationResult {
	st := d.st
	tick := d.tick
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	roles := configStrings(rule, "roles")
	if len(roles) > 0 && !containsString(roles, st.Profiles[cand.ActorID].Role) {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target := actorCityID(st, cand.ActorID)
	cs := st.Cities[target]
	if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if cs.BoostUntilTick >= tick {
		return validationResult{reason: "RULE_REJECTED"}
	}
	cost := configInt(rule, "charcoalCost", 0)
	if cost > 0 && st.amount(target, "charcoal") < cost {
		return validationResult{reason: "RULE_REJECTED"}
	}
	duration := configInt(rule, "durationTicks", 4)
	if duration < 1 {
		duration = 1
	}
	boost := configInt(rule, "boostBp", 2000)
	if cost > 0 {
		before := st.amount(target, "charcoal")
		st.adjust(target, "charcoal", -cost, "车")
		after := st.amount(target, "charcoal")
		if before != after {
			d.emit(eventSpec{
				Kind: "ResourceChanged", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
				Summary: fmt.Sprintf("%s 组织生产消耗木炭 %d 车（%d → %d）", entityName(st, target), cost, before, after),
				Payload: map[string]any{"entityId": target, "resourceKey": "charcoal", "before": before, "after": after, "consumed": cost, "reason": "organize_production_cost", "actorId": cand.ActorID},
			})
		}
	}
	cs.BoostUntilTick = tick + duration
	cs.BoostBP = boost
	cs.ProductivityBP = cityProductivity(st, cs, tick)
	act := d.newActiveAction(cand.ActorID, "OrganizeProduction", target, cand.Args, tick, tick+duration)
	primary := d.emit(eventSpec{
		Kind: "ActionStarted", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 在%s组织生产（产能提升 %d%%，持续 %d 日）", actor.Name, entityName(st, target), boost/100, duration),
		Payload: map[string]any{
			"actionId": act.ID, "actorId": cand.ActorID, "kind": "OrganizeProduction", "targetId": target,
			"durationTicks": duration, "boostBp": boost, "dueTick": act.DueTick, "level": cand.Level,
		},
	})
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateAppease(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	roles := configStrings(rule, "roles")
	if len(roles) > 0 && !containsString(roles, st.Profiles[cand.ActorID].Role) {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target := actorCityID(st, cand.ActorID)
	cs := st.Cities[target]
	if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if state := st.Characters[cand.ActorID]; state != nil && state.CurrentActionID != "" && st.Actions[state.CurrentActionID] != nil {
		return validationResult{reason: "RULE_REJECTED"}
	}
	duration := configInt(rule, "durationTicks", 3)
	if duration < 1 {
		duration = 1
	}
	act := d.newActiveAction(cand.ActorID, "Appease", target, cand.Args, d.tick, d.tick+duration)
	primary := d.emit(eventSpec{
		Kind: "ActionStarted", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 在%s安抚民心、主持祭仪（持续 %d 日）", actor.Name, entityName(st, target), duration),
		Payload: map[string]any{
			"actionId": act.ID, "actorId": cand.ActorID, "kind": "Appease", "targetId": target,
			"durationTicks": duration, "dueTick": act.DueTick, "level": cand.Level,
		},
	})
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateFactionAid(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "faction" || cand.Issuer != "faction" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	cfg := asMap(configMap(rule, "factions")[cand.ActorID])
	if cfg == nil {
		return validationResult{reason: "RULE_REJECTED"}
	}
	target, ok := st.Entities[cand.TargetID]
	if !ok || target.Kind != "city" {
		return validationResult{reason: "RULE_REJECTED"}
	}
	cs := st.Cities[cand.TargetID]
	if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
		return validationResult{reason: "RULE_REJECTED"}
	}
	resource := mapStringValue(cfg, "resource", "grain")
	reserve := mapIntValue(cfg, "reserve", 0)
	amount := int64FromPayload(cand.Args, "amount")
	if amount <= 0 || st.amount(cand.ActorID, resource)-amount < reserve {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if st.hasRelationEither(cand.ActorID, cand.TargetID, "敌对") {
		return validationResult{reason: "RELATION_REFUSED"}
	}
	st.adjust(cand.ActorID, resource, -amount, unitFor(resource))
	st.adjust(cand.TargetID, resource, amount, unitFor(resource))
	act := d.newCompletedAction(cand.ActorID, "FactionAid", cand.TargetID, cand.Args, map[string]any{"from": cand.ActorID, "to": cand.TargetID, "resourceKey": resource, "amount": amount})
	primary := d.emit(eventSpec{
		Kind: "FactionAid", Class: "Canon", ActorID: cand.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 向%s拨付赈济%s %d %s", actor.Name, target.Name, resourceName(resource), amount, unitFor(resource)),
		Payload: map[string]any{"factionId": cand.ActorID, "targetId": cand.TargetID, "resourceKey": resource, "amount": amount, "actionId": act.ID},
	})
	relRule := st.Rules["RELATION_DYNAMICS"]
	d.adjustRelation(cand.ActorID, cand.TargetID, "援助", "援助", configInt(relRule, "factionAid", 10), "势力赈济灾城", primary)
	for _, actorID := range actorsAt(st, cand.TargetID) {
		d.memory(actorID, "目睹："+fmt.Sprintf("%s 向%s拨付赈济%s %d %s", actor.Name, target.Name, resourceName(resource), amount, unitFor(resource)), 65, primary)
	}
	if fs, ok := st.Factions[cand.ActorID]; ok && fs != nil {
		fs.LastActionTick = d.tick
		fs.UpdatedTick = d.tick
	}
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func actorName(state *SimState, id string) string {
	if entity, ok := state.Entities[id]; ok {
		return entity.Name
	}
	return id
}

func entityName(state *SimState, id string) string {
	if entity, ok := state.Entities[id]; ok {
		return entity.Name
	}
	return id
}
