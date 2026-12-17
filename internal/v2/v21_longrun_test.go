package v2

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// V2.1 长期模拟验收：7 / 30 / 100 / 365 / 1000 天的真实运行、统计导出与硬验收。
// 默认跳过（避免日常 go test 过慢）；使用：
//
//	TW_LONG=1 TW_LONG_OUT="D:/The world/odyssey/v2.1/test-results/longrun-results.json" go test ./internal/v2 -run TestV21LongRun -v
//
// 可选 TW_LONG_DB=1 把每个场景的 SQLite 存档复制到输出目录下 db/ 供审查。

type longRunScenario struct {
	Name        string
	Note        string
	Days        int
	Seed        int64
	Mutate      func(*SeedData)
	Intervene   []authorIntervention
	Provider    DecisionProvider
	ProviderTag string
	// V2.2：按日切换规则开关（在对应世界日推进完成后生效）。
	RuleToggles []ruleToggle
	// V2.2：长跑结束前回调（存档仍打开），用于收集 V2.2 维度统计。
	PostRun func(ctx context.Context, store *Store, res *longRunResult)
}

type ruleToggle struct {
	Tick    int64
	RuleID  string
	Enabled bool
}

type authorIntervention struct {
	Tick     int64
	Kind     string
	ActorID  string
	TargetID string
	Args     map[string]any
	Facts    []string
}

type longRunCitySnapshot struct {
	EntityID          string `json:"entityId"`
	Name              string `json:"name"`
	Population        int64  `json:"population"`
	InitialPopulation int64  `json:"initialPopulation"`
	Status            string `json:"status"`
	CrisisLevel       int64  `json:"crisisLevel"`
	CrisisName        string `json:"crisisName"`
	StabilityBP       int64  `json:"stabilityBp"`
	ProductivityBP    int64  `json:"productivityBp"`
	Grain             int64  `json:"grain"`
	Water             int64  `json:"water"`
	Charcoal          int64  `json:"charcoal"`
	GrainProd         int64  `json:"grainDailyProduction"`
	GrainCons         int64  `json:"grainDailyConsumption"`
	WaterProd         int64  `json:"waterDailyProduction"`
	WaterCons         int64  `json:"waterDailyConsumption"`
	UnmetGrain        int64  `json:"unmetGrain"`
	UnmetWater        int64  `json:"unmetWater"`
}

type longRunCheckpoint struct {
	Tick        int64                 `json:"tick"`
	Season      string                `json:"season"`
	Weather     string                `json:"weather"`
	DroughtBP   int64                 `json:"droughtBp"`
	RainfallBP  int64                 `json:"rainfallBp"`
	WorldStatus string                `json:"worldStatus"`
	Cities      []longRunCitySnapshot `json:"cities"`
	TotalStocks map[string]int64      `json:"totalStocks"`
	Produced    map[string]int64      `json:"cumulativeProduced"`
	Consumed    map[string]int64      `json:"cumulativeConsumed"`
	Spoiled     map[string]int64      `json:"cumulativeSpoiled"`
	Unmet       map[string]int64      `json:"cumulativeUnmet"`
	Prices      map[string]int64      `json:"prices"`
	Metrics     WorldMetrics          `json:"metrics"`
}

type longRunCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

type longRunResult struct {
	Scenario           string                `json:"scenario"`
	Note               string                `json:"note"`
	HorizonDays        int                   `json:"horizonDays"`
	WorldDays          int64                 `json:"worldDays"`
	Seed               int64                 `json:"seed"`
	Provider           string                `json:"provider"`
	Ended              bool                  `json:"endedEarly"`
	EndedTick          int64                 `json:"endedTick,omitempty"`
	EndedSummary       string                `json:"endedSummary,omitempty"`
	ElapsedMs          int64                 `json:"elapsedMs"`
	DBSizeBytes        int64                 `json:"dbSizeBytes"`
	PopulationByCity   map[string]int64      `json:"populationByCity"`
	GrainByCity        map[string]int64      `json:"grainByCity"`
	WaterByCity        map[string]int64      `json:"waterByCity"`
	CityLifeStates     map[string]string     `json:"cityLifeStates"`
	CitiesFinal        []longRunCitySnapshot `json:"citiesFinal"`
	TotalProduced      map[string]int64      `json:"totalProduced"`
	TotalConsumed      map[string]int64      `json:"totalConsumed"`
	Unmet              map[string]int64      `json:"unmet"`
	Trades             int64                 `json:"successfulTrades"`
	Migrations         int64                 `json:"migrations"`
	ActionsTotal       int64                 `json:"characterActions"`
	ActionsSucceeded   int64                 `json:"actionsSucceeded"`
	ActionsFailed      int64                 `json:"actionsFailed"`
	RelationChanges    int64                 `json:"relationChanges"`
	CrisesStarted      int64                 `json:"crisesStarted"`
	CrisesResolved     int64                 `json:"crisesResolved"`
	EffectiveEvents    int64                 `json:"effectiveEvents"`
	NoopResourceEvents int64                 `json:"noopResourceEvents"`
	TotalEvents        int64                 `json:"totalEvents"`
	LedgerEvents       int64                 `json:"ledgerEvents"`
	CanonEvents        int64                 `json:"canonEvents"`
	MaxStallDays       int64                 `json:"maxConsecutiveDaysWithoutSubstantiveChange"`
	StallWindows       []string              `json:"stallWindows,omitempty"`
	StallAssessments   []string              `json:"stallAssessments,omitempty"`
	Checkpoints        []longRunCheckpoint   `json:"checkpoints"`
	Samples            []longRunCheckpoint   `json:"-"`
	Interventions      []string              `json:"authorInterventions,omitempty"`
	ProposalsExecuted  int                   `json:"authorProposalsExecuted,omitempty"`
	ProposalsRejected  int                   `json:"authorProposalsRejected,omitempty"`
	Checks             []longRunCheck        `json:"hardChecks"`
	Failures           []string              `json:"failures,omitempty"`
	DBExport           string                `json:"dbExport,omitempty"`
	DegradedRuns       int                   `json:"degradedRuns,omitempty"`
	ModelCalls         int                   `json:"modelCalls,omitempty"`
}

