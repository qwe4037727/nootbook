package v2

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

var (
	ErrWorldExists   = errors.New("v2: world already exists")
	ErrWorldNotFound = errors.New("v2: world not found")
	ErrRunNotFound   = errors.New("v2: run not found")
	ErrReceiptExists = errors.New("v2: command already committed")
)

//go:embed migrations/001_demo.sql
var demoSchema string

//go:embed migrations/002_dynamics.sql
var dynamicsSchema string

//go:embed migrations/003_v22.sql
var v22Schema string

// Store 是 V2 Demo 的独立 SQLite 存储。它不接触旧项目的 agent.db 或 projects.db。
type Store struct {
	db  *sql.DB
	log *slog.Logger
}

// Open 在数据目录下打开独立的 demo.db 并执行幂等迁移（001 + 002）。
// 旧存档升级：002 只新增表，不删改旧表；随后 ensureDynamics 为既有世界补齐持续演化状态。
func Open(dir string, logger *slog.Logger) (*Store, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("v2: create data dir: %w", err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "demo.db"))
	if err != nil {
		return nil, fmt.Errorf("v2: open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
		`PRAGMA foreign_keys=ON`,
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("v2: %s: %w", pragma, err)
		}
	}
	if _, err := db.Exec(demoSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: migrate schema v1: %w", err)
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO schema_migration(version, applied_ms) VALUES (1, ?)`, time.Now().UnixMilli()); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: record migration v1: %w", err)
	}
	if _, err := db.Exec(dynamicsSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: migrate schema v2: %w", err)
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO schema_migration(version, applied_ms) VALUES (2, ?)`, time.Now().UnixMilli()); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: record migration v2: %w", err)
	}
	// 为早期已应用 002 的库补充新增列（幂等；CREATE TABLE IF NOT EXISTS 不会加列）。
	if err := ensureColumn(db, "character_state", "model_last_tick", `ALTER TABLE character_state ADD COLUMN model_last_tick INTEGER NOT NULL DEFAULT 0`); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: ensure character_state.model_last_tick: %w", err)
	}
	// 为早期库补充累计损耗计量列（003：仅新增列，不修改既有数据）。
	if err := ensureColumn(db, "world_metrics", "spoiled_json", `ALTER TABLE world_metrics ADD COLUMN spoiled_json TEXT NOT NULL DEFAULT '{}'`); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: ensure world_metrics.spoiled_json: %w", err)
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO schema_migration(version, applied_ms) VALUES (3, ?)`, time.Now().UnixMilli()); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: record migration v3: %w", err)
	}
	// V2.2：人物属性、动态目标、决策依据、社会互动与事件因果均为增量升级。
	if _, err := db.Exec(v22Schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: migrate schema v22: %w", err)
	}
	type columnMigration struct {
		table, column, alter string
	}
	v22Columns := []columnMigration{
		{"character_state", "traits_json", `ALTER TABLE character_state ADD COLUMN traits_json TEXT NOT NULL DEFAULT '{}'`},
		{"character_state", "needs_json", `ALTER TABLE character_state ADD COLUMN needs_json TEXT NOT NULL DEFAULT '{}'`},
		{"character_state", "last_goal_tick", `ALTER TABLE character_state ADD COLUMN last_goal_tick INTEGER NOT NULL DEFAULT 0`},
		{"character_state", "last_failure_tick", `ALTER TABLE character_state ADD COLUMN last_failure_tick INTEGER NOT NULL DEFAULT 0`},
		{"character_goal", "kind", `ALTER TABLE character_goal ADD COLUMN kind TEXT NOT NULL DEFAULT ''`},
		{"character_goal", "created_tick", `ALTER TABLE character_goal ADD COLUMN created_tick INTEGER NOT NULL DEFAULT 0`},
		{"character_goal", "updated_tick", `ALTER TABLE character_goal ADD COLUMN updated_tick INTEGER NOT NULL DEFAULT 0`},
		{"character_goal", "reason", `ALTER TABLE character_goal ADD COLUMN reason TEXT NOT NULL DEFAULT ''`},
		{"character_goal", "source_seq", `ALTER TABLE character_goal ADD COLUMN source_seq INTEGER NOT NULL DEFAULT 0`},
		{"character_goal", "completion_json", `ALTER TABLE character_goal ADD COLUMN completion_json TEXT NOT NULL DEFAULT '{}'`},
		{"character_goal", "failure_json", `ALTER TABLE character_goal ADD COLUMN failure_json TEXT NOT NULL DEFAULT '{}'`},
		{"character_action", "decision_id", `ALTER TABLE character_action ADD COLUMN decision_id TEXT NOT NULL DEFAULT ''`},
		{"character_knowledge", "last_checked_tick", `ALTER TABLE character_knowledge ADD COLUMN last_checked_tick INTEGER NOT NULL DEFAULT 0`},
		{"character_knowledge", "expires_tick", `ALTER TABLE character_knowledge ADD COLUMN expires_tick INTEGER NOT NULL DEFAULT 0`},
		{"world_event", "event_level", `ALTER TABLE world_event ADD COLUMN event_level TEXT NOT NULL DEFAULT 'normal'`},
		{"world_event", "participants_json", `ALTER TABLE world_event ADD COLUMN participants_json TEXT NOT NULL DEFAULT '[]'`},
		{"world_event", "location_id", `ALTER TABLE world_event ADD COLUMN location_id TEXT NOT NULL DEFAULT ''`},
		{"world_event", "related_json", `ALTER TABLE world_event ADD COLUMN related_json TEXT NOT NULL DEFAULT '[]'`},
		{"world_event", "trigger", `ALTER TABLE world_event ADD COLUMN trigger TEXT NOT NULL DEFAULT ''`},
		{"world_event", "cause_seqs_json", `ALTER TABLE world_event ADD COLUMN cause_seqs_json TEXT NOT NULL DEFAULT '[]'`},
		{"world_event", "goal_id", `ALTER TABLE world_event ADD COLUMN goal_id TEXT NOT NULL DEFAULT ''`},
		{"world_event", "state_before_json", `ALTER TABLE world_event ADD COLUMN state_before_json TEXT NOT NULL DEFAULT '{}'`},
		{"world_event", "state_after_json", `ALTER TABLE world_event ADD COLUMN state_after_json TEXT NOT NULL DEFAULT '{}'`},
		{"world_event", "impact_json", `ALTER TABLE world_event ADD COLUMN impact_json TEXT NOT NULL DEFAULT '{}'`},
		{"world_metrics", "imported_json", `ALTER TABLE world_metrics ADD COLUMN imported_json TEXT NOT NULL DEFAULT '{}'`},
		{"world_metrics", "exported_json", `ALTER TABLE world_metrics ADD COLUMN exported_json TEXT NOT NULL DEFAULT '{}'`},
		{"world_metrics", "special_json", `ALTER TABLE world_metrics ADD COLUMN special_json TEXT NOT NULL DEFAULT '{}'`},
		{"relation", "updated_tick", `ALTER TABLE relation ADD COLUMN updated_tick INTEGER NOT NULL DEFAULT 0`},
		{"relation", "source_seq", `ALTER TABLE relation ADD COLUMN source_seq INTEGER NOT NULL DEFAULT 0`},
		{"relation", "reason", `ALTER TABLE relation ADD COLUMN reason TEXT NOT NULL DEFAULT ''`},
		{"faction_state", "policy_json", `ALTER TABLE faction_state ADD COLUMN policy_json TEXT NOT NULL DEFAULT '{}'`},
	}
	for _, col := range v22Columns {
		if err := ensureColumn(db, col.table, col.column, col.alter); err != nil {
			db.Close()
			return nil, fmt.Errorf("v2: ensure %s.%s: %w", col.table, col.column, err)
		}
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO schema_migration(version, applied_ms) VALUES (4, ?)`, time.Now().UnixMilli()); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: record migration v4: %w", err)
	}
	store := &Store{db: db, log: logger}
	if err := store.ensureDynamics(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: ensure dynamics: %w", err)
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

// ensureColumn 幂等地为已有表补充缺失列，用于让早期升级过的存档对齐最新 schema。
func ensureColumn(db *sql.DB, table, column, alterSQL string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	exists := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			exists = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if exists {
		return nil
	}
	_, err = db.Exec(alterSQL)
	return err
}

func (s *Store) withTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func mustJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func decodeObject(raw string) map[string]any {
	out := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return map[string]any{}
	}
	return out
}

