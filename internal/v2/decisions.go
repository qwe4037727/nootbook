package v2

import (
	"fmt"
	"sort"
	"strings"
)

type actorChoice struct {
	cand     candidate
	utility  int64
	strategy string
}

func strategyForKind(kind string) string {
	switch kind {
	case "RequestAid":
		return "寻求外援"
	case "Trade":
		return "经营贸易"
	case "Investigate":
		return "调查粮仓"
	case "Rationing":
		return "节食度荒"
	case "OrganizeProduction":
		return "组织生产"
	case "Appease":
		return "安抚民心"
	case "OpenGranary":
		return "开仓放粮"
	case "FactionAid":
		return "赈济灾城"
	}
	return "观望"
}

func strategyAfterFailure(kind, reason string) string {
	switch kind {
	case "RequestAid":
		return "求援受阻，转向自救"
	case "Trade":
		return "交易受阻，等待时机"
	case "Investigate":
		return "调查受阻，暂缓行动"
	case "Rationing":
		return "节粮受阻，另寻他法"
	case "OrganizeProduction":
		return "组织生产受阻"
	case "Appease":
		return "安抚活动受阻"
	}
	return "观望（行动被拒：" + reason + "）"
}

func kindLabel(kind string) string {
	switch kind {
	case "RequestAid":
		return "求援"
	case "Trade":
		return "贸易"
	case "Investigate":
		return "调查"
	case "Rationing":
		return "节粮"
	case "OrganizeProduction":
		return "组织生产"
	case "Appease":
		return "安抚"
	case "OpenGranary":
		return "开仓"
	case "FactionAid":
		return "赈济"
	}
	return kind
}