func longRunRule(seed *SeedData, id string) *Rule {
	for i := range seed.Rules {
		if seed.Rules[i].ID == id {
			return &seed.Rules[i]
		}
	}
	return nil
}

func longRunConfigInt(rule *Rule, key string, value int64) {
	if rule == nil {
		return
	}
	if rule.Config == nil {
		rule.Config = map[string]any{}
	}
	rule.Config[key] = value
}

func longRunScaleStocks(seed *SeedData, factor int64) {
	for i := range seed.Stocks {
		if strings.HasPrefix(seed.Stocks[i].EntityID, "city_") {
			seed.Stocks[i].Amount *= factor
		}
	}
}

func longRunSetCityStocks(seed *SeedData, grain, water, charcoal map[string]int64) {
	for i := range seed.Stocks {
		s := &seed.Stocks[i]
		switch s.ResourceKey {
		case "grain":
			if v, ok := grain[s.EntityID]; ok {
				s.Amount = v
			}
		case "water":
			if v, ok := water[s.EntityID]; ok {
				s.Amount = v
			}
		case "charcoal":
			if v, ok := charcoal[s.EntityID]; ok {
				s.Amount = v
			}
		}
	}
}

func longRunScaleCityProduction(seed *SeedData, factor int64) {
	rule := longRunRule(seed, "rule_resource_production")
	if rule == nil {
		return
	}
	entities, ok := rule.Config["entities"].(map[string]any)
	if !ok {
		return
	}
	for id, raw := range entities {
		if !strings.HasPrefix(id, "city_") {
			continue
		}
		em, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		for _, res := range []string{"grain", "water", "charcoal"} {
			if v, ok := em[res]; ok {
				switch n := v.(type) {
				case int:
					em[res] = n * int(factor)
				case int64:
					em[res] = n * factor
				}
			}
		}
	}
}

func longRunDroughtMutate(seed *SeedData) {
	rule := longRunRule(seed, "rule_drought")
	if rule == nil {
		return
	}
	longRunConfigInt(rule, "startDroughtBp", 9000)
	longRunConfigInt(rule, "droughtDriftBp", 160)
	longRunConfigInt(rule, "droughtRecoveryBp", 15)
	longRunConfigInt(rule, "droughtMeanBp", 8200)
	longRunConfigInt(rule, "droughtEndedBp", 800)
	longRunConfigInt(rule, "droughtMeanBp", 8200)
}

func longRunRichMutate(seed *SeedData) {
	longRunScaleStocks(seed, 3)
	longRunScaleCityProduction(seed, 2)
}

func longRunScarceMutate(seed *SeedData) {
	longRunSetCityStocks(seed,
		map[string]int64{"city_ash_capital": 30, "city_gray_port": 20, "city_wasteland_fort": 10},
		map[string]int64{"city_ash_capital": 20, "city_gray_port": 15, "city_wasteland_fort": 10},
		map[string]int64{"city_ash_capital": 5, "city_gray_port": 3, "city_wasteland_fort": 2},
	)
}

func longRunTradeDisruptedMutate(seed *SeedData) {
	if rule := longRunRule(seed, "rule_trade"); rule != nil {
		rule.Enabled = false
	}
}

func longRunModelFreeMutate(seed *SeedData) {
	// 无模型：不配置 provider，且停用模型策略规则，验证纯确定性引擎可独立运行。
	if rule := longRunRule(seed, "rule_model_policy"); rule != nil {
		rule.Enabled = false
	}
}

func longRunAuthorInterventions() []authorIntervention {
	return []authorIntervention{
		{Tick: 7, Kind: "OpenGranary", ActorID: "char_han_jin", TargetID: "city_ash_capital", Args: map[string]any{"amount": 50}, Facts: []string{}},
		{Tick: 39, Kind: "OpenGranary", ActorID: "char_han_jin", TargetID: "city_ash_capital", Args: map[string]any{"amount": 30}, Facts: []string{}},
	}
}

func longRunSnapshot(state StateView) longRunCheckpoint {
	cp := longRunCheckpoint{
		Tick: state.World.TickNo, Season: state.Environment.Season, Weather: state.Environment.Weather,
		DroughtBP: state.Environment.DroughtBP, RainfallBP: state.Environment.RainfallBP,
		WorldStatus: state.World.Status,
		TotalStocks: map[string]int64{}, Produced: copyIntMap(state.Metrics.Produced),
		Consumed: copyIntMap(state.Metrics.Consumed), Spoiled: copyIntMap(state.Metrics.Spoiled), Unmet: copyIntMap(state.Metrics.Unmet),
		Prices: copyIntMap(state.Metrics.Prices), Metrics: state.Metrics,
		Cities: []longRunCitySnapshot{},
	}
	for _, s := range state.Stocks {
		cp.TotalStocks[s.ResourceKey] += s.Amount
	}
	for _, c := range state.Cities {
		snap := longRunCitySnapshot{
			EntityID: c.EntityID, Name: c.Name, Population: c.Population, InitialPopulation: c.InitialPopulation,
			Status: c.Status, CrisisLevel: c.CrisisLevel, CrisisName: c.CrisisName,
			StabilityBP: c.StabilityBP, ProductivityBP: c.ProductivityBP,
			UnmetGrain: c.UnmetGrain, UnmetWater: c.UnmetWater,
		}
		for _, s := range c.Stocks {
			switch s.ResourceKey {
			case "grain":
				snap.Grain = s.Amount
			case "water":
				snap.Water = s.Amount
			case "charcoal":
				snap.Charcoal = s.Amount
			}
		}
		if f, ok := c.Forecast["grain"]; ok {
			snap.GrainProd, snap.GrainCons = f.DailyProduction, f.DailyConsumption
		}
		if f, ok := c.Forecast["water"]; ok {
			snap.WaterProd, snap.WaterCons = f.DailyProduction, f.DailyConsumption
		}
		cp.Cities = append(cp.Cities, snap)
	}
	return cp
}

