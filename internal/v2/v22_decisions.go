package v2

import (
	"fmt"
	"sort"
	"strings"
)

type marketFact struct {
	TargetID string
	Resource string
	Kind     string
	FactKey  string
}

// decideActor 是 V2.2 的可解释候选评估入口。
// 它复用 V2.1 的合法候选生成器，再加入 V2.2 的信息、社交和动态贸易候选，
// 统一按需求、目标、性格、能力、收益、成本、风险与失败史评分；无合适候选时主动等待。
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
	city := st.Cities[cs.LocationID]
	if city == nil || city.Status == "abandoned" || city.Population <= 0 {
		return nil
	}

	choices := []actorChoice{}
	if legacy := d.decideActorV21(actorID); legacy != nil {
		legacy.utility, legacy.reason, legacy.breakdown = d.scoreCandidate(actorID, *legacy)
		choices = append(choices, *legacy)
	}
	for _, cand := range d.v22Candidates(actorID) {
		score, reason, breakdown := d.scoreCandidate(actorID, actorChoice{cand: cand})
		choices = append(choices, actorChoice{cand: cand, utility: score, reason: reason, breakdown: breakdown})
	}
	if len(choices) == 0 {
		cs.Strategy = "观望"
		cs.StrategyJSON = mustJSON(map[string]any{"strategy": "wait", "reason": "没有合法候选或收益不足", "tick": tick})
		cs.UpdatedTick = tick
		d.recordDecision(actorID, nil, candidate{}, "no_viable_candidate")
		return nil
	}
	sort.SliceStable(choices, func(i, j int) bool {
		if choices[i].utility != choices[j].utility {
			return choices[i].utility > choices[j].utility
		}
		ki := choices[i].cand.Kind + "/" + choices[i].cand.TargetID
		kj := choices[j].cand.Kind + "/" + choices[j].cand.TargetID
		return ki < kj
	})
	best := choices[0]
	limitRule := st.Rules["ACTION_LIMIT"]
	minUtil := configInt(limitRule, "minUtility", 15)
	if best.utility < minUtil {
		cs.Strategy = "观望"
		cs.StrategyJSON = mustJSON(map[string]any{"strategy": "wait", "reason": "候选收益低于门槛", "tick": tick, "bestScore": best.utility})
		cs.UpdatedTick = tick
		d.recordDecision(actorID, choices, candidate{}, "utility_below_threshold")
		return nil
	}
	decisionID := d.recordDecision(actorID, choices, best.cand, best.reason)
	best.cand.DecisionID = decisionID
	best.cand.GoalID = goalForCandidate(st, actorID, best.cand.Kind)
	return &best
}

func (d *dayRun) v22Candidates(actorID string) []candidate {
	out := []candidate{}
	out = append(out, d.marketCandidates(actorID)...)
	for _, c := range []candidate{
		d.gatherInfoCandidate(actorID),
		d.shareInfoCandidate(actorID),
		d.offerHelpCandidate(actorID),
	} {
		if c.Kind != "" {
			out = append(out, c)
		}
	}
	return out
}

func goalForCandidate(st *SimState, actorID, kind string) string {
	for _, g := range st.Goals[actorID] {
		if g.Status != "active" {
			continue
		}
		if g.Kind == kind || (kind == "Trade" && g.Kind == "find_trade") ||
			(kind == "GatherMarketInfo" && g.Kind == "gather_market_info") ||
			(kind == "OrganizeProduction" && g.Kind == "build_reserve") ||
			(kind == "ShareInformation" && g.Kind == "repair_trust") {
			return g.ID
		}
	}
	return ""
}