// decideActor 基于行动者可见信息（所在城市状态、已知事实、目标、失败历史）评估候选行动。
// 没有写死的日期取模；允许主动等待（返回 nil），不要求每天产生事件。
func (d *dayRun) decideActor(actorID string) *actorChoice {
	st := d.st
	tick := d.tick
	cs := st.Characters[actorID]
	if cs == nil || cs.Status != "active" {
		return nil
	}
	if cs.CurrentActionID != "" && st.Actions[cs.CurrentActionID] != nil {
		return nil
	}
	if cs.CooldownUntil > tick {
		return nil
	}
	cityID := cs.LocationID
	city := st.Cities[cityID]
	if city == nil || city.Status == "abandoned" || city.Population <= 0 {
		return nil
	}
	profile := st.Profiles[actorID]
	goalPri := actorPriority(st, actorID)
	limitRule := st.Rules["ACTION_LIMIT"]
	minUtil := configInt(limitRule, "minUtility", 15)
	failPenalty := configInt(limitRule, "failurePenaltyUtility", 120)
	gdl := grainDaysLeft(st, city)

	best := (*actorChoice)(nil)
	consider := func(utility int64, strategy string, cand candidate) {
		if cs.LastFailureReason != "" && cs.LastActionKind == cand.Kind {
			utility -= failPenalty
		}
		utility -= cs.ConsecutiveFailures * failPenalty
		if utility < minUtil {
			return
		}
		if best == nil || utility > best.utility || (utility == best.utility && cand.Kind < best.cand.Kind) {
			best = &actorChoice{cand: cand, utility: utility, strategy: strategy}
		}
	}

	// 1) 求援
	if rule, ok := st.Rules["ALLOW_REQUEST_AID"]; ok && rule.Enabled {
		minCrisis := configInt(rule, "minCrisisLevel", 1)
		requiredFact := configString(rule, "requiredFact", "")
		needAid := city.CrisisLevel >= minCrisis && (gdl >= 0 && gdl <= 25 || city.CrisisLevel >= 3 || city.UnmetGrain > 0)
		if needAid {
			base := int64(30) + city.CrisisLevel*12 + goalPri/5
			switch {
			case gdl >= 0 && gdl <= 10:
				base += 25
			case gdl >= 0 && gdl <= 20:
				base += 15
			case gdl >= 0 && gdl <= 25:
				base += 8
			}
			if city.UnmetGrain > 0 {
				base += 30
			}
			amount := configInt(rule, "amount", 120)
			factionAmount := configInt(rule, "factionAmount", 40)
			// 已知余粮的城市目标
			for _, targetID := range configStrings(rule, "targets") {
				if targetID == cityID || st.Entities[targetID].Kind != "city" {
					continue
				}
				known := requiredFact == "" || st.hasFact(actorID, requiredFact, tick)
				if !known {
					continue
				}
				facts := []string{}
				if requiredFact != "" {
					facts = append(facts, requiredFact)
				}
				consider(base, "寻求外援，向"+entityName(st, targetID)+"求粮", candidate{
					ActorID: actorID, Issuer: "character", Kind: "RequestAid", TargetID: targetID,
					Args: map[string]any{"amount": amount}, Facts: facts, Level: 1,
				})
			}
			// 自己隶属的势力目标
			for _, rel := range st.Relations {
				if rel.SrcID != actorID || rel.Kind != "隶属" {
					continue
				}
				if st.Entities[rel.DstID].Kind != "faction" {
					continue
				}
				consider(base-8, "向所属势力"+entityName(st, rel.DstID)+"请援", candidate{
					ActorID: actorID, Issuer: "character", Kind: "RequestAid", TargetID: rel.DstID,
					Args: map[string]any{"amount": factionAmount}, Facts: []string{}, Level: 1,
				})
				break
			}
		}
	}

	// 2) 贸易
	if rule, ok := st.Rules["ALLOW_TRADE"]; ok && rule.Enabled {
		traderID := configString(rule, "traderId", "")
		requiredFact := configString(rule, "requiredFact", "")
		targetID := configString(rule, "targetId", "")
		if traderID != "" && targetID != "" && st.Entities[targetID].Kind != "" && hasAffiliation(st, actorID, traderID) {
			known := requiredFact == "" || st.hasFact(actorID, requiredFact, tick)
			giveResource := configString(rule, "giveResource", "horse")
			giveAmount := configInt(rule, "giveAmount", 0)
			minStock := configInt(rule, "minTraderStock", 0)
			if known && giveAmount > 0 && st.amount(traderID, giveResource) >= giveAmount+minStock {
				base := int64(28) + goalPri/4
				if st.amount(traderID, "grain") < 80 {
					base += 12
				}
				if pairRelationStrength(st, traderID, targetID) < 40 {
					base += 5
				}
				facts := []string{}
				if requiredFact != "" {
					facts = append(facts, requiredFact)
				}
				consider(base, "经营贸易，向"+entityName(st, targetID)+"换粮", candidate{
					ActorID: actorID, Issuer: "character", Kind: "Trade", TargetID: targetID,
					Args: map[string]any{
						"giveResource": giveResource, "giveAmount": giveAmount,
						"takeResource": configString(rule, "takeResource", "grain"),
						"takeAmount":   configInt(rule, "takeAmount", 0),
					}, Facts: facts, Level: 1,
				})
			}
		}
	}

	// 3) 调查
	if rule, ok := st.Rules["ALLOW_INVESTIGATE"]; ok && rule.Enabled {
		requiredFact := configString(rule, "requiredFact", "")
		resultFact := configString(rule, "resultFact", "granary_audited")
		if st.hasFact(actorID, requiredFact, tick) && (resultFact == "" || !st.hasFact(actorID, resultFact, tick)) {
			base := int64(24) + goalPri/3
			if city.CrisisLevel >= 1 {
				base += 6
			}
			consider(base, "调查粮仓账目", candidate{
				ActorID: actorID, Issuer: "character", Kind: "Investigate", TargetID: cityID,
				Args: map[string]any{"subject": "granary"}, Facts: []string{requiredFact}, Level: 1,
			})
		}
	}

	// 4) 节粮
	if rule, ok := st.Rules["ALLOW_RATIONING"]; ok && rule.Enabled {
		roles := configStrings(rule, "roles")
		minCrisis := configInt(rule, "minCrisisLevel", 1)
		if (len(roles) == 0 || containsString(roles, profile.Role)) && city.RationingUntilTick < tick {
			if city.CrisisLevel >= minCrisis || (gdl >= 0 && gdl <= 20) {
				base := int64(20) + city.CrisisLevel*8 + goalPri/5
				if gdl >= 0 && gdl <= 7 {
					base += 18
				}
				if city.UnmetGrain > 0 {
					base += 15
				}
				if city.StabilityBP < 3500 {
					base -= 10
				}
				consider(base, "推行节粮，压低消耗", candidate{
					ActorID: actorID, Issuer: "character", Kind: "Rationing", TargetID: cityID,
					Args: map[string]any{}, Facts: []string{}, Level: 1,
				})
			}
		}
	}

	// 5) 组织生产
	if rule, ok := st.Rules["ALLOW_ORGANIZE_PRODUCTION"]; ok && rule.Enabled {
		roles := configStrings(rule, "roles")
		minCrisis := configInt(rule, "minCrisisLevel", 1)
		cost := configInt(rule, "charcoalCost", 0)
		if (len(roles) == 0 || containsString(roles, profile.Role)) && city.BoostUntilTick < tick && st.amount(cityID, "charcoal") >= cost {
			if city.CrisisLevel >= minCrisis || st.Env.DroughtBP >= 4000 || (gdl >= 0 && gdl <= 20) {
				base := int64(22) + city.CrisisLevel*7 + goalPri/5
				if st.Env.DroughtBP >= 5000 {
					base += 8
				}
				if gdl >= 0 && gdl <= 10 {
					base += 10
				}
				consider(base, "组织生产，抢修水利与农事", candidate{
					ActorID: actorID, Issuer: "character", Kind: "OrganizeProduction", TargetID: cityID,
					Args: map[string]any{}, Facts: []string{}, Level: 1,
				})
			}
		}
	}

	// 6) 安抚民心（祭司等角色）
	if rule, ok := st.Rules["ALLOW_APPEASE"]; ok && rule.Enabled {
		roles := configStrings(rule, "roles")
		minCrisis := configInt(rule, "minCrisisLevel", 1)
		if (len(roles) == 0 || containsString(roles, profile.Role)) && city.CrisisLevel >= minCrisis {
			base := int64(20) + city.CrisisLevel*7 + goalPri/5
			if city.StabilityBP < 4000 {
				base += 15
			}
			consider(base, "安抚民心，主持祭仪", candidate{
				ActorID: actorID, Issuer: "character", Kind: "Appease", TargetID: cityID,
				Args: map[string]any{}, Facts: []string{}, Level: 1,
			})
		}
	}

	_ = tick
	return best
}