func copyIntMap(in map[string]int64) map[string]int64 {
	out := map[string]int64{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

func longRunCityLife(snap longRunCitySnapshot) string {
	if snap.Status == "abandoned" {
		return "城市废弃（人口 " + strconv.FormatInt(snap.Population, 10) + "）"
	}
	if snap.Status == "declining" {
		return "城市衰败：" + snap.CrisisName
	}
	return snap.Status + "/" + snap.CrisisName
}

func runLongScenario(t *testing.T, sc longRunScenario, exportDB bool, outDir string) longRunResult {
	t.Helper()
	ctx := context.Background()
	start := time.Now()
	res := longRunResult{Scenario: sc.Name, Note: sc.Note, HorizonDays: sc.Days, Seed: sc.Seed, Provider: sc.ProviderTag}
	if res.Provider == "" {
		res.Provider = "none"
	}

	seed := AshKingdomSeed()
	seed.World.Seed = strconv.FormatInt(sc.Seed, 10)
	if sc.Mutate != nil {
		sc.Mutate(&seed)
	}
	storeDir := filepath.Join(t.TempDir(), "v2")
	store, err := Open(storeDir, nil)
	if err != nil {
		t.Fatalf("%s: open store: %v", sc.Name, err)
	}
	defer store.Close()
	if err := store.CreateWorld(ctx, seed); err != nil {
		t.Fatalf("%s: create world: %v", sc.Name, err)
	}
	engine := NewEngine(store, nil)
	if sc.Provider != nil {
		engine.SetProvider(sc.Provider)
	}

	checkpointTicks := map[int64]bool{}
	for _, c := range []int64{7, 30, 100, 365, 1000} {
		if c <= int64(sc.Days) {
			checkpointTicks[c] = true
		}
	}
	checkpointTicks[int64(sc.Days)] = true

	state, err := store.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("%s: initial state: %v", sc.Name, err)
	}
	res.Checkpoints = append(res.Checkpoints, longRunSnapshot(state))
	res.Samples = append(res.Samples, longRunSnapshot(state))

	interventions := append([]authorIntervention(nil), sc.Intervene...)
	sort.SliceStable(interventions, func(i, j int) bool { return interventions[i].Tick < interventions[j].Tick })
	nextIntervention := 0
	nextToggle := 0
	currentTick := state.World.TickNo
	ended := false
	runCounter := 0
	proposalCounter := 0

	for currentTick < int64(sc.Days) && !ended {
		// 作者干预：在指定世界日结算完成后排队，下一日结算执行。
		for nextIntervention < len(interventions) && interventions[nextIntervention].Tick <= currentTick {
			iv := interventions[nextIntervention]
			nextIntervention++
			_, head, err := store.Head(ctx, "ash-kingdom")
			if err != nil {
				t.Fatalf("%s: head: %v", sc.Name, err)
			}
			proposalCounter++
			p := Proposal{
				ID: "prop_author_long_" + strconv.Itoa(proposalCounter), WorldID: "ash-kingdom",
				ActorID: iv.ActorID, Issuer: "author", Kind: iv.Kind, TargetID: iv.TargetID,
				ArgsJSON: mustJSON(iv.Args), FactsJSON: mustJSON(iv.Facts), Status: "ready",
				BaseSeq: head, CreatedMS: time.Now().UnixMilli(),
			}
			if err := store.SaveProposal(ctx, p); err != nil {
				t.Fatalf("%s: save proposal: %v", sc.Name, err)
			}
			res.Interventions = append(res.Interventions, fmt.Sprintf("第 %d 日结束后排队：作者 %s %s → %s（%s）", currentTick, iv.Kind, iv.ActorID, iv.TargetID, mustJSON(iv.Args)))
		}

		nextTarget := int64(sc.Days)
		if currentTick+30 < nextTarget {
			nextTarget = currentTick + 30
		}
		for tick := range checkpointTicks {
			if tick > currentTick && tick < nextTarget {
				nextTarget = tick
			}
		}
		if nextIntervention < len(interventions) && interventions[nextIntervention].Tick > currentTick && interventions[nextIntervention].Tick < nextTarget {
			nextTarget = interventions[nextIntervention].Tick
		}
		count := int(nextTarget - currentTick)
		if count > 30 {
			count = 30
		}
		if count <= 0 {
			count = 1
		}
		runCounter++
		runRes, err := engine.Run(ctx, RunCommand{
			WorldID: "ash-kingdom", IdempotencyKey: fmt.Sprintf("long-%s-%d", sc.Name, runCounter),
			Mode: "batch", Count: count,
		})
		if err != nil {
			t.Fatalf("%s: run at tick %d: %v", sc.Name, currentTick, err)
		}
		if runRes.Degraded {
			res.DegradedRuns++
		}
		currentTick = runRes.ToTick
		if currentTick > int64(sc.Days) {
			currentTick = int64(sc.Days)
		}
		// V2.2：规则开关（如贸易恢复）在对应世界日推进完成后生效。
		for nextToggle < len(sc.RuleToggles) && sc.RuleToggles[nextToggle].Tick <= currentTick {
			tg := sc.RuleToggles[nextToggle]
			nextToggle++
			if err := store.SetRuleEnabled(ctx, "ash-kingdom", tg.RuleID, tg.Enabled); err != nil {
				t.Fatalf("%s: toggle rule %s at tick %d: %v", sc.Name, tg.RuleID, currentTick, err)
			}
			res.Interventions = append(res.Interventions, fmt.Sprintf("第 %d 日推进完成后切换规则 %s → %v", currentTick, tg.RuleID, tg.Enabled))
		}
		state, err = store.State(ctx, "ash-kingdom")
		if err != nil {
			t.Fatalf("%s: state at tick %d: %v", sc.Name, currentTick, err)
		}
		snap := longRunSnapshot(state)
		res.Samples = append(res.Samples, snap)
		if checkpointTicks[currentTick] {
			res.Checkpoints = append(res.Checkpoints, snap)
		}
		if state.World.Status == "ended" {
			ended = true
			res.Ended = true
			res.EndedTick = currentTick
			for _, e := range allEvents(t, store, "ash-kingdom") {
				if e.Kind == "CivilizationEnded" {
					res.EndedSummary = e.Summary
					break
				}
			}
		}
		if ended {
			break
		}
	}

	finalState, err := store.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("%s: final state: %v", sc.Name, err)
	}
	if finalTick := finalState.World.TickNo; finalTick != int64(sc.Days) && !res.Ended {
		res.Failures = append(res.Failures, fmt.Sprintf("模拟未到达目标天数：%d/%d", finalTick, sc.Days))
	}
	events := allEvents(t, store, "ash-kingdom")
	finalSnap := longRunSnapshot(finalState)
	if len(res.Checkpoints) == 0 || res.Checkpoints[len(res.Checkpoints)-1].Tick != finalSnap.Tick {
		// 提前终局时补记终局状态
		res.Checkpoints = append(res.Checkpoints, finalSnap)
	}
	res.WorldDays = finalSnap.Tick
	res.PopulationByCity = map[string]int64{}
	res.GrainByCity = map[string]int64{}
	res.WaterByCity = map[string]int64{}
	res.CityLifeStates = map[string]string{}
	for _, c := range finalSnap.Cities {
		res.PopulationByCity[c.Name] = c.Population
		res.GrainByCity[c.Name] = c.Grain
		res.WaterByCity[c.Name] = c.Water
		res.CityLifeStates[c.Name] = longRunCityLife(c)
	}
	res.CitiesFinal = finalSnap.Cities
	res.TotalProduced = finalSnap.Metrics.Produced
	res.TotalConsumed = finalSnap.Metrics.Consumed
	res.Unmet = finalSnap.Metrics.Unmet
	res.Trades = finalSnap.Metrics.Trades
	res.Migrations = finalSnap.Metrics.Migrations
	res.ActionsTotal = finalSnap.Metrics.ActionsTotal
	res.ActionsSucceeded = finalSnap.Metrics.ActionsSucceeded
	res.ActionsFailed = finalSnap.Metrics.ActionsFailed
	res.RelationChanges = finalSnap.Metrics.RelationChanges
	res.CrisesStarted = finalSnap.Metrics.CrisesStarted
	res.CrisesResolved = finalSnap.Metrics.CrisesResolved
	res.EffectiveEvents = finalSnap.Metrics.EffectiveEvents
	res.ProposalsExecuted = 0
	res.ProposalsRejected = 0

	res.ElapsedMs = time.Since(start).Milliseconds()
	if rp, ok := sc.Provider.(*recordingProvider); ok {
		res.ModelCalls = len(rp.views)
	}
	// DB 大小（含 WAL；导出前先 WAL checkpoint 由 sqlite 自动在 Close 后完成）。
	if info, err := os.Stat(filepath.Join(storeDir, "demo.db")); err == nil {
		res.DBSizeBytes = info.Size()
	}

	runLongChecks(t, sc, store, finalSnap, res.Checkpoints, events, &res)
	res.StallWindows, res.MaxStallDays, res.StallAssessments = longRunStallAnalysis(events, finalSnap.Tick, res.Ended)

	// 作者提案执行统计
	if len(sc.Intervene) > 0 {
		props, err := store.Proposals(ctx, "ash-kingdom", "")
		if err == nil {
			for _, p := range props {
				if p.Issuer == "author" {
					switch p.Status {
					case "executed":
						res.ProposalsExecuted++
					case "rejected":
						res.ProposalsRejected++
					}
				}
			}
		}
	}

	// V2.2：存档仍打开时收集扩展统计
	if sc.PostRun != nil {
		sc.PostRun(ctx, store, &res)
	}

	if exportDB && outDir != "" {
		// checkpoint WAL 并导出可审查存档。
		_, _ = store.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
		dbDir := filepath.Join(outDir, "db")
		if err := os.MkdirAll(dbDir, 0o755); err == nil {
			name := fmt.Sprintf("%s-%dd-seed%d.db", sc.Name, sc.Days, sc.Seed)
			if data, err := os.ReadFile(filepath.Join(storeDir, "demo.db")); err == nil {
				target := filepath.Join(dbDir, name)
				if err := os.WriteFile(target, data, 0o644); err == nil {
					res.DBExport = target
				}
			}
		}
		if info, err := os.Stat(filepath.Join(storeDir, "demo.db")); err == nil {
			res.DBSizeBytes = info.Size()
		}
	}

	return res
}

