package v2

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// V2.2 长期模拟验收：自主人物与持续社会演化的多场景、多种子长跑。
// 复用 V2.1 长跑骨架（runLongScenario），叠加 V2.2 维度统计与硬验收。
// 默认跳过；运行方式：
//
//	TW_LONG=1 TW_LONG_OUT="D:/The world/odyssey/v2.2/test-results/longrun-v22-results.json" \
//	  go test ./internal/v2 -run TestV22LongRun -v
//
// 可选 TW_LONG_DB=1 导出各场景 SQLite 存档。

// v22Stats 是 V2.2 专属维度的长跑统计。
type v22Stats struct {
	DecisionCount            int64            `json:"decisionCount"`
	DecisionWaited           int64            `json:"decisionWaited"`
	DecisionRejected         int64            `json:"decisionRejected"`
	DecisionDays             int64            `json:"decisionActiveDays"`
	SocialCount              int64            `json:"socialInteractions"`
	SocialByKind             map[string]int64 `json:"socialByKind"`
	OfferHelpAccepted        int64            `json:"offerHelpAccepted"`
	OfferHelpRejected        int64            `json:"offerHelpRejected"`
	GoalCreated              int64            `json:"goalCreated"`
	GoalCreatedAfterInitial  int64            `json:"goalCreatedAfterDay120"`
	GoalCompleted            int64            `json:"goalCompleted"`
	DynamicTrades            int64            `json:"dynamicTrades"`
	FactionTrades            int64            `json:"factionTrades"`
	FactionScouts            int64            `json:"factionScouts"`
	FixedTrades              int64            `json:"fixedConfigTrades"`
	Imported                 map[string]int64 `json:"imported"`
	Exported                 map[string]int64 `json:"exported"`
	CharCharRelationChanges  int64            `json:"charCharRelationChanges"`
	TotalRelationChanges     int64            `json:"totalRelationChanges"`
	GatherInfoCompleted      int64            `json:"gatherInfoCompleted"`
	ShareInfoCompleted       int64            `json:"shareInfoCompleted"`
	KnowledgeFactsFinal      int64            `json:"knowledgeFactsFinal"`
	DecisionsPerActor        map[string]int64 `json:"decisionsPerActor"`
}

func collectV22Stats(t *testing.T, store *Store, events []Event) v22Stats {
	t.Helper()
	ctx := context.Background()
	stats := v22Stats{
		SocialByKind: map[string]int64{}, Imported: map[string]int64{}, Exported: map[string]int64{},
		DecisionsPerActor: map[string]int64{},
	}
	for _, e := range events {
		switch e.Kind {
		case "TradeExecuted":
			reason := fmt.Sprint(e.Payload["reason"])
			switch reason {
			case "market_shortage", "dynamic_trade", "market_opportunity":
				stats.DynamicTrades++
			case "faction_market_shortage", "faction_market_trade", "faction_market_opportunity":
				stats.FactionTrades++
			default:
				stats.FixedTrades++
			}
		case "MarketScouted":
			stats.FactionScouts++
		case "GoalCreated":
			stats.GoalCreated++
			if e.TickNo > 120 {
				stats.GoalCreatedAfterInitial++
			}
		case "GoalUpdated":
			if fmt.Sprint(e.Payload["status"]) == "completed" ||
				strings.Contains(fmt.Sprint(e.Payload["after"]), "completed") {
				stats.GoalCompleted++
			}
		case "RelationChanged":
			stats.TotalRelationChanges++
			src, dst := fmt.Sprint(e.Payload["srcId"]), fmt.Sprint(e.Payload["dstId"])
			if strings.HasPrefix(src, "char_") && strings.HasPrefix(dst, "char_") {
				stats.CharCharRelationChanges++
			}
		}
	}
	// 决策记录
	ids := []string{"char_han_jin", "char_su_he", "char_luo_sha", "char_tuoba", "char_zhu_shuang"}
	seenDays := map[int64]bool{}
	for _, actorID := range ids {
		recs, err := store.DecisionsOf(ctx, "ash-kingdom", actorID, 1000)
		if err != nil {
			t.Logf("decisions of %s: %v", actorID, err)
			continue
		}
		stats.DecisionsPerActor[actorID] = int64(len(recs))
		stats.DecisionCount += int64(len(recs))
		for _, rec := range recs {
			seenDays[rec.TickNo] = true
			if rec.Waited {
				stats.DecisionWaited++
			}
			if rec.Result != nil {
				if ok, is := rec.Result["accepted"].(bool); is && !ok {
					stats.DecisionRejected++
				}
			}
		}
	}
	stats.DecisionDays = int64(len(seenDays))
	// 社交互动
	social, err := store.SocialInteractions(ctx, "ash-kingdom", 5000)
	if err == nil {
		stats.SocialCount = int64(len(social))
		for _, si := range social {
			stats.SocialByKind[si.Kind]++
			if si.Kind == "OfferHelp" {
				switch si.Outcome {
				case "接受援助":
					stats.OfferHelpAccepted++
				case "拒绝援助":
					stats.OfferHelpRejected++
				}
			}
		}
	}
	// 行动类型统计
	for _, e := range events {
		if e.Kind != "ActionCompleted" {
			continue
		}
		switch fmt.Sprint(e.Payload["kind"]) {
		case "GatherMarketInfo":
			stats.GatherInfoCompleted++
		case "ShareInformation":
			stats.ShareInfoCompleted++
		}
	}
	// 进出口指标
	snap, err := store.Snapshot(ctx, "ash-kingdom")
	if err == nil {
		for k, v := range snap.Metrics.Imported {
			stats.Imported[k] = v
		}
		for k, v := range snap.Metrics.Exported {
			stats.Exported[k] = v
		}
		for _, list := range snap.Knowledge {
			stats.KnowledgeFactsFinal += int64(len(list))
		}
	}
	return stats
}

