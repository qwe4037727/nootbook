package v2

import (
	"fmt"
	"sort"
)

var resourceKeys = []string{"grain", "water", "charcoal", "horse"}

func resourceName(res string) string {
	switch res {
	case "grain":
		return "粮食"
	case "water":
		return "水"
	case "charcoal":
		return "木炭"
	case "horse":
		return "马匹"
	}
	return res
}

func unitFor(res string) string {
	switch res {
	case "grain":
		return "石"
	case "water":
		return "桶"
	case "charcoal":
		return "车"
	case "horse":
		return "匹"
	}
	return ""
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func seasonFactorBP(prodRule Rule, resource, season string) int64 {
	species := configMap(prodRule, "seasonFactors")
	if species == nil {
		return 10000
	}
	rm := asMap(species[resource])
	if rm == nil {
		return 10000
	}
	return int64(anyFloat(rm[season], 1.0)*10000 + 0.5)
}

// droughtFactorBP 把旱情折算成产量系数（万分比）。非粮水作物不受直接影响。
func droughtFactorBP(st *SimState, resource string) int64 {
	rule, ok := st.Rules["DROUGHT_EFFECT"]
	if !ok || !rule.Enabled {
		return 10000
	}
	switch resource {
	case "grain":
		return clampInt(10000-configInt(rule, "grainSensitivityBp", 0)*st.Env.DroughtBP/10000, 0, 10000)
	case "water":
		return clampInt(10000-configInt(rule, "waterSensitivityBp", 0)*st.Env.DroughtBP/10000, 0, 10000)
	}
	return 10000
}

// cityProductivity 计算城市当日有效生产率（含危机损失、加成、缺粮惩罚）。
func cityProductivity(st *SimState, cs *CityState, tick int64) int64 {
	loss := int64(0)
	if rule, ok := st.Rules["CRISIS_LIFECYCLE"]; ok && rule.Enabled {
		loss = configInt(rule, "productivityLossPerLevelBp", 0)
	}
	boost := int64(0)
	if cs.BoostUntilTick >= tick && cs.BoostBP > 0 {
		boost = cs.BoostBP
	}
	penalty := int64(0)
	if cs.UnmetGrain > 0 || cs.UnmetWater > 0 {
		penalty = 1000
	}
	return clampInt(10000-cs.CrisisLevel*loss+boost-penalty, 2500, 14000)
}

// productionFor 根据配置、季节、旱情、人口劳力、生产率计算某实体某种资源的日产量。
func productionFor(st *SimState, entity Entity, resource string, prodRule Rule, tick int64) int64 {
	entitiesMap := configMap(prodRule, "entities")
	if entitiesMap == nil {
		return 0
	}
	em := asMap(entitiesMap[entity.ID])
	if em == nil {
		return 0
	}
	base := mapIntValue(em, resource, 0)
	if base <= 0 {
		return 0
	}
	out := mulBP(base, seasonFactorBP(prodRule, resource, st.Env.Season))
	out = mulBP(out, droughtFactorBP(st, resource))
	if entity.Kind == "city" {
		cs := st.Cities[entity.ID]
		if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
			return 0
		}
		laborBP := int64(10000)
		if cs.InitialPopulation > 0 {
			laborBP = clampInt(cs.Population*10000/cs.InitialPopulation, 0, 15000)
		}
		out = mulBP(out, laborBP)
		out = mulBP(out, cityProductivity(st, cs, tick))
	}
	return out
}

// cityNeed 计算城市当日某种资源的实际需求（已计入节粮措施；木炭只在冬季消耗）。
func cityNeed(st *SimState, cityID, resource string, tick int64) int64 {
	rule, ok := st.Rules["DAILY_CONSUMPTION"]
	if !ok || !rule.Enabled {
		return 0
	}
	cs := st.Cities[cityID]
	if cs == nil || cs.Population <= 0 || cs.Status == "abandoned" {
		return 0
	}
	var milli int64
	switch resource {
	case "grain":
		milli = configInt(rule, "grainPerPersonMilli", 20)
	case "water":
		milli = configInt(rule, "waterPerPersonMilli", 30)
	case "charcoal":
		if st.Env.Season != "winter" {
			return 0
		}
		milli = configInt(rule, "winterCharcoalPerPersonMilli", 6)
	default:
		return 0
	}
	if milli <= 0 {
		return 0
	}
	need := cs.Population * milli / 1000
	if need == 0 && resource != "charcoal" {
		need = 1
	}
	if (resource == "grain" || resource == "water") && cs.RationingUntilTick >= tick && cs.RationingReduction > 0 {
		need = mulBP(need, 10000-cs.RationingReduction)
		if need == 0 {
			need = 1
		}
	}
	return need
}