func findSeedRule(rules []Rule, opcode string) Rule {
	for _, rule := range rules {
		if rule.Opcode == opcode {
			return rule
		}
	}
	return Rule{}
}

func initDynamicsTx(ctx context.Context, tx *sql.Tx, worldID string, seed SeedData) error {
	// environment
	env := initEnvironment(findSeedRule(seed.Rules, "DROUGHT_EFFECT"))
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO world_env(world_id,day_index,season,drought_bp,rainfall_bp,weather,last_reported_drought_bp,updated_tick)
		VALUES(?,?,?,?,?,?,?,?)`, worldID, env.DayIndex, env.Season, env.DroughtBP, env.RainfallBP, env.Weather, env.LastReportedDroughtBP, env.UpdatedTick); err != nil {
		return err
	}
	entityLoc := map[string]string{}
	for _, e := range seed.Entities {
		entityLoc[e.ID] = e.LocationID
		if e.Kind == "city" {
			pop := entityPopulation(e)
			status := e.Status
			if status == "" {
				status = "active"
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO city_state(world_id,entity_id,population,initial_population,stability_bp,order_bp,productivity_bp,crisis_level,status,updated_tick)
				VALUES(?,?,?,?,?,?,?,?,?,?)`, worldID, e.ID, pop, pop, 7000, 7500, 10000, 0, status, 0); err != nil {
				return err
			}
		}
		if e.Kind == "faction" {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO faction_state(world_id,entity_id,status,last_action_tick,strategy_json,updated_tick)
				VALUES(?,?,?,?,?,?)`, worldID, e.ID, "active", 0, `{"strategy":"watch"}`, 0); err != nil {
				return err
			}
		}
	}
	for _, p := range seed.Profiles {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO character_state(world_id,entity_id,status,location_id,cooldown_until,last_action_tick,last_action_kind,last_failure_reason,consecutive_failures,current_action_id,strategy_json,updated_tick)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, worldID, p.EntityID, "active", entityLoc[p.EntityID], 0, 0, "", "", 0, "", `{"strategy":"wait"}`, 0); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO world_metrics(world_id,produced_json,consumed_json,unmet_json,prices_json,updated_tick) VALUES(?,?,?,?,?,?)`,
		worldID, "{}", "{}", "{}", "{}", 0); err != nil {
		return err
	}
	return nil
}