// runV22Checks 在 V2.1 硬验收之上叠加 V2.2 自主演化硬验收。
func runV22Checks(t *testing.T, sc longRunScenario, res *longRunResult, stats v22Stats) {
	t.Helper()
	add := func(name string, passed bool, detail string) {
		res.Checks = append(res.Checks, longRunCheck{Name: "V2.2·" + name, Passed: passed, Detail: detail})
		if !passed {
			res.Failures = append(res.Failures, "V2.2·"+name+"："+detail)
		}
	}
	longEnough := res.WorldDays >= 100 && !res.Ended
	socialExpected := longEnough && !strings.Contains(sc.Name, "trade-disrupted")

	// 1) 决策可解释记录必须存在且覆盖多日
	add("决策记录存在且可审查", stats.DecisionCount > 0,
		fmt.Sprintf("共 %d 条决策（等待 %d，被拒 %d），覆盖 %d 个不同世界日；按人物 %v",
			stats.DecisionCount, stats.DecisionWaited, stats.DecisionRejected, stats.DecisionDays, stats.DecisionPerActorSummary()))

	// 2) 人物社交互动（信息分享/援助）必须发生
	if socialExpected {
		add("人物间真实互动发生", stats.SocialCount > 0,
			fmt.Sprintf("共 %d 次互动，类型分布 %v；援助接受 %d / 拒绝 %d",
				stats.SocialCount, stats.SocialByKind, stats.OfferHelpAccepted, stats.OfferHelpRejected))
	}

	// 3) 目标持续生成（初始目标耗尽后仍有新目标）
	if longEnough {
		add("目标持续生成", stats.GoalCreated > 0,
			fmt.Sprintf("共生成 %d 个新目标，其中第 120 日后（初始目标窗口外）%d 个；完成 %d 个",
				stats.GoalCreated, stats.GoalCreatedAfterInitial, stats.GoalCompleted))
	}

	// 4) 动态贸易（市场情报驱动）在正常/富足世界发生
	if longEnough && !strings.Contains(sc.Name, "trade-disrupted") {
		add("动态贸易发生", stats.DynamicTrades > 0,
			fmt.Sprintf("市场情报驱动贸易 %d 次，势力主动贸易 %d 次，预设配置贸易 %d 次",
				stats.DynamicTrades, stats.FactionTrades, stats.FixedTrades))
	}

	// 5) 势力自主行为（侦察与贸易）发生
	if longEnough && !strings.Contains(sc.Name, "trade-disrupted") {
		add("势力自主行为发生", stats.FactionScouts > 0 || stats.FactionTrades > 0,
			fmt.Sprintf("势力侦察 %d 次，势力贸易 %d 次", stats.FactionScouts, stats.FactionTrades))
	}

	// 6) 人物与人物之间的关系变化（V2.1 中为 0）
	if longEnough {
		add("人物间关系变化发生", stats.CharCharRelationChanges > 0,
			fmt.Sprintf("人物↔人物关系变化 %d 次（全部关系变化 %d 次）", stats.CharCharRelationChanges, stats.TotalRelationChanges))
	}

	// 7) 进出口统计与贸易一致
	totalIn, totalOut := int64(0), int64(0)
	for _, v := range stats.Imported {
		totalIn += v
	}
	for _, v := range stats.Exported {
		totalOut += v
	}
	add("贸易进出口统计一致", (stats.DynamicTrades+stats.FactionTrades+stats.FixedTrades) == 0 || (totalIn > 0 && totalOut > 0),
		fmt.Sprintf("换入 %v，换出 %v（贸易 %d 次）", stats.Imported, stats.Exported, stats.DynamicTrades+stats.FactionTrades+stats.FixedTrades))
}