// CitiesFinal 保存终局城市快照（用于报告第 0/7/30/100/365/1000 日对比）。
// 声明在 longRunResult 之外，便于 JSON 直接读取。
// （字段通过下方嵌入方式补充，保持结构体简单。）

func runLongChecks(t *testing.T, sc longRunScenario, store *Store, finalSnap longRunCheckpoint, checkpoints []longRunCheckpoint, events []Event, res *longRunResult) {
	t.Helper()
	add := func(name string, passed bool, detail string) {
		res.Checks = append(res.Checks, longRunCheck{Name: name, Passed: passed, Detail: detail})
		if !passed {
			res.Failures = append(res.Failures, name+"："+detail)
		}
	}

	// 1) 无负库存（所有检查点 + 事件）
	negative := []string{}
	for _, cp := range checkpoints {
		for _, c := range cp.Cities {
			if c.Grain < 0 || c.Water < 0 || c.Charcoal < 0 {
				negative = append(negative, fmt.Sprintf("第 %d 日 %s 库存为负(粮%d 水%d 炭%d)", cp.Tick, c.Name, c.Grain, c.Water, c.Charcoal))
			}
		}
	}
	for _, e := range events {
		if e.Kind != "ResourceChanged" {
			continue
		}
		after := anyInt64(e.Payload["after"])
		if after < 0 {
			negative = append(negative, fmt.Sprintf("事件 #%d 第 %d 日 after=%d", e.Seq, e.TickNo, after))
		}
	}
	add("无负库存", len(negative) == 0, strings.Join(limitStrings(negative, 5), "；"))

	// 2) 无 0→0 / 无操作资源事件 + 账本守恒
	noop := 0
	ledgerBad := []string{}
	totalLedger := 0
	totalCanon := 0
	noopExamples := []string{}
	spoilByRes := map[string]int64{}
	nonDailyDelta := map[string]int64{}
	for _, e := range events {
		if e.Class == "Ledger" {
			totalLedger++
		} else {
			totalCanon++
		}
		if e.Kind != "ResourceChanged" {
			continue
		}
		before := anyInt64(e.Payload["before"])
		after := anyInt64(e.Payload["after"])
		resKey := fmt.Sprint(e.Payload["resourceKey"])
		reason := fmt.Sprint(e.Payload["reason"])
		if before == after {
			noop++
			if len(noopExamples) < 5 {
				noopExamples = append(noopExamples, fmt.Sprintf("事件 #%d %s %s %d→%d", e.Seq, resKey, reason, before, after))
			}
		}
		switch reason {
		case "daily_settlement":
			produced := anyInt64(e.Payload["produced"])
			consumed := anyInt64(e.Payload["consumed"])
			spoil := anyInt64(e.Payload["spoil"])
			spoilByRes[resKey] += spoil
			if before+produced != after+consumed+spoil {
				ledgerBad = append(ledgerBad, fmt.Sprintf("事件 #%d %s: %d+%d != %d+%d+%d", e.Seq, resKey, before, produced, after, consumed, spoil))
			}
		case "investigation_recovered":
			produced := anyInt64(e.Payload["produced"])
			if before+produced != after {
				ledgerBad = append(ledgerBad, fmt.Sprintf("事件 #%d 调查归还 %s: %d+%d != %d", e.Seq, resKey, before, produced, after))
			}
			nonDailyDelta[resKey] += after - before
		case "organize_production_cost":
			consumed := anyInt64(e.Payload["consumed"])
			if before-consumed != after {
				ledgerBad = append(ledgerBad, fmt.Sprintf("事件 #%d 组织生产耗材 %s: %d-%d != %d", e.Seq, resKey, before, consumed, after))
			}
			nonDailyDelta[resKey] += after - before
		case "gather_market_info_cost":
			consumed := anyInt64(e.Payload["consumed"])
			if before-consumed != after {
				ledgerBad = append(ledgerBad, fmt.Sprintf("事件 #%d 打探行情耗材 %s: %d-%d != %d", e.Seq, resKey, before, consumed, after))
			}
			nonDailyDelta[resKey] += after - before
		default:
			ledgerBad = append(ledgerBad, fmt.Sprintf("事件 #%d 未知资源变动原因 %q（%s %d→%d）", e.Seq, reason, resKey, before, after))
			nonDailyDelta[resKey] += after - before
		}
		if after < 0 {
			ledgerBad = append(ledgerBad, fmt.Sprintf("事件 #%d %s after=%d < 0", e.Seq, resKey, after))
		}
	}
	res.NoopResourceEvents = int64(noop)
	res.TotalEvents = int64(len(events))
	res.LedgerEvents = int64(totalLedger)
	res.CanonEvents = int64(totalCanon)
	add("无无操作资源事件（0→0 / 同值）", noop == 0, fmt.Sprintf("发现 %d 条：%s", noop, strings.Join(noopExamples, "；")))
	add("资源账本逐条守恒", len(ledgerBad) == 0, strings.Join(limitStrings(ledgerBad, 5), "；"))

	// 3) 全局资源守恒：期初 + 累计生产 - 累计消费 - 累计损耗 + 非日常调整 == 期末（精确匹配，由 WorldMetrics.Spoiled 记录全部损耗）
	start := checkpoints[0]
	unexplainedGrowth := []string{}
	unexplainedLoss := []string{}
	for _, resKey := range resourceKeys {
		s0 := start.TotalStocks[resKey]
		s1 := finalSnap.TotalStocks[resKey]
		produced := finalSnap.Metrics.Produced[resKey]
		consumed := finalSnap.Metrics.Consumed[resKey]
		spoil := finalSnap.Metrics.Spoiled[resKey]
		expected := s0 + produced - consumed - spoil + nonDailyDelta[resKey]
		diff := expected - s1 // 正值 = 少计/不明损失，负值 = 凭空多出
		if diff < 0 {
			unexplainedGrowth = append(unexplainedGrowth, fmt.Sprintf("%s 多出 %d（期初%d 产%d 耗%d 损%d 非日常%d 期末%d）", resKey, -diff, s0, produced, consumed, spoil, nonDailyDelta[resKey], s1))
		} else if diff > 0 {
			unexplainedLoss = append(unexplainedLoss, fmt.Sprintf("%s 不明损失 %d（期初%d 产%d 耗%d 损%d 非日常%d 期末%d）", resKey, diff, s0, produced, consumed, spoil, nonDailyDelta[resKey], s1))
		}
	}
	add("无无源资源增长", len(unexplainedGrowth) == 0, strings.Join(limitStrings(unexplainedGrowth, 3), "；"))
	add("无不明资源损失", len(unexplainedLoss) == 0, strings.Join(limitStrings(unexplainedLoss, 3), "；"))

	// 4) 迁移守恒与人口/废弃一致性
	migBad := []string{}
	migCount := 0
	for _, e := range events {
		if e.Kind != "MigrationOccurred" {
			continue
		}
		migCount++
		total := anyInt64(e.Payload["total"])
		toRaw, _ := e.Payload["to"].([]any)
		sum := int64(0)
		for _, item := range toRaw {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			c := anyInt64(m["count"])
			if c <= 0 {
				migBad = append(migBad, fmt.Sprintf("事件 #%d 迁入人数非正：%d", e.Seq, c))
			}
			sum += c
		}
		if total <= 0 || total != sum {
			migBad = append(migBad, fmt.Sprintf("事件 #%d 总迁移 %d != 迁入合计 %d", e.Seq, total, sum))
		}
	}
	add("迁移人数守恒", len(migBad) == 0, strings.Join(limitStrings(migBad, 5), "；"))

	ghostCities := []string{}
	abandonedActive := []string{}
	for _, c := range finalSnap.Cities {
		if c.Status == "abandoned" {
			if !res.Ended && c.Population > 0 {
				ghostCities = append(ghostCities, fmt.Sprintf("%s 已废弃但仍有 %d 人", c.Name, c.Population))
			}
			if c.ProductivityBP > 0 || c.GrainProd > 0 || c.GrainCons > 0 || c.WaterProd > 0 || c.WaterCons > 0 {
				abandonedActive = append(abandonedActive, fmt.Sprintf("%s 已废弃但仍有产耗（生产率%d 粮%d/%d 水%d/%d）", c.Name, c.ProductivityBP, c.GrainProd, c.GrainCons, c.WaterProd, c.WaterCons))
			}
		}
		if c.Population < 0 {
			ghostCities = append(ghostCities, fmt.Sprintf("%s 人口为负 %d", c.Name, c.Population))
		}
	}
	add("废弃城市无残留人口（世界未终局）", len(ghostCities) == 0, strings.Join(ghostCities, "；"))
	add("废弃城市停止生产与消费", len(abandonedActive) == 0, strings.Join(abandonedActive, "；"))

	// 5) 正常城市长期无粮无水而无社会后果（每 30 日采样连续两次）
	noConsequence := []string{}
	for i := 1; i < len(res.Samples); i++ {
		prev, cur := res.Samples[i-1], res.Samples[i]
		for _, c := range cur.Cities {
			if c.Status != "active" {
				continue
			}
			if c.Grain > 0 || c.Water > 0 {
				continue
			}
			var pc *longRunCitySnapshot
			for j := range prev.Cities {
				if prev.Cities[j].EntityID == c.EntityID {
					pc = &prev.Cities[j]
					break
				}
			}
			if pc == nil || pc.Status != "active" || pc.Grain > 0 || pc.Water > 0 {
				continue
			}
			if c.CrisisLevel == 0 && c.StabilityBP >= pc.StabilityBP && c.Population >= pc.Population {
				noConsequence = append(noConsequence, fmt.Sprintf("%s 第 %d→%d 日粮水均为 0 但危机/稳定/人口无恶化", c.Name, prev.Tick, cur.Tick))
			}
		}
	}
	add("正常城市缺粮缺水有社会后果", len(noConsequence) == 0, strings.Join(limitStrings(noConsequence, 5), "；"))

	// 6) 核心人物长时间重复同类失败而不调整
	type failKey struct {
		actor, kind, reason string
	}
	failse := map[failKey][]int64{}
	successKinds := map[string]map[string]bool{}
	for _, e := range events {
		switch e.Kind {
		case "ActionRejected":
			k := failKey{e.ActorID, fmt.Sprint(e.Payload["kind"]), fmt.Sprint(e.Payload["reason"])}
			failse[k] = append(failse[k], e.TickNo)
		case "ActionStarted", "ActionCompleted":
			if successKinds[e.ActorID] == nil {
				successKinds[e.ActorID] = map[string]bool{}
			}
			if k := fmt.Sprint(e.Payload["kind"]); k != "" && k != "<nil>" {
				successKinds[e.ActorID][k] = true
			}
		}
	}
	repeatBad := []string{}
	for k, ticks := range failse {
		if len(ticks) >= 5 && !successKinds[k.actor][k.kind] {
			repeatBad = append(repeatBad, fmt.Sprintf("%s 的 %s 因 %s 失败 %d 次且从未成功（首次第 %d 日，末次第 %d 日）", k.actor, k.kind, k.reason, len(ticks), ticks[0], ticks[len(ticks)-1]))
		}
	}
	add("核心人物不永久重复同一失败行动", len(repeatBad) == 0, strings.Join(limitStrings(repeatBad, 5), "；"))

	// 7) 世界终局一致性
	if res.Ended {
		activeCities := 0
		for _, c := range finalSnap.Cities {
			if c.Status != "abandoned" {
				activeCities++
			}
		}
		add("终局时所有城市均已废弃且停止结算", activeCities == 0 && finalSnap.WorldStatus == "ended", fmt.Sprintf("活跃城市 %d，世界状态 %s，终局第 %d 日：%s", activeCities, finalSnap.WorldStatus, res.EndedTick, res.EndedSummary))
	}
	_, _ = store, t
}