// CreateWorld 以单一事务写入种子数据、初始演化状态和一个 WorldCreated 事件。
func (s *Store) CreateWorld(ctx context.Context, seed SeedData) error {
	if seed.World.ID == "" || seed.World.Name == "" {
		return fmt.Errorf("v2: world id and name are required")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM world WHERE id = ?`, seed.World.ID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return ErrWorldExists
		}
		w := seed.World
		now := time.Now().UnixMilli()
		w.TickNo, w.HeadSeq, w.Status, w.CreatedMS = 0, 0, "active", now
		if _, err := tx.ExecContext(ctx, `INSERT INTO world(id,name,seed,tick_no,head_seq,status,created_ms) VALUES(?,?,?,?,?,?,?)`,
			w.ID, w.Name, w.Seed, w.TickNo, w.HeadSeq, w.Status, w.CreatedMS); err != nil {
			return err
		}
		for _, e := range seed.Entities {
			if e.Status == "" {
				e.Status = "active"
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO entity(id,world_id,kind,name,location_id,status,attrs_json) VALUES(?,?,?,?,?,?,?)`,
				e.ID, w.ID, e.Kind, e.Name, e.LocationID, e.Status, mustJSON(e.Attrs)); err != nil {
				return err
			}
		}
		for _, rel := range seed.Relations {
			if _, err := tx.ExecContext(ctx, `INSERT INTO relation(id,world_id,src_id,dst_id,kind,strength,note) VALUES(?,?,?,?,?,?,?)`,
				rel.ID, w.ID, rel.SrcID, rel.DstID, rel.Kind, rel.Strength, rel.Note); err != nil {
				return err
			}
		}
		for _, stock := range seed.Stocks {
			if _, err := tx.ExecContext(ctx, `INSERT INTO resource_stock(world_id,entity_id,resource_key,amount,unit) VALUES(?,?,?,?,?)`,
				w.ID, stock.EntityID, stock.ResourceKey, stock.Amount, stock.Unit); err != nil {
				return err
			}
		}
		for _, rule := range seed.Rules {
			if _, err := tx.ExecContext(ctx, `INSERT INTO rule(id,world_id,opcode,priority,enabled,config_json) VALUES(?,?,?,?,?,?)`,
				rule.ID, w.ID, rule.Opcode, rule.Priority, boolInt(rule.Enabled), mustJSON(rule.Config)); err != nil {
				return err
			}
		}
		for _, p := range seed.Profiles {
			if _, err := tx.ExecContext(ctx, `INSERT INTO character_profile(world_id,entity_id,persona,role,visibility) VALUES(?,?,?,?,?)`,
				w.ID, p.EntityID, p.Persona, p.Role, p.Visibility); err != nil {
				return err
			}
		}
		for _, goal := range seed.Goals {
			if _, err := tx.ExecContext(ctx, `INSERT INTO character_goal(id,world_id,owner_id,target_id,description,priority,progress_bp,deadline_tick,status,
				kind,created_tick,updated_tick,reason,source_seq,completion_json,failure_json) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				goal.ID, w.ID, goal.OwnerID, goal.TargetID, goal.Description, goal.Priority, goal.ProgressBP, goal.DeadlineTick, goal.Status,
				goal.Kind, goal.CreatedTick, goal.UpdatedTick, goal.Reason, goal.SourceSeq, goal.CompletionJSON, goal.FailureJSON); err != nil {
				return err
			}
		}
		for _, mem := range seed.Memories {
			if _, err := tx.ExecContext(ctx, `INSERT INTO character_memory(id,world_id,owner_id,at_tick,summary,source_seq,salience_bp) VALUES(?,?,?,?,?,?,?)`,
				mem.ID, w.ID, mem.OwnerID, mem.AtTick, mem.Summary, mem.SourceSeq, mem.SalienceBP); err != nil {
				return err
			}
		}
		for _, know := range seed.Knowledge {
			if _, err := tx.ExecContext(ctx, `INSERT INTO character_knowledge(id,world_id,owner_id,fact_key,claim,class,confidence_bp,source_memory_id,known_tick,revoked_tick,last_checked_tick,expires_tick) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
				know.ID, w.ID, know.OwnerID, know.FactKey, know.Claim, know.Class, know.ConfidenceBP, know.SourceMemoryID, know.KnownTick, know.RevokedTick, know.LastCheckedTick, know.ExpiresTick); err != nil {
				return err
			}
		}
		if err := initDynamicsTx(ctx, tx, w.ID, seed); err != nil {
			return err
		}
		payload := map[string]any{
			"worldId": w.ID, "seed": w.Seed, "entityCount": len(seed.Entities),
			"relationCount": len(seed.Relations), "ruleCount": len(seed.Rules),
			"stocks": len(seed.Stocks), "environment": "initialized", "dynamicsVersion": 2,
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO world_event(seq,world_id,tick_no,minute,actor_id,kind,summary,class,cause_seq,payload_json,created_ms) VALUES(1,?,?,?,?,?,?,?,?,?,?)`,
			w.ID, 0, 0, "", "WorldCreated", "世界创建："+w.Name, "Canon", 0, mustJSON(payload), now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE world SET head_seq = 1 WHERE id = ?`, w.ID); err != nil {
			return err
		}
		return nil
	})
}

