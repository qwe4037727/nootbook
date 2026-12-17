package v2

import (
	"fmt"
	"strings"
)

// updateKnowledge 把已存在知识的失效时间写回库（INSERT OR REPLACE），新 ID 时等同新增。
func (d *dayRun) updateKnowledge(k Knowledge) {
	for i := range d.knowledge {
		if d.knowledge[i].ID == k.ID {
			d.knowledge[i] = k
			return
		}
	}
	d.knowledge = append(d.knowledge, k)
}

// validateDynamicTrade 使用候选自带的双方、资源、数量与理由执行交易；配置只提供边界与价格容忍度。
func (d *dayRun) validateDynamicTrade(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	traderID := anyString(cand.Args["traderId"], "")
	targetID := cand.TargetID
	if traderID == "" || !hasAffiliation(st, cand.ActorID, traderID) {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target, ok := st.Entities[targetID]
	if !ok || (target.Kind != "city" && target.Kind != "faction") {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if st.Cities[targetID] != nil && st.Cities[targetID].Status == "abandoned" {
		return validationResult{reason: "RULE_REJECTED"}
	}
	giveRes := anyString(cand.Args["giveResource"], "")
	takeRes := anyString(cand.Args["takeResource"], "")
	giveAmount := int64FromPayload(cand.Args, "giveAmount")
	takeAmount := int64FromPayload(cand.Args, "takeAmount")
	if giveRes == "" || takeRes == "" || giveRes == takeRes || giveAmount <= 0 || takeAmount <= 0 {
		return validationResult{reason: "RULE_REJECTED"}
	}
	dynamic := st.Rules["TRADE_DYNAMICS"]
	reserveBP := configInt(dynamic, "reserveBp", 2000)
	if st.amount(traderID, giveRes)-st.amount(traderID, giveRes)*reserveBP/10000 < giveAmount {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if st.amount(targetID, takeRes)-st.amount(targetID, takeRes)*reserveBP/10000 < takeAmount {
		return validationResult{reason: "RULE_REJECTED"}
	}
	minRel := configInt(rule, "minRelation", -20)
	if pairRelationStrength(st, traderID, targetID) < minRel {
		return validationResult{reason: "RELATION_REFUSED"}
	}
	priceGive, priceTake := d.priceOf(giveRes), d.priceOf(takeRes)
	if !d.acceptableTrade(priceGive*giveAmount, priceTake*takeAmount) {
		return validationResult{reason: "PRICE_REFUSED"}
	}
	before := map[string]any{
		"traderGive": st.amount(traderID, giveRes), "traderTake": st.amount(traderID, takeRes),
		"targetGive": st.amount(targetID, takeRes), "targetTake": st.amount(targetID, giveRes),
	}
	st.adjust(traderID, giveRes, -giveAmount, unitFor(giveRes))
	st.adjust(targetID, giveRes, giveAmount, unitFor(giveRes))
	st.adjust(targetID, takeRes, -takeAmount, unitFor(takeRes))
	st.adjust(traderID, takeRes, takeAmount, unitFor(takeRes))
	if st.Metrics.Imported == nil {
		st.Metrics.Imported = map[string]int64{}
	}
	if st.Metrics.Exported == nil {
		st.Metrics.Exported = map[string]int64{}
	}
	st.Metrics.Imported[takeRes] += takeAmount
	st.Metrics.Exported[giveRes] += giveAmount
	st.Metrics.Imported[giveRes] += giveAmount
	st.Metrics.Exported[takeRes] += takeAmount
	for _, factKey := range cand.Facts {
		if !strings.HasPrefix(factKey, "market_") {
			continue
		}
		for i := range st.Knowledge[cand.ActorID] {
			k := st.Knowledge[cand.ActorID][i]
			if k.FactKey == factKey && k.RevokedTick == 0 {
				k.ExpiresTick = d.tick
				st.Knowledge[cand.ActorID][i] = k
				d.updateKnowledge(k)
			}
		}
	}
	act := d.newCompletedAction(cand.ActorID, "Trade", targetID, cand.Args, map[string]any{
		"traderId": traderID, "giveResource": giveRes, "giveAmount": giveAmount,
		"takeResource": takeRes, "takeAmount": takeAmount, "reason": anyString(cand.Args["reason"], "dynamic_trade"),
	})
	act.DecisionID = cand.DecisionID
	primary := d.emit(eventSpec{
		TickNo: d.tick, ActorID: cand.ActorID, Kind: "TradeExecuted", Class: "Canon", Level: "important",
		Participants: []string{traderID, targetID}, Related: []string{traderID, targetID},
		LocationID: actorCityID(st, cand.ActorID), Trigger: anyString(cand.Args["reason"], "market_opportunity"),
		StateBefore: before,
		StateAfter: map[string]any{
			"traderGive": st.amount(traderID, giveRes), "traderTake": st.amount(traderID, takeRes),
			"targetGive": st.amount(targetID, takeRes), "targetTake": st.amount(targetID, giveRes),
		},
		Impact:   map[string]any{"priceGive": priceGive, "priceTake": priceTake, "traderId": traderID},
		CauseIdx: d.dailyIdx, GoalID: cand.GoalID,
		Summary: fmt.Sprintf("%s 促成 %s 以 %d %s向 %s 换取 %d %s", actor.Name, entityName(st, traderID), giveAmount, resourceName(giveRes), target.Name, takeAmount, resourceName(takeRes)),
		Payload: map[string]any{
			"actorId": cand.ActorID, "traderId": traderID, "targetId": targetID,
			"giveResource": giveRes, "giveAmount": giveAmount, "takeResource": takeRes, "takeAmount": takeAmount,
			"reason": anyString(cand.Args["reason"], "dynamic_trade"), "actionId": act.ID,
			"priceGive": priceGive, "priceTake": priceTake, "level": cand.Level, "decisionId": cand.DecisionID,
		},
	})
	st.Metrics.Trades++
	relRule := st.Rules["RELATION_DYNAMICS"]
	d.adjustRelation(traderID, targetID, "贸易", "贸易", configInt(relRule, "tradeSuccess", 5), "互利交易达成", primary)
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

// validateFactionTrade 是势力版的动态贸易：势力以自身库存交易，其余校验与人物版一致。
func (d *dayRun) validateFactionTrade(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "faction" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	traderID := cand.ActorID
	targetID := cand.TargetID
	target, ok := st.Entities[targetID]
	if !ok || (target.Kind != "city" && target.Kind != "faction") {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if st.Cities[targetID] != nil && st.Cities[targetID].Status == "abandoned" {
		return validationResult{reason: "RULE_REJECTED"}
	}
	giveRes := anyString(cand.Args["giveResource"], "")
	takeRes := anyString(cand.Args["takeResource"], "")
	giveAmount := int64FromPayload(cand.Args, "giveAmount")
	takeAmount := int64FromPayload(cand.Args, "takeAmount")
	if giveRes == "" || takeRes == "" || giveRes == takeRes || giveAmount <= 0 || takeAmount <= 0 {
		return validationResult{reason: "RULE_REJECTED"}
	}
	dynamic := st.Rules["TRADE_DYNAMICS"]
	reserveBP := configInt(dynamic, "reserveBp", 2000)
	if st.amount(traderID, giveRes)-st.amount(traderID, giveRes)*reserveBP/10000 < giveAmount {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if st.amount(targetID, takeRes)-st.amount(targetID, takeRes)*reserveBP/10000 < takeAmount {
		return validationResult{reason: "RULE_REJECTED"}
	}
	minRel := configInt(rule, "minRelation", -20)
	if pairRelationStrength(st, traderID, targetID) < minRel {
		return validationResult{reason: "RELATION_REFUSED"}
	}
	priceGive, priceTake := d.priceOf(giveRes), d.priceOf(takeRes)
	if !d.acceptableTrade(priceGive*giveAmount, priceTake*takeAmount) {
		return validationResult{reason: "PRICE_REFUSED"}
	}
	before := map[string]any{
		"traderGive": st.amount(traderID, giveRes), "traderTake": st.amount(traderID, takeRes),
		"targetGive": st.amount(targetID, takeRes), "targetTake": st.amount(targetID, giveRes),
	}
	st.adjust(traderID, giveRes, -giveAmount, unitFor(giveRes))
	st.adjust(targetID, giveRes, giveAmount, unitFor(giveRes))
	st.adjust(targetID, takeRes, -takeAmount, unitFor(takeRes))
	st.adjust(traderID, takeRes, takeAmount, unitFor(takeRes))
	if st.Metrics.Imported == nil {
		st.Metrics.Imported = map[string]int64{}
	}
	if st.Metrics.Exported == nil {
		st.Metrics.Exported = map[string]int64{}
	}
	st.Metrics.Imported[takeRes] += takeAmount
	st.Metrics.Exported[giveRes] += giveAmount
	st.Metrics.Imported[giveRes] += giveAmount
	st.Metrics.Exported[takeRes] += takeAmount
	for _, factKey := range cand.Facts {
		if !strings.HasPrefix(factKey, "market_") {
			continue
		}
		for i := range st.Knowledge[cand.ActorID] {
			k := st.Knowledge[cand.ActorID][i]
			if k.FactKey == factKey && k.RevokedTick == 0 {
				k.ExpiresTick = d.tick
				st.Knowledge[cand.ActorID][i] = k
				d.updateKnowledge(k)
			}
		}
	}
	act := d.newCompletedAction(cand.ActorID, "FactionTrade", targetID, cand.Args, map[string]any{
		"traderId": traderID, "giveResource": giveRes, "giveAmount": giveAmount,
		"takeResource": takeRes, "takeAmount": takeAmount, "reason": anyString(cand.Args["reason"], "faction_market_trade"),
	})
	act.DecisionID = cand.DecisionID
	primary := d.emit(eventSpec{
		TickNo: d.tick, ActorID: cand.ActorID, Kind: "TradeExecuted", Class: "Canon", Level: "important",
		Participants: []string{traderID, targetID}, Related: []string{traderID, targetID},
		LocationID:   actorCityID(st, cand.ActorID),
		Trigger:      anyString(cand.Args["reason"], "faction_market_opportunity"),
		StateBefore:  before,
		StateAfter: map[string]any{
			"traderGive": st.amount(traderID, giveRes), "traderTake": st.amount(traderID, takeRes),
			"targetGive": st.amount(targetID, takeRes), "targetTake": st.amount(targetID, giveRes),
		},
		Impact: map[string]any{"priceGive": priceGive, "priceTake": priceTake, "traderId": traderID},
		Summary: fmt.Sprintf("%s 主动以 %d %s向 %s 换取 %d %s", actor.Name, giveAmount, resourceName(giveRes), target.Name, takeAmount, resourceName(takeRes)),
		Payload: map[string]any{
			"actorId": cand.ActorID, "traderId": traderID, "targetId": targetID,
			"giveResource": giveRes, "giveAmount": giveAmount, "takeResource": takeRes, "takeAmount": takeAmount,
			"reason": anyString(cand.Args["reason"], "faction_market_trade"), "actionId": act.ID,
			"priceGive": priceGive, "priceTake": priceTake, "level": cand.Level, "decisionId": cand.DecisionID,
		},
	})
	st.Metrics.Trades++
	relRule := st.Rules["RELATION_DYNAMICS"]
	d.adjustRelation(traderID, targetID, "贸易", "贸易", configInt(relRule, "tradeSuccess", 5), "势力主动互利交易", primary)
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateGatherMarketInfo(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	targetID := anyString(cand.Args["targetId"], cand.TargetID)
	if targetID == "" || st.Entities[targetID].Kind == "" {
		return validationResult{reason: "RULE_REJECTED"}
	}
	if !hasVisibility(st, cand.ActorID, targetID) && !st.hasRelationEither(cand.ActorID, targetID, "隶属") {
		return validationResult{reason: "KNOWLEDGE_DENIED"}
	}
	cityID := actorCityID(st, cand.ActorID)
	cost := configInt(rule, "charcoalCost", 0)
	if cost > 0 {
		if st.amount(cityID, "charcoal") < cost {
			return validationResult{reason: "RULE_REJECTED"}
		}
		before := st.amount(cityID, "charcoal")
		st.adjust(cityID, "charcoal", -cost, "车")
		d.emit(eventSpec{
			TickNo: d.tick, ActorID: cand.ActorID, Kind: "ResourceChanged", Class: "Canon",
			Summary: fmt.Sprintf("%s 为打探市场消息消耗木炭 %d 车", actor.Name, cost), CauseIdx: d.dailyIdx,
			Payload: map[string]any{"entityId": cityID, "resourceKey": "charcoal", "before": before, "after": st.amount(cityID, "charcoal"), "consumed": cost, "reason": "gather_market_info_cost"},
		})
	}
	duration := configInt(rule, "durationTicks", 3)
	if duration < 1 {
		duration = 1
	}
	act := d.newActiveAction(cand.ActorID, "GatherMarketInfo", targetID, cand.Args, d.tick, d.tick+duration)
	act.DecisionID = cand.DecisionID
	primary := d.emit(eventSpec{
		TickNo: d.tick, ActorID: cand.ActorID, Kind: "ActionStarted", Class: "Canon", Level: "normal",
		Participants: []string{cand.ActorID, targetID}, Trigger: "market_information_stale",
		CauseIdx: d.dailyIdx, GoalID: cand.GoalID,
		Summary: fmt.Sprintf("%s 开始打探%s的供需消息（需 %d 日）", actor.Name, entityName(st, targetID), duration),
		Payload: map[string]any{"actionId": act.ID, "actorId": cand.ActorID, "kind": act.Kind, "targetId": targetID, "dueTick": act.DueTick, "decisionId": cand.DecisionID},
	})
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateShareInformation(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target, ok := st.Entities[cand.TargetID]
	if !ok || target.Kind != "character" || st.Characters[cand.TargetID] == nil || st.Characters[cand.TargetID].Status != "active" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	factKey := anyString(cand.Args["factKey"], "")
	if factKey == "" || !st.hasFact(cand.ActorID, factKey, d.tick) {
		return validationResult{reason: "KNOWLEDGE_DENIED"}
	}
	if st.hasFact(cand.TargetID, factKey, d.tick) {
		return validationResult{reason: "RULE_REJECTED"}
	}
	var source Knowledge
	for _, k := range st.Knowledge[cand.ActorID] {
		if k.FactKey == factKey && k.RevokedTick == 0 {
			source = k
			break
		}
	}
	claim := "听闻：" + source.Claim
	k := d.addKnowledge(cand.TargetID, factKey, claim, "Hypothesis", configInt(rule, "confidenceBp", 6000))
	k.ExpiresTick = d.tick + configInt(rule, "validTicks", 60)
	d.knowledge = append(d.knowledge, k)
	receiver := st.Characters[cand.TargetID]
	response := int64(configInt(rule, "trustGain", 8)) +
		(receiver.Traits.CooperationBP-receiver.Traits.SelfInterestBP)/1000
	outcome := "接受"
	if response < 2 {
		response = -1
		outcome = "冷淡回应"
	}
	delta := d.adjustSocialRelation(cand.TargetID, cand.ActorID, "信任", response, actor.Name+"分享了可靠消息", -1)
	act := d.newCompletedAction(cand.ActorID, "ShareInformation", cand.TargetID, cand.Args, map[string]any{
		"factKey": factKey, "outcome": outcome, "trustDelta": delta,
	})
	act.DecisionID = cand.DecisionID
	primary := d.emit(eventSpec{
		TickNo: d.tick, ActorID: cand.ActorID, Kind: "SocialInteractionOccurred", Class: "Canon", Level: "important",
		Participants: []string{cand.ActorID, cand.TargetID}, Related: []string{factKey},
		Trigger: "information_shared", CauseIdx: d.dailyIdx, GoalID: cand.GoalID,
		StateAfter: map[string]any{"targetKnownFact": factKey, "trustDelta": delta},
		Summary:    fmt.Sprintf("%s 向 %s 分享「%s」，对方%s", actor.Name, target.Name, source.Claim, outcome),
		Payload: map[string]any{
			"kind": "ShareInformation", "srcId": cand.ActorID, "dstId": cand.TargetID,
			"factKey": factKey, "outcome": outcome, "trustDelta": delta, "actionId": act.ID, "decisionId": cand.DecisionID,
		},
	})
	d.recordSocial("ShareInformation", cand.ActorID, cand.TargetID, "共享信息", outcome, primary, map[string]any{"factKey": factKey, "trustDelta": delta})
	d.memory(cand.TargetID, "收到"+actor.Name+"分享的消息："+source.Claim, 60, primary)
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}

func (d *dayRun) validateOfferHelp(cand candidate, rule Rule) validationResult {
	st := d.st
	actor, ok := st.Entities[cand.ActorID]
	if !ok || actor.Kind != "character" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	target, ok := st.Entities[cand.TargetID]
	if !ok || target.Kind != "character" || st.Characters[cand.TargetID] == nil || st.Characters[cand.TargetID].Status != "active" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	srcCity := actorCityID(st, cand.ActorID)
	dstCity := actorCityID(st, cand.TargetID)
	if srcCity == dstCity || st.Cities[srcCity] == nil || st.Cities[dstCity] == nil {
		return validationResult{reason: "RULE_REJECTED"}
	}
	amount := int64FromPayload(cand.Args, "amount")
	resource := anyString(cand.Args["resourceKey"], "grain")
	if amount <= 0 || st.amount(srcCity, resource) < amount {
		return validationResult{reason: "RULE_REJECTED"}
	}
	need := cityNeed(st, srcCity, resource, d.tick)
	reserve := need * configInt(rule, "reserveDays", 10)
	if st.amount(srcCity, resource)-amount < reserve {
		return validationResult{reason: "RULE_REJECTED"}
	}
	receiver := st.Characters[cand.TargetID]
	trust := int64(0)
	if idx := findDirectedRelation(st, cand.TargetID, cand.ActorID, "信任"); idx >= 0 {
		trust = st.Relations[idx].Strength
	}
	acceptScore := trust/4 + receiver.Needs.StressBP/300 - receiver.Traits.SelfInterestBP/500 + receiver.Traits.CooperationBP/1000
	outcome := "接受援助"
	if acceptScore < 12 {
		outcome = "拒绝援助"
		actRejected := d.newCompletedAction(cand.ActorID, "OfferHelp", cand.TargetID, cand.Args, map[string]any{"outcome": outcome, "amount": 0})
		actRejected.DecisionID = cand.DecisionID
		idx := d.emit(eventSpec{
			TickNo: d.tick, ActorID: cand.ActorID, Kind: "SocialInteractionOccurred", Class: "Canon", Level: "important",
			Participants: []string{cand.ActorID, cand.TargetID}, Trigger: "help_requested",
			CauseIdx: d.dailyIdx, GoalID: cand.GoalID,
			Summary: fmt.Sprintf("%s 愿向 %s 提供 %d %s，但对方拒绝", actor.Name, target.Name, amount, resourceName(resource)),
			Payload: map[string]any{"kind": "OfferHelp", "srcId": cand.ActorID, "dstId": cand.TargetID, "outcome": outcome, "amount": 0},
		})
		d.adjustSocialRelation(cand.TargetID, cand.ActorID, "信任", -configInt(rule, "refusalTrustCost", 3), "援助被拒", idx)
		d.recordSocial("OfferHelp", cand.ActorID, cand.TargetID, "缓解对方压力", outcome, idx, map[string]any{"amount": 0})
		receiver.Needs.StressBP = clampBP(receiver.Needs.StressBP + 300)
		receiver.NeedsJSON = mustJSON(receiver.Needs)
		return validationResult{ok: true, primary: idx, action: actRejected, rule: rule}
	}
	before := map[string]any{"srcStock": st.amount(srcCity, resource), "dstStock": st.amount(dstCity, resource)}
	st.adjust(srcCity, resource, -amount, unitFor(resource))
	st.adjust(dstCity, resource, amount, unitFor(resource))
	if st.Metrics.Imported == nil {
		st.Metrics.Imported = map[string]int64{}
	}
	if st.Metrics.Exported == nil {
		st.Metrics.Exported = map[string]int64{}
	}
	st.Metrics.Imported[resource] += amount
	st.Metrics.Exported[resource] += amount
	d.addEffect("stress_relief", cand.TargetID, configInt(rule, "stressReliefBp", 1200), configInt(rule, "effectTicks", 10), map[string]any{"source": cand.ActorID})
	delta := d.adjustSocialRelation(cand.TargetID, cand.ActorID, "信任", configInt(rule, "trustGain", 10), "实际援助缓解危机", -1)
	act := d.newCompletedAction(cand.ActorID, "OfferHelp", cand.TargetID, cand.Args, map[string]any{
		"outcome": outcome, "amount": amount, "trustDelta": delta,
	})
	act.DecisionID = cand.DecisionID
	primary := d.emit(eventSpec{
		TickNo: d.tick, ActorID: cand.ActorID, Kind: "SocialInteractionOccurred", Class: "Canon", Level: "important",
		Participants: []string{cand.ActorID, cand.TargetID}, Related: []string{srcCity, dstCity},
		LocationID: dstCity, Trigger: "target_under_stress", CauseIdx: d.dailyIdx, GoalID: cand.GoalID,
		StateBefore: before,
		StateAfter:  map[string]any{"srcStock": st.amount(srcCity, resource), "dstStock": st.amount(dstCity, resource)},
		Impact:      map[string]any{"amount": amount, "trustDelta": delta},
		Summary:     fmt.Sprintf("%s 从%s调拨 %d %s 帮助%s", actor.Name, entityName(st, srcCity), amount, resourceName(resource), target.Name),
		Payload: map[string]any{
			"kind": "OfferHelp", "srcId": cand.ActorID, "dstId": cand.TargetID, "outcome": outcome,
			"amount": amount, "resourceKey": resource, "from": srcCity, "to": dstCity,
			"trustDelta": delta, "actionId": act.ID, "decisionId": cand.DecisionID,
		},
	})
	d.recordSocial("OfferHelp", cand.ActorID, cand.TargetID, "对方压力过高", outcome, primary, map[string]any{"amount": amount, "trustDelta": delta})
	return validationResult{ok: true, primary: primary, action: act, rule: rule}
}