func limitStrings(in []string, max int) []string {
	if len(in) <= max {
		return in
	}
	return append(in[:max:max], fmt.Sprintf("（共 %d 条，其余省略）", len(in)))
}

// longRunStallAnalysis 从事件流计算无实质变化的最长连续日数与停滞窗口评估。
func longRunStallAnalysis(events []Event, finalTick int64, ended bool) ([]string, int64, []string) {
	substantive := map[int64]bool{}
	seenReject := map[string]bool{}
	for _, e := range events {
		if e.Class != "Canon" && e.Class != "" {
			continue
		}
		if e.TickNo <= 0 {
			continue
		}
		switch e.Kind {
		case "DailySettled":
			continue
		case "ResourceChanged":
			if fmt.Sprint(e.Payload["reason"]) == "daily_settlement" {
				continue
			}
			if anyInt64(e.Payload["before"]) == anyInt64(e.Payload["after"]) {
				continue
			}
		case "FoodShortageAlert":
			if fmt.Sprint(e.Payload["severity"]) == "milestone" {
				continue
			}
		case "ActionRejected":
			key := fmt.Sprintf("%s|%s|%s", e.ActorID, fmt.Sprint(e.Payload["kind"]), fmt.Sprint(e.Payload["reason"]))
			if seenReject[key] {
				continue
			}
			seenReject[key] = true
		case "AgentDegraded":
			continue
		}
		substantive[e.TickNo] = true
	}

	type window struct{ start, end int64 }
	var windows []window
	var maxStreak int64
	var streakStart int64
	for t := int64(1); t <= finalTick; t++ {
		if substantive[t] {
			streakStart = 0
			continue
		}
		if streakStart == 0 {
			streakStart = t
		}
		length := t - streakStart + 1
		if length > maxStreak {
			maxStreak = length
		}
		if length == 30 {
			windows = append(windows, window{streakStart, t})
		} else if length > 30 && length%30 == 0 {
			// 每 30 日报告一个窗口，避免输出爆炸
			windows = append(windows, window{streakStart, t})
		}
	}

	stallWindows := []string{}
	assessments := []string{}
	crisisLevelsAt := func(tick int64) map[string]int64 {
		levels := map[string]int64{}
		for _, e := range events {
			if e.TickNo > tick {
				break
			}
			switch e.Kind {
			case "FoodShortageAlert":
				if id := fmt.Sprint(e.Payload["entityId"]); id != "" && id != "<nil>" {
					levels[id] = anyInt64(e.Payload["level"])
				}
			case "CrisisRelieved":
				if id := fmt.Sprint(e.Payload["entityId"]); id != "" && id != "<nil>" {
					levels[id] = anyInt64(e.Payload["level"])
				}
			}
		}
		return levels
	}
	for _, w := range windows {
		stallWindows = append(stallWindows, fmt.Sprintf("第 %d–%d 日（%d 日无实质变化）", w.start, w.end, w.end-w.start+1))
		if ended {
			assessments = append(assessments, fmt.Sprintf("第 %d–%d 日：文明已终局，无城市与可行动主体，停止结算合理", w.start, w.end))
			continue
		}
		levels := crisisLevelsAt(w.start)
		unresolved := []string{}
		for id, lv := range levels {
			if lv > 0 && lv < 7 {
				unresolved = append(unresolved, fmt.Sprintf("%s 危机等级 %d", id, lv))
			}
		}
		sort.Strings(unresolved)
		if len(unresolved) > 0 {
			assessments = append(assessments, fmt.Sprintf("第 %d–%d 日：存在未解决危机（%s）且仍有可行动主体，需调查是否有合理等待/无候选策略", w.start, w.end, strings.Join(unresolved, "、")))
		} else {
			assessments = append(assessments, fmt.Sprintf("第 %d–%d 日：无未解决危机，城市正常或处于合理等待，不视为停滞", w.start, w.end))
		}
	}
	return stallWindows, maxStreak, assessments
}