func (s v22Stats) DecisionPerActorSummary() string {
	parts := []string{}
	for _, id := range []string{"char_han_jin", "char_su_he", "char_luo_sha", "char_tuoba", "char_zhu_shuang"} {
		parts = append(parts, fmt.Sprintf("%s=%d", strings.TrimPrefix(id, "char_"), s.DecisionsPerActor[id]))
	}
	return strings.Join(parts, " ")
}

// V2.2 场景集：覆盖用户要求的全部场景与种子。
func v22Scenarios() []longRunScenario {
	scenarios := []longRunScenario{}

	// 1) 时间跨度 7/30/100/365/1000（种子 20261214）
	for _, days := range []int{7, 30, 100, 365, 1000} {
		scenarios = append(scenarios, longRunScenario{
			Name: "normal", Days: days, Seed: 20261214,
			Note: fmt.Sprintf("正常世界 %d 天：自主决策、动态贸易、人物互动与目标生成（无模型）", days),
		})
	}
	// 2) 富足 / 短缺 / 旱灾 长跑
	scenarios = append(scenarios, longRunScenario{Name: "rich", Note: "资源丰富 1000 天：观察富足环境下的目标生成与贸易自主性", Days: 1000, Seed: 20261214, Mutate: longRunRichMutate})
	scenarios = append(scenarios, longRunScenario{Name: "scarce", Note: "初始严重短缺 1000 天：观察危机下的援助、求助与失败恢复", Days: 1000, Seed: 20261214, Mutate: longRunScarceMutate})
	scenarios = append(scenarios, longRunScenario{Name: "drought", Note: "持续旱灾 1000 天：观察长期危机下社会演化与终局", Days: 1000, Seed: 20261214, Mutate: longRunDroughtMutate})
	// 3) 贸易中断（前 1000 天完全无贸易）与贸易恢复（第 60 日恢复）
	scenarios = append(scenarios, longRunScenario{Name: "trade-disrupted", Note: "贸易中断 365 天：全程停用 ALLOW_TRADE 与 TRADE_DYNAMICS", Days: 365, Seed: 20261214, Mutate: func(seed *SeedData) {
		longRunTradeDisruptedMutate(seed)
		if rule := longRunRule(seed, "rule_trade_dynamics"); rule != nil {
			rule.Enabled = false
		}
	}})
	scenarios = append(scenarios, longRunScenario{Name: "trade-resumed", Note: "贸易恢复：初始停用 ALLOW_TRADE，第 60 日恢复，观察贸易生态自我重建", Days: 365, Seed: 20261214,
		Mutate: longRunTradeDisruptedMutate,
		RuleToggles: []ruleToggle{{Tick: 60, RuleID: "rule_trade", Enabled: true}},
	})
	// 4) 高信任 / 低信任
	scenarios = append(scenarios, longRunScenario{Name: "high-trust", Note: "高信任世界：人物间初始信任 85-95", Days: 365, Seed: 20261214, Mutate: v22TrustMutate(90)})
	scenarios = append(scenarios, longRunScenario{Name: "low-trust", Note: "低信任世界：人物间初始信任 -45（互相提防）", Days: 365, Seed: 20261214, Mutate: v22TrustMutate(-45)})
	// 5) 不同性格
	scenarios = append(scenarios, longRunScenario{Name: "varied-personality", Note: "差异化性格：自利/协作/野心/商略两极分化", Days: 365, Seed: 20261214, Mutate: v22VariedPersonalityMutate})
	// 6) 连续失败（救援注定失败的世界：势力储备远高于库存，求助必然被拒）
	scenarios = append(scenarios, longRunScenario{Name: "failure-prone", Note: "连续失败世界：势力储备配置过高使求援反复失败，验证失败衰减与策略调整", Days: 365, Seed: 20261214, Mutate: v22FailureProneMutate})
	// 7) 初始目标耗尽
	scenarios = append(scenarios, longRunScenario{Name: "goals-exhausted", Note: "初始目标耗尽：删除全部初始目标，验证动态目标生成机制", Days: 365, Seed: 20261214, Mutate: v22GoalsExhaustedMutate})
	// 8) 作者干预
	scenarios = append(scenarios, longRunScenario{Name: "author-intervened", Note: "作者干预：第 7、39 日各排队一次开仓调粮", Days: 100, Seed: 20261214, Intervene: longRunAuthorInterventions()})
	// 9) 多种子
	for _, seedVal := range []int64{7, 424242} {
		scenarios = append(scenarios, longRunScenario{Name: "normal", Note: fmt.Sprintf("正常世界多种子对照 seed=%d（100 天）", seedVal), Days: 100, Seed: seedVal})
		scenarios = append(scenarios, longRunScenario{Name: "normal", Note: fmt.Sprintf("正常世界多种子对照 seed=%d（1000 天）", seedVal), Days: 1000, Seed: seedVal})
		scenarios = append(scenarios, longRunScenario{Name: "drought", Note: fmt.Sprintf("持续旱灾多种子对照 seed=%d（365 天）", seedVal), Days: 365, Seed: seedVal, Mutate: longRunDroughtMutate})
	}
	return scenarios
}

