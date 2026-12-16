package v2

import (
	"fmt"
	"sort"
	"strings"
)

func sortedCityIDs(st *SimState) []string {
	ids := make([]string, 0, len(st.Cities))
	for id, cs := range st.Cities {
		if cs != nil && st.Entities[id].Kind == "city" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func resourceStress(stock, need, prod, unmet int64) int64 {
	if need <= 0 {
		return 0
	}
	if unmet > 0 {
		ratio := unmet * 100 / need
		return clampInt(60+ratio*40/100, 60, 100)
	}
	if prod >= need {
		return 0
	}
	deficit := need - prod
	cover := stock / deficit
	switch {
	case cover <= 2:
		return 50
	case cover <= 5:
		return 38
	case cover <= 10:
		return 28
	case cover <= 20:
		return 18
	case cover <= 40:
		return 8
	}
	return 0
}

// settlePopulation 处理出生、自然死亡、饥荒/缺水死亡与危机驱动的迁移（人数守恒）。
func (d *dayRun) settlePopulation() {
	st := d.st
	rule, ok := st.Rules["POPULATION_DYNAMICS"]
	if !ok || !rule.Enabled {
		return
	}
	birthBP := configInt(rule, "birthBp", 0)
	deathBP := configInt(rule, "deathBp", 0)
	famineBP := configInt(rule, "famineDeathBp", 0)
	thirstBP := configInt(rule, "thirstDeathBp", 0)
	minDelta := configInt(rule, "populationEventMinDelta", 10)
	if minDelta < 1 {
		minDelta = 1
	}

	for _, id := range sortedCityIDs(st) {
		cs := st.Cities[id]
		if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
			continue
		}
		pop := cs.Population
		births := int64(0)
		if cs.CrisisLevel < 4 && birthBP > 0 {
			cs.BirthAcc += pop * birthBP
			births = cs.BirthAcc / 10000
			cs.BirthAcc %= 10000
		}
		deaths := int64(0)
		if deathBP > 0 {
			cs.DeathAcc += pop * deathBP
			deaths = cs.DeathAcc / 10000
			cs.DeathAcc %= 10000
		}
		natural := births - deaths

		famineDeaths := int64(0)
		if cs.UnmetGrain > 0 && famineBP > 0 {
			totalNeed := cs.LastGrainCons + cs.UnmetGrain
			ratioBP := clampInt(cs.UnmetGrain*10000/max64(1, totalNeed), 0, 10000)
			famineDeaths = pop * famineBP / 10000 * ratioBP / 10000
			if famineDeaths == 0 && pop > 0 {
				famineDeaths = 1
			}
		}
		thirstDeaths := int64(0)
		if cs.UnmetWater > 0 && thirstBP > 0 {
			totalNeed := cs.LastWaterCons + cs.UnmetWater
			ratioBP := clampInt(cs.UnmetWater*10000/max64(1, totalNeed), 0, 10000)
			thirstDeaths = pop * thirstBP / 10000 * ratioBP / 10000
			if thirstDeaths == 0 && pop > 0 {
				thirstDeaths = 1
			}
		}
		special := famineDeaths + thirstDeaths
		newPop := pop + births - deaths - special
		if newPop < 0 {
			newPop = 0
		}
		cs.Population = newPop

		if special > 0 {
			parts := []string{}
			if famineDeaths > 0 {
				parts = append(parts, fmt.Sprintf("饥荒死亡 %d 人", famineDeaths))
			}
			if thirstDeaths > 0 {
				parts = append(parts, fmt.Sprintf("缺水死亡 %d 人", thirstDeaths))
			}
			idx := d.emit(eventSpec{
				Kind: "PopulationDied", Class: "Canon", CauseIdx: d.dailyIdx,
				Summary: fmt.Sprintf("%s 人口 %d → %d（%s）", entityName(st, id), pop, newPop, strings.Join(parts, "，")),
				Payload: map[string]any{
					"entityId": id, "before": pop, "after": newPop, "births": births,
					"naturalDeaths": deaths, "famineDeaths": famineDeaths, "thirstDeaths": thirstDeaths,
					"reason": "subsistence_crisis",
				},
			})
			for _, actorID := range actorsAt(st, id) {
				d.memory(actorID, "目睹："+entityName(st, id)+" 出现人口死亡", 85, idx)
			}
		} else if absInt64(natural) >= minDelta {
			d.emit(eventSpec{
				Kind: "PopulationChanged", Class: "Canon", CauseIdx: d.dailyIdx,
				Summary: fmt.Sprintf("%s 人口 %d → %d（出生 %d，自然死亡 %d）", entityName(st, id), pop, newPop, births, deaths),
				Payload: map[string]any{"entityId": id, "before": pop, "after": newPop, "births": births, "naturalDeaths": deaths, "reason": "natural"},
			})
		}
	}

	migBP := configInt(rule, "migrationBp", 0)
	migLevel := configInt(rule, "migrationCrisisLevel", 3)
	if migBP <= 0 {
		return
	}
	for _, srcID := range sortedCityIDs(st) {
		src := st.Cities[srcID]
		if src == nil || src.Status == "abandoned" || src.Population <= 0 || src.CrisisLevel < migLevel {
			continue
		}
		dests := []*CityState{}
		for _, destID := range sortedCityIDs(st) {
			if destID == srcID {
				continue
			}
			dest := st.Cities[destID]
			if dest == nil || dest.Status == "abandoned" || dest.Population <= 0 || dest.CrisisLevel >= src.CrisisLevel {
				continue
			}
			dests = append(dests, dest)
		}
		if len(dests) == 0 {
			continue
		}
		outgoing := src.Population * migBP / 10000
		if outgoing <= 0 {
			outgoing = 1
		}
		if outgoing >= src.Population {
			outgoing = src.Population - 1
		}
		if outgoing <= 0 {
			continue
		}
		totalWeight := int64(0)
		for _, dest := range dests {
			totalWeight += 10 - dest.CrisisLevel
		}
		if totalWeight <= 0 {
			continue
		}
		moved := int64(0)
		destList := []map[string]any{}
		for i, dest := range dests {
			share := outgoing * (10 - dest.CrisisLevel) / totalWeight
			if i == len(dests)-1 {
				share = outgoing - moved
			}
			if share <= 0 {
				continue
			}
			dest.Population += share
			moved += share
			destList = append(destList, map[string]any{"cityId": dest.EntityID, "count": share})
		}
		if moved <= 0 {
			continue
		}
		src.Population -= moved
		st.Metrics.Migrations += moved
		names := make([]string, 0, len(destList))
		for _, item := range destList {
			names = append(names, fmt.Sprintf("%s %d 人", entityName(st, item["cityId"].(string)), item["count"].(int64)))
		}
		idx := d.emit(eventSpec{
			Kind: "MigrationOccurred", Class: "Canon", CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 危机持续，%d 人外迁：%s", entityName(st, srcID), moved, strings.Join(names, "、")),
			Payload: map[string]any{"entityId": srcID, "from": srcID, "total": moved, "to": destList, "reason": "crisis_migration"},
		})
		for _, actorID := range actorsAt(st, srcID) {
			d.memory(actorID, "目睹："+entityName(st, srcID)+" 居民持续外迁", 70, idx)
		}
	}
}

func actorsAt(st *SimState, cityID string) []string {
	ids := []string{}
	for id, entity := range st.Entities {
		if entity.Kind != "character" {
			continue
		}
		loc := entity.LocationID
		if cs, ok := st.Characters[id]; ok && cs != nil && cs.LocationID != "" {
			loc = cs.LocationID
		}
		if loc == cityID {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// evaluateCities 推进城市危机状态机、稳定度/秩序/生产率，并处理城市废弃与人口迁移后的安置。
func (d *dayRun) evaluateCities() {
	st := d.st
	crisisRule, hasCrisis := st.Rules["CRISIS_LIFECYCLE"]
	lowRule := st.Rules["LOW_STOCK_ALERT"]

	for _, id := range sortedCityIDs(st) {
		cs := st.Cities[id]
		if cs == nil {
			continue
		}
		if cs.Status == "abandoned" || cs.CrisisLevel >= 7 {
			cs.CrisisLevel = 7
			cs.Status = "abandoned"
			cs.ProductivityBP = 0
			cs.UpdatedTick = d.tick
			continue
		}
		old := cs.CrisisLevel
		grain := st.amount(id, "grain")
		water := st.amount(id, "water")
		grainNeed := cs.LastGrainCons + cs.UnmetGrain
		waterNeed := cs.LastWaterCons + cs.UnmetWater

		stressGrain := resourceStress(grain, grainNeed, cs.LastGrainProd, cs.UnmetGrain)
		stressWater := resourceStress(water, waterNeed, cs.LastWaterProd, cs.UnmetWater)
		stress := max64(stressGrain, stressWater)
		if lowRule.Enabled {
			gThr := configInt(lowRule, "threshold", 100)
			wThr := configInt(lowRule, "waterThreshold", 40)
			if (grain < gThr && cs.LastGrainProd < grainNeed) || (water < wThr && cs.LastWaterProd < waterNeed) {
				stress = max64(stress, 20)
			}
		}
		if st.Env.Season == "winter" && hasCrisis {
			needC := cityNeed(st, id, "charcoal", d.tick)
			if needC > cs.LastCharcoalCons {
				stress = max64(stress, 28)
				cs.StabilityBP -= configInt(crisisRule, "winterCharcoalStabilityBp", 100)
			}
		}

		// 1) 基于压力计算晋升目标
		promote := int64(0)
		switch {
		case stress >= 75:
			promote = 4
		case stress >= 55:
			promote = 3
		case stress >= 35:
			promote = 2
		case stress >= 15:
			promote = 1
		}
		required := int64(1)
		if hasCrisis {
			switch old + 1 {
			case 2:
				required = configInt(crisisRule, "shortageDays", 2)
			case 3:
				required = configInt(crisisRule, "severeDays", 2)
			case 4:
				required = configInt(crisisRule, "famineDays", 2)
			}
		}
		if required < 1 {
			required = 1
		}
		resolveDays := int64(3)
		if hasCrisis {
			resolveDays = configInt(crisisRule, "resolveDays", 3)
		}
		if resolveDays < 1 {
			resolveDays = 1
		}

		newLevel := old
		if promote >= old+1 {
			cs.CrisisWorseDays++
			cs.CrisisGoodDays = 0
			if cs.CrisisWorseDays >= required {
				newLevel = old + 1
				cs.CrisisWorseDays = 0
			}
		} else if promote < old {
			cs.CrisisWorseDays = 0
			// 恢复使用更低阈值（滞回），避免在阈值附近反复跳变
			lowLevel := int64(0)
			switch {
			case stress >= 70:
				lowLevel = 4
			case stress >= 50:
				lowLevel = 3
			case stress >= 30:
				lowLevel = 2
			case stress >= 10:
				lowLevel = 1
			}
			if lowLevel < old {
				cs.CrisisGoodDays++
				if cs.CrisisGoodDays >= resolveDays {
					newLevel = old - 1
					cs.CrisisGoodDays = 0
				}
			} else {
				cs.CrisisGoodDays = 0
			}
		} else {
			cs.CrisisWorseDays = 0
			cs.CrisisGoodDays = 0
		}

		// 2) 结构性跳变：失序、衰败、废弃
		disorderBP, declineBP, abandonPct := int64(3000), int64(6000), int64(10)
		if hasCrisis {
			disorderBP = configInt(crisisRule, "disorderStabilityBp", 3000)
			declineBP = configInt(crisisRule, "declinePopBp", 6000)
			abandonPct = configInt(crisisRule, "abandonPopPercent", 10)
		}
		if newLevel >= 4 && cs.StabilityBP < disorderBP {
			newLevel = 5
		}
		if old == 5 && newLevel == 4 && cs.StabilityBP < disorderBP+300 {
			newLevel = 5
		}
		initial := cs.InitialPopulation
		if initial <= 0 {
			initial = cs.Population
			cs.InitialPopulation = initial
		}
		popBP := int64(10000)
		if initial > 0 {
			popBP = cs.Population * 10000 / initial
		}
		if newLevel >= 5 && popBP <= declineBP {
			newLevel = 6
		}
		if old >= 6 && newLevel == 5 && popBP <= declineBP+500 {
			newLevel = 6
		}
		if old >= 6 && newLevel < 6 && popBP <= declineBP {
			newLevel = 6
		}
		if newLevel >= 6 && newLevel < 7 {
			cs.DeclineDays++
			abandonDays := int64(15)
			if hasCrisis {
				abandonDays = configInt(crisisRule, "abandonDays", 15)
			}
			if abandonDays > 0 && cs.DeclineDays >= abandonDays {
				newLevel = 7
			}
		} else if newLevel < 6 {
			cs.DeclineDays = 0
		}
		if cs.Population <= 0 || (initial > 0 && cs.Population*100 <= initial*abandonPct) {
			newLevel = 7
		}

		// 3) 稳定度、秩序、生产率
		if hasCrisis {
			if newLevel == 0 {
				cs.StabilityBP += configInt(crisisRule, "recoveryStabilityGainBp", 150)
			} else {
				cs.StabilityBP -= newLevel * configInt(crisisRule, "stabilityLossPerLevelBp", 700) / 5
			}
		}
		cs.StabilityBP = clampInt(cs.StabilityBP, 0, 10000)
		cs.OrderBP = clampInt(cs.StabilityBP+500-newLevel*300, 0, 10000)
		cs.CrisisLevel = newLevel
		if newLevel == 7 {
			cs.ProductivityBP = 0
		} else {
			cs.ProductivityBP = cityProductivity(st, cs, d.tick)
		}
		switch {
		case newLevel == 7:
			cs.Status = "abandoned"
		case newLevel >= 6:
			cs.Status = "declining"
		default:
			cs.Status = "active"
		}
		cs.UpdatedTick = d.tick

		// 4) 事件
		daysLeftGrain := int64(-1)
		if cs.LastGrainProd < grainNeed {
			daysLeftGrain = grain / max64(1, grainNeed-cs.LastGrainProd)
		}
		daysLeftWater := int64(-1)
		if cs.LastWaterProd < waterNeed {
			daysLeftWater = water / max64(1, waterNeed-cs.LastWaterProd)
		}
		basePayload := map[string]any{
			"entityId": id, "level": newLevel, "levelName": crisisName(newLevel), "previousLevel": old,
			"amount": grain, "waterAmount": water, "unmetGrain": cs.UnmetGrain, "unmetWater": cs.UnmetWater,
			"daysLeftGrain": daysLeftGrain, "daysLeftWater": daysLeftWater,
			"population": cs.Population, "stabilityBp": cs.StabilityBP, "stress": stress,
		}
		switch {
		case newLevel > old:
			if old == 0 {
				st.Metrics.CrisesStarted++
				cs.CrisisStartedTick = d.tick
				idx := d.emit(eventSpec{
					Kind: "FoodShortageAlert", Class: "Canon", CauseIdx: d.dailyIdx,
					Summary: fmt.Sprintf("%s 进入%s（粮食 %d，水 %d）", entityName(st, id), crisisName(newLevel), grain, water),
					Payload: withEntries(basePayload, map[string]any{"severity": "entered", "startedTick": d.tick}),
				})
				for _, actorID := range actorsAt(st, id) {
					d.memory(actorID, "目睹："+entityName(st, id)+" 出现资源危机："+crisisName(newLevel), 80, idx)
				}
			} else {
				idx := d.emit(eventSpec{
					Kind: "FoodShortageAlert", Class: "Canon", CauseIdx: d.dailyIdx,
					Summary: fmt.Sprintf("危机升级：%s 进入%s（粮食 %d，水 %d）", entityName(st, id), crisisName(newLevel), grain, water),
					Payload: withEntries(basePayload, map[string]any{"severity": "escalated"}),
				})
				for _, actorID := range actorsAt(st, id) {
					d.memory(actorID, "目睹："+entityName(st, id)+" 危机升级为"+crisisName(newLevel), 85, idx)
				}
			}
			if newLevel == 6 {
				d.emit(eventSpec{
					Kind: "CityDeclining", Class: "Canon", CauseIdx: d.dailyIdx,
					Summary: fmt.Sprintf("%s 开始衰败：人口 %d（立国时 %d）", entityName(st, id), cs.Population, initial),
					Payload: map[string]any{"entityId": id, "population": cs.Population, "initialPopulation": initial, "stabilityBp": cs.StabilityBP},
				})
			}
			if newLevel == 7 {
				d.abandonCity(cs)
			}
		case newLevel < old:
			if newLevel == 0 {
				st.Metrics.CrisesResolved++
				cs.CrisisStartedTick = 0
				d.emit(eventSpec{
					Kind: "CrisisRelieved", Class: "Canon", CauseIdx: d.dailyIdx,
					Summary: fmt.Sprintf("危机解除：%s 恢复正常（粮食 %d，水 %d）", entityName(st, id), grain, water),
					Payload: withEntries(basePayload, map[string]any{"severity": "resolved"}),
				})
			} else {
				d.emit(eventSpec{
					Kind: "CrisisRelieved", Class: "Canon", CauseIdx: d.dailyIdx,
					Summary: fmt.Sprintf("危机缓解：%s 降至%s", entityName(st, id), crisisName(newLevel)),
					Payload: withEntries(basePayload, map[string]any{"severity": "relieved"}),
				})
			}
		case newLevel >= 2:
			milestone := int64(10)
			if hasCrisis {
				milestone = configInt(crisisRule, "milestoneDays", 10)
			}
			dur := d.tick - cs.CrisisStartedTick
			if milestone > 0 && dur > 0 && dur%milestone == 0 {
				d.emit(eventSpec{
					Kind: "FoodShortageAlert", Class: "Canon", CauseIdx: d.dailyIdx,
					Summary: fmt.Sprintf("%s 处于%s已 %d 日（粮食 %d，水 %d，人口 %d）", entityName(st, id), crisisName(newLevel), dur, grain, water, cs.Population),
					Payload: withEntries(basePayload, map[string]any{"severity": "milestone", "milestone": true, "duration": dur}),
				})
			}
		}
	}
}

func withEntries(base, extra map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// abandonCity 处理城市废弃：停止生产与常规行动，取消未完成行动，幸存人物迁往仍有生机的城市。
func (d *dayRun) abandonCity(cs *CityState) {
	st := d.st
	cityID := cs.EntityID
	cs.Status = "abandoned"
	cs.CrisisLevel = 7
	cs.UpdatedTick = d.tick
	// 废弃城市不再生产消费：清空上一日流量，避免预测与界面继续显示旧供需。
	cs.LastGrainProd, cs.LastGrainCons, cs.UnmetGrain = 0, 0, 0
	cs.LastWaterProd, cs.LastWaterCons, cs.UnmetWater = 0, 0, 0
	cs.LastCharcoalProd, cs.LastCharcoalCons = 0, 0
	cs.ProductivityBP = 0
	cs.RationingUntilTick, cs.RationingReduction = 0, 0
	cs.BoostUntilTick, cs.BoostBP = 0, 0
	if ent, ok := st.Entities[cityID]; ok {
		ent.Status = "abandoned"
		st.Entities[cityID] = ent
	}

	// 取消该城所有进行中的行动
	activeIDs := make([]string, 0, len(st.Actions))
	for id := range st.Actions {
		activeIDs = append(activeIDs, id)
	}
	sort.Strings(activeIDs)
	for _, aid := range activeIDs {
		action := st.Actions[aid]
		if action == nil {
			continue
		}
		loc := action.ActorID
		if actorLoc, ok := st.Characters[action.ActorID]; ok && actorLoc != nil {
			loc = actorLoc.LocationID
		}
		if loc != cityID {
			continue
		}
		action.Status = "cancelled"
		action.Reason = "CITY_ABANDONED"
		delete(st.Actions, aid)
		d.recordAction(action)
		if charState, ok := st.Characters[action.ActorID]; ok && charState != nil && charState.CurrentActionID == aid {
			charState.CurrentActionID = ""
		}
		d.emit(eventSpec{
			Kind: "ActionCancelled", Class: "Canon", ActorID: action.ActorID, CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 的行动 %s 因%s废弃而中止", actorName(st, action.ActorID), action.Kind, entityName(st, cityID)),
			Payload: map[string]any{"actionId": aid, "actorId": action.ActorID, "kind": action.Kind, "reason": "CITY_ABANDONED", "cityId": cityID},
		})
	}

	// 寻找安置城市
	var best *CityState
	for _, otherID := range sortedCityIDs(st) {
		other := st.Cities[otherID]
		if other == nil || other == cs || other.Status == "abandoned" || other.Population <= 0 || other.CrisisLevel >= 7 {
			continue
		}
		if best == nil || other.CrisisLevel < best.CrisisLevel ||
			(other.CrisisLevel == best.CrisisLevel && other.StabilityBP > best.StabilityBP) {
			best = other
		}
	}
	// 剩余居民整体迁往安置城市（迁移守恒：废弃城减少的人数等于安置城增加的人数）。
	if best != nil && cs.Population > 0 {
		moved := cs.Population
		cs.Population = 0
		best.Population += moved
		st.Metrics.Migrations += moved
		d.emit(eventSpec{
			Kind: "MigrationOccurred", Class: "Canon", CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 废弃，剩余 %d 人迁往%s", entityName(st, cityID), moved, entityName(st, best.EntityID)),
			Payload: map[string]any{"entityId": cityID, "from": cityID, "total": moved,
				"to": []map[string]any{{"cityId": best.EntityID, "count": moved}}, "reason": "city_abandoned"},
		})
	}
	residents := actorsAt(st, cityID)
	for _, actorID := range residents {
		charState, ok := st.Characters[actorID]
		if !ok || charState == nil {
			continue
		}
		if best == nil {
			charState.Status = "displaced"
			charState.UpdatedTick = d.tick
			idx := d.emit(eventSpec{
				Kind: "CharacterDisplaced", Class: "Canon", ActorID: actorID, CauseIdx: d.dailyIdx,
				Summary: fmt.Sprintf("%s 因%s废弃而无处可去", actorName(st, actorID), entityName(st, cityID)),
				Payload: map[string]any{"actorId": actorID, "from": cityID, "reason": "NO_HOST_CITY"},
			})
			d.memory(actorID, "目睹："+entityName(st, cityID)+" 废弃，自己流离失所", 95, idx)
			continue
		}
		charState.LocationID = best.EntityID
		charState.Status = "active"
		charState.UpdatedTick = d.tick
		if ent, ok := st.Entities[actorID]; ok {
			ent.LocationID = best.EntityID
			st.Entities[actorID] = ent
		}
		idx := d.emit(eventSpec{
			Kind: "CharacterRelocated", Class: "Canon", ActorID: actorID, CauseIdx: d.dailyIdx,
			Summary: fmt.Sprintf("%s 因%s废弃迁往%s", actorName(st, actorID), entityName(st, cityID), entityName(st, best.EntityID)),
			Payload: map[string]any{"actorId": actorID, "from": cityID, "to": best.EntityID, "reason": "CITY_ABANDONED"},
		})
		d.memory(actorID, "目睹："+entityName(st, cityID)+" 废弃，迁往"+entityName(st, best.EntityID), 95, idx)
	}
}