func anyInt64(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	case nil:
		return 0
	default:
		return 0
	}
}

func longRunScenarios() []longRunScenario {
	base := longRunScenario{Name: "normal", Note: "默认灰烬王国参数，无作者干预、无模型", Mutate: nil}
	scenarios := []longRunScenario{}

	// 1) 时间跨度：7 / 30 / 100 / 365 / 1000 天（各自独立存档）
	for _, days := range []int{7, 30, 100, 365, 1000} {
		sc := base
		sc.Name = "normal"
		sc.Days = days
		sc.Seed = 20261214
		sc.Note = fmt.Sprintf("正常世界，%d 天独立存档（无作者干预、无模型）", days)
		scenarios = append(scenarios, sc)
	}

	// 2) 全场景对照（100 天基准 + 长周期 365/1000 天关键场景）
	scenarios = append(scenarios, longRunScenario{Name: "drought", Note: "持续旱灾：高旱情起点与均值，允许随机游走与恢复", Days: 100, Seed: 20261214, Mutate: longRunDroughtMutate})
	scenarios = append(scenarios, longRunScenario{Name: "rich", Note: "资源丰富：城市初始库存 ×3、基础产能 ×2", Days: 100, Seed: 20261214, Mutate: longRunRichMutate})
	scenarios = append(scenarios, longRunScenario{Name: "scarce", Note: "初始严重短缺：城市粮水炭库存大幅压低", Days: 100, Seed: 20261214, Mutate: longRunScarceMutate})
	scenarios = append(scenarios, longRunScenario{Name: "trade-disrupted", Note: "贸易中断：停用 ALLOW_TRADE 规则", Days: 100, Seed: 20261214, Mutate: longRunTradeDisruptedMutate})
	scenarios = append(scenarios, longRunScenario{Name: "author-intervened", Note: "作者干预：第 7、39 日结束后各排队一次开仓（50/30 石）", Days: 100, Seed: 20261214, Intervene: longRunAuthorInterventions()})
	scenarios = append(scenarios, longRunScenario{Name: "no-intervention", Note: "无作者干预对照组（与 normal 相同初始条件）", Days: 100, Seed: 20261214})
	scenarios = append(scenarios, longRunScenario{Name: "model-free", Note: "无模型：不配置 provider 且停用 MODEL_POLICY，仅确定性引擎", Days: 100, Seed: 20261214, Mutate: longRunModelFreeMutate})
	scenarios = append(scenarios, longRunScenario{Name: "drought", Note: "持续旱灾 365 天独立存档", Days: 365, Seed: 20261214, Mutate: longRunDroughtMutate})
	scenarios = append(scenarios, longRunScenario{Name: "scarce", Note: "初始严重短缺 365 天独立存档", Days: 365, Seed: 20261214, Mutate: longRunScarceMutate})
	scenarios = append(scenarios, longRunScenario{Name: "drought", Note: "持续旱灾 1000 天独立存档", Days: 1000, Seed: 20261214, Mutate: longRunDroughtMutate})
	scenarios = append(scenarios, longRunScenario{Name: "rich", Note: "资源丰富 1000 天独立存档", Days: 1000, Seed: 20261214, Mutate: longRunRichMutate})

	// 3) 固定模型响应的有 AI 场景（固定 Wait，不依赖真实模型）
	modelProvider := &recordingProvider{respond: func(view ActorView) (candidate, error) {
		return candidate{Kind: "Wait", Issuer: "agent", Level: 3}, nil
	}}
	scenarios = append(scenarios, longRunScenario{Name: "model-fixed", Note: "固定模型响应（全部 Wait），验证模型策略、冷却与降级路径在长跑中工作", Days: 100, Seed: 20261214, Provider: modelProvider, ProviderTag: "fixed-wait"})

	// 4) 多固定种子：正常 / 旱灾 / 匮乏
	for _, seedVal := range []int64{7, 424242} {
		scenarios = append(scenarios, longRunScenario{Name: "normal", Note: fmt.Sprintf("正常世界多种子对照 seed=%d", seedVal), Days: 100, Seed: seedVal})
		scenarios = append(scenarios, longRunScenario{Name: "drought", Note: fmt.Sprintf("持续旱灾多种子对照 seed=%d", seedVal), Days: 100, Seed: seedVal, Mutate: longRunDroughtMutate})
		scenarios = append(scenarios, longRunScenario{Name: "scarce", Note: fmt.Sprintf("初始严重短缺多种子对照 seed=%d", seedVal), Days: 100, Seed: seedVal, Mutate: longRunScarceMutate})
	}
	return scenarios
}