// processActiveActions 推进长时行动进度，到期完成并产生真实结果。
func (d *dayRun) processActiveActions() {
	st := d.st
	ids := make([]string, 0, len(st.Actions))
	for id := range st.Actions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		act := st.Actions[id]
		if act == nil || act.Status != "active" {
			continue
		}
		actor := st.Characters[act.ActorID]
		loc := actorCityID(st, act.ActorID)
		city := st.Cities[loc]
		if actor == nil || actor.Status != "active" || city == nil || city.Status == "abandoned" || city.Population <= 0 {
			act.Status = "cancelled"
			act.Reason = "CITY_ABANDONED"
			delete(st.Actions, id)
			d.recordAction(act)
			if actor != nil && actor.CurrentActionID == id {
				actor.CurrentActionID = ""
			}
			d.emit(eventSpec{
				Kind: "ActionCancelled", Class: "Canon", ActorID: act.ActorID, CauseIdx: d.dailyIdx,
				Summary: fmt.Sprintf("%s 的%s行动因所在城市废弃而中止", actorName(st, act.ActorID), kindLabel(act.Kind)),
				Payload: map[string]any{"actionId": id, "actorId": act.ActorID, "kind": act.Kind, "reason": "CITY_ABANDONED"},
			})
			continue
		}
		if d.tick >= act.DueTick {
			act.Status = "completed"
			act.ProgressBP = 100
			act.CompletedTick = d.tick
			delete(st.Actions, id)
			if actor.CurrentActionID == id {
				actor.CurrentActionID = ""
			}
			result := d.completeAction(act)
			act.ResultJSON = mustJSON(result)
			d.recordAction(act)
			st.Metrics.ActionsSucceeded++
			d.advanceGoals(act.ActorID, act.Kind)
			actor.LastActionTick = d.tick
			actor.LastActionKind = act.Kind
			actor.UpdatedTick = d.tick
			actor.Strategy = strategyForKind(act.Kind)
			actor.StrategyJSON = mustJSON(map[string]any{"action": act.Kind, "status": "completed", "progressBp": 100})
		} else {
			dur := act.DueTick - act.StartedTick
			if dur < 1 {
				dur = 1
			}
			act.ProgressBP = clampInt((d.tick-act.StartedTick)*100/dur, 0, 99)
			d.recordAction(act)
		}
	}
}