// ensureDynamics 为旧存档补齐 002 新增的状态行（幂等；不改动已有行）。
func (s *Store) ensureDynamics(ctx context.Context) error {
	type worldInfo struct {
		id   string
		tick int64
	}
	worlds := []worldInfo{}
	rows, err := s.db.QueryContext(ctx, `SELECT id, tick_no FROM world`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var w worldInfo
		if err := rows.Scan(&w.id, &w.tick); err != nil {
			rows.Close()
			return err
		}
		worlds = append(worlds, w)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, w := range worlds {
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM world_env WHERE world_id = ?`, w.id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			rules, err := s.ListRules(ctx, w.id)
			if err != nil {
				return err
			}
			rule := findRuleByOpcode(rules, "DROUGHT_EFFECT")
			env := initEnvironment(rule)
			season, seasonDay, _, _ := seasonAt(rule, w.tick)
			env.WorldID = w.id
			env.DayIndex = w.tick
			env.Season = season
			env.SeasonDay = seasonDay
			env.RainfallBP = calcRainfall(rule, env.DroughtBP, season)
			env.Weather = weatherLabel(env.DroughtBP, env.RainfallBP)
			env.UpdatedTick = w.tick
			if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO world_env(world_id,day_index,season,drought_bp,rainfall_bp,weather,last_reported_drought_bp,updated_tick)
				VALUES(?,?,?,?,?,?,?,?)`, w.id, env.DayIndex, env.Season, env.DroughtBP, env.RainfallBP, env.Weather, env.LastReportedDroughtBP, env.UpdatedTick); err != nil {
				return err
			}
		}
		entities, err := s.ListEntities(ctx, w.id, "")
		if err != nil {
			return err
		}
		for _, e := range entities {
			switch e.Kind {
			case "city":
				pop := entityPopulation(e)
				if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO city_state(world_id,entity_id,population,initial_population,stability_bp,order_bp,productivity_bp,crisis_level,status,updated_tick)
					VALUES(?,?,?,?,?,?,?,?,?,?)`, w.id, e.ID, pop, pop, 7000, 7500, 10000, 0, "active", w.tick); err != nil {
					return err
				}
			case "faction":
				if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO faction_state(world_id,entity_id,status,last_action_tick,strategy_json,updated_tick)
					VALUES(?,?,?,?,?,?)`, w.id, e.ID, "active", 0, `{"strategy":"watch"}`, w.tick); err != nil {
					return err
				}
			}
		}
		type charLoc struct{ id, loc string }
		chars := []charLoc{}
		rows, err := s.db.QueryContext(ctx, `SELECT p.entity_id, e.location_id FROM character_profile p JOIN entity e ON e.world_id = p.world_id AND e.id = p.entity_id WHERE p.world_id = ?`, w.id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var c charLoc
			if err := rows.Scan(&c.id, &c.loc); err != nil {
				rows.Close()
				return err
			}
			chars = append(chars, c)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, c := range chars {
			if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO character_state(world_id,entity_id,status,location_id,cooldown_until,last_action_tick,last_action_kind,last_failure_reason,consecutive_failures,current_action_id,strategy_json,updated_tick)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, w.id, c.id, "active", c.loc, 0, 0, "", "", 0, "", `{"strategy":"wait"}`, w.tick); err != nil {
				return err
			}
		}
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO world_metrics(world_id,produced_json,consumed_json,unmet_json,prices_json,updated_tick) VALUES(?,?,?,?,?,?)`,
			w.id, "{}", "{}", "{}", "{}", w.tick); err != nil {
			return err
		}
	}
	return nil
}

func findRuleByOpcode(rules []Rule, opcode string) Rule {
	for _, rule := range rules {
		if rule.Opcode == opcode {
			return rule
		}
	}
	return Rule{}
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func scanWorld(row interface{ Scan(...any) error }) (World, error) {
	var w World
	err := row.Scan(&w.ID, &w.Name, &w.Seed, &w.TickNo, &w.HeadSeq, &w.Status, &w.CreatedMS)
	return w, err
}

const worldColumns = `id,name,seed,tick_no,head_seq,status,created_ms`

func (s *Store) GetWorld(ctx context.Context, id string) (World, error) {
	w, err := scanWorld(s.db.QueryRowContext(ctx, `SELECT `+worldColumns+` FROM world WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return World{}, ErrWorldNotFound
	}
	return w, err
}

func (s *Store) Head(ctx context.Context, id string) (int64, int64, error) {
	var tick, seq int64
	err := s.db.QueryRowContext(ctx, `SELECT tick_no, head_seq FROM world WHERE id = ?`, id).Scan(&tick, &seq)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, ErrWorldNotFound
	}
	return tick, seq, err
}

