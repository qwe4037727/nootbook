package v2

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"
)

var (
	ErrWorldChanged    = errors.New("v2: world head changed during simulation")
	ErrMissingIdemKey  = errors.New("v2: Idempotency-Key is required")
	ErrInvalidRunCount = errors.New("v2: run count must be between 1 and 30")
	ErrActorNotFound   = errors.New("v2: actor not found")
)

type stockKey struct {
	entity   string
	resource string
}

// SimState 是一次命令开始时读到的完整一致视图。
type SimState struct {
	World         World
	Entities      map[string]Entity
	Stocks        map[stockKey]Stock
	Rules         map[string]Rule
	Profiles      map[string]CharacterProfile
	Goals         map[string][]Goal
	Knowledge     map[string][]Knowledge
	ActorMemories map[string][]Memory
	Relations     []Relation
}

// Snapshot 在一次读阶段内装载全部领域数据，不在遍历中发起嵌套查询。
func (s *Store) Snapshot(ctx context.Context, worldID string) (SimState, error) {
	world, err := s.GetWorld(ctx, worldID)
	if err != nil {
		return SimState{}, err
	}
	out := SimState{
		World: world, Entities: map[string]Entity{}, Stocks: map[stockKey]Stock{},
		Rules: map[string]Rule{}, Profiles: map[string]CharacterProfile{},
		Goals: map[string][]Goal{}, Knowledge: map[string][]Knowledge{},
		ActorMemories: map[string][]Memory{}, Relations: []Relation{},
	}

	entities, err := s.ListEntities(ctx, worldID, "")
	if err != nil {
		return SimState{}, err
	}
	for _, e := range entities {
		out.Entities[e.ID] = e
	}
	stocks, err := s.db.QueryContext(ctx, `SELECT entity_id,resource_key,amount,unit FROM resource_stock WHERE world_id = ?`, worldID)
	if err != nil {
		return SimState{}, err
	}
	for stocks.Next() {
		var stock Stock
		if err := stocks.Scan(&stock.EntityID, &stock.ResourceKey, &stock.Amount, &stock.Unit); err != nil {
			stocks.Close()
			return SimState{}, err
		}
		stock.WorldID = worldID
		out.Stocks[stockKey{stock.EntityID, stock.ResourceKey}] = stock
	}
	if err := stocks.Err(); err != nil {
		stocks.Close()
		return SimState{}, err
	}
	stocks.Close()

	rules, err := s.ListRules(ctx, worldID)
	if err != nil {
		return SimState{}, err
	}
	for _, rule := range rules {
		out.Rules[rule.Opcode] = rule
	}
	profiles, err := s.db.QueryContext(ctx, `SELECT entity_id,persona,role,visibility FROM character_profile WHERE world_id = ?`, worldID)
	if err != nil {
		return SimState{}, err
	}
	for profiles.Next() {
		var p CharacterProfile
		if err := profiles.Scan(&p.EntityID, &p.Persona, &p.Role, &p.Visibility); err != nil {
			profiles.Close()
			return SimState{}, err
		}
		out.Profiles[p.EntityID] = p
	}
	if err := profiles.Err(); err != nil {
		profiles.Close()
		return SimState{}, err
	}
	profiles.Close()

	goals, err := s.db.QueryContext(ctx, `SELECT id,owner_id,target_id,description,priority,progress_bp,deadline_tick,status
		FROM character_goal WHERE world_id = ? ORDER BY priority DESC, id`, worldID)
	if err != nil {
		return SimState{}, err
	}
	for goals.Next() {
		var g Goal
		if err := goals.Scan(&g.ID, &g.OwnerID, &g.TargetID, &g.Description, &g.Priority, &g.ProgressBP, &g.DeadlineTick, &g.Status); err != nil {
			goals.Close()
			return SimState{}, err
		}
		g.WorldID = worldID
		out.Goals[g.OwnerID] = append(out.Goals[g.OwnerID], g)
	}
	if err := goals.Err(); err != nil {
		goals.Close()
		return SimState{}, err
	}
	goals.Close()

	knowledge, err := s.db.QueryContext(ctx, `SELECT id,owner_id,fact_key,claim,class,confidence_bp,source_memory_id,known_tick,revoked_tick
		FROM character_knowledge WHERE world_id = ? ORDER BY known_tick, id`, worldID)
	if err != nil {
		return SimState{}, err
	}
	for knowledge.Next() {
		var k Knowledge
		if err := knowledge.Scan(&k.ID, &k.OwnerID, &k.FactKey, &k.Claim, &k.Class, &k.ConfidenceBP, &k.SourceMemoryID, &k.KnownTick, &k.RevokedTick); err != nil {
			knowledge.Close()
			return SimState{}, err
		}
		k.WorldID = worldID
		out.Knowledge[k.OwnerID] = append(out.Knowledge[k.OwnerID], k)
	}
	if err := knowledge.Err(); err != nil {
		knowledge.Close()
		return SimState{}, err
	}
	knowledge.Close()

	memories, err := s.db.QueryContext(ctx, `SELECT id,owner_id,at_tick,summary,source_seq,salience_bp
		FROM character_memory WHERE world_id = ? ORDER BY at_tick DESC, id`, worldID)
	if err != nil {
		return SimState{}, err
	}
	for memories.Next() {
		var mem Memory
		if err := memories.Scan(&mem.ID, &mem.OwnerID, &mem.AtTick, &mem.Summary, &mem.SourceSeq, &mem.SalienceBP); err != nil {
			memories.Close()
			return SimState{}, err
		}
		mem.WorldID = worldID
		out.ActorMemories[mem.OwnerID] = append(out.ActorMemories[mem.OwnerID], mem)
	}
	if err := memories.Err(); err != nil {
		memories.Close()
		return SimState{}, err
	}
	memories.Close()

	out.Relations, err = s.ListRelations(ctx, worldID)
	return out, err
}