func (d *dayRun) completeAction(act *CharacterAction) map[string]any {
	st := d.st
	switch act.Kind {
	case "Investigate":
		rule := st.Rules["ALLOW_INVESTIGATE"]
		hidden := configInt(rule, "hiddenGrain", 0)
		target := act.TargetID
		resultFact := configString(rule, "resultFact", "granary_audited")
		primary := d.emit(eventSpec{
			Kind: "ActionCompleted", Class: "Canon", ActorID: act.ActorID, CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 完成%s粮仓调查", actorName(st, act.ActorID), entityName(st, target)),
			Payload: map[string]any{
				"actionId": act.ID, "actorId": act.ActorID, "kind": act.Kind, "targetId": target,
				"progressBp": 100, "durationTicks": act.DueTick - act.StartedTick,
				"result": map[string]any{"hiddenGrain": hidden, "factKey": resultFact},
			},
		})
		recovered := int64(0)
		if hidden > 0 {
			if cs := st.Cities[target]; cs != nil && cs.Status != "abandoned" && cs.Population > 0 {
				before := st.amount(target, "grain")
				st.adjust(target, "grain", hidden, "石")
				after := st.amount(target, "grain")
				recovered = after - before
				d.emit(eventSpec{
					Kind: "ResourceChanged", Class: "Canon", ActorID: act.ActorID, CauseIdx: primary,
					Summary: fmt.Sprintf("%s 查出账外余粮 %d 石，归入库存（%d → %d）", entityName(st, target), recovered, before, after),
					Payload: map[string]any{"entityId": target, "resourceKey": "grain", "before": before, "after": after, "produced": recovered, "reason": "investigation_recovered", "actionId": act.ID},
				})
			}
		}
		if resultFact != "" {
			claim := fmt.Sprintf("粮仓调查完成：查出账外余粮 %d 石，已归入%s库存", recovered, entityName(st, target))
			k := d.addKnowledge(act.ActorID, resultFact, claim, "Observed", 10000)
			d.knowledge = append(d.knowledge, k)
		}
		d.memory(act.ActorID, fmt.Sprintf("调查完成：在%s查出账外余粮 %d 石", entityName(st, target), recovered), 85, primary)
		return map[string]any{"hiddenGrain": recovered, "factKey": resultFact, "cityId": target}
	case "Rationing":
		if cs := st.Cities[act.TargetID]; cs != nil {
			cs.RationingUntilTick = 0
			cs.RationingReduction = 0
		}
		d.emit(eventSpec{
			Kind: "ActionCompleted", Class: "Canon", ActorID: act.ActorID, CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 在%s推行的节粮措施期满", actorName(st, act.ActorID), entityName(st, act.TargetID)),
			Payload: map[string]any{"actionId": act.ID, "actorId": act.ActorID, "kind": act.Kind, "targetId": act.TargetID, "progressBp": 100, "result": map[string]any{"ended": true}},
		})
		return map[string]any{"ended": true}
	case "Appease":
		rule := st.Rules["ALLOW_APPEASE"]
		gain := configInt(rule, "stabilityGainBp", 600)
		stabilityBefore := int64(0)
		stabilityAfter := int64(0)
		if cs := st.Cities[act.TargetID]; cs != nil {
			stabilityBefore = cs.StabilityBP
			cs.StabilityBP = clampInt(cs.StabilityBP+gain, 0, 10000)
			stabilityAfter = cs.StabilityBP
		}
		d.emit(eventSpec{
			Kind: "ActionCompleted", Class: "Canon", ActorID: act.ActorID, CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 完成对%s的安抚：稳定度 %d → %d", actorName(st, act.ActorID), entityName(st, act.TargetID), stabilityBefore/100, stabilityAfter/100),
			Payload: map[string]any{
				"actionId": act.ID, "actorId": act.ActorID, "kind": act.Kind, "targetId": act.TargetID, "progressBp": 100,
				"result": map[string]any{"stabilityGainBp": gain, "stabilityBefore": stabilityBefore, "stabilityAfter": stabilityAfter},
			},
		})
		return map[string]any{"stabilityGainBp": gain, "stabilityBefore": stabilityBefore, "stabilityAfter": stabilityAfter}
	case "OrganizeProduction":
		if cs := st.Cities[act.TargetID]; cs != nil && cs.BoostUntilTick <= d.tick {
			cs.BoostUntilTick = 0
			cs.BoostBP = 0
		}
		d.emit(eventSpec{
			Kind: "ActionCompleted", Class: "Canon", ActorID: act.ActorID, CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 在%s的组织生产期满", actorName(st, act.ActorID), entityName(st, act.TargetID)),
			Payload: map[string]any{"actionId": act.ID, "actorId": act.ActorID, "kind": act.Kind, "targetId": act.TargetID, "progressBp": 100, "result": map[string]any{"ended": true}},
		})
		return map[string]any{"ended": true}
	}
	d.emit(eventSpec{
		Kind: "ActionCompleted", Class: "Canon", ActorID: act.ActorID, CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 完成%s行动", actorName(st, act.ActorID), kindLabel(act.Kind)),
		Payload: map[string]any{"actionId": act.ID, "actorId": act.ActorID, "kind": act.Kind, "targetId": act.TargetID, "progressBp": 100},
	})
	return map[string]any{"ended": true}
}