func TestV21LongRun(t *testing.T) {
	if os.Getenv("TW_LONG") != "1" {
		t.Skip("长跑验收默认跳过：设置 TW_LONG=1 运行（可选 TW_LONG_OUT 指定结果 JSON，TW_LONG_DB=1 导出存档）")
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
	scenarios := longRunScenarios()
	results := make([]longRunResult, 0, len(scenarios))
	failures := 0
	for _, sc := range scenarios {
		label := fmt.Sprintf("%s/%dd/seed%d", sc.Name, sc.Days, sc.Seed)
		t.Logf("运行 %s ...", label)
		res := runLongScenario(t, sc, exportDB, outDir)
		results = append(results, res)
		t.Logf("完成 %s：worldDays=%d ended=%v elapsed=%dms events=%d effective=%d migrations=%d trades=%d actions=%d/%d crises=%d/%d stallMax=%d db=%d",
			label, res.WorldDays, res.Ended, res.ElapsedMs, res.TotalEvents, res.EffectiveEvents, res.Migrations, res.Trades,
			res.ActionsSucceeded, res.ActionsTotal, res.CrisesStarted, res.CrisesResolved, res.MaxStallDays, res.DBSizeBytes)
		if len(res.Failures) > 0 {
			failures++
			for _, f := range res.Failures {
				t.Errorf("%s 硬验收失败：%s", label, f)
			}
		}
	}
	payload := map[string]any{
		"generatedAt":   time.Now().Format(time.RFC3339),
		"engine":        "The World V2.1 长跑自动化验收",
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
	if failures > 0 {
		t.Fatalf("%d 个场景存在硬验收失败", failures)
	}
}

// BenchmarkV21Batch30 衡量批量 30 日推进的稳态性能（含 DB 快照与落库）。
func BenchmarkV21Batch30(b *testing.B) {
	store, err := Open(filepath.Join(b.TempDir(), "v2"), nil)
	if err != nil {
		b.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if err := store.CreateWorld(context.Background(), AshKingdomSeed()); err != nil {
		b.Fatalf("seed: %v", err)
	}
	engine := NewEngine(store, nil)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engine.Run(ctx, RunCommand{
			WorldID: "ash-kingdom", IdempotencyKey: fmt.Sprintf("bench-%d", i), Mode: "batch", Count: 30,
		}); err != nil {
			b.Fatalf("run: %v", err)
		}
	}
	b.StopTimer()
	if b.N > 0 {
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*30), "ns/day")
	}
}