func configInt(rule Rule, key string, fallback int64) int64 {
	if rule.Config == nil {
		return fallback
	}
	value, ok := rule.Config[key]
	if !ok {
		return fallback
	}
	switch v := value.(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return fallback
}

func configString(rule Rule, key, fallback string) string {
	if rule.Config == nil {
		return fallback
	}
	if value, ok := rule.Config[key].(string); ok && value != "" {
		return value
	}
	return fallback
}

func entityPopulation(e Entity) int64 {
	return configInt(Rule{Config: e.Attrs}, "population", 0)
}

func (st *SimState) amount(entityID, resource string) int64 {
	return st.Stocks[stockKey{entityID, resource}].Amount
}

func (st *SimState) setAmount(entityID, resource string, value int64) {
	key := stockKey{entityID, resource}
	stock := st.Stocks[key]
	stock.Amount = value
	st.Stocks[key] = stock
}

func (st *SimState) hasFact(actorID, factKey string, tick int64) bool {
	for _, k := range st.Knowledge[actorID] {
		if k.FactKey != factKey {
			continue
		}
		if k.KnownTick > tick {
			continue
		}
		if k.RevokedTick != 0 && k.RevokedTick <= tick {
			continue
		}
		return true
	}
	return false
}

func (st *SimState) hasRelation(src, dst, kind string) bool {
	for _, rel := range st.Relations {
		if rel.SrcID == src && rel.DstID == dst && rel.Kind == kind {
			return true
		}
	}
	return false
}

type eventSpec struct {
	TickNo   int64
	ActorID  string
	Kind     string
	Summary  string
	Class    string
	CauseIdx int
	Payload  map[string]any
	Seq      int64
}

type stockChange struct {
	EntityID string
	Resource string
	Before   int64
	After    int64
}

type memoryAdd struct {
	ID        string
	OwnerID   string
	AtTick    int64
	Summary   string
	SourceSeq int64
	Salience  int64
}

type knowledgeAdd struct {
	ID             string
	OwnerID        string
	FactKey        string
	Claim          string
	Class          string
	ConfidenceBP   int64
	SourceMemoryID string
	KnownTick      int64
}

type proposalRecord struct {
	ID        string
	ActorID   string
	Issuer    string
	Kind      string
	TargetID  string
	Args      map[string]any
	Facts     []string
	Status    string
	Reason    string
	BaseSeq   int64
	CreatedMS int64
}

// candidate 是规则或模型产生的行动候选，尚未被授权执行。
type candidate struct {
	ActorID    string         `json:"actorId"`
	Issuer     string         `json:"issuer"`
	Kind       string         `json:"kind"`
	TargetID   string         `json:"targetId"`
	Args       map[string]any `json:"args"`
	Facts      []string       `json:"facts"`
	Level      int            `json:"level"`
	ProposalID string         `json:"proposalId,omitempty"`
}

// Engine 编排日 Tick、规则、提案校验与事件提交。
type Engine struct {
	store            *Store
	log              *slog.Logger
	nextID           func() string
	provider         DecisionProvider
	modelCallsPerRun int
}

func NewEngine(store *Store, logger *slog.Logger) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	return &Engine{store: store, log: logger, nextID: newV2ID, modelCallsPerRun: 1}
}