func (d *dayRun) advanceGoals(ownerID, actionKind string) {
	st := d.st
	rule, ok := st.Rules["GOAL_RULES"]
	if !ok || !rule.Enabled {
		return
	}
	goalsCfg := configMap(rule, "goals")
	if goalsCfg == nil {
		return
	}
	for i := range st.Goals[ownerID] {
		g := &st.Goals[ownerID][i]
		if g.Status != "active" {
			continue
		}
		cfg := asMap(goalsCfg[g.ID])
		if cfg == nil {
			continue
		}
		kinds := mapStringsValue(cfg, "kinds")
		if !containsString(kinds, actionKind) {
			continue
		}
		add := mapIntValue(cfg, "progressBp", 0)
		if add <= 0 {
			continue
		}
		before := g.ProgressBP
		g.ProgressBP = clampInt(g.ProgressBP+add, 0, 10000)
		status := g.Status
		if g.ProgressBP >= 10000 {
			status = "completed"
			g.Status = status
		}
		d.touchGoal(g.ID)
		d.emit(eventSpec{
			Kind: "GoalUpdated", Class: "Canon", ActorID: ownerID, CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 目标「%s」进度 %d%% → %d%%（%s）", actorName(st, ownerID), g.Description, before/100, g.ProgressBP/100, goalStatusName(status)),
			Payload: map[string]any{"goalId": g.ID, "ownerId": ownerID, "status": status, "progressBp": g.ProgressBP, "previousStatus": "active", "reason": "action:" + actionKind},
		})
	}
}