func (d *dayRun) scoreCandidate(actorID string, choice actorChoice) (int64, string, map[string]int64) {
	st := d.st
	cs := st.Characters[actorID]
	cand := choice.cand
	bd := map[string]int64{}
	base := choice.utility
	if cand.Utility > base {
		base = cand.Utility
	}
	if base == 0 {
		base = 20
	}
	bd["base"] = base
	policy := st.Rules["DECISION_POLICY"]
	needWeight := configInt(policy, "needWeightBp", 60)
	goalBonus := configInt(policy, "goalBonus", 18)
	abilityWeight := configInt(policy, "abilityWeightBp", 25)
	riskWeight := configInt(policy, "riskWeightBp", 20)

	need := int64(0)
	if cs != nil {
		switch cand.Kind {
		case "RequestAid", "Rationing", "OrganizeProduction", "OpenGranary":
			need = (cs.Needs.SurvivalBP*4 + cs.Needs.SecurityBP*5 + cs.Needs.DutyBP*2) / 11
		case "Trade":
			need = (cs.Needs.WealthBP*4 + cs.Needs.SecurityBP*4 + cs.Needs.PurposeBP*2) / 10
		case "GatherMarketInfo":
			need = (cs.Needs.SecurityBP*3 + cs.Needs.WealthBP*3 + cs.Needs.PurposeBP*2) / 8
		case "ShareInformation", "OfferHelp":
			need = (cs.Needs.SocialBP*4 + cs.Needs.ReputationBP*3 + cs.Needs.DutyBP*2) / 9
		case "Appease":
			need = (cs.Needs.DutyBP*4 + cs.Needs.InfluenceBP*3 + cs.Needs.StressBP) / 8
		case "Investigate":
			need = (cs.Needs.PurposeBP*3 + cs.Needs.SecurityBP*3 + cs.Needs.DutyBP*2) / 8
		default:
			need = cs.Needs.PurposeBP
		}
	}
	needScore := need * needWeight / 10000
	bd["need"] = needScore

	goal := int64(0)
	if cand.GoalID != "" {
		goal = goalBonus
		bd["goal"] = goal
	}

	ability := int64(0)
	if cs != nil {
		switch cand.Kind {
		case "RequestAid", "OfferHelp":
			ability = cs.Traits.SocialBP
		case "Trade":
			ability = cs.Traits.CommerceBP
		case "GatherMarketInfo", "Investigate":
			ability = (cs.Traits.CommerceBP + cs.Traits.ExecutionBP) / 2
		case "Rationing", "OrganizeProduction", "OpenGranary":
			ability = cs.Traits.GovernanceBP
		case "ShareInformation", "Appease":
			ability = (cs.Traits.SocialBP + cs.Traits.PrincipleBP) / 2
		default:
			ability = cs.Traits.ExecutionBP
		}
	}
	abilityScore := ability * abilityWeight / 10000
	bd["ability"] = abilityScore

	risk := int64(0)
	if cs != nil {
		risk = cs.Traits.RiskBP * riskWeight / 10000
		if cand.Kind == "Trade" || cand.Kind == "RequestAid" {
			risk += (10000 - cs.Traits.PrincipleBP) / 800
		}
	}
	bd["riskCost"] = -risk

	preference := int64(0)
	if cs != nil {
		switch cand.Kind {
		case "OfferHelp", "Appease":
			preference = (10000 - cs.Traits.SelfInterestBP) * configInt(policy, "altruismWeightBp", 20) / 10000
		case "Trade":
			preference = cs.Traits.SelfInterestBP * configInt(policy, "wealthWeightBp", 15) / 10000
		case "OrganizeProduction", "Rationing":
			preference = cs.Traits.PrincipleBP * configInt(policy, "principleWeightBp", 12) / 10000
		case "ShareInformation":
			preference = cs.Traits.CooperationBP * configInt(policy, "cooperationWeightBp", 15) / 10000
		}
	}
	bd["preference"] = preference

	failure := int64(0)
	if cs != nil {
		penalty := decayedFailurePenalty(st, cs, d.tick)
		if cs.LastActionKind == cand.Kind || (cs.LastFailureReason != "" && cs.LastActionKind == cand.Kind) {
			failure = -penalty
		} else {
			failure = -penalty / 3
		}
		if penalty == 0 && cs.ConsecutiveFailures > 0 {
			cs.ConsecutiveFailures = 0
			cs.LastFailureReason = ""
		}
	}
	bd["failure"] = failure

	relation := int64(0)
	if cand.Kind == "ShareInformation" || cand.Kind == "OfferHelp" {
		if cs != nil {
			relation = cs.Traits.SocialBP / 300
		}
		bd["relation"] = relation
	}

	total := base + needScore + goal + abilityScore + preference + relation - risk + failure
	reasons := []string{}
	if needScore != 0 {
		reasons = append(reasons, fmt.Sprintf("需求%+d", needScore))
	}
	if goal != 0 {
		reasons = append(reasons, "匹配当前目标")
	}
	if abilityScore != 0 {
		reasons = append(reasons, fmt.Sprintf("能力适配%+d", abilityScore))
	}
	if failure != 0 {
		reasons = append(reasons, fmt.Sprintf("失败史%d", failure))
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "基础规则")
	}
	return total, strings.Join(reasons, "；"), bd
}

