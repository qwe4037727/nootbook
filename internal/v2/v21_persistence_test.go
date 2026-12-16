package v2

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// V2.1 一致性验收：100 天连续 ≡ 50 天 + 关闭存档 + 重新打开 + 50 天（业务状态一致）。
func TestV21ContinuityAcrossRestart(t *testing.T) {
	ctx := context.Background()

	// A：一次连续推进 100 天
	dirA := filepath.Join(t.TempDir(), "v2")
	storeA, err := Open(dirA, nil)
	if err != nil {
		t.Fatalf("open A: %v", err)
	}
	if err := storeA.CreateWorld(ctx, AshKingdomSeed()); err != nil {
		t.Fatalf("create A: %v", err)
	}
	engineA := NewEngine(storeA, nil)
	if _, err := engineA.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "cont-a-1", Mode: "batch", Count: 30}); err != nil {
		t.Fatalf("A run 1: %v", err)
	}
	if _, err := engineA.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "cont-a-2", Mode: "batch", Count: 30}); err != nil {
		t.Fatalf("A run 2: %v", err)
	}
	if _, err := engineA.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "cont-a-3", Mode: "batch", Count: 30}); err != nil {
		t.Fatalf("A run 3: %v", err)
	}
	if _, err := engineA.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "cont-a-4", Mode: "batch", Count: 10}); err != nil {
		t.Fatalf("A run 4: %v", err)
	}
	stateA, err := storeA.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("A state: %v", err)
	}
	charsA, _ := storeA.ListCharacters(ctx, "ash-kingdom")
	eventsA := allEvents(t, storeA, "ash-kingdom")
	storeA.Close()

	// B：50 天 → 关闭 → 重新打开同一存档 → 再 50 天
	dirB := filepath.Join(t.TempDir(), "v2")
	storeB, err := Open(dirB, nil)
	if err != nil {
		t.Fatalf("open B: %v", err)
	}
	if err := storeB.CreateWorld(ctx, AshKingdomSeed()); err != nil {
		t.Fatalf("create B: %v", err)
	}
	engineB := NewEngine(storeB, nil)
	if _, err := engineB.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "cont-b-1", Mode: "batch", Count: 30}); err != nil {
		t.Fatalf("B run 1: %v", err)
	}
	if _, err := engineB.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "cont-b-2", Mode: "batch", Count: 20}); err != nil {
		t.Fatalf("B run 2: %v", err)
	}
	if err := storeB.Close(); err != nil {
		t.Fatalf("close B: %v", err)
	}
	storeB, err = Open(dirB, nil)
	if err != nil {
		t.Fatalf("reopen B: %v", err)
	}
	defer storeB.Close()
	engineB = NewEngine(storeB, nil)
	if _, err := engineB.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "cont-b-3", Mode: "batch", Count: 30}); err != nil {
		t.Fatalf("B run 3: %v", err)
	}
	if _, err := engineB.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "cont-b-4", Mode: "batch", Count: 20}); err != nil {
		t.Fatalf("B run 4: %v", err)
	}
	stateB, err := storeB.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("B state: %v", err)
	}
	charsB, _ := storeB.ListCharacters(ctx, "ash-kingdom")
	eventsB := allEvents(t, storeB, "ash-kingdom")

	if stateA.World.TickNo != 100 || stateB.World.TickNo != 100 {
		t.Fatalf("unexpected ticks: A=%d B=%d", stateA.World.TickNo, stateB.World.TickNo)
	}
	if stateA.World.HeadSeq != stateB.World.HeadSeq {
		t.Fatalf("headSeq differs: A=%d B=%d", stateA.World.HeadSeq, stateB.World.HeadSeq)
	}
	if len(eventsA) != len(eventsB) {
		t.Fatalf("event count differs: A=%d B=%d", len(eventsA), len(eventsB))
	}
	for i := range eventsA {
		if eventsA[i].Seq != eventsB[i].Seq || eventsA[i].Kind != eventsB[i].Kind || eventsA[i].TickNo != eventsB[i].TickNo || eventsA[i].Summary != eventsB[i].Summary {
			t.Fatalf("event %d differs: A=%+v B=%+v", i, eventsA[i], eventsB[i])
		}
	}
	if !reflect.DeepEqual(stateA.Environment, stateB.Environment) {
		t.Fatalf("environment differs:\nA=%+v\nB=%+v", stateA.Environment, stateB.Environment)
	}
	if !reflect.DeepEqual(stockMap(stateA.Stocks), stockMap(stateB.Stocks)) {
		t.Fatalf("stocks differ:\nA=%v\nB=%v", stockMap(stateA.Stocks), stockMap(stateB.Stocks))
	}
	if !reflect.DeepEqual(citySig(stateA.Cities), citySig(stateB.Cities)) {
		t.Fatalf("cities differ:\nA=%+v\nB=%+v", citySig(stateA.Cities), citySig(stateB.Cities))
	}
	if !reflect.DeepEqual(metricsSig(stateA.Metrics), metricsSig(stateB.Metrics)) {
		t.Fatalf("metrics differ:\nA=%+v\nB=%+v", metricsSig(stateA.Metrics), metricsSig(stateB.Metrics))
	}
	if !reflect.DeepEqual(characterSig(charsA), characterSig(charsB)) {
		t.Fatalf("characters differ:\nA=%+v\nB=%+v", characterSig(charsA), characterSig(charsB))
	}
}

func stockMap(stocks []Stock) map[string]int64 {
	out := map[string]int64{}
	for _, s := range stocks {
		out[s.EntityID+"|"+s.ResourceKey] = s.Amount
	}
	return out
}