func goalStatusName(status string) string {
	switch status {
	case "completed":
		return "已完成"
	case "failed":
		return "已失败"
	case "invalid":
		return "已失效"
	}
	return "进行中"
}

// expireGoals 检查超期目标并标记失败。目标失败是真实生命周期的一部分。
func (d *dayRun) expireGoals() {
	st := d.st
	owners := make([]string, 0, len(st.Goals))
	for owner := range st.Goals {
		owners = append(owners, owner)
	}
	sort.Strings(owners)
	for _, owner := range owners {
		for i := range st.Goals[owner] {
			g := &st.Goals[owner][i]
			if g.Status != "active" || g.DeadlineTick <= 0 || d.tick <= g.DeadlineTick {
				continue
			}
			before := g.Status
			g.Status = "failed"
			d.touchGoal(g.ID)
			d.emit(eventSpec{
				Kind: "GoalUpdated", Class: "Canon", ActorID: owner, CauseIdx: d.dailyIdx,
				Summary: fmt.Sprintf("%s 目标「%s」超期未完成，标记失败", actorName(st, owner), g.Description),
				Payload: map[string]any{"goalId": g.ID, "ownerId": owner, "status": "failed", "progressBp": g.ProgressBP, "previousStatus": before, "reason": "deadline_exceeded", "deadlineTick": g.DeadlineTick},
			})
		}
	}
}

func (d *dayRun) onActionAccepted(cand candidate, res validationResult) {
	st := d.st
	st.Metrics.ActionsTotal++
	if cand.Kind == "FactionAid" {
		if fs, ok := st.Factions[cand.ActorID]; ok && fs != nil {
			strategy := fmt.Sprintf("赈济%s", entityName(st, cand.TargetID))
			fs.Strategy = strategy
			fs.StrategyJSON = mustJSON(map[string]any{"strategy": "aid", "targetId": cand.TargetID, "lastActionKind": cand.Kind})
			fs.UpdatedTick = d.tick
		}
	} else {
		cs := st.Characters[cand.ActorID]
		if cs != nil {
			cooldown := int64(1)
			if cfg := res.rule.Config; cfg != nil {
				if v, ok := cfg["cooldownTicks"]; ok {
					cooldown = anyInt(v, 1)
				}
			}
			if cooldown < 0 {
				cooldown = 0
			}
			cs.CooldownUntil = d.tick + cooldown
			cs.ConsecutiveFailures = 0
			cs.LastFailureReason = ""
			cs.LastActionTick = d.tick
			cs.LastActionKind = cand.Kind
			cs.UpdatedTick = d.tick
			cs.Strategy = strategyForKind(cand.Kind)
			if res.action != nil && res.action.Status == "active" {
				cs.StrategyJSON = mustJSON(map[string]any{"action": cand.Kind, "status": "active", "targetId": cand.TargetID, "utility": cand.Utility})
			} else {
				cs.StrategyJSON = mustJSON(map[string]any{"action": cand.Kind, "status": "completed", "targetId": cand.TargetID, "utility": cand.Utility})
			}
		}
	}
	if res.action != nil && res.action.Status == "completed" {
		st.Metrics.ActionsSucceeded++
		d.advanceGoals(cand.ActorID, cand.Kind)
	}
}