// parseMarketFact 解析 market_<entity>_<resource>_{surplus|shortage}；不依赖具体实体命名。
func parseMarketFact(key string) (marketFact, bool) {
	if !strings.HasPrefix(key, "market_") {
		return marketFact{}, false
	}
	kind := ""
	rest := strings.TrimPrefix(key, "market_")
	if strings.HasSuffix(rest, "_surplus") {
		kind = "surplus"
		rest = strings.TrimSuffix(rest, "_surplus")
	} else if strings.HasSuffix(rest, "_shortage") {
		kind = "shortage"
		rest = strings.TrimSuffix(rest, "_shortage")
	} else {
		return marketFact{}, false
	}
	for _, res := range resourceKeys {
		if strings.HasSuffix(rest, "_"+res) {
			return marketFact{TargetID: strings.TrimSuffix(rest, "_"+res), Resource: res, Kind: kind, FactKey: key}, true
		}
	}
	return marketFact{}, false
}

func (d *dayRun) activeMarketFacts(actorID string) []marketFact {
	out := []marketFact{}
	for _, k := range d.st.Knowledge[actorID] {
		if k.KnownTick > d.tick || (k.RevokedTick != 0 && k.RevokedTick <= d.tick) || (k.ExpiresTick > 0 && k.ExpiresTick <= d.tick) {
			continue
		}
		if mf, ok := parseMarketFact(k.FactKey); ok {
			out = append(out, mf)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FactKey < out[j].FactKey })
	return out
}