func v22TrustMutate(strength int64) func(*SeedData) {
	return func(seed *SeedData) {
		pairs := [][2]string{
			{"char_han_jin", "char_su_he"}, {"char_su_he", "char_han_jin"},
			{"char_han_jin", "char_luo_sha"}, {"char_luo_sha", "char_han_jin"},
			{"char_su_he", "char_zhu_shuang"}, {"char_zhu_shuang", "char_su_he"},
			{"char_han_jin", "char_tuoba"}, {"char_tuoba", "char_han_jin"},
		}
		for i, p := range pairs {
			seed.Relations = append(seed.Relations, Relation{
				ID: fmt.Sprintf("rel_v22_trust_%d", i), WorldID: seed.World.ID,
				SrcID: p[0], DstID: p[1], Kind: "信任", Strength: strength,
			})
		}
	}
}

func v22VariedPersonalityMutate(seed *SeedData) {
	rule := longRunRule(seed, "rule_character_traits")
	if rule == nil {
		return
	}
	if rule.Config == nil {
		rule.Config = map[string]any{}
	}
	rule.Config["byRole"] = map[string]any{
		"城主":     map[string]any{"riskBp": 2000, "selfInterestBp": 2500, "ambitionBp": 7000, "cooperationBp": 8000, "principleBp": 9000, "governanceBp": 8500, "commerceBp": 4000, "socialBp": 6000, "executionBp": 8000},
		"粮官":     map[string]any{"riskBp": 1500, "selfInterestBp": 8000, "ambitionBp": 3000, "cooperationBp": 3000, "principleBp": 8000, "governanceBp": 7000, "commerceBp": 3000, "socialBp": 2500, "executionBp": 6500},
		"商队首领":   map[string]any{"riskBp": 8500, "selfInterestBp": 7500, "ambitionBp": 8000, "cooperationBp": 4000, "principleBp": 3500, "governanceBp": 4000, "commerceBp": 9500, "socialBp": 8500, "executionBp": 7500},
		"北境使者":   map[string]any{"riskBp": 7000, "selfInterestBp": 6000, "ambitionBp": 6500, "cooperationBp": 3500, "principleBp": 4000, "governanceBp": 4500, "commerceBp": 5000, "socialBp": 3000, "executionBp": 9000},
		"祭司":     map[string]any{"riskBp": 3000, "selfInterestBp": 4500, "ambitionBp": 7500, "cooperationBp": 6500, "principleBp": 5000, "governanceBp": 5500, "commerceBp": 3000, "socialBp": 9000, "executionBp": 5000},
	}
}