// SetProvider 注册可选模型决策器；未设置时全部由 L0/L1 驱动。
func (e *Engine) SetProvider(provider DecisionProvider) {
	e.provider = provider
}

// ActorView 供前端检查人物决策依据。
func (e *Engine) ActorView(ctx context.Context, worldID, actorID string) (ActorView, error) {
	state, err := e.store.Snapshot(ctx, worldID)
	if err != nil {
		return ActorView{}, err
	}
	if _, ok := state.Profiles[actorID]; !ok {
		return ActorView{}, ErrActorNotFound
	}
	return e.buildActorView(&state, actorID, state.World.TickNo), nil
}

func newV2ID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// RunCommand 是一次单步或批量推进命令。
type RunCommand struct {
	WorldID        string
	Principal      string
	IdempotencyKey string
	Mode           string
	Count          int
	Issuer         string
}

// RunResult 是命令回执。
type RunResult struct {
	RunID    string `json:"runId"`
	FromTick int64  `json:"fromTick"`
	ToTick   int64  `json:"toTick"`
	FromSeq  int64  `json:"fromSeq"`
	ToSeq    int64  `json:"toSeq"`
	Executed int    `json:"executed"`
	Rejected int    `json:"rejected"`
	Degraded bool   `json:"degraded"`
	Status   string `json:"status"`
}

// Receipt 查询已有幂等回执。
func (s *Store) Receipt(ctx context.Context, principal, key string) (Receipt, error) {
	var out Receipt
	err := s.db.QueryRowContext(ctx, `SELECT principal,idem_key,first_seq,last_seq,result_json FROM command_receipt WHERE principal = ? AND idem_key = ?`, principal, key).
		Scan(&out.Principal, &out.Key, &out.FirstSeq, &out.LastSeq, &out.ResultJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, nil
	}
	return out, err
}

