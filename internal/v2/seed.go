package v2

// AshKingdomSeed 返回可重复创建的「灰烬王国」示例世界。
// 所有 ID 都是固定值，方便测试断言与事件时间线对照。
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
			{EntityID: "fac_northern_warlords", ResourceKey: "horse", Amount: 60, Unit: "匹"},
			{EntityID: "fac_northern_warlords", ResourceKey: "grain", Amount: 90, Unit: "石"},
		},
		Rules: []Rule{
			{ID: "rule_daily_consumption", Opcode: "DAILY_CONSUMPTION", Priority: 100, Enabled: true, Config: map[string]any{"grainBp": 2500, "waterBp": 2000}},
			{ID: "rule_drought", Opcode: "DROUGHT_EFFECT", Priority: 90, Enabled: true, Config: map[string]any{"entityId": "city_ash_capital", "grainPerDay": 10}},
			{ID: "rule_low_stock", Opcode: "LOW_STOCK_ALERT", Priority: 70, Enabled: true, Config: map[string]any{"resourceKey": "grain", "threshold": 100}},
			{ID: "rule_request_aid", Opcode: "ALLOW_REQUEST_AID", Priority: 60, Enabled: true, Config: map[string]any{"surplusRatioBp": 12000, "amount": 120}},
			{ID: "rule_open_granary", Opcode: "ALLOW_OPEN_GRANARY", Priority: 50, Enabled: true, Config: map[string]any{"amount": 80, "requiresAuthor": true}},
			{ID: "rule_trade", Opcode: "ALLOW_TRADE", Priority: 40, Enabled: true, Config: map[string]any{"amount": 40}},
			{ID: "rule_action_limit", Opcode: "ACTION_LIMIT", Priority: 30, Enabled: true, Config: map[string]any{"maxActionsPerTick": 1}},
		},
		Profiles: []CharacterProfile{
			{EntityID: "char_han_jin", Persona: "守城者，务实而多疑", Role: "城主", Visibility: "city_ash_capital,city_gray_port"},
			{EntityID: "char_su_he", Persona: "谨慎的账房官员", Role: "粮官", Visibility: "city_ash_capital"},
			{EntityID: "char_luo_sha", Persona: "精于计算的商人", Role: "商队首领", Visibility: "city_gray_port,fac_caravan_league"},
			{EntityID: "char_tuoba", Persona: "强硬但讲究体面", Role: "北境使者", Visibility: "fac_northern_warlords,city_wasteland_fort"},
			{EntityID: "char_zhu_shuang", Persona: "善于借势的祭司", Role: "祭司", Visibility: "fac_ash_church,city_ash_capital"},
		},
		Goals: []Goal{
			{ID: "goal_han_survive", OwnerID: "char_han_jin", TargetID: "city_ash_capital", Description: "让烬城撑过旱季", Priority: 90, DeadlineTick: 15, Status: "active"},
			{ID: "goal_su_audit", OwnerID: "char_su_he", Description: "查明粮仓亏空", Priority: 70, Status: "active"},
			{ID: "goal_luo_trade", OwnerID: "char_luo_sha", Description: "完成灰港—烬城交易获利", Priority: 60, Status: "active"},
			{ID: "goal_tuoba_grain", OwnerID: "char_tuoba", Description: "为北境争取粮草", Priority: 80, Status: "active"},
			{ID: "goal_zhu_influence", OwnerID: "char_zhu_shuang", Description: "维持教会对赈济的影响力", Priority: 50, Status: "active"},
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