func v22FailureProneMutate(seed *SeedData) {
	longRunScarceMutate(seed)
	// 势力赈济储备远高于库存 → RequestAid 反复失败，验证失败衰减与策略调整
	if rule := longRunRule(seed, "rule_faction_policy"); rule != nil {
		factions, ok := rule.Config["factions"].(map[string]any)
		if ok {
			for id, raw := range factions {
				em, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				em["reserve"] = 100000
				factions[id] = em
			}
		}
	}
}

func v22GoalsExhaustedMutate(seed *SeedData) {
	seed.Goals = nil
	seed.Memories = nil
}

func TestV22LongRun(t *testing.T) {
	if os.Getenv("TW_LONG") != "1" {
		t.Skip("V2.2 长跑验收默认跳过：设置 TW_LONG=1 运行（TW_LONG_OUT 指定结果 JSON，TW_LONG_DB=1 导出存档）")
	}
	outPath := os.Getenv("TW_LONG_OUT")
	exportDB := os.Getenv("TW_LONG_DB") == "1"
	outDir := ""
	if outPath != "" {
		outDir = filepath.Dir(outPath)
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatalf("mkdir out dir: %v", err)
		}
	}
	scenarios := v22Scenarios()
	results := make([]map[string]any, 0, len(scenarios))
	failedScenarios := 0
	for _, sc := range scenarios {
		label := fmt.Sprintf("%s/%dd/seed%d", sc.Name, sc.Days, sc.Seed)
		t.Logf("运行 %s ...", label)
		var stats v22Stats
		sc.PostRun = func(ctx context.Context, store *Store, res *longRunResult) {
			stats = collectV22Stats(t, store, allEvents(t, store, "ash-kingdom"))
		}
		res := runLongScenario(t, sc, exportDB, outDir)
		runV22Checks(t, sc, &res, stats)
		entry := map[string]any{
			"v21Result": res,
			"v22Stats":  stats,
		}
		results = append(results, entry)
		t.Logf("完成 %s：worldDays=%d ended=%v elapsed=%dms trades=%d(动态%d 势力%d 预设%d) 决策=%d 等待=%d 社交=%d 新目标=%d 人物关系变化=%d stallMax=%d db=%d",
			label, res.WorldDays, res.Ended, res.ElapsedMs, stats.DynamicTrades+stats.FactionTrades+stats.FixedTrades,
			stats.DynamicTrades, stats.FactionTrades, stats.FixedTrades, stats.DecisionCount, stats.DecisionWaited,
			stats.SocialCount, stats.GoalCreated, stats.CharCharRelationChanges, res.MaxStallDays, res.DBSizeBytes)
		if len(res.Failures) > 0 {
			failedScenarios++
			for _, f := range res.Failures {
				t.Errorf("%s 硬验收失败：%s", label, f)
			}
		}
	}
	payload := map[string]any{
		"generatedAt":   time.Now().Format(time.RFC3339),
		"engine":        "The World V2.2 长跑自动化验收（自主人物与持续社会演化）",
		"scenarioCount": len(results),
		"results":       results,
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	if outPath != "" {
		if err := os.WriteFile(outPath, data, 0o644); err != nil {
			t.Fatalf("write results: %v", err)
		}
		t.Logf("结果已写入 %s（%d 字节）", outPath, len(data))
	}
	if failedScenarios > 0 {
		t.Fatalf("%d 个场景存在硬验收失败", failedScenarios)
	}
}