// marketCandidates 只在人物持有有效市场事实时生成动态贸易；目标/资源/数量均由当前库存与价格决定。
func (d *dayRun) marketCandidates(actorID string) []candidate {
	st := d.st
	rule := st.Rules["TRADE_DYNAMICS"]
	allowRule, hasAllow := st.Rules["ALLOW_TRADE"]
	if !rule.Enabled || !hasAllow || !allowRule.Enabled {
		return nil
	}
	cs := st.Characters[actorID]
	if cs == nil || cs.LastActionTick+configInt(rule, "cooldownTicks", 4) > d.tick {
		return nil
	}
	sourceID := d.tradeSourceID(actorID)
	if sourceID == "" {
		return nil
	}
	facts := d.activeMarketFacts(actorID)
	shortages := map[string]map[string]bool{}
	surpluses := map[string]map[string]bool{}
	for _, f := range facts {
		if f.Kind == "shortage" {
			if shortages[f.TargetID] == nil {
				shortages[f.TargetID] = map[string]bool{}
			}
			shortages[f.TargetID][f.Resource] = true
		} else {
			if surpluses[f.TargetID] == nil {
				surpluses[f.TargetID] = map[string]bool{}
			}
			surpluses[f.TargetID][f.Resource] = true
		}
	}
	out := []candidate{}
	for _, f := range facts {
		if f.Kind != "shortage" || f.TargetID == sourceID {
			continue
		}
		if st.Entities[f.TargetID].Kind == "" {
			continue
		}
		if tc := st.Cities[f.TargetID]; tc != nil && (tc.Status == "abandoned" || tc.Population <= 0) {
			continue
		}
		giveRes := f.Resource
		stock := st.amount(sourceID, giveRes)
		reserve := configInt(rule, "reserveBp", 2000) * st.amount(sourceID, giveRes) / 10000
		spare := stock - reserve
		maxAmount := configInt(rule, "maxAmount", 30)
		giveAmount := min64(spare*20/100, maxAmount)
		if giveAmount < configInt(rule, "minAmount", 1) {
			continue
		}
		for _, takeRes := range sortedKeys(surpluses[f.TargetID]) {
			if takeRes == giveRes {
				continue
			}
			targetSpare := st.amount(f.TargetID, takeRes) - configInt(rule, "reserveBp", 2000)*st.amount(f.TargetID, takeRes)/10000
			if targetSpare < 1 {
				continue
			}
			priceGive := d.priceOf(giveRes)
			priceTake := d.priceOf(takeRes)
			takeAmount := clampInt(giveAmount*priceGive/max64(1, priceTake), 1, targetSpare)
			if !d.acceptableTrade(priceGive*giveAmount, priceTake*takeAmount) {
				continue
			}
			out = append(out, candidate{
				ActorID: actorID, Issuer: "character", Kind: "Trade", TargetID: f.TargetID,
				Args: map[string]any{
					"traderId": sourceID, "targetId": f.TargetID, "giveResource": giveRes, "giveAmount": giveAmount,
					"takeResource": takeRes, "takeAmount": takeAmount, "reason": "market_shortage",
				},
				Facts: []string{f.FactKey, "market_" + f.TargetID + "_" + takeRes + "_surplus"},
				Level: 1, Utility: 34, Reason: "依据有效市场信息组织互利交换",
			})
		}
	}
	return out
}

// factionTradeCandidates 商队势力基于自身市场知识生成贸易候选（与人物动态贸易同一套事实与价格机制）。
func (d *dayRun) factionTradeCandidates(facID string) []candidate {
	st := d.st
	rule := st.Rules["TRADE_DYNAMICS"]
	allowRule, hasAllow := st.Rules["ALLOW_TRADE"]
	if !rule.Enabled || !hasAllow || !allowRule.Enabled {
		return nil
	}
	fs := st.Factions[facID]
	if fs == nil {
		return nil
	}
	// 侦察与交易属于同一次商业决策：侦察当日直接放行，其余情况遵守冷却。
	if fs.LastActionTick != d.tick && fs.LastActionTick+configInt(rule, "cooldownTicks", 4) > d.tick {
		return nil
	}
	facts := d.activeMarketFacts(facID)
	shortages := map[string]map[string]bool{}
	surpluses := map[string]map[string]bool{}
	for _, f := range facts {
		if f.Kind == "shortage" {
			if shortages[f.TargetID] == nil {
				shortages[f.TargetID] = map[string]bool{}
			}
			shortages[f.TargetID][f.Resource] = true
		} else {
			if surpluses[f.TargetID] == nil {
				surpluses[f.TargetID] = map[string]bool{}
			}
			surpluses[f.TargetID][f.Resource] = true
		}
	}
	out := []candidate{}
	for _, f := range facts {
		if f.Kind != "shortage" || f.TargetID == facID {
			continue
		}
		if st.Entities[f.TargetID].Kind == "" {
			continue
		}
		if tc := st.Cities[f.TargetID]; tc != nil && (tc.Status == "abandoned" || tc.Population <= 0) {
			continue
		}
		giveRes := f.Resource
		stock := st.amount(facID, giveRes)
		reserve := configInt(rule, "reserveBp", 2000) * stock / 10000
		spare := stock - reserve
		maxAmount := configInt(rule, "maxAmount", 30)
		giveAmount := min64(spare*20/100, maxAmount)
		if giveAmount < configInt(rule, "minAmount", 1) {
			continue
		}
		for _, takeRes := range sortedKeys(surpluses[f.TargetID]) {
			if takeRes == giveRes {
				continue
			}
			targetSpare := st.amount(f.TargetID, takeRes) - configInt(rule, "reserveBp", 2000)*st.amount(f.TargetID, takeRes)/10000
			if targetSpare < 1 {
				continue
			}
			priceGive := d.priceOf(giveRes)
			priceTake := d.priceOf(takeRes)
			takeAmount := clampInt(giveAmount*priceGive/max64(1, priceTake), 1, targetSpare)
			if !d.acceptableTrade(priceGive*giveAmount, priceTake*takeAmount) {
				continue
			}
			out = append(out, candidate{
				ActorID: facID, Issuer: "faction", Kind: "FactionTrade", TargetID: f.TargetID,
				Args: map[string]any{
					"giveResource": giveRes, "giveAmount": giveAmount,
					"takeResource": takeRes, "takeAmount": takeAmount, "reason": "faction_market_shortage",
				},
				Facts: []string{f.FactKey, "market_" + f.TargetID + "_" + takeRes + "_surplus"},
				Level: 1, Utility: 32, Reason: "商队依据市场情报主动组织互利交换",
			})
		}
	}
	return out
}