// onActionRejected 处理失败反馈：冷却、记忆、降低同类行动优先级，并在适当时撤销过时知识。
func (d *dayRun) onActionRejected(cand candidate, reason string, rejectedIdx int) {
	st := d.st
	st.Metrics.ActionsTotal++
	st.Metrics.ActionsFailed++
	if cand.Issuer != "character" {
		return
	}
	cs := st.Characters[cand.ActorID]
	if cs == nil {
		return
	}
	limitRule := st.Rules["ACTION_LIMIT"]
	failTicks := configInt(limitRule, "failurePenaltyTicks", 12)
	cs.ConsecutiveFailures++
	cs.LastFailureReason = reason
	cs.LastActionKind = cand.Kind
	cs.CooldownUntil = d.tick + failTicks
	cs.UpdatedTick = d.tick
	cs.Strategy = strategyAfterFailure(cand.Kind, reason)
	cs.StrategyJSON = mustJSON(map[string]any{
		"strategy": "adjusted", "lastKind": cand.Kind, "lastFailure": reason,
		"consecutiveFailures": cs.ConsecutiveFailures,
	})
	d.memory(cand.ActorID, fmt.Sprintf("行动受阻：%s失败（%s）", kindLabel(cand.Kind), reason), 60, rejectedIdx)

	// 求援/贸易因对方无货被拒且行动者本来就能观察到对方 -> 过时知识失效
	if (cand.Kind == "RequestAid" || cand.Kind == "Trade") && reason == "RULE_REJECTED" {
		rule := st.Rules[map[string]string{"RequestAid": "ALLOW_REQUEST_AID", "Trade": "ALLOW_TRADE"}[cand.Kind]]
		requiredFact := configString(rule, "requiredFact", "")
		observedTarget := cand.TargetID
		if cand.Kind == "Trade" {
			observedTarget = configString(rule, "traderId", "")
			// 商人看不到远方目标的库存，但对贸易对手的旧判断同样会过时
		}
		if requiredFact != "" && st.hasFact(cand.ActorID, requiredFact, d.tick) {
			d.revokeKnowledge(cand.ActorID, requiredFact, d.tick)
			scanFact := observedTarget + "_depleted"
			if !st.hasFact(cand.ActorID, scanFact, d.tick+1) {
				k := d.addKnowledge(cand.ActorID, scanFact, entityName(st, cand.TargetID)+"已无力继续提供交换物资", "Observed", 8000)
				d.knowledge = append(d.knowledge, k)
			}
			d.memory(cand.ActorID, "探知："+entityName(st, cand.TargetID)+"已无力继续交易或供粮，须另寻他法", 75, rejectedIdx)
		}
	}
}

