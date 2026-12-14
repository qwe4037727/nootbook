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

// Store 是 V2 Demo 的独立 SQLite 存储。它不接触旧项目的 agent.db 或 projects.db。
type Store struct {
	db  *sql.DB
	log *slog.Logger
}

// Open 在数据目录下打开独立的 demo.db 并执行幂等建表。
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
		return nil, fmt.Errorf("v2: migrate schema: %w", err)
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO schema_migration(version, applied_ms) VALUES (1, ?)`, time.Now().UnixMilli()); err != nil {
		db.Close()
		return nil, fmt.Errorf("v2: record migration: %w", err)
	}
	return &Store{db: db, log: logger}, nil
}

func (s *Store) Close() error { return s.db.Close() }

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

// CreateWorld 以单一事务写入种子数据和一个 WorldCreated 事件。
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
			if _, err := tx.ExecContext(ctx, `INSERT INTO character_goal(id,world_id,owner_id,target_id,description,priority,progress_bp,deadline_tick,status) VALUES(?,?,?,?,?,?,?,?,?)`,
				goal.ID, w.ID, goal.OwnerID, goal.TargetID, goal.Description, goal.Priority, goal.ProgressBP, goal.DeadlineTick, goal.Status); err != nil {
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
			if _, err := tx.ExecContext(ctx, `INSERT INTO character_knowledge(id,world_id,owner_id,fact_key,claim,class,confidence_bp,source_memory_id,known_tick,revoked_tick) VALUES(?,?,?,?,?,?,?,?,?,?)`,
				know.ID, w.ID, know.OwnerID, know.FactKey, know.Claim, know.Class, know.ConfidenceBP, know.SourceMemoryID, know.KnownTick, know.RevokedTick); err != nil {
				return err
			}
		}
		payload := map[string]any{
			"worldId": w.ID, "seed": w.Seed, "entityCount": len(seed.Entities),
			"relationCount": len(seed.Relations), "ruleCount": len(seed.Rules),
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

func (s *Store) State(ctx context.Context, id string) (StateView, error) {
	w, err := s.GetWorld(ctx, id)
	if err != nil {
		return StateView{}, err
	}
	out := StateView{World: w, Stocks: []Stock{}}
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
	defer rows.Close()
	for rows.Next() {
		var stock Stock
		if err := rows.Scan(&stock.WorldID, &stock.EntityID, &stock.ResourceKey, &stock.Amount, &stock.Unit); err != nil {
			return StateView{}, err
		}
		out.Stocks = append(out.Stocks, stock)
	}
	return out, rows.Err()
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
	rows, err := s.db.QueryContext(ctx, `SELECT id,world_id,src_id,dst_id,kind,strength,note FROM relation WHERE world_id = ? ORDER BY id`, worldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Relation{}
	for rows.Next() {
		var rel Relation
		if err := rows.Scan(&rel.ID, &rel.WorldID, &rel.SrcID, &rel.DstID, &rel.Kind, &rel.Strength, &rel.Note); err != nil {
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

// CharacterView 把人物实体、私有档案与目标合并给前端展示。
type CharacterView struct {
	Entity  Entity           `json:"entity"`
	Profile CharacterProfile `json:"profile"`
	Goals   []Goal           `json:"goals"`
}

func (s *Store) ListCharacters(ctx context.Context, worldID string) ([]CharacterView, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,e.world_id,e.kind,e.name,e.location_id,e.status,e.attrs_json,p.persona,p.role,p.visibility
		FROM entity e JOIN character_profile p ON p.world_id = e.world_id AND p.entity_id = e.id
		WHERE e.world_id = ? ORDER BY e.id`, worldID)
	if err != nil {
		return nil, err
	}
	out := []CharacterView{}
	for rows.Next() {
		var item CharacterView
		var attrs string
		if err := rows.Scan(&item.Entity.ID, &item.Entity.WorldID, &item.Entity.Kind, &item.Entity.Name,
			&item.Entity.LocationID, &item.Entity.Status, &attrs,
			&item.Profile.Persona, &item.Profile.Role, &item.Profile.Visibility); err != nil {
			rows.Close()
			return nil, err
		}
		item.Entity.Attrs = decodeObject(attrs)
		item.Profile.EntityID = item.Entity.ID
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
	rows, err := s.db.QueryContext(ctx, `SELECT id,world_id,owner_id,target_id,description,priority,progress_bp,deadline_tick,status
		FROM character_goal WHERE world_id = ? AND owner_id = ? ORDER BY priority DESC, id`, worldID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Goal{}
	for rows.Next() {
		var g Goal
		if err := rows.Scan(&g.ID, &g.WorldID, &g.OwnerID, &g.TargetID, &g.Description, &g.Priority, &g.ProgressBP, &g.DeadlineTick, &g.Status); err != nil {
			return nil, err
		}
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

func scanEvent(row interface{ Scan(...any) error }) (Event, error) {
	var e Event
	var payload string
	err := row.Scan(&e.Seq, &e.WorldID, &e.TickNo, &e.Minute, &e.ActorID, &e.Kind, &e.Summary, &e.Class, &e.CauseSeq, &payload, &e.CreatedMS)
	e.Payload = decodeObject(payload)
	return e, err
}

func (s *Store) Events(ctx context.Context, worldID string, afterSeq int64, limit int) ([]Event, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT seq,world_id,tick_no,minute,actor_id,kind,summary,class,cause_seq,payload_json,created_ms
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