// factionScout 商队势力周期性派出斥候：按真实库存与需求生成带过期时间的市场知识。
func (d *dayRun) factionScout(facID string) {
	st := d.st
	rule := st.Rules["TRADE_DYNAMICS"]
	if !rule.Enabled {
		return
	}
	scoutCooldown := configInt(rule, "scoutCooldownTicks", 10)
	validTicks := configInt(rule, "scoutValidTicks", 90)
	fs := st.Factions[facID]
	if fs == nil || d.tick < fs.LastActionTick+scoutCooldown {
		return
	}
	// 候选侦察对象：与势力有关系（任何关系）的城/势力，排除自己
	targets := []string{}
	for _, rel := range st.Relations {
		other := ""
		if rel.SrcID == facID {
			other = rel.DstID
		} else if rel.DstID == facID {
			other = rel.SrcID
		}
		if other == "" || other == facID {
			continue
		}
		if ent := st.Entities[other]; ent.Kind == "city" || ent.Kind == "faction" {
			// 已废弃/无人城市不再是有效市场，不派斥候，避免生成永远无法成交的过期情报。
			if tc := st.Cities[other]; tc != nil && (tc.Status == "abandoned" || tc.Population <= 0) {
				continue
			}
			targets = append(targets, other)
		}
	}
	if len(targets) == 0 {
		return
	}
	sort.Strings(targets)
	// 确定性的伪随机选择：日序 + 实体数决定侦察对象，保证同种子可复现
	idx := (int(d.tick) + len(st.Knowledge[facID])) % len(targets)
	targetID := targets[idx]
	before := len(st.Knowledge[facID])
	// 依据目标真实库存生成市场事实
	reserveBP := configInt(rule, "reserveBp", 2000)
	shortStock := configInt(rule, "scoutShortageStock", 10)
	for _, res := range resourceKeys {
		stock := st.amount(targetID, res)
		need := int64(0)
		if st.Entities[targetID].Kind == "city" {
			need = cityNeed(st, targetID, res, d.tick)
		}
		reserve := stock * reserveBP / 10000
		factKey := ""
		claim := ""
		shortThreshold := max64(need*3, shortStock)
		if stock < shortThreshold {
			factKey = "market_" + targetID + "_" + res + "_shortage"
			claim = fmt.Sprintf("%s 的 %s 储备偏低（%d）", entityName(st, targetID), resourceName(res), stock)
		} else if stock-reserve >= configInt(rule, "maxAmount", 30) {
			factKey = "market_" + targetID + "_" + res + "_surplus"
			claim = fmt.Sprintf("%s 的 %s 有余裕（约 %d）", entityName(st, targetID), resourceName(res), stock-reserve)
		}
		if factKey == "" {
			continue
		}
		// 已有同 key 未过期知识则跳过
		dup := false
		for _, k := range st.Knowledge[facID] {
			if k.FactKey == factKey && k.RevokedTick == 0 && (k.ExpiresTick == 0 || k.ExpiresTick > d.tick) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		k := Knowledge{
			ID: fmt.Sprintf("know_%d_fscout_%s_%s_%s", d.tick, facID, targetID, res),
			WorldID: st.World.ID, OwnerID: facID, FactKey: factKey, Claim: claim,
			Class: "Observed", ConfidenceBP: configInt(rule, "confidenceBp", 8000), KnownTick: d.tick,
			LastCheckedTick: d.tick, ExpiresTick: d.tick + validTicks,
		}
		st.Knowledge[facID] = append(st.Knowledge[facID], k)
		d.knowledge = append(d.knowledge, k)
	}
	fs.LastActionTick = d.tick
	fs.UpdatedTick = d.tick
	if len(st.Knowledge[facID]) > before {
		fs.Strategy = "派出斥候"
		fs.StrategyJSON = mustJSON(map[string]any{"strategy": "trader", "scouted": targetID, "tick": d.tick})
		d.emit(eventSpec{
			TickNo: d.tick, ActorID: facID, Kind: "MarketScouted", Class: "Canon", Level: "normal",
			Participants: []string{facID, targetID}, Trigger: "trader_scout_patrol", CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 派斥候探得 %s 的供需行情", entityName(st, facID), entityName(st, targetID)),
			Payload: map[string]any{"factionId": facID, "targetId": targetID, "factsGained": len(st.Knowledge[facID]) - before},
		})
	}
}

func (d *dayRun) tradeSourceID(actorID string) string {
	st := d.st
	rule := st.Rules["TRADE_DYNAMICS"]
	for _, rel := range st.Relations {
		if rel.SrcID != actorID || rel.Kind != "隶属" || st.Entities[rel.DstID].Kind != "faction" {
			continue
		}
		cfg := asMap(configMap(st.Rules["FACTION_POLICY"], "factions")[rel.DstID])
		if cfg != nil && anyBool(cfg["trader"], false) {
			return rel.DstID
		}
	}
	if configInt(rule, "allowCityTrade", 0) == 1 {
		return actorCityID(st, actorID)
	}
	return ""
}

func (d *dayRun) priceOf(res string) int64 {
	if p := d.st.Metrics.Prices[res]; p > 0 {
		return p
	}
	cfg := asMap(configMap(d.st.Rules["TRADE_DYNAMICS"], "basePrices")[res])
	return mapIntValue(cfg, "price", 10000)
}

func (d *dayRun) acceptableTrade(giveValue, takeValue int64) bool {
	if giveValue <= 0 || takeValue <= 0 {
		return false
	}
	tol := configInt(d.st.Rules["TRADE_DYNAMICS"], "priceToleranceBp", 1500)
	low := giveValue * (10000 - tol) / 10000
	high := giveValue * (10000 + tol) / 10000
	return takeValue >= low && takeValue <= high
}

// gatherInfoCandidate 在知识过期或信息不足时提供合法的重新调查路径。
func (d *dayRun) gatherInfoCandidate(actorID string) candidate {
	st := d.st
	rule := st.Rules["ALLOW_GATHER_INFO"]
	if !rule.Enabled {
		return candidate{}
	}
	cs := st.Characters[actorID]
	if cs == nil || d.tick < cs.LastActionTick+configInt(rule, "cooldownTicks", 8) {
		return candidate{}
	}
	needInfo := false
	for _, k := range st.Knowledge[actorID] {
		if k.RevokedTick > 0 && strings.HasPrefix(k.FactKey, "market_") {
			needInfo = true
			break
		}
	}
	if !needInfo && len(d.activeMarketFacts(actorID)) == 0 {
		needInfo = true
	}
	if !needInfo {
		return candidate{}
	}
	targets := []string{}
	for _, id := range strings.Split(st.Profiles[actorID].Visibility, ",") {
		id = strings.TrimSpace(id)
		if id != "" && st.Entities[id].Kind != "" && id != actorCityID(st, actorID) {
			targets = append(targets, id)
		}
	}
	sort.Strings(targets)
	if len(targets) == 0 {
		return candidate{}
	}
	targetID := targets[int(d.tick+int64(len(actorID)))%len(targets)]
	return candidate{
		ActorID: actorID, Issuer: "character", Kind: "GatherMarketInfo", TargetID: targetID,
		Args:  map[string]any{"targetId": targetID, "resource": "grain"},
		Facts: []string{}, Level: 1, Utility: 30, Reason: "重新获取可验证的市场信息",
	}
}

// shareInfoCandidate 让人物之间传递自己确实知道的事实，并改变定向信任/好感。
func (d *dayRun) shareInfoCandidate(actorID string) candidate {
	st := d.st
	rule := st.Rules["ALLOW_SHARE_INFO"]
	if !rule.Enabled {
		return candidate{}
	}
	cs := st.Characters[actorID]
	if cs == nil || d.tick < cs.LastActionTick+configInt(rule, "cooldownTicks", 5) {
		return candidate{}
	}
	factKey := ""
	for _, k := range st.Knowledge[actorID] {
		if k.KnownTick <= d.tick && (k.RevokedTick == 0 || k.RevokedTick > d.tick) && (k.ExpiresTick == 0 || k.ExpiresTick > d.tick) && k.FactKey != "canary_secret" {
			factKey = k.FactKey
			break
		}
	}
	if factKey == "" {
		return candidate{}
	}
	peers := []string{}
	for id := range st.Characters {
		if id == actorID || st.Characters[id].Status != "active" {
			continue
		}
		if actorCityID(st, id) == actorCityID(st, actorID) || hasAffiliation(st, actorID, id) {
			peers = append(peers, id)
		}
	}
	sort.Strings(peers)
	for _, peer := range peers {
		if st.hasFact(peer, factKey, d.tick) {
			continue
		}
		trust := int64(0)
		if idx := findDirectedRelation(st, peer, actorID, "信任"); idx >= 0 {
			trust = st.Relations[idx].Strength
		}
		return candidate{
			ActorID: actorID, Issuer: "character", Kind: "ShareInformation", TargetID: peer,
			Args: map[string]any{"factKey": factKey}, Facts: []string{factKey},
			Level: 1, Utility: 24 + max64(0, 40-trust)/4,
			Reason: "共享已知事实，改善相互信任",
		}
	}
	return candidate{}
}

// offerHelpCandidate 在自身城市有安全余粮且对方处于压力中时提供真实援助。
func (d *dayRun) offerHelpCandidate(actorID string) candidate {
	st := d.st
	rule := st.Rules["ALLOW_OFFER_HELP"]
	if !rule.Enabled {
		return candidate{}
	}
	cs := st.Characters[actorID]
	if cs == nil || d.tick < cs.LastActionTick+configInt(rule, "cooldownTicks", 7) {
		return candidate{}
	}
	cityID := actorCityID(st, actorID)
	grain := st.amount(cityID, "grain")
	need := cityNeed(st, cityID, "grain", d.tick)
	reserve := need * configInt(rule, "reserveDays", 10)
	spare := grain - reserve
	if spare < configInt(rule, "minAmount", 5) {
		return candidate{}
	}
	peers := []string{}
	for id := range st.Characters {
		if id == actorID || st.Characters[id].Status != "active" {
			continue
		}
		if actorCityID(st, id) == cityID {
			peers = append(peers, id)
		}
	}
	sort.Strings(peers)
	for _, peer := range peers {
		if st.Characters[peer].Needs.StressBP < configInt(rule, "minStressBp", 5000) {
			continue
		}
		amount := min64(spare/4, configInt(rule, "maxAmount", 40))
		if amount <= 0 {
			continue
		}
		return candidate{
			ActorID: actorID, Issuer: "character", Kind: "OfferHelp", TargetID: peer,
			Args:  map[string]any{"amount": amount, "resourceKey": "grain"},
			Facts: []string{}, Level: 1, Utility: 26, Reason: "对方压力较高，提供可承受的援助",
		}
	}
	return candidate{}
}