// State 返回前端首屏视图：既有字段保持兼容，并追加 V2.1 的环境、城市、指标与进行中行动。
func (s *Store) State(ctx context.Context, id string) (StateView, error) {
	w, err := s.GetWorld(ctx, id)
	if err != nil {
		return StateView{}, err
	}
	out := StateView{World: w, Stocks: []Stock{}, Cities: []CityView{}, ActiveActions: []CharacterAction{}}
	counts := []struct {
		query string
		dest  *int
	}{
		{`SELECT COUNT(*) FROM entity WHERE world_id = ?`, &out.EntityCount},
		{`SELECT COUNT(*) FROM relation WHERE world_id = ?`, &out.RelationCount},
		{`SELECT COUNT(*) FROM rule WHERE world_id = ?`, &out.RuleCount},
		{`SELECT COUNT(*) FROM character_profile WHERE world_id = ?`, &out.CharacterCount},
		{`SELECT COUNT(*) FROM world_event WHERE world_id = ?`, &out.EventCount},
	}
	for _, c := range counts {
		if err := s.db.QueryRowContext(ctx, c.query, id).Scan(c.dest); err != nil {
			return StateView{}, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT world_id,entity_id,resource_key,amount,unit FROM resource_stock WHERE world_id = ? ORDER BY entity_id, resource_key`, id)
	if err != nil {
		return StateView{}, err
	}
	for rows.Next() {
		var stock Stock
		if err := rows.Scan(&stock.WorldID, &stock.EntityID, &stock.ResourceKey, &stock.Amount, &stock.Unit); err != nil {
			rows.Close()
			return StateView{}, err
		}
		out.Stocks = append(out.Stocks, stock)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return StateView{}, err
	}
	rows.Close()

	// environment
	env := Environment{WorldID: id, Season: "spring", RainfallBP: 10000, LastReportedDroughtBP: -1, DayIndex: w.TickNo}
	err = s.db.QueryRowContext(ctx, `SELECT day_index,season,drought_bp,rainfall_bp,weather,last_reported_drought_bp,updated_tick FROM world_env WHERE world_id = ?`, id).
		Scan(&env.DayIndex, &env.Season, &env.DroughtBP, &env.RainfallBP, &env.Weather, &env.LastReportedDroughtBP, &env.UpdatedTick)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return StateView{}, err
	}
	if env.Season == "" {
		env.Season = "spring"
	}
	out.Environment = env

	// cities + forecast
	cityStocks := map[string]map[string]int64{}
	cityStockList := map[string][]Stock{}
	for _, stock := range out.Stocks {
		if cityStocks[stock.EntityID] == nil {
			cityStocks[stock.EntityID] = map[string]int64{}
		}
		cityStocks[stock.EntityID][stock.ResourceKey] = stock.Amount
		cityStockList[stock.EntityID] = append(cityStockList[stock.EntityID], stock)
	}
	type cityRow struct {
		entityID, name, location, role string
		attrs                          map[string]any
		cs                             CityState
	}
	cityRows := []cityRow{}
	crows, err := s.db.QueryContext(ctx, `SELECT e.id, e.name, e.location_id, e.attrs_json, c.population, c.initial_population, c.stability_bp, c.order_bp,
		c.productivity_bp, c.crisis_level, c.crisis_started_tick, c.unmet_grain, c.unmet_water, c.rationing_until_tick, c.boost_until_tick,
		c.last_grain_prod, c.last_grain_cons, c.last_water_prod, c.last_water_cons, c.last_charcoal_prod, c.last_charcoal_cons,
		c.status, c.updated_tick
		FROM entity e LEFT JOIN city_state c ON c.world_id = e.world_id AND c.entity_id = e.id
		WHERE e.world_id = ? AND e.kind = 'city' ORDER BY e.id`, id)
	if err != nil {
		return StateView{}, err
	}
	for crows.Next() {
		var row cityRow
		var attrsJSON string
		var pop, initPop, stab, ord, prod, level, started, ug, uw, rationUntil, boostUntil sql.NullInt64
		var gProd, gCons, wProd, wCons, cProd, cCons sql.NullInt64
		var status sql.NullString
		var updated sql.NullInt64
		if err := crows.Scan(&row.entityID, &row.name, &row.location, &attrsJSON, &pop, &initPop, &stab, &ord, &prod, &level, &started, &ug, &uw, &rationUntil, &boostUntil,
			&gProd, &gCons, &wProd, &wCons, &cProd, &cCons, &status, &updated); err != nil {
			crows.Close()
			return StateView{}, err
		}
		row.attrs = decodeObject(attrsJSON)
		row.role = mapStringValue(row.attrs, "role", "")
		row.cs = CityState{
			WorldID: id, EntityID: row.entityID, Population: pop.Int64, InitialPopulation: initPop.Int64,
			StabilityBP: 7000, OrderBP: 7500, ProductivityBP: 10000, Status: "active",
			LastGrainProd: gProd.Int64, LastGrainCons: gCons.Int64, LastWaterProd: wProd.Int64, LastWaterCons: wCons.Int64,
			LastCharcoalProd: cProd.Int64, LastCharcoalCons: cCons.Int64,
		}
		if pop.Valid {
			row.cs.Population = pop.Int64
		} else {
			row.cs.Population = entityPopulation(Entity{Attrs: row.attrs})
			row.cs.InitialPopulation = row.cs.Population
		}
		if initPop.Valid {
			row.cs.InitialPopulation = initPop.Int64
		}
		if stab.Valid {
			row.cs.StabilityBP = stab.Int64
		}
		if ord.Valid {
			row.cs.OrderBP = ord.Int64
		}
		if prod.Valid {
			row.cs.ProductivityBP = prod.Int64
		}
		row.cs.CrisisLevel = level.Int64
		row.cs.CrisisStartedTick = started.Int64
		row.cs.UnmetGrain = ug.Int64
		row.cs.UnmetWater = uw.Int64
		row.cs.RationingUntilTick = rationUntil.Int64
		row.cs.BoostUntilTick = boostUntil.Int64
		if status.Valid && status.String != "" {
			row.cs.Status = status.String
		}
		row.cs.UpdatedTick = updated.Int64
		cityRows = append(cityRows, row)
	}
	if err := crows.Err(); err != nil {
		crows.Close()
		return StateView{}, err
	}
	crows.Close()
	for _, row := range cityRows {
		cs := row.cs
		view := CityView{
			EntityID: row.entityID, Name: row.name, LocationID: row.location, Role: row.role,
			Population: cs.Population, InitialPopulation: cs.InitialPopulation, Status: cs.Status,
			CrisisLevel: cs.CrisisLevel, CrisisName: crisisName(cs.CrisisLevel), StabilityBP: cs.StabilityBP,
			OrderBP: cs.OrderBP, ProductivityBP: cs.ProductivityBP, UnmetGrain: cs.UnmetGrain, UnmetWater: cs.UnmetWater,
			RationingUntilTick: cs.RationingUntilTick, BoostUntilTick: cs.BoostUntilTick,
			CrisisStartedTick: cs.CrisisStartedTick, UpdatedTick: cs.UpdatedTick,
			Stocks: cityStockList[row.entityID], Forecast: forecastFor(&cs, cityStocks[row.entityID]),
		}
		if view.Stocks == nil {
			view.Stocks = []Stock{}
		}
		out.Cities = append(out.Cities, view)
	}

	// metrics
	metrics, err := s.loadMetricsView(ctx, id)
	if err != nil {
		return StateView{}, err
	}
	out.Metrics = metrics

	// active actions
	arows, err := s.db.QueryContext(ctx, `SELECT id,actor_id,kind,target_id,args_json,status,progress_bp,started_tick,due_tick,completed_tick,result_json,reason,source_seq
		FROM character_action WHERE world_id = ? AND status = 'active' ORDER BY id`, id)
	if err != nil {
		return StateView{}, err
	}
	for arows.Next() {
		act := CharacterAction{WorldID: id}
		if err := arows.Scan(&act.ID, &act.ActorID, &act.Kind, &act.TargetID, &act.ArgsJSON, &act.Status, &act.ProgressBP,
			&act.StartedTick, &act.DueTick, &act.CompletedTick, &act.ResultJSON, &act.Reason, &act.SourceSeq); err != nil {
			arows.Close()
			return StateView{}, err
		}
		// 进度按当前 tick 实时计算
		dur := act.DueTick - act.StartedTick
		if dur < 1 {
			dur = 1
		}
		if w.TickNo > act.StartedTick {
			act.ProgressBP = clampInt((w.TickNo-act.StartedTick)*100/dur, 0, 99)
		}
		out.ActiveActions = append(out.ActiveActions, act)
	}
	if err := arows.Err(); err != nil {
		arows.Close()
		return StateView{}, err
	}
	arows.Close()
	return out, nil
}

func (s *Store) loadMetricsView(ctx context.Context, worldID string) (WorldMetrics, error) {
	m := WorldMetrics{WorldID: worldID, Produced: map[string]int64{}, Consumed: map[string]int64{}, Spoiled: map[string]int64{},
		Imported: map[string]int64{}, Exported: map[string]int64{}, Special: map[string]int64{}, Unmet: map[string]int64{}, Prices: map[string]int64{}}
	var produced, consumed, spoiled, imported, exported, special, unmet, prices string
	err := s.db.QueryRowContext(ctx, `SELECT produced_json,consumed_json,spoiled_json,imported_json,exported_json,special_json,unmet_json,prices_json,trades,migrations,actions_total,actions_succeeded,actions_failed,relation_changes,crises_started,crises_resolved,effective_events,updated_tick FROM world_metrics WHERE world_id = ?`, worldID).
		Scan(&produced, &consumed, &spoiled, &imported, &exported, &special, &unmet, &prices, &m.Trades, &m.Migrations, &m.ActionsTotal, &m.ActionsSucceeded, &m.ActionsFailed,
			&m.RelationChanges, &m.CrisesStarted, &m.CrisesResolved, &m.EffectiveEvents, &m.UpdatedTick)
	if errors.Is(err, sql.ErrNoRows) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	_ = json.Unmarshal([]byte(produced), &m.Produced)
	_ = json.Unmarshal([]byte(consumed), &m.Consumed)
	_ = json.Unmarshal([]byte(spoiled), &m.Spoiled)
	_ = json.Unmarshal([]byte(imported), &m.Imported)
	_ = json.Unmarshal([]byte(exported), &m.Exported)
	_ = json.Unmarshal([]byte(special), &m.Special)
	_ = json.Unmarshal([]byte(unmet), &m.Unmet)
	_ = json.Unmarshal([]byte(prices), &m.Prices)
	if m.Produced == nil {
		m.Produced = map[string]int64{}
	}
	if m.Consumed == nil {
		m.Consumed = map[string]int64{}
	}
	if m.Spoiled == nil {
		m.Spoiled = map[string]int64{}
	}
	if m.Imported == nil {
		m.Imported = map[string]int64{}
	}
	if m.Exported == nil {
		m.Exported = map[string]int64{}
	}
	if m.Special == nil {
		m.Special = map[string]int64{}
	}
	if m.Unmet == nil {
		m.Unmet = map[string]int64{}
	}
	if m.Prices == nil {
		m.Prices = map[string]int64{}
	}
	return m, nil
}

func (s *Store) ListEntities(ctx context.Context, worldID, kind string) ([]Entity, error) {
	query := `SELECT id,world_id,kind,name,location_id,status,attrs_json FROM entity WHERE world_id = ?`
	args := []any{worldID}
	if kind != "" {
		query += ` AND kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY kind, id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entity{}
	for rows.Next() {
		var e Entity
		var attrs string
		if err := rows.Scan(&e.ID, &e.WorldID, &e.Kind, &e.Name, &e.LocationID, &e.Status, &attrs); err != nil {
			return nil, err
		}
		e.Attrs = decodeObject(attrs)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ListRelations(ctx context.Context, worldID string) ([]Relation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,world_id,src_id,dst_id,kind,strength,note,updated_tick,source_seq,reason FROM relation WHERE world_id = ? ORDER BY id`, worldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Relation{}
	for rows.Next() {
		var rel Relation
		if err := rows.Scan(&rel.ID, &rel.WorldID, &rel.SrcID, &rel.DstID, &rel.Kind, &rel.Strength, &rel.Note, &rel.UpdatedTick, &rel.SourceSeq, &rel.Reason); err != nil {
			return nil, err
		}
		out = append(out, rel)
	}
	return out, rows.Err()
}

func (s *Store) ListRules(ctx context.Context, worldID string) ([]Rule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,world_id,opcode,priority,enabled,config_json FROM rule WHERE world_id = ? ORDER BY priority DESC, id`, worldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		var rule Rule
		var enabled int
		var config string
		if err := rows.Scan(&rule.ID, &rule.WorldID, &rule.Opcode, &rule.Priority, &enabled, &config); err != nil {
			return nil, err
		}
		rule.Enabled = enabled != 0
		rule.Config = decodeObject(config)
		out = append(out, rule)
	}
	return out, rows.Err()
}

// CharacterView 把人物实体、私有档案、模拟状态与目标合并给前端展示。
type CharacterView struct {
	Entity  Entity           `json:"entity"`
	Profile CharacterProfile `json:"profile"`
	Goals   []Goal           `json:"goals"`
	State   *CharacterState  `json:"state,omitempty"`
}

// strategyLabel 从持久化的 strategy_json 中提取可读策略文本。
func strategyLabel(raw string) string {
	obj := decodeObject(raw)
	if s, ok := obj["strategy"].(string); ok {
		switch s {
		case "wait":
			return "观望"
		case "adjusted":
			reason, _ := obj["lastFailure"].(string)
			kind, _ := obj["lastKind"].(string)
			label := "策略调整"
			if kind != "" {
				label = "「" + kindLabel(kind) + "」受阻后调整"
			}
			if reason != "" {
				label += "（" + reason + "）"
			}
			return label
		case "active":
		default:
			if s != "" {
				return s
			}
		}
	}
	if kind, ok := obj["action"].(string); ok && kind != "" {
		return strategyForKind(kind)
	}
	return ""
}

func (s *Store) ListCharacters(ctx context.Context, worldID string) ([]CharacterView, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,e.world_id,e.kind,e.name,e.location_id,e.status,e.attrs_json,p.persona,p.role,p.visibility,
		cs.status, cs.location_id, cs.cooldown_until, cs.last_action_tick, cs.last_action_kind, cs.last_failure_reason,
		cs.consecutive_failures, cs.current_action_id, cs.strategy_json, cs.model_last_tick, cs.updated_tick, cs.last_action_tick,
		cs.last_goal_tick, cs.last_failure_tick, cs.traits_json, cs.needs_json
		FROM entity e JOIN character_profile p ON p.world_id = e.world_id AND p.entity_id = e.id
		LEFT JOIN character_state cs ON cs.world_id = e.world_id AND cs.entity_id = e.id
		WHERE e.world_id = ? ORDER BY e.id`, worldID)
	if err != nil {
		return nil, err
	}
	out := []CharacterView{}
	for rows.Next() {
		var item CharacterView
		var attrs string
		var csStatus, csLocation, csLastKind, csLastFailure, csActionID, csStrategy, csTraits, csNeeds sql.NullString
		var csCooldown, csLastTick, csFailures, csModelLast, csUpdated, csLastTick2, csLastGoal, csLastFailureTick sql.NullInt64
		if err := rows.Scan(&item.Entity.ID, &item.Entity.WorldID, &item.Entity.Kind, &item.Entity.Name,
			&item.Entity.LocationID, &item.Entity.Status, &attrs,
			&item.Profile.Persona, &item.Profile.Role, &item.Profile.Visibility,
			&csStatus, &csLocation, &csCooldown, &csLastTick, &csLastKind, &csLastFailure,
			&csFailures, &csActionID, &csStrategy, &csModelLast, &csUpdated, &csLastTick2,
			&csLastGoal, &csLastFailureTick, &csTraits, &csNeeds); err != nil {
			rows.Close()
			return nil, err
		}
		item.Entity.Attrs = decodeObject(attrs)
		item.Profile.EntityID = item.Entity.ID
		if csStatus.Valid {
			state := &CharacterState{
				WorldID: worldID, EntityID: item.Entity.ID, Status: csStatus.String, LocationID: csLocation.String,
				CooldownUntil: csCooldown.Int64, LastActionTick: csLastTick.Int64, LastActionKind: csLastKind.String,
				LastFailureReason: csLastFailure.String, ConsecutiveFailures: csFailures.Int64,
				CurrentActionID: csActionID.String, StrategyJSON: csStrategy.String, ModelLastTick: csModelLast.Int64,
				UpdatedTick: csUpdated.Int64,
				LastGoalTick: csLastGoal.Int64, LastFailureTick: csLastFailureTick.Int64,
				TraitsJSON: csTraits.String, NeedsJSON: csNeeds.String,
			}
			state.Strategy = strategyLabel(state.StrategyJSON)
			state.Traits = normalizeTraits(decodeObject(state.TraitsJSON))
			state.Needs = normalizeNeeds(decodeObject(state.NeedsJSON))
			item.State = state
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	// 必须先关闭 Rows：Store 使用单连接，不能在遍历时发起嵌套查询。
	rows.Close()
	for i := range out {
		goals, err := s.Goals(ctx, worldID, out[i].Entity.ID)
		if err != nil {
			return nil, err
		}
		out[i].Goals = goals
	}
	return out, nil
}

func (s *Store) Goals(ctx context.Context, worldID, ownerID string) ([]Goal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,world_id,owner_id,target_id,description,priority,progress_bp,deadline_tick,status,
		kind,created_tick,updated_tick,reason,source_seq,completion_json,failure_json
		FROM character_goal WHERE world_id = ? AND owner_id = ? ORDER BY priority DESC, id`, worldID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Goal{}
	for rows.Next() {
		var g Goal
		if err := rows.Scan(&g.ID, &g.WorldID, &g.OwnerID, &g.TargetID, &g.Description, &g.Priority, &g.ProgressBP, &g.DeadlineTick, &g.Status,
			&g.Kind, &g.CreatedTick, &g.UpdatedTick, &g.Reason, &g.SourceSeq, &g.CompletionJSON, &g.FailureJSON); err != nil {
			return nil, err
		}
		g.CompletionChecks = decodeObject(g.CompletionJSON)
		g.FailureChecks = decodeObject(g.FailureJSON)
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) Memories(ctx context.Context, worldID, ownerID string) ([]Memory, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,world_id,owner_id,at_tick,summary,source_seq,salience_bp
		FROM character_memory WHERE world_id = ? AND owner_id = ? ORDER BY at_tick DESC, id`, worldID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.WorldID, &m.OwnerID, &m.AtTick, &m.Summary, &m.SourceSeq, &m.SalienceBP); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) Knowledge(ctx context.Context, worldID, ownerID string) ([]Knowledge, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,world_id,owner_id,fact_key,claim,class,confidence_bp,source_memory_id,known_tick,revoked_tick
		FROM character_knowledge WHERE world_id = ? AND owner_id = ? ORDER BY known_tick, id`, worldID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Knowledge{}
	for rows.Next() {
		var k Knowledge
		if err := rows.Scan(&k.ID, &k.WorldID, &k.OwnerID, &k.FactKey, &k.Claim, &k.Class, &k.ConfidenceBP, &k.SourceMemoryID, &k.KnownTick, &k.RevokedTick); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DecisionsOf 返回人物的近期可解释决策记录（按日与序倒序）。
func (s *Store) DecisionsOf(ctx context.Context, worldID, actorID string, limit int) ([]DecisionRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,actor_id,tick_no,chosen,waited,reason,needs_json,candidates_json,facts_json,goal_ids_json,result_json,cause_seq,created_ms
		FROM character_decision WHERE world_id = ? AND actor_id = ? ORDER BY tick_no DESC, id DESC LIMIT ?`, worldID, actorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DecisionRecord{}
	for rows.Next() {
		var rec DecisionRecord
		var needsJSON, candidatesJSON, factsJSON, goalsJSON, resultJSON string
		if err := rows.Scan(&rec.ID, &rec.ActorID, &rec.TickNo, &rec.Chosen, &rec.Waited, &rec.Reason,
			&needsJSON, &candidatesJSON, &factsJSON, &goalsJSON, &resultJSON, &rec.CauseSeq, &rec.CreatedMS); err != nil {
			return nil, err
		}
		rec.WorldID = worldID
		_ = json.Unmarshal([]byte(needsJSON), &rec.Needs)
		_ = json.Unmarshal([]byte(candidatesJSON), &rec.Candidates)
		_ = json.Unmarshal([]byte(factsJSON), &rec.Facts)
		_ = json.Unmarshal([]byte(goalsJSON), &rec.GoalIDs)
		_ = json.Unmarshal([]byte(resultJSON), &rec.Result)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// SocialInteractions 返回世界的人物互动记录（按日倒序）。
func (s *Store) SocialInteractions(ctx context.Context, worldID string, limit int) ([]SocialInteraction, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,tick_no,src_id,dst_id,kind,motive,outcome,result_json,source_seq
		FROM social_interaction WHERE world_id = ? ORDER BY tick_no DESC, id DESC LIMIT ?`, worldID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SocialInteraction{}
	for rows.Next() {
		var si SocialInteraction
		var resultJSON string
		if err := rows.Scan(&si.ID, &si.TickNo, &si.SrcID, &si.DstID, &si.Kind, &si.Motive, &si.Outcome, &resultJSON, &si.SourceSeq); err != nil {
			return nil, err
		}
		si.WorldID = worldID
		si.Result = decodeObject(resultJSON)
		out = append(out, si)
	}
	return out, rows.Err()
}

func scanEvent(row interface{ Scan(...any) error }) (Event, error) {
	var e Event
	var payload, participants, related, causeSeqs, stateBefore, stateAfter, impact string
	err := row.Scan(&e.Seq, &e.WorldID, &e.TickNo, &e.Minute, &e.ActorID, &e.Kind, &e.Summary, &e.Class,
		&e.CauseSeq, &payload, &e.CreatedMS,
		&e.Level, &participants, &e.LocationID, &related, &e.Trigger, &causeSeqs, &e.GoalID,
		&stateBefore, &stateAfter, &impact)
	e.Payload = decodeObject(payload)
	e.Participants = decodeStringSlice(participants)
	e.Related = decodeStringSlice(related)
	e.CauseSeqs = decodeInt64Slice(causeSeqs)
	e.StateBefore = decodeObject(stateBefore)
	e.StateAfter = decodeObject(stateAfter)
	e.Impact = decodeObject(impact)
	return e, err
}

func (s *Store) Events(ctx context.Context, worldID string, afterSeq int64, limit int) ([]Event, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT seq,world_id,tick_no,minute,actor_id,kind,summary,class,cause_seq,payload_json,created_ms,
		event_level,participants_json,location_id,related_json,trigger,cause_seqs_json,goal_id,state_before_json,state_after_json,impact_json
		FROM world_event WHERE world_id = ? AND seq > ? ORDER BY seq ASC LIMIT ?`, worldID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		event, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

// SaveProposal 写入作者提案，等待下一 Tick 执行。
func (s *Store) SaveProposal(ctx context.Context, p Proposal) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO proposal(id,world_id,actor_id,issuer,kind,target_id,args_json,facts_json,status,reason,base_seq,created_ms)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, p.ID, p.WorldID, p.ActorID, p.Issuer, p.Kind, p.TargetID,
		p.ArgsJSON, p.FactsJSON, p.Status, p.Reason, p.BaseSeq, p.CreatedMS)
	return err
}

// SetRuleEnabled 切换规则开关，供作者干预使用。
func (s *Store) SetRuleEnabled(ctx context.Context, worldID, ruleID string, enabled bool) error {
	result, err := s.db.ExecContext(ctx, `UPDATE rule SET enabled = ? WHERE world_id = ? AND id = ?`, boolInt(enabled), worldID, ruleID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrWorldNotFound
	}
	return nil
}

// Run 查询一次模拟运行。
func (s *Store) Run(ctx context.Context, worldID, runID string) (Run, error) {
	var run Run
	err := s.db.QueryRowContext(ctx, `SELECT id,world_id,status,mode,target_tick,completed_tick FROM sim_run WHERE world_id = ? AND id = ?`, worldID, runID).
		Scan(&run.ID, &run.WorldID, &run.Status, &run.Mode, &run.TargetTick, &run.CompletedTick)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrRunNotFound
	}
	return run, err
}

func (s *Store) Proposals(ctx context.Context, worldID, status string) ([]Proposal, error) {
	query := `SELECT id,world_id,actor_id,issuer,kind,target_id,args_json,facts_json,status,reason,base_seq,created_ms FROM proposal WHERE world_id = ?`
	args := []any{worldID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY created_ms DESC, id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Proposal{}
	for rows.Next() {
		var p Proposal
		if err := rows.Scan(&p.ID, &p.WorldID, &p.ActorID, &p.Issuer, &p.Kind, &p.TargetID, &p.ArgsJSON, &p.FactsJSON, &p.Status, &p.Reason, &p.BaseSeq, &p.CreatedMS); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
