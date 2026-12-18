package v2

// AshKingdomSeed 返回可重复创建的「灰烬王国」示例世界。
// 所有 ID 都是固定值，方便测试断言与事件时间线对照。
//
// V2.1：世界差异全部放在配置里（规则 Config / 种子数据），引擎只实现通用机制。
func AshKingdomSeed() SeedData {
	seed := SeedData{
		World: World{ID: "ash-kingdom", Name: "灰烬王国", Seed: "20261214", Status: "active"},
		Entities: []Entity{
			{ID: "nat_ash_kingdom", Kind: "nation", Name: "灰烬王国", Attrs: map[string]any{"description": "连续旱灾第三年的边境王国"}},
			{ID: "city_ash_capital", Kind: "city", Name: "烬城", LocationID: "nat_ash_kingdom", Attrs: map[string]any{"population": 1200, "role": "首都"}},
			{ID: "city_gray_port", Kind: "city", Name: "灰港", LocationID: "nat_ash_kingdom", Attrs: map[string]any{"population": 500, "role": "商港"}},
			{ID: "city_wasteland_fort", Kind: "city", Name: "荒原堡", LocationID: "nat_ash_kingdom", Attrs: map[string]any{"population": 300, "role": "北境要塞"}},
			{ID: "fac_royal_court", Kind: "faction", Name: "王廷", Attrs: map[string]any{"stance": "正统"}},
			{ID: "fac_ash_church", Kind: "faction", Name: "灰烬教会", Attrs: map[string]any{"stance": "神秘"}},
			{ID: "fac_caravan_league", Kind: "faction", Name: "商队联盟", Attrs: map[string]any{"stance": "中立"}},
			{ID: "fac_northern_warlords", Kind: "faction", Name: "北境军阀", Attrs: map[string]any{"stance": "敌对"}},
			{ID: "res_grain", Kind: "resource", Name: "粮食", Attrs: map[string]any{"unit": "石"}},
			{ID: "res_water", Kind: "resource", Name: "水", Attrs: map[string]any{"unit": "桶"}},
			{ID: "res_charcoal", Kind: "resource", Name: "木炭", Attrs: map[string]any{"unit": "车"}},
			{ID: "res_horse", Kind: "resource", Name: "马匹", Attrs: map[string]any{"unit": "匹"}},
			{ID: "char_han_jin", Kind: "character", Name: "韩烬", LocationID: "city_ash_capital", Attrs: map[string]any{"title": "城主"}},
			{ID: "char_su_he", Kind: "character", Name: "苏禾", LocationID: "city_ash_capital", Attrs: map[string]any{"title": "粮官"}},
			{ID: "char_luo_sha", Kind: "character", Name: "罗砂", LocationID: "city_gray_port", Attrs: map[string]any{"title": "商队首领"}},
			{ID: "char_tuoba", Kind: "character", Name: "拓跋严守", LocationID: "city_wasteland_fort", Attrs: map[string]any{"title": "北境使者"}},
			{ID: "char_zhu_shuang", Kind: "character", Name: "祝霜", LocationID: "city_ash_capital", Attrs: map[string]any{"title": "祭司"}},
		},
		Relations: []Relation{
			{ID: "rel_han_rules", SrcID: "char_han_jin", DstID: "city_ash_capital", Kind: "统治", Strength: 90},
			{ID: "rel_su_loyal", SrcID: "char_su_he", DstID: "char_han_jin", Kind: "效忠", Strength: 80},
			{ID: "rel_luo_caravan", SrcID: "char_luo_sha", DstID: "fac_caravan_league", Kind: "隶属", Strength: 85},
			{ID: "rel_tuoba_north", SrcID: "char_tuoba", DstID: "fac_northern_warlords", Kind: "隶属", Strength: 85},
			{ID: "rel_church_court", SrcID: "fac_ash_church", DstID: "fac_royal_court", Kind: "紧张", Strength: -60},
			{ID: "rel_capital_port", SrcID: "city_ash_capital", DstID: "city_gray_port", Kind: "商路", Strength: 40},
			{ID: "rel_north_capital", SrcID: "fac_northern_warlords", DstID: "city_ash_capital", Kind: "敌对", Strength: -70},
			{ID: "rel_league_capital", SrcID: "fac_caravan_league", DstID: "city_ash_capital", Kind: "商路", Strength: 45},
			{ID: "rel_league_north", SrcID: "fac_caravan_league", DstID: "fac_northern_warlords", Kind: "中立", Strength: 10},
		},
		Stocks: []Stock{
			{EntityID: "city_ash_capital", ResourceKey: "grain", Amount: 600, Unit: "石"},
			{EntityID: "city_ash_capital", ResourceKey: "water", Amount: 260, Unit: "桶"},
			{EntityID: "city_ash_capital", ResourceKey: "charcoal", Amount: 40, Unit: "车"},
			{EntityID: "city_gray_port", ResourceKey: "grain", Amount: 320, Unit: "石"},
			{EntityID: "city_gray_port", ResourceKey: "water", Amount: 400, Unit: "桶"},
			{EntityID: "city_gray_port", ResourceKey: "charcoal", Amount: 25, Unit: "车"},
			{EntityID: "city_wasteland_fort", ResourceKey: "grain", Amount: 180, Unit: "石"},
			{EntityID: "city_wasteland_fort", ResourceKey: "water", Amount: 120, Unit: "桶"},
			{EntityID: "city_wasteland_fort", ResourceKey: "charcoal", Amount: 15, Unit: "车"},
			{EntityID: "fac_caravan_league", ResourceKey: "horse", Amount: 30, Unit: "匹"},
			{EntityID: "fac_caravan_league", ResourceKey: "grain", Amount: 40, Unit: "石"},
			{EntityID: "fac_royal_court", ResourceKey: "grain", Amount: 60, Unit: "石"},
			{EntityID: "fac_ash_church", ResourceKey: "grain", Amount: 50, Unit: "石"},
			{EntityID: "fac_northern_warlords", ResourceKey: "horse", Amount: 60, Unit: "匹"},
			{EntityID: "fac_northern_warlords", ResourceKey: "grain", Amount: 90, Unit: "石"},
		},
		Rules: []Rule{
			{ID: "rule_daily_consumption", Opcode: "DAILY_CONSUMPTION", Priority: 100, Enabled: true, Config: map[string]any{
				"grainPerPersonMilli": 20, "waterPerPersonMilli": 30, "winterCharcoalPerPersonMilli": 6,
			}},
			{ID: "rule_resource_production", Opcode: "RESOURCE_PRODUCTION", Priority: 95, Enabled: true, Config: map[string]any{
				"entities": map[string]any{
					"city_ash_capital":      map[string]any{"grain": 28, "water": 42, "charcoal": 5, "horse": 0},
					"city_gray_port":        map[string]any{"grain": 30, "water": 26, "charcoal": 2, "horse": 0},
					"city_wasteland_fort":   map[string]any{"grain": 8, "water": 9, "charcoal": 1, "horse": 1},
					"fac_caravan_league":    map[string]any{"horse": 1},
					"fac_northern_warlords": map[string]any{"grain": 1, "horse": 1},
				},
				"seasonFactors": map[string]any{
					"grain":    map[string]any{"spring": 0.9, "summer": 1.0, "autumn": 1.35, "winter": 0.6},
					"water":    map[string]any{"spring": 1.1, "summer": 0.95, "autumn": 0.9, "winter": 0.75},
					"charcoal": map[string]any{"spring": 1.0, "summer": 1.0, "autumn": 1.1, "winter": 1.3},
					"horse":    map[string]any{"spring": 1.0, "summer": 1.0, "autumn": 1.0, "winter": 1.0},
				},
				"capacity":   map[string]any{"grain": 1500, "water": 1000, "charcoal": 200, "horse": 150},
				"spoilageBp": map[string]any{"grain": 25, "water": 5},
			}},
			{ID: "rule_drought", Opcode: "DROUGHT_EFFECT", Priority: 90, Enabled: true, Config: map[string]any{
				"seasonLength": 90, "yearLength": 360, "startSeason": "spring",
				"startDroughtBp": 6500, "droughtDriftBp": 110, "droughtRecoveryBp": 35, "droughtMeanBp": 4500,
				"droughtAlertStepBp": 1200, "droughtBeganBp": 6000, "droughtEndedBp": 3000,
				"baseRainfallBp": 10000, "rainDroughtSensitivityBp": 7000,
				"grainSensitivityBp": 8000, "waterSensitivityBp": 4500,
				"seasonRainBp": map[string]any{"spring": 11000, "summer": 9000, "autumn": 8500, "winter": 6500},
			}},
			{ID: "rule_population_dynamics", Opcode: "POPULATION_DYNAMICS", Priority: 85, Enabled: true, Config: map[string]any{
				"birthBp": 2, "deathBp": 1, "famineDeathBp": 700, "thirstDeathBp": 900,
				"migrationBp": 80, "migrationCrisisLevel": 3, "populationEventMinDelta": 10,
			}},
			{ID: "rule_crisis_lifecycle", Opcode: "CRISIS_LIFECYCLE", Priority: 80, Enabled: true, Config: map[string]any{
				"shortageDays": 2, "severeDays": 2, "famineDays": 2, "resolveDays": 3,
				"disorderStabilityBp": 3000, "declinePopBp": 6000, "abandonPopPercent": 10,
				"milestoneDays": 10, "productivityLossPerLevelBp": 800, "stabilityLossPerLevelBp": 700,
				"winterCharcoalStabilityBp": 100, "recoveryStabilityGainBp": 150, "abandonDays": 15,
			}},
			{ID: "rule_low_stock", Opcode: "LOW_STOCK_ALERT", Priority: 70, Enabled: true, Config: map[string]any{
				"resourceKey": "grain", "threshold": 100, "waterThreshold": 40, "milestoneDays": 10,
			}},
			{ID: "rule_request_aid", Opcode: "ALLOW_REQUEST_AID", Priority: 60, Enabled: true, Config: map[string]any{
				"surplusRatioBp": 12000, "amount": 120, "requiredFact": "gray_port_surplus",
				"targets": []string{"city_gray_port"}, "cooldownTicks": 4, "blockedRelationKinds": []string{"敌对"},
				"minCrisisLevel": 1, "factionAmount": 40,
			}},
			{ID: "rule_open_granary", Opcode: "ALLOW_OPEN_GRANARY", Priority: 50, Enabled: true, Config: map[string]any{
				"amount": 80, "requiresAuthor": true, "sourceId": "city_gray_port", "destinationId": "city_ash_capital",
				"relationCost": 6, "stabilityCostBp": 250,
			}},
			{ID: "rule_trade", Opcode: "ALLOW_TRADE", Priority: 45, Enabled: true, Config: map[string]any{
				"amount": 40, "traderId": "fac_caravan_league", "requiredFact": "north_needs_horses",
				"targetId": "fac_northern_warlords", "giveResource": "horse", "giveAmount": 10,
				"takeResource": "grain", "takeAmount": 30, "cooldownTicks": 4, "minTraderStock": 15, "minRelation": -20,
			}},
			{ID: "rule_investigate", Opcode: "ALLOW_INVESTIGATE", Priority: 44, Enabled: true, Config: map[string]any{
				"requiredFact": "granary_gap", "durationTicks": 3, "hiddenGrain": 60, "resultFact": "granary_audited",
			}},
			{ID: "rule_rationing", Opcode: "ALLOW_RATIONING", Priority: 43, Enabled: true, Config: map[string]any{
				"roles": []string{"城主", "粮官", "祭司"}, "durationTicks": 5, "reductionBp": 1500,
				"stabilityCostBp": 250, "minCrisisLevel": 1, "cooldownTicks": 2,
			}},
			{ID: "rule_organize_production", Opcode: "ALLOW_ORGANIZE_PRODUCTION", Priority: 42, Enabled: true, Config: map[string]any{
				"roles": []string{"城主", "粮官", "祭司"}, "durationTicks": 4, "boostBp": 2000,
				"charcoalCost": 3, "minCrisisLevel": 1, "cooldownTicks": 2,
			}},
			{ID: "rule_appease", Opcode: "ALLOW_APPEASE", Priority: 41, Enabled: true, Config: map[string]any{
				"roles": []string{"祭司"}, "durationTicks": 3, "stabilityGainBp": 600,
				"minCrisisLevel": 1, "cooldownTicks": 5,
			}},
			{ID: "rule_faction_policy", Opcode: "FACTION_POLICY", Priority: 35, Enabled: true, Config: map[string]any{
				"factions": map[string]any{
					"fac_royal_court":       map[string]any{"aidRatioBp": 2500, "reserve": 20, "cooldownTicks": 2, "minCrisisLevel": 2, "resource": "grain"},
					"fac_ash_church":        map[string]any{"aidRatioBp": 3000, "reserve": 15, "cooldownTicks": 3, "minCrisisLevel": 2, "resource": "grain"},
					"fac_caravan_league":    map[string]any{"trader": true},
					"fac_northern_warlords": map[string]any{"aidRatioBp": 1500, "reserve": 25, "cooldownTicks": 4, "minCrisisLevel": 2, "resource": "grain"},
				},
			}},
			{ID: "rule_relation_dynamics", Opcode: "RELATION_DYNAMICS", Priority: 34, Enabled: true, Config: map[string]any{
				"aidSuccess": 8, "aidRejected": -4, "tradeSuccess": 5, "tradeRejected": -3,
				"factionAid": 10, "granaryResentment": -6, "minStrength": -100, "maxStrength": 100, "newRelationDefault": 20,
			}},
			{ID: "rule_action_limit", Opcode: "ACTION_LIMIT", Priority: 30, Enabled: true, Config: map[string]any{
				"maxActionsPerTick": 4, "perActorPerTick": 1, "failurePenaltyTicks": 12,
				"failurePenaltyUtility": 120, "minUtility": 15,
			}},
			{ID: "rule_model_policy", Opcode: "MODEL_POLICY", Priority: 31, Enabled: true, Config: map[string]any{
				"maxCallsPerDay": 1, "cooldownTicks": 15, "timeoutMs": 8000,
				"crisisTriggerLevel": 2, "droughtTriggerBp": 6000, "criticalDays": 7, "nearDeadlineTicks": 10,
				"maxConsecutiveFailures": 2,
			}},
			{ID: "rule_goal_rules", Opcode: "GOAL_RULES", Priority: 20, Enabled: true, Config: map[string]any{
				"goals": map[string]any{
					"goal_han_survive":   map[string]any{"kinds": []string{"RequestAid", "Rationing", "OrganizeProduction"}, "progressBp": 3400},
					"goal_su_audit":      map[string]any{"kinds": []string{"Investigate"}, "progressBp": 10000},
					"goal_luo_trade":     map[string]any{"kinds": []string{"Trade"}, "progressBp": 5000},
					"goal_tuoba_grain":   map[string]any{"kinds": []string{"RequestAid"}, "progressBp": 5000},
					"goal_zhu_influence": map[string]any{"kinds": []string{"Rationing", "OrganizeProduction", "Appease"}, "progressBp": 5000},
				},
			}},
			// V2.2：世界差异全部在配置中，引擎只实现通用机制。
			{ID: "rule_character_traits", Opcode: "CHARACTER_TRAITS", Priority: 19, Enabled: true, Config: map[string]any{
				"defaults": map[string]any{
					"riskBp": 3500, "selfInterestBp": 5000, "ambitionBp": 4500, "cooperationBp": 5500,
					"principleBp": 6000, "governanceBp": 5000, "commerceBp": 5000, "socialBp": 5000, "executionBp": 5500,
				},
				"byRole": map[string]any{
					"城主":   map[string]any{"riskBp": 2500, "principleBp": 7200, "governanceBp": 8200, "selfInterestBp": 3800},
					"粮官":   map[string]any{"riskBp": 1800, "principleBp": 7800, "governanceBp": 8600, "executionBp": 7600},
					"商队首领": map[string]any{"riskBp": 7200, "commerceBp": 9200, "selfInterestBp": 7600, "cooperationBp": 4200},
					"北境使者": map[string]any{"riskBp": 6800, "ambitionBp": 7400, "cooperationBp": 4000, "principleBp": 4500},
					"祭司":   map[string]any{"selfInterestBp": 3200, "socialBp": 8600, "principleBp": 7400, "ambitionBp": 6800},
				},
			}},
			{ID: "rule_needs_model", Opcode: "NEEDS_MODEL", Priority: 18, Enabled: true, Config: map[string]any{
				"criticalDays": 3, "severeDays": 10, "crisisSurvivalLevel": 4,
				"lowStabilityBp": 4000, "stressPerFailure": 40, "idlePurposeBp": 7500,
			}},
			{ID: "rule_decision_policy", Opcode: "DECISION_POLICY", Priority: 17, Enabled: true, Config: map[string]any{
				"needWeightBp": 60, "goalBonus": 18, "abilityWeightBp": 25, "riskWeightBp": 20,
				"altruismWeightBp": 20, "wealthWeightBp": 15, "principleWeightBp": 12, "cooperationWeightBp": 15,
			}},
			{ID: "rule_trade_dynamics", Opcode: "TRADE_DYNAMICS", Priority: 16, Enabled: true, Config: map[string]any{
				"reserveBp": 2000, "minAmount": 1, "maxAmount": 30, "cooldownTicks": 4,
				"priceToleranceBp": 1500, "allowCityTrade": 0,
				"scoutCooldownTicks": 10, "scoutValidTicks": 90, "confidenceBp": 8000, "scoutShortageStock": 10,
				"basePrices": map[string]any{
					"grain":    map[string]any{"price": 10000},
					"water":    map[string]any{"price": 8000},
					"charcoal": map[string]any{"price": 12000},
					"horse":    map[string]any{"price": 8000},
				},
			}},
			{ID: "rule_gather_info", Opcode: "ALLOW_GATHER_INFO", Priority: 15, Enabled: true, Config: map[string]any{
				"durationTicks": 3, "cooldownTicks": 8, "charcoalCost": 1, "validTicks": 90, "confidenceBp": 8200,
			}},
			{ID: "rule_share_info", Opcode: "ALLOW_SHARE_INFO", Priority: 14, Enabled: true, Config: map[string]any{
				"cooldownTicks": 5, "trustGain": 8, "confidenceBp": 6000, "validTicks": 60,
			}},
			{ID: "rule_offer_help", Opcode: "ALLOW_OFFER_HELP", Priority: 13, Enabled: true, Config: map[string]any{
				"cooldownTicks": 7, "reserveDays": 10, "minAmount": 5, "maxAmount": 40,
				"minStressBp": 5000, "trustGain": 10, "refusalTrustCost": 3,
				"stressReliefBp": 1200, "effectTicks": 10,
			}},
			{ID: "rule_goal_generation", Opcode: "GOAL_GENERATION", Priority: 12, Enabled: true, Config: map[string]any{
				"cooldownTicks": 14,
				// V2.4-P0：停滞目标重规划。缺这些键时 replanStalledTicks=0，行为与 V2.3 一致。
				"replanStalledTicks": 30, "replanProgressBp": 3000, "maxActiveGoals": 3,
				"templates": map[string]any{
					"build_reserve": map[string]any{
						"kind": "build_reserve", "enabled": true, "priority": 70, "deadlineTicks": 80,
						"reserveDays": 10, "description": "为所在城市建立安全储备", "reason": "库存可支撑天数偏低",
						"completion": map[string]any{"stock": map[string]any{"entityId": "", "resource": "grain", "atLeast": 0}},
					},
					"find_trade": map[string]any{
						"kind": "find_trade", "enabled": true, "priority": 60, "deadlineTicks": 70,
						"description": "完成一次互利贸易", "reason": "财富与储备需求尚未满足",
						"completion": map[string]any{"metric": map[string]any{"field": "trades", "atLeast": 0}},
					},
					"gather_market_info": map[string]any{
						"kind": "gather_market_info", "enabled": true, "priority": 65, "deadlineTicks": 40,
						"description": "重新核实一条过时市场信息", "reason": "原有市场知识失效",
						"completion": map[string]any{"fact": ""},
					},
					"repair_trust": map[string]any{
						"kind": "repair_trust", "enabled": true, "priority": 55, "deadlineTicks": 90,
						"description": "修复一段重要人际信任", "reason": "人物关系信任偏低",
						"completion": map[string]any{"relation": map[string]any{"srcId": "", "dstId": "", "kind": "信任", "atLeast": 40}},
					},
					"build_reputation": map[string]any{
						"kind": "build_reputation", "enabled": true, "priority": 45, "deadlineTicks": 100,
						"description": "通过实际行动提高个人声望", "reason": "影响力与声望需求持续存在",
						"completion": map[string]any{"reputation": 0},
					},
				},
			}},
		},
		Profiles: []CharacterProfile{
			{EntityID: "char_han_jin", Persona: "守城者，务实而多疑", Role: "城主", Visibility: "city_ash_capital,city_gray_port"},
			{EntityID: "char_su_he", Persona: "谨慎的账房官员", Role: "粮官", Visibility: "city_ash_capital"},
			{EntityID: "char_luo_sha", Persona: "精于计算的商人", Role: "商队首领", Visibility: "city_gray_port,fac_caravan_league,fac_northern_warlords"},
			{EntityID: "char_tuoba", Persona: "强硬但讲究体面", Role: "北境使者", Visibility: "fac_northern_warlords,city_wasteland_fort"},
			{EntityID: "char_zhu_shuang", Persona: "善于借势的祭司", Role: "祭司", Visibility: "fac_ash_church,city_ash_capital"},
		},
		Goals: []Goal{
			{ID: "goal_han_survive", OwnerID: "char_han_jin", TargetID: "city_ash_capital", Description: "让烬城撑过旱季", Priority: 90, DeadlineTick: 120, Status: "active"},
			{ID: "goal_su_audit", OwnerID: "char_su_he", TargetID: "city_ash_capital", Description: "查明粮仓亏空", Priority: 75, DeadlineTick: 60, Status: "active"},
			{ID: "goal_luo_trade", OwnerID: "char_luo_sha", TargetID: "fac_northern_warlords", Description: "完成灰烬王国的粮食贸易", Priority: 60, DeadlineTick: 120, Status: "active"},
			{ID: "goal_tuoba_grain", OwnerID: "char_tuoba", TargetID: "city_wasteland_fort", Description: "为北境争取粮草", Priority: 80, DeadlineTick: 90, Status: "active"},
			{ID: "goal_zhu_influence", OwnerID: "char_zhu_shuang", TargetID: "city_ash_capital", Description: "维持教会对赈济的影响力", Priority: 50, DeadlineTick: 120, Status: "active"},
		},
		Memories: []Memory{
			{ID: "mem_han_port", OwnerID: "char_han_jin", AtTick: 0, Summary: "探子回报：灰港仍有余粮", SalienceBP: 80},
			{ID: "mem_su_gap", OwnerID: "char_su_he", AtTick: 0, Summary: "粮账账面缺口 80 石", SalienceBP: 90},
			{ID: "mem_luo_horse", OwnerID: "char_luo_sha", AtTick: 0, Summary: "北境缺马，可接受换粮", SalienceBP: 60},
			{ID: "mem_zhu_altar", OwnerID: "char_zhu_shuang", AtTick: 0, Summary: "祭坛可在三日内动员民众", SalienceBP: 70},
		},
		Knowledge: []Knowledge{
			{ID: "know_han_port", OwnerID: "char_han_jin", FactKey: "gray_port_surplus", Claim: "灰港有余粮", Class: "Observed", ConfidenceBP: 9000, SourceMemoryID: "mem_han_port", KnownTick: 0},
			{ID: "know_han_canary", OwnerID: "char_han_jin", FactKey: "canary_secret", Claim: "CANARY-ONLY-HAN", Class: "Observed", ConfidenceBP: 10000, SourceMemoryID: "mem_han_port", KnownTick: 0},
			{ID: "know_su_gap", OwnerID: "char_su_he", FactKey: "granary_gap", Claim: "粮仓账面缺口 80 石", Class: "Observed", ConfidenceBP: 9500, SourceMemoryID: "mem_su_gap", KnownTick: 0},
			{ID: "know_luo_horse", OwnerID: "char_luo_sha", FactKey: "north_needs_horses", Claim: "北境缺马，可用马换粮", Class: "Hypothesis", ConfidenceBP: 6000, SourceMemoryID: "mem_luo_horse", KnownTick: 0},
			{ID: "know_luo_north_grain", OwnerID: "char_luo_sha", FactKey: "market_fac_northern_warlords_grain_shortage", Claim: "北境势力粮食储备偏低，愿意提供可交换物资", Class: "Hypothesis", ConfidenceBP: 6500, SourceMemoryID: "mem_luo_horse", KnownTick: 0},
			{ID: "know_luo_north_horse", OwnerID: "char_luo_sha", FactKey: "market_fac_northern_warlords_horse_surplus", Claim: "北境势力马匹有余，可作为交换来源", Class: "Hypothesis", ConfidenceBP: 6200, SourceMemoryID: "mem_luo_horse", KnownTick: 0},
			{ID: "know_han_gray_surplus", OwnerID: "char_han_jin", FactKey: "market_city_gray_port_grain_surplus", Claim: "灰港粮食储备高于安全线", Class: "Hypothesis", ConfidenceBP: 7000, SourceMemoryID: "mem_han_port", KnownTick: 0},
			{ID: "know_zhu_altar", OwnerID: "char_zhu_shuang", FactKey: "altar_mobilize", Claim: "祭坛可在三日内动员民众", Class: "Observed", ConfidenceBP: 8000, SourceMemoryID: "mem_zhu_altar", KnownTick: 0},
		},
	}
	for i := range seed.Entities {
		seed.Entities[i].WorldID = seed.World.ID
		if seed.Entities[i].Status == "" {
			seed.Entities[i].Status = "active"
		}
	}
	for i := range seed.Relations {
		seed.Relations[i].WorldID = seed.World.ID
	}
	for i := range seed.Stocks {
		seed.Stocks[i].WorldID = seed.World.ID
	}
	for i := range seed.Rules {
		seed.Rules[i].WorldID = seed.World.ID
	}
	for i := range seed.Goals {
		seed.Goals[i].WorldID = seed.World.ID
	}
	for i := range seed.Memories {
		seed.Memories[i].WorldID = seed.World.ID
	}
	for i := range seed.Knowledge {
		seed.Knowledge[i].WorldID = seed.World.ID
	}
	return seed
}