func (e *Engine) Run(ctx context.Context, cmd RunCommand) (RunResult, error) {
	if cmd.IdempotencyKey == "" {
		return RunResult{}, ErrMissingIdemKey
	}
	principal := cmd.Principal
	if principal == "" {
		principal = "operator"
	}
	receipt, err := e.store.Receipt(ctx, principal, cmd.IdempotencyKey)
	if err != nil {
		return RunResult{}, err
	}
	if receipt.Key != "" {
		var result RunResult
		if err := json.Unmarshal([]byte(receipt.ResultJSON), &result); err != nil {
			return RunResult{}, err
		}
		return result, nil
	}
	if cmd.Mode != "step" && cmd.Mode != "batch" {
		cmd.Mode = "step"
	}
	if cmd.Count <= 0 || cmd.Count > 30 {
		return RunResult{}, ErrInvalidRunCount
	}
	issuer := cmd.Issuer
	if issuer == "" {
		issuer = "operator"
	}

	state, err := e.store.Snapshot(ctx, cmd.WorldID)
	if err != nil {
		return RunResult{}, err
	}
	fromTick, fromSeq := state.World.TickNo, state.World.HeadSeq
	events := []eventSpec{}
	changes := map[stockKey]stockChange{}
	memories := []memoryAdd{}
	knowledge := []knowledgeAdd{}
	proposals := []proposalRecord{}
	executed, rejected := 0, 0
	degraded := false
	modelCalls := 0

	for i := 0; i < cmd.Count; i++ {
		tickNo := fromTick + int64(i) + 1
		settlementEvents, err := settleDay(&state, tickNo, len(events))
		if err != nil {
			return RunResult{}, err
		}
		for idx := range settlementEvents {
			settlementEvents[idx].Seq = fromSeq + int64(len(events)+idx) + 1
		}
		for _, ev := range settlementEvents {
			for key, change := range e.changedStocks(ev) {
				changes[key] = change
			}
		}
		events = append(events, settlementEvents...)

		alertIdx := -1
		for idx, ev := range events {
			if ev.Kind == "FoodShortageAlert" && ev.TickNo == tickNo {
				alertIdx = idx
			}
		}
		cands := decideL1(&state, tickNo, issuer)
		for _, ready := range e.readyProposals(ctx, cmd.WorldID) {
			cands = append(cands, candidate{
				ActorID: ready.ActorID, Issuer: ready.Issuer, Kind: ready.Kind, TargetID: ready.TargetID,
				Args: decodeObject(ready.ArgsJSON), Facts: decodeStringSlice(ready.FactsJSON), Level: 2,
				ProposalID: ready.ID,
			})
		}
		if e.provider != nil && modelCalls < e.modelCallsPerRun {
			modelCalls++
			view := e.buildActorView(&state, "char_han_jin", tickNo)
			cand, err := e.provider.Decide(ctx, view)
			if err != nil {
				degraded = true
				events = append(events, eventSpec{
					TickNo: tickNo, ActorID: "char_han_jin", Kind: "AgentDegraded", Class: "Canon",
					Summary:  "模型决策失败，降级为 L1 规则",
					CauseIdx: -1, Payload: map[string]any{"reason": err.Error()},
				})
			} else {
				replaced := false
				for idx := range cands {
					if cands[idx].ActorID == "char_han_jin" {
						cands[idx] = cand
						replaced = true
						break
					}
				}
				if !replaced {
					cands = append(cands, cand)
				}
			}
		}
		for _, cand := range cands {
			result := validateCandidate(&state, cand, tickNo, alertIdx)
			proposalID := cand.ProposalID
			if proposalID == "" {
				proposalID = "prop_" + e.nextID() + "_" + cand.ActorID
			}
			record := proposalRecord{
				ID: proposalID, ActorID: cand.ActorID, Issuer: cand.Issuer,
				Kind: cand.Kind, TargetID: cand.TargetID, Args: cand.Args, Facts: cand.Facts,
				Status: "rejected", Reason: result.reason, BaseSeq: fromSeq + int64(len(events)), CreatedMS: time.Now().UnixMilli(),
			}
			if result.ok {
				record.Status = "executed"
				executed++
				for key, change := range result.changes {
					changes[key] = change
				}
				events = append(events, result.event)
				e.recordObservers(&state, &events, result.event, &memories, &knowledge)
			} else {
				rejected++
				events = append(events, eventSpec{
					TickNo: tickNo, ActorID: cand.ActorID, Kind: "ActionRejected",
					Summary: fmt.Sprintf("%s 被拒绝：%s", cand.Kind, result.reason), Class: "Canon",
					CauseIdx: -1, Payload: map[string]any{"kind": cand.Kind, "reason": result.reason, "level": cand.Level},
				})
			}
			proposals = append(proposals, record)
		}
	}

	for idx := range events {
		events[idx].Seq = fromSeq + int64(idx) + 1
		if events[idx].CauseIdx >= 0 && events[idx].CauseIdx < len(events) {
			events[idx].Payload["causeSeq"] = events[events[idx].CauseIdx].Seq
		}
		delete(events[idx].Payload, "_causeIndex")
	}
	toSeq := fromSeq + int64(len(events))
	toTick := fromTick + int64(cmd.Count)
	runID := "run_" + e.nextID()
	result := RunResult{
		RunID: runID, FromTick: fromTick, ToTick: toTick, FromSeq: fromSeq, ToSeq: toSeq,
		Executed: executed, Rejected: rejected, Degraded: degraded, Status: "completed",
	}
	receiptJSON := mustJSON(result)

	err = e.store.withTx(ctx, func(tx *sql.Tx) error {
		var head int64
		if err := tx.QueryRowContext(ctx, `SELECT head_seq FROM world WHERE id = ?`, cmd.WorldID).Scan(&head); err != nil {
			return err
		}
		if head != fromSeq {
			return ErrWorldChanged
		}
		now := time.Now().UnixMilli()
		for _, ev := range events {
			if _, err := tx.ExecContext(ctx, `INSERT INTO world_event(seq,world_id,tick_no,minute,actor_id,kind,summary,class,cause_seq,payload_json,created_ms)
				VALUES(?,?,?,?,?,?,?,?,?,?,?)`, ev.Seq, cmd.WorldID, ev.TickNo, 1440, ev.ActorID, ev.Kind, ev.Summary,
				ev.Class, int64FromPayload(ev.Payload, "causeSeq"), mustJSON(ev.Payload), now); err != nil {
				return err
			}
		}
		for _, change := range changes {
			if _, err := tx.ExecContext(ctx, `UPDATE resource_stock SET amount = ? WHERE world_id = ? AND entity_id = ? AND resource_key = ?`,
				change.After, cmd.WorldID, change.EntityID, change.Resource); err != nil {
				return err
			}
		}
		for _, mem := range memories {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO character_memory(id,world_id,owner_id,at_tick,summary,source_seq,salience_bp) VALUES(?,?,?,?,?,?,?)`,
				mem.ID, cmd.WorldID, mem.OwnerID, mem.AtTick, mem.Summary, mem.SourceSeq, mem.Salience); err != nil {
				return err
			}
		}
		for _, know := range knowledge {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO character_knowledge(id,world_id,owner_id,fact_key,claim,class,confidence_bp,source_memory_id,known_tick,revoked_tick) VALUES(?,?,?,?,?,?,?,?,?,?)`,
				know.ID, cmd.WorldID, know.OwnerID, know.FactKey, know.Claim, know.Class, know.ConfidenceBP, know.SourceMemoryID, know.KnownTick, 0); err != nil {
				return err
			}
		}
		for _, p := range proposals {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO proposal(id,world_id,actor_id,issuer,kind,target_id,args_json,facts_json,status,reason,base_seq,created_ms) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
				p.ID, cmd.WorldID, p.ActorID, p.Issuer, p.Kind, p.TargetID, mustJSON(p.Args), mustJSON(p.Facts), p.Status, p.Reason, p.BaseSeq, p.CreatedMS); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sim_run(id,world_id,status,mode,target_tick,completed_tick) VALUES(?,?,?,?,?,?)`,
			runID, cmd.WorldID, result.Status, cmd.Mode, toTick, toTick); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO command_receipt(principal,idem_key,first_seq,last_seq,result_json) VALUES(?,?,?,?,?)`,
			principal, cmd.IdempotencyKey, fromSeq+1, toSeq, receiptJSON); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE world SET tick_no = ?, head_seq = ? WHERE id = ?`, toTick, toSeq, cmd.WorldID)
		return err
	})
	if err != nil {
		return RunResult{}, err
	}
	return result, nil
}

func decodeStringSlice(raw string) []string {
	out := []string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

func (e *Engine) readyProposals(ctx context.Context, worldID string) []Proposal {
	items, err := e.store.Proposals(ctx, worldID, "ready")
	if err != nil {
		e.log.Error("v2 load ready proposals", "err", err)
		return nil
	}
	return items
}

func int64FromPayload(payload map[string]any, key string) int64 {
	if value, ok := payload[key]; ok {
		switch v := value.(type) {
		case int64:
			return v
		case float64:
			return int64(v)
		case int:
			return int64(v)
		}
	}
	return 0
}

func (e *Engine) changedStocks(ev eventSpec) map[stockKey]stockChange {
	out := map[stockKey]stockChange{}
	if ev.Kind != "ResourceChanged" {
		return out
	}
	entityID, _ := ev.Payload["entityId"].(string)
	resource, _ := ev.Payload["resourceKey"].(string)
	before := int64FromPayload(ev.Payload, "before")
	after := int64FromPayload(ev.Payload, "after")
	out[stockKey{entityID, resource}] = stockChange{EntityID: entityID, Resource: resource, Before: before, After: after}
	return out
}

func (e *Engine) recordObservers(state *SimState, events *[]eventSpec, cause eventSpec, memories *[]memoryAdd, knowledge *[]knowledgeAdd) {
	if cause.ActorID == "" {
		return
	}
	location := ""
	if actor, ok := state.Entities[cause.ActorID]; ok {
		location = actor.LocationID
	}
	if location == "" {
		return
	}
	ids := []string{}
	for id, entity := range state.Entities {
		if entity.Kind == "character" && entity.LocationID == location && id != cause.ActorID {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		memID := "mem_" + fmt.Sprint(cause.Seq) + "_" + id
		*memories = append(*memories, memoryAdd{
			ID: memID, OwnerID: id, AtTick: cause.TickNo,
			Summary: "目击：" + cause.Summary, SourceSeq: cause.Seq, Salience: 70,
		})
		if cause.Kind == "AidRequested" {
			*knowledge = append(*knowledge, knowledgeAdd{
				ID: "know_" + fmt.Sprint(cause.Seq) + "_" + id, OwnerID: id,
				FactKey: fmt.Sprintf("aid_requested_%d", cause.Seq), Claim: cause.Summary,
				Class: "Observed", ConfidenceBP: 9000, SourceMemoryID: memID, KnownTick: cause.TickNo,
			})
		}
	}
	_ = events
}