func citySig(cities []CityView) []string {
	out := make([]string, 0, len(cities))
	for _, c := range cities {
		out = append(out, fmt.Sprintf("%s|pop=%d|status=%s|crisis=%d|stab=%d|order=%d|prod=%d|unmet=%d/%d|g=%d|w=%d|gp=%d|gc=%d|wp=%d|wc=%d",
			c.EntityID, c.Population, c.Status, c.CrisisLevel, c.StabilityBP, c.OrderBP, c.ProductivityBP,
			c.UnmetGrain, c.UnmetWater, c.Forecast["grain"].Current, c.Forecast["water"].Current,
			c.Forecast["grain"].DailyProduction, c.Forecast["grain"].DailyConsumption,
			c.Forecast["water"].DailyProduction, c.Forecast["water"].DailyConsumption))
	}
	sort.Strings(out)
	return out
}

func metricsSig(m WorldMetrics) string {
	return fmt.Sprintf("prod=%v cons=%v spoil=%v unmet=%v prices=%v trades=%d mig=%d act=%d/%d/%d rel=%d crisis=%d/%d eff=%d",
		m.Produced, m.Consumed, m.Spoiled, m.Unmet, m.Prices, m.Trades, m.Migrations,
		m.ActionsTotal, m.ActionsSucceeded, m.ActionsFailed, m.RelationChanges, m.CrisesStarted, m.CrisesResolved, m.EffectiveEvents)
}

func characterSig(chars []CharacterView) []string {
	out := make([]string, 0, len(chars))
	for _, c := range chars {
		st := c.State
		line := c.Entity.ID + "|loc=" + c.Entity.LocationID
		if st != nil {
			line += fmt.Sprintf("|status=%s|loc=%s|cool=%d|last=%s@%d|fail=%s|consec=%d|strategy=%s|modelLast=%d",
				st.Status, st.LocationID, st.CooldownUntil, st.LastActionKind, st.LastActionTick, st.LastFailureReason,
				st.ConsecutiveFailures, st.Strategy, st.ModelLastTick)
		}
		out = append(out, line)
	}
	sort.Strings(out)
	return out
}

// V2.1 数据库迁移：旧存档（缺少 spoiled_json / model_last_tick 列且无 metrics 行）
// 通过正式幂等迁移升级后保留世界数据，并能继续模拟。
func TestV21LegacyDatabaseUpgrade(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "v2")
	store, err := Open(dir, nil)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := store.CreateWorld(ctx, AshKingdomSeed()); err != nil {
		t.Fatalf("create: %v", err)
	}
	engine := NewEngine(store, nil)
	if _, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "legacy-seed", Mode: "batch", Count: 5}); err != nil {
		t.Fatalf("run: %v", err)
	}
	before, err := store.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	store.Close()

	// 模拟早期 V2.1 存档：移除后加的列、指标行与版本 3 记录。
	raw, err := sql.Open("sqlite", filepath.Join(dir, "demo.db"))
	if err != nil {
		t.Fatalf("raw open: %v", err)
	}
	for _, stmt := range []string{
		`ALTER TABLE world_metrics DROP COLUMN spoiled_json`,
		`ALTER TABLE character_state DROP COLUMN model_last_tick`,
		`DELETE FROM schema_migration WHERE version >= 3`,
		`DELETE FROM world_metrics`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			raw.Close()
			t.Fatalf("prepare legacy (%s): %v", stmt, err)
		}
	}
	raw.Close()

	store2, err := Open(dir, nil)
	if err != nil {
		t.Fatalf("reopen legacy: %v", err)
	}
	defer store2.Close()

	// 列已补齐
	cols := map[string]bool{}
	for _, table := range []struct{ name, column string }{
		{"world_metrics", "spoiled_json"}, {"character_state", "model_last_tick"},
	} {
		rows, err := store2.db.Query(`PRAGMA table_info(` + table.name + `)`)
		if err != nil {
			t.Fatalf("table_info %s: %v", table.name, err)
		}
		for rows.Next() {
			var cid int
			var name, ctype string
			var notnull, pk int
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
				rows.Close()
				t.Fatalf("scan table_info: %v", err)
			}
			if name == table.column {
				cols[table.name+"."+table.column] = true
			}
		}
		rows.Close()
	}
	if !cols["world_metrics.spoiled_json"] || !cols["character_state.model_last_tick"] {
		t.Fatalf("legacy upgrade missing columns: %v", cols)
	}
	var version int
	if err := store2.db.QueryRow(`SELECT MAX(version) FROM schema_migration`).Scan(&version); err != nil {
		t.Fatalf("schema version: %v", err)
	}
	if version < 3 {
		t.Fatalf("schema_migration version = %d, want >= 3", version)
	}
	after, err := store2.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("state after upgrade: %v", err)
	}
	if after.World.TickNo != before.World.TickNo || after.World.HeadSeq != before.World.HeadSeq {
		t.Fatalf("world progress lost: before=%+v after=%+v", before.World, after.World)
	}
	if !reflect.DeepEqual(stockMap(before.Stocks), stockMap(after.Stocks)) {
		t.Fatalf("stocks lost during upgrade: before=%v after=%v", stockMap(before.Stocks), stockMap(after.Stocks))
	}
	if after.Metrics.Spoiled == nil || after.Metrics.Produced == nil {
		t.Fatalf("metrics not reinitialized: %+v", after.Metrics)
	}
	engine2 := NewEngine(store2, nil)
	res, err := engine2.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "legacy-continue", Mode: "batch", Count: 3})
	if err != nil {
		t.Fatalf("continue after upgrade: %v", err)
	}
	if res.ToTick != before.World.TickNo+3 {
		t.Fatalf("unexpected continuation tick: %+v", res)
	}
}