// decideFactions 让势力根据真实世界状态（城市危机、自身库存、关系、储备策略）决定是否赈济。
func (d *dayRun) decideFactions() []*actorChoice {
	st := d.st
	rule, ok := st.Rules["FACTION_POLICY"]
	if !ok || !rule.Enabled {
		return nil
	}
	factionsCfg := configMap(rule, "factions")
	if factionsCfg == nil {
		return nil
	}
	ids := make([]string, 0, len(st.Factions))
	for id := range st.Factions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []*actorChoice{}
	for _, facID := range ids {
		fs := st.Factions[facID]
		if fs == nil {
			continue
		}
		cfg := asMap(factionsCfg[facID])
		if cfg == nil {
			continue
		}
		if anyBool(cfg["trader"], false) {
			strategy := "等待商机"
			if st.amount(facID, "grain") < 60 && st.amount(facID, "horse") < 20 {
				strategy = "储备不足"
			}
			if fs.Strategy != strategy {
				fs.Strategy = strategy
				fs.StrategyJSON = mustJSON(map[string]any{"strategy": "trader", "grain": st.amount(facID, "grain"), "horse": st.amount(facID, "horse")})
				fs.UpdatedTick = d.tick
			}
			continue
		}
		aidRatio := mapIntValue(cfg, "aidRatioBp", 0)
		if aidRatio <= 0 {
			continue
		}
		cooldown := mapIntValue(cfg, "cooldownTicks", 1)
		if d.tick < fs.LastActionTick+cooldown {
			continue
		}
		minCrisis := mapIntValue(cfg, "minCrisisLevel", 2)
		reserve := mapIntValue(cfg, "reserve", 0)
		resource := mapStringValue(cfg, "resource", "grain")
		var target *CityState
		for _, cid := range sortedCityIDs(st) {
			cs := st.Cities[cid]
			if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
				continue
			}
			if cs.CrisisLevel < minCrisis {
				continue
			}
			if st.hasRelationEither(facID, cid, "敌对") {
				continue
			}
			if target == nil || cs.CrisisLevel > target.CrisisLevel ||
				(cs.CrisisLevel == target.CrisisLevel && st.amount(cid, "grain") < st.amount(target.EntityID, "grain")) ||
				(cs.CrisisLevel == target.CrisisLevel && st.amount(cid, "grain") == st.amount(target.EntityID, "grain") && cid < target.EntityID) {
				target = cs
			}
		}
		if target == nil {
			if fs.Strategy != "观望" {
				fs.Strategy = "观望"
				fs.StrategyJSON = mustJSON(map[string]any{"strategy": "watch", "reason": "暂无达到赈济门槛的城市"})
				fs.UpdatedTick = d.tick
			}
			continue
		}
		spare := st.amount(facID, resource) - reserve
		amount := spare * aidRatio / 10000
		if spare <= 0 || amount <= 0 {
			if fs.Strategy != "无力赈济" {
				fs.Strategy = "无力赈济（储备不足）"
				fs.StrategyJSON = mustJSON(map[string]any{"strategy": "hold", "stock": st.amount(facID, resource), "reserve": reserve})
				fs.UpdatedTick = d.tick
			}
			continue
		}
		utility := int64(50) + target.CrisisLevel*8
		if st.amount(facID, resource) > reserve*3 {
			utility += 10
		}
		out = append(out, &actorChoice{
			cand: candidate{
				ActorID: facID, Issuer: "faction", Kind: "FactionAid", TargetID: target.EntityID,
				Args: map[string]any{"amount": amount, "resourceKey": resource}, Facts: []string{}, Level: 1,
			},
			utility:  utility,
			strategy: fmt.Sprintf("赈济%s（动用 %d %s）", entityName(st, target.EntityID), amount, unitFor(resource)),
		})
	}
	return out
}

// checkWorldEnd 判断是否所有城市都已废弃；若是则进入终局，停止无意义结算。
func (d *dayRun) checkWorldEnd() {
	st := d.st
	if st.World.Status == "ended" {
		return
	}
	for _, id := range sortedCityIDs(st) {
		cs := st.Cities[id]
		if cs != nil && cs.Status != "abandoned" && cs.CrisisLevel < 7 && cs.Population > 0 {
			return
		}
	}
	st.World.Status = "ended"
	idx := d.emit(eventSpec{
		Kind: "CivilizationEnded", Class: "Canon", CauseIdx: d.dailyIdx,
		Summary: fmt.Sprintf("%s 最后一座城市废弃，文明终结于第 %d 日", st.World.Name, d.tick),
		Payload: map[string]any{"tick": d.tick, "worldId": st.World.ID},
	})
	for actorID := range st.Profiles {
		d.memory(actorID, fmt.Sprintf("目睹：%s最后一座城市废弃，文明终结", st.World.Name), 100, idx)
	}
}

// activeActionTargets 返回当前进行中的行动的可读摘要（用于控制台/人物页）。
func activeActionTargets(st *SimState) []CharacterAction {
	out := make([]CharacterAction, 0, len(st.Actions))
	for _, act := range st.Actions {
		if act != nil && act.Status == "active" {
			out = append(out, *act)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

var _ = strings.TrimSpace