// settleEconomy 执行生产 → 容量上限 → 损耗 → 消费 → 未满足需求 的完整资源结算。
// 守恒式：期初 + 产量 = 期末 + 溢出 + 损耗 + 实际消费。
func settleEconomy(st *SimState, tick int64, dailyIdx int) []eventSpec {
	prodRule, productionEnabled := st.Rules["RESOURCE_PRODUCTION"]
	// 规则表包含已禁用的规则：必须显式检查 Enabled，否则关闭生产会连消费一起冻结。
	if !productionEnabled || !prodRule.Enabled {
		productionEnabled = false
		prodRule = Rule{}
	}
	out := []eventSpec{}
	capacity := configMap(prodRule, "capacity")
	spoilage := configMap(prodRule, "spoilageBp")
	entitiesMap := configMap(prodRule, "entities")

	ordered := []Entity{}
	for _, kind := range []string{"city", "faction"} {
		list := []Entity{}
		for _, entity := range st.Entities {
			if entity.Kind == kind {
				list = append(list, entity)
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
		ordered = append(ordered, list...)
	}
	if st.Metrics.Produced == nil {
		st.Metrics.Produced = map[string]int64{}
	}
	if st.Metrics.Consumed == nil {
		st.Metrics.Consumed = map[string]int64{}
	}
	if st.Metrics.Spoiled == nil {
		st.Metrics.Spoiled = map[string]int64{}
	}
	if st.Metrics.Imported == nil {
		st.Metrics.Imported = map[string]int64{}
	}
	if st.Metrics.Exported == nil {
		st.Metrics.Exported = map[string]int64{}
	}
	if st.Metrics.Special == nil {
		st.Metrics.Special = map[string]int64{}
	}
	if st.Metrics.Unmet == nil {
		st.Metrics.Unmet = map[string]int64{}
	}

	for _, entity := range ordered {
		isCity := entity.Kind == "city"
		var cs *CityState
		if isCity {
			cs = st.Cities[entity.ID]
			if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
				continue
			}
		}
		hasConfig := false
		if productionEnabled && entitiesMap != nil {
			if em := asMap(entitiesMap[entity.ID]); em != nil {
				hasConfig = true
			}
		}
		for _, res := range resourceKeys {
			produced := int64(0)
			if hasConfig {
				produced = productionFor(st, entity, res, prodRule, tick)
			}
			need := int64(0)
			if isCity {
				need = cityNeed(st, entity.ID, res, tick)
			}
			if produced == 0 && need == 0 {
				continue
			}
			before := st.amount(entity.ID, res)
			capLimit := int64(0)
			if capacity != nil {
				capLimit = mapIntValue(capacity, res, 0)
			}
			overflow := int64(0)
			storedProd := produced
			if capLimit > 0 && before+storedProd > capLimit {
				overflow = before + storedProd - capLimit
				if overflow > storedProd {
					overflow = storedProd
				}
				storedProd -= overflow
			}
			afterProd := before + storedProd
			spoilBP := int64(0)
			if spoilage != nil {
				spoilBP = mapIntValue(spoilage, res, 0)
			}
			spoiled := int64(0)
			if spoilBP > 0 && afterProd > 0 {
				spoiled = mulBP(afterProd, spoilBP)
			}
			available := afterProd - spoiled
			consumed := min64(need, max64(0, available))
			unmet := need - consumed
			after := available - consumed
			delta := after - before

			if delta != 0 {
				st.adjust(entity.ID, res, delta, unitFor(res))
				out = append(out, eventSpec{
					TickNo: tick, Kind: "ResourceChanged", Class: "Ledger", CauseIdx: dailyIdx,
					Summary: fmt.Sprintf("%s %s %d → %d（产 %d，耗 %d，损 %d）", entity.Name, resourceName(res), before, after, storedProd, consumed, spoiled),
					Payload: map[string]any{
						"entityId": entity.ID, "resourceKey": res, "before": before, "after": after,
						"produced": storedProd, "consumed": consumed, "spoil": spoiled,
						"overflow": overflow, "unmet": unmet, "imported": int64(0), "exported": int64(0),
						"special": int64(0), "reason": "daily_settlement",
					},
				})
			}
			if storedProd != 0 {
				st.Metrics.Produced[res] += storedProd
			}
			if consumed != 0 {
				st.Metrics.Consumed[res] += consumed
			}
			if spoiled != 0 {
				st.Metrics.Spoiled[res] += spoiled
			}
			if unmet != 0 {
				st.Metrics.Unmet[res] += unmet
			}
			if isCity && cs != nil {
				switch res {
				case "grain":
					cs.LastGrainProd, cs.LastGrainCons, cs.UnmetGrain = storedProd, consumed, unmet
				case "water":
					cs.LastWaterProd, cs.LastWaterCons, cs.UnmetWater = storedProd, consumed, unmet
				case "charcoal":
					cs.LastCharcoalProd, cs.LastCharcoalCons = storedProd, consumed
				}
			}
		}
	}
	return out
}

// forecastFor 基于上一日产量与实际消耗给出资源预测；净增长时不给耗尽日。
func forecastFor(cs *CityState, current map[string]int64) map[string]ResourceForecast {
	out := map[string]ResourceForecast{}
	specs := []struct {
		res        string
		prod, cons int64
		name       string
	}{
		{"grain", cs.LastGrainProd, cs.LastGrainCons, "粮食"},
		{"water", cs.LastWaterProd, cs.LastWaterCons, "水"},
		{"charcoal", cs.LastCharcoalProd, cs.LastCharcoalCons, "木炭"},
	}
	for _, spec := range specs {
		cur := current[spec.res]
		net := spec.prod - spec.cons
		var days *int64
		if net < 0 {
			d := cur / (-net)
			days = &d
		}
		risk := "稳定"
		switch {
		case cur == 0 && net < 0:
			risk = "耗尽"
		case cur == 0 && net == 0 && spec.cons > 0:
			risk = "耗尽"
		case cur == 0 && net > 0:
			risk = "恢复中"
		case spec.res == "grain" && cs.UnmetGrain > 0:
			risk = "耗尽"
		case spec.res == "water" && cs.UnmetWater > 0:
			risk = "耗尽"
		case net < 0:
			d := *days
			switch {
			case d <= 3:
				risk = "耗尽"
			case d <= 7:
				risk = "短缺"
			case d <= 15:
				risk = "紧张"
			}
		case net == 0 && spec.cons > 0 && cur < spec.cons*3:
			risk = "紧张"
		}
		out[spec.res] = ResourceForecast{
			Resource: spec.res, Current: cur, DailyProduction: spec.prod, DailyConsumption: spec.cons,
			Net: net, DaysLeft: days, Risk: risk,
			Basis: fmt.Sprintf("基于上一日产量 %d 与实际消耗 %d 估算", spec.prod, spec.cons),
		}
	}
	return out
}

// grainDaysLeft 返回按上一日净消耗估算的粮食可支撑天数；-1 表示产量可覆盖消费。
func grainDaysLeft(st *SimState, cs *CityState) int64 {
	if cs == nil {
		return -1
	}
	net := cs.LastGrainProd - cs.LastGrainCons
	if net >= 0 {
		return -1
	}
	return st.amount(cs.EntityID, "grain") / (-net)
}

// waterDaysLeft 返回按上一日净消耗估算的水可支撑天数；-1 表示产量可覆盖消费。
func waterDaysLeft(st *SimState, cs *CityState) int64 {
	if cs == nil {
		return -1
	}
	net := cs.LastWaterProd - cs.LastWaterCons
	if net >= 0 {
		return -1
	}
	return st.amount(cs.EntityID, "water") / (-net)
}

// updatePrices 根据全世界的供给与需求计算基础价格指数（10000 = 基准价）。
func updatePrices(st *SimState, tick int64, dailyIdx int) []eventSpec {
	if st.Metrics.Prices == nil {
		st.Metrics.Prices = map[string]int64{}
	}
	need := map[string]int64{}
	stock := map[string]int64{}
	prod := map[string]int64{}
	for id, cs := range st.Cities {
		if cs == nil || cs.Status == "abandoned" || cs.Population <= 0 {
			continue
		}
		for _, res := range []string{"grain", "water", "charcoal"} {
			need[res] += cityNeed(st, id, res, tick)
			stock[res] += st.amount(id, res)
		}
		prod["grain"] += cs.LastGrainProd
		prod["water"] += cs.LastWaterProd
		prod["charcoal"] += cs.LastCharcoalProd
	}
	out := []eventSpec{}
	for _, res := range []string{"grain", "water", "charcoal"} {
		price := int64(10000)
		if need[res] > 0 {
			supply := stock[res] + prod[res]*30
			ratioBP := clampInt(supply*10000/(need[res]*30), 2500, 30000)
			price = clampInt(10000*10000/ratioBP, 2500, 30000)
		}
		prev := st.Metrics.Prices[res]
		if prev == 0 {
			prev = 10000
		}
		if absInt64(price-prev)*100 >= prev*20 {
			out = append(out, eventSpec{
				TickNo: tick, Kind: "MarketPriceChanged", Class: "Canon", CauseIdx: dailyIdx,
				Summary: fmt.Sprintf("%s价格指数 %d%% → %d%%（供给 %d，日需求 %d）", resourceName(res), prev/100, price/100, stock[res], need[res]),
				Payload: map[string]any{"resourceKey": res, "before": prev, "after": price, "stock": stock[res], "dailyNeed": need[res], "dailyProduction": prod[res]},
			})
		}
		st.Metrics.Prices[res] = price
	}
	return out
}
