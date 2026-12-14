package v2

import (
	"fmt"
	"sort"
)

type validationResult struct {
	ok      bool
	reason  string
	event   eventSpec
	changes map[stockKey]stockChange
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

// settleDay 执行 L0 确定性结算：人口消耗、持续旱灾、库存警报。
func settleDay(state *SimState, tick int64, base int) ([]eventSpec, error) {
	out := []eventSpec{{
		TickNo: tick, Kind: "DailySettled", Class: "Canon", CauseIdx: -1,
		Summary: fmt.Sprintf("第 %d 日结算开始", tick),
		Payload: map[string]any{"tick": tick},
	}}
	dailyIdx := base

	consumption := state.Rules["DAILY_CONSUMPTION"]
	if consumption.Enabled {
		for _, city := range sortedCities(state) {
			population := entityPopulation(city)
			for _, spec := range []struct{ resource, configKey, label string }{
				{"grain", "grainBp", "粮食"}, {"water", "waterBp", "水"},
			} {
				bp := configInt(consumption, spec.configKey, 0)
				if bp == 0 {
					continue
				}
				before := state.amount(city.ID, spec.resource)
				after := before - (population*bp)/10000
				if after < 0 {
					after = 0
				}
				state.setAmount(city.ID, spec.resource, after)
				out = append(out, eventSpec{
					TickNo: tick, Kind: "ResourceChanged", Class: "Canon", CauseIdx: dailyIdx,
					Summary: fmt.Sprintf("%s %s %d → %d", city.Name, spec.label, before, after),
					Payload: map[string]any{
						"entityId": city.ID, "resourceKey": spec.resource,
						"before": before, "after": after, "reason": "daily_consumption",
					},
				})
			}
		}
	}

	drought := state.Rules["DROUGHT_EFFECT"]
	if drought.Enabled {
		cityID := configString(drought, "entityId", "")
		if cityID != "" {
			before := state.amount(cityID, "grain")
			after := before - configInt(drought, "grainPerDay", 0)
			if after < 0 {
				after = 0
			}
			state.setAmount(cityID, "grain", after)
			out = append(out, eventSpec{
				TickNo: tick, Kind: "ResourceChanged", Class: "Canon", CauseIdx: dailyIdx,
				Summary: fmt.Sprintf("旱灾额外消耗粮食 %d → %d", before, after),
				Payload: map[string]any{
					"entityId": cityID, "resourceKey": "grain",
					"before": before, "after": after, "reason": "drought",
				},
			})
		}
	}

	alert := state.Rules["LOW_STOCK_ALERT"]
	if alert.Enabled {
		threshold := configInt(alert, "threshold", 100)
		for _, city := range sortedCities(state) {
			if state.amount(city.ID, "grain") >= threshold {
				continue
			}
			out = append(out, eventSpec{
				TickNo: tick, Kind: "FoodShortageAlert", Class: "Canon", CauseIdx: dailyIdx,
				Summary: fmt.Sprintf("%s 粮食低于 %d", city.Name, threshold),
				Payload: map[string]any{"entityId": city.ID, "threshold": threshold, "amount": state.amount(city.ID, "grain")},
			})
		}
	}
	return out, nil
}

// decideL1 在无模型条件下按条件规则产生行动候选。
func decideL1(state *SimState, tick int64, issuer string) []candidate {
	out := []candidate{}
	for _, actorID := range sortedActors(state) {
		switch actorID {
		case "char_han_jin":
			if state.amount("city_ash_capital", "grain") >= 350 || state.amount("city_gray_port", "grain") < 120 {
				continue
			}
			out = append(out, candidate{
				ActorID: actorID, Issuer: "character", Kind: "RequestAid", TargetID: "city_gray_port",
				Args: map[string]any{"amount": 120}, Facts: []string{"gray_port_surplus"}, Level: 1,
			})
		case "char_su_he":
			if tick%4 != 1 || !state.hasFact(actorID, "granary_gap", tick) {
				continue
			}
			out = append(out, candidate{
				ActorID: actorID, Issuer: "character", Kind: "Investigate", TargetID: "city_ash_capital",
				Args: map[string]any{"subject": "granary"}, Facts: []string{"granary_gap"}, Level: 1,
			})
		case "char_luo_sha":
			if tick%3 != 0 || !state.hasFact(actorID, "north_needs_horses", tick) {
				continue
			}
			out = append(out, candidate{
				ActorID: actorID, Issuer: "character", Kind: "Trade", TargetID: "fac_northern_warlords",
				Args:  map[string]any{"giveResource": "horse", "giveAmount": 10, "takeResource": "grain", "takeAmount": 30},
				Facts: []string{"north_needs_horses"}, Level: 1,
			})
		case "char_tuoba":
			if tick%2 != 0 {
				continue
			}
			out = append(out, candidate{
				ActorID: actorID, Issuer: "character", Kind: "RequestAid", TargetID: "city_gray_port",
				Args: map[string]any{"amount": 100}, Facts: []string{}, Level: 1,
			})
		case "char_zhu_shuang":
			if tick != 3 {
				continue
			}
			out = append(out, candidate{
				ActorID: actorID, Issuer: "character", Kind: "OpenGranary", TargetID: "city_ash_capital",
				Args: map[string]any{"amount": 80}, Facts: []string{}, Level: 1,
			})
		}
	}
	_ = issuer
	return out
}

func ruleForKind(state *SimState, kind string) (Rule, bool) {
	switch kind {
	case "RequestAid":
		rule, ok := state.Rules["ALLOW_REQUEST_AID"]
		return rule, ok
	case "Trade":
		rule, ok := state.Rules["ALLOW_TRADE"]
		return rule, ok
	case "OpenGranary":
		rule, ok := state.Rules["ALLOW_OPEN_GRANARY"]
		return rule, ok
	default:
		return Rule{}, false
	}
}

func requiredFactForKind(kind string) string {
	switch kind {
	case "RequestAid":
		return "gray_port_surplus"
	case "Trade":
		return "north_needs_horses"
	case "Investigate":
		return "granary_gap"
	default:
		return ""
	}
}

// validateCandidate 依次执行知识、权限、规则与资源检查，并在临时状态试算。
func validateCandidate(state *SimState, cand candidate, tick int64, causeIdx int) validationResult {
	if need := requiredFactForKind(cand.Kind); need != "" {
		declared := false
		for _, fact := range cand.Facts {
			if fact == need {
				declared = true
				break
			}
		}
		if !declared {
			return validationResult{reason: "KNOWLEDGE_DENIED"}
		}
	}
	for _, factKey := range cand.Facts {
		if !state.hasFact(cand.ActorID, factKey, tick) {
			return validationResult{reason: "KNOWLEDGE_DENIED"}
		}
	}
	if cand.Kind == "OpenGranary" && cand.Issuer != "author" {
		return validationResult{reason: "PERMISSION_DENIED"}
	}
	if rule, ok := ruleForKind(state, cand.Kind); ok && !rule.Enabled {
		return validationResult{reason: "RULE_REJECTED"}
	}

	changes := map[stockKey]stockChange{}
	applyTransfer := func(from, to, resource string, amount int64) {
		beforeFrom := state.amount(from, resource)
		beforeTo := state.amount(to, resource)
		state.setAmount(from, resource, beforeFrom-amount)
		state.setAmount(to, resource, beforeTo+amount)
		changes[stockKey{from, resource}] = stockChange{EntityID: from, Resource: resource, Before: beforeFrom, After: beforeFrom - amount}
		changes[stockKey{to, resource}] = stockChange{EntityID: to, Resource: resource, Before: beforeTo, After: beforeTo + amount}
	}

	var eventKind, summary string
	payload := map[string]any{"actorId": cand.ActorID, "targetId": cand.TargetID, "args": cand.Args}
	switch cand.Kind {
	case "RequestAid":
		amount := int64FromPayload(cand.Args, "amount")
		if amount <= 0 || state.amount(cand.TargetID, "grain") < amount {
			return validationResult{reason: "RULE_REJECTED"}
		}
		if state.hasRelation("fac_northern_warlords", cand.TargetID, "敌对") {
			return validationResult{reason: "RULE_REJECTED"}
		}
		applyTransfer(cand.TargetID, "city_ash_capital", "grain", amount)
		eventKind, summary = "AidRequested", fmt.Sprintf("%s 向 %s 求援 %d 石粮食", actorName(state, cand.ActorID), entityName(state, cand.TargetID), amount)
	case "Investigate":
		eventKind, summary = "InvestigationStarted", fmt.Sprintf("%s 开始调查%s", actorName(state, cand.ActorID), entityName(state, cand.TargetID))
	case "Trade":
		giveResource, _ := cand.Args["giveResource"].(string)
		takeResource, _ := cand.Args["takeResource"].(string)
		giveAmount := int64FromPayload(cand.Args, "giveAmount")
		takeAmount := int64FromPayload(cand.Args, "takeAmount")
		if giveResource == "" || takeResource == "" || giveAmount <= 0 || takeAmount <= 0 ||
			state.amount("fac_caravan_league", giveResource) < giveAmount ||
			state.amount(cand.TargetID, takeResource) < takeAmount {
			return validationResult{reason: "RULE_REJECTED"}
		}
		applyTransfer("fac_caravan_league", cand.TargetID, giveResource, giveAmount)
		applyTransfer(cand.TargetID, "fac_caravan_league", takeResource, takeAmount)
		eventKind, summary = "TradeExecuted", fmt.Sprintf("%s 与 %s 完成交易", actorName(state, cand.ActorID), entityName(state, cand.TargetID))
	case "OpenGranary":
		amount := int64FromPayload(cand.Args, "amount")
		if amount <= 0 || state.amount("city_gray_port", "grain") < amount {
			return validationResult{reason: "RULE_REJECTED"}
		}
		applyTransfer("city_gray_port", "city_ash_capital", "grain", amount)
		payload["politicalCost"] = "gray_port_resentment"
		eventKind, summary = "GranaryOpened", fmt.Sprintf("作者开仓，向烬城转运 %d 石粮食", amount)
	default:
		return validationResult{reason: "RULE_REJECTED"}
	}

	return validationResult{
		ok: true, changes: changes,
		event: eventSpec{
			TickNo: tick, ActorID: cand.ActorID, Kind: eventKind, Class: "Canon",
			Summary: summary, CauseIdx: causeIdx, Payload: payload,
		},
	}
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
