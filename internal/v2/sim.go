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

// SimState 是一次命令开始时读到的完整一致视图（含 V2.1 的持续演化状态）。
type SimState struct {
	World         World
	Env           Environment
	Entities      map[string]Entity
	Stocks        map[stockKey]Stock
	Changes       map[stockKey]stockChange
	Rules         map[string]Rule
	Profiles      map[string]CharacterProfile
	Goals         map[string][]Goal
	Knowledge     map[string][]Knowledge
	ActorMemories map[string][]Memory
	Relations     []Relation
	Cities        map[string]*CityState
	Characters    map[string]*CharacterState
	Actions       map[string]*CharacterAction
	Factions      map[string]*FactionState
	Metrics       WorldMetrics
	Decisions     map[string]DecisionRecord
	Effects       map[string]ActiveEffect
	Social        map[string]SocialInteraction
}

// Snapshot 在一次读阶段内装载全部领域数据，不在遍历中发起嵌套查询。
func (s *Store) Snapshot(ctx context.Context, worldID string) (SimState, error) {
	world, err := s.GetWorld(ctx, worldID)
	if err != nil {
		return SimState{}, err
	}
	out := SimState{
		World: world, Entities: map[string]Entity{}, Stocks: map[stockKey]Stock{},
		Changes: map[stockKey]stockChange{}, Rules: map[string]Rule{}, Profiles: map[string]CharacterProfile{},
		Goals: map[string][]Goal{}, Knowledge: map[string][]Knowledge{},
		ActorMemories: map[string][]Memory{}, Relations: []Relation{},
		Cities: map[string]*CityState{}, Characters: map[string]*CharacterState{},
		Actions: map[string]*CharacterAction{}, Factions: map[string]*FactionState{},
		Decisions: map[string]DecisionRecord{}, Effects: map[string]ActiveEffect{}, Social: map[string]SocialInteraction{},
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

	goals, err := s.db.QueryContext(ctx, `SELECT id,owner_id,target_id,description,priority,progress_bp,deadline_tick,status,
		kind,created_tick,updated_tick,reason,source_seq,completion_json,failure_json
		FROM character_goal WHERE world_id = ? ORDER BY priority DESC, id`, worldID)
	if err != nil {
		return SimState{}, err
	}
	for goals.Next() {
		var g Goal
		if err := goals.Scan(&g.ID, &g.OwnerID, &g.TargetID, &g.Description, &g.Priority, &g.ProgressBP, &g.DeadlineTick, &g.Status,
			&g.Kind, &g.CreatedTick, &g.UpdatedTick, &g.Reason, &g.SourceSeq, &g.CompletionJSON, &g.FailureJSON); err != nil {
			goals.Close()
			return SimState{}, err
		}
		g.WorldID = worldID
		g.CompletionChecks = decodeObject(g.CompletionJSON)
		g.FailureChecks = decodeObject(g.FailureJSON)
		out.Goals[g.OwnerID] = append(out.Goals[g.OwnerID], g)
	}
	if err := goals.Err(); err != nil {
		goals.Close()
		return SimState{}, err
	}
	goals.Close()

	knowledge, err := s.db.QueryContext(ctx, `SELECT id,owner_id,fact_key,claim,class,confidence_bp,source_memory_id,known_tick,revoked_tick,last_checked_tick,expires_tick
		FROM character_knowledge WHERE world_id = ? ORDER BY known_tick, id`, worldID)
	if err != nil {
		return SimState{}, err
	}
	for knowledge.Next() {
		var k Knowledge
		if err := knowledge.Scan(&k.ID, &k.OwnerID, &k.FactKey, &k.Claim, &k.Class, &k.ConfidenceBP, &k.SourceMemoryID, &k.KnownTick, &k.RevokedTick, &k.LastCheckedTick, &k.ExpiresTick); err != nil {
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
	if err != nil {
		return SimState{}, err
	}
	if err := s.loadDynamicsSnapshot(ctx, &out); err != nil {
		return SimState{}, err
	}
	return out, nil
}

func (s *Store) loadDynamicsSnapshot(ctx context.Context, out *SimState) error {
	worldID := out.World.ID
	// environment
	err := s.db.QueryRowContext(ctx, `SELECT day_index,season,drought_bp,rainfall_bp,weather,last_reported_drought_bp,updated_tick FROM world_env WHERE world_id = ?`, worldID).
		Scan(&out.Env.DayIndex, &out.Env.Season, &out.Env.DroughtBP, &out.Env.RainfallBP, &out.Env.Weather, &out.Env.LastReportedDroughtBP, &out.Env.UpdatedTick)
	if errors.Is(err, sql.ErrNoRows) {
		out.Env = initEnvironment(out.Rules["DROUGHT_EFFECT"])
		out.Env.DayIndex = out.World.TickNo
	} else if err != nil {
		return err
	}
	out.Env.WorldID = worldID
	if out.Env.Season == "" {
		out.Env.Season = "spring"
	}

	// cities
	rows, err := s.db.QueryContext(ctx, `SELECT entity_id,population,initial_population,stability_bp,order_bp,productivity_bp,
		crisis_level,crisis_started_tick,crisis_good_days,crisis_worse_days,decline_days,status,unmet_grain,unmet_water,
		last_grain_prod,last_grain_cons,last_water_prod,last_water_cons,last_charcoal_prod,last_charcoal_cons,
		birth_acc,death_acc,rationing_until_tick,rationing_reduction_bp,boost_until_tick,boost_bp,updated_tick
		FROM city_state WHERE world_id = ?`, worldID)
	if err != nil {
		return err
	}
	for rows.Next() {
		cs := &CityState{WorldID: worldID}
		if err := rows.Scan(&cs.EntityID, &cs.Population, &cs.InitialPopulation, &cs.StabilityBP, &cs.OrderBP, &cs.ProductivityBP,
			&cs.CrisisLevel, &cs.CrisisStartedTick, &cs.CrisisGoodDays, &cs.CrisisWorseDays, &cs.DeclineDays, &cs.Status, &cs.UnmetGrain, &cs.UnmetWater,
			&cs.LastGrainProd, &cs.LastGrainCons, &cs.LastWaterProd, &cs.LastWaterCons, &cs.LastCharcoalProd, &cs.LastCharcoalCons,
			&cs.BirthAcc, &cs.DeathAcc, &cs.RationingUntilTick, &cs.RationingReduction, &cs.BoostUntilTick, &cs.BoostBP, &cs.UpdatedTick); err != nil {
			rows.Close()
			return err
		}
		out.Cities[cs.EntityID] = cs
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, e := range out.Entities {
		if e.Kind != "city" {
			continue
		}
		if _, ok := out.Cities[e.ID]; !ok {
			pop := entityPopulation(e)
			out.Cities[e.ID] = &CityState{
				WorldID: worldID, EntityID: e.ID, Population: pop, InitialPopulation: pop,
				StabilityBP: 7000, OrderBP: 7500, ProductivityBP: 10000, Status: "active",
			}
		}
	}

	// characters
	rows, err = s.db.QueryContext(ctx, `SELECT entity_id,status,location_id,cooldown_until,last_action_tick,last_action_kind,
		last_failure_reason,consecutive_failures,current_action_id,strategy_json,model_last_tick,updated_tick,
		last_goal_tick,last_failure_tick,traits_json,needs_json FROM character_state WHERE world_id = ?`, worldID)
	if err != nil {
		return err
	}
	for rows.Next() {
		cs := &CharacterState{WorldID: worldID}
		if err := rows.Scan(&cs.EntityID, &cs.Status, &cs.LocationID, &cs.CooldownUntil, &cs.LastActionTick, &cs.LastActionKind,
			&cs.LastFailureReason, &cs.ConsecutiveFailures, &cs.CurrentActionID, &cs.StrategyJSON, &cs.ModelLastTick, &cs.UpdatedTick,
			&cs.LastGoalTick, &cs.LastFailureTick, &cs.TraitsJSON, &cs.NeedsJSON); err != nil {
			rows.Close()
			return err
		}
		cs.Traits = normalizeTraits(decodeObject(cs.TraitsJSON))
		cs.Needs = normalizeNeeds(decodeObject(cs.NeedsJSON))
		out.Characters[cs.EntityID] = cs
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for id, p := range out.Profiles {
		if _, ok := out.Characters[id]; !ok {
			loc := ""
			if e, ok := out.Entities[id]; ok {
				loc = e.LocationID
			}
			cs := &CharacterState{WorldID: worldID, EntityID: id, Status: "active", LocationID: loc, StrategyJSON: "{}"}
			cs.Traits = defaultTraits()
			cs.Needs = defaultNeeds()
			out.Characters[id] = cs
		} else if out.Characters[id].LocationID == "" {
			if e, ok := out.Entities[id]; ok {
				out.Characters[id].LocationID = e.LocationID
			}
		}
		_ = p
	}

	// factions
	rows, err = s.db.QueryContext(ctx, `SELECT entity_id,status,last_action_tick,strategy_json,updated_tick FROM faction_state WHERE world_id = ?`, worldID)
	if err != nil {
		return err
	}
	for rows.Next() {
		fs := &FactionState{WorldID: worldID}
		if err := rows.Scan(&fs.EntityID, &fs.Status, &fs.LastActionTick, &fs.StrategyJSON, &fs.UpdatedTick); err != nil {
			rows.Close()
			return err
		}
		out.Factions[fs.EntityID] = fs
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for id, e := range out.Entities {
		if e.Kind != "faction" {
			continue
		}
		if _, ok := out.Factions[id]; !ok {
			out.Factions[id] = &FactionState{WorldID: worldID, EntityID: id, Status: "active", StrategyJSON: "{}"}
		}
	}

	// active actions
	rows, err = s.db.QueryContext(ctx, `SELECT id,actor_id,kind,target_id,args_json,status,progress_bp,started_tick,due_tick,completed_tick,result_json,reason,source_seq,decision_id
		FROM character_action WHERE world_id = ? AND status = 'active' ORDER BY id`, worldID)
	if err != nil {
		return err
	}
	for rows.Next() {
		act := &CharacterAction{WorldID: worldID}
		if err := rows.Scan(&act.ID, &act.ActorID, &act.Kind, &act.TargetID, &act.ArgsJSON, &act.Status, &act.ProgressBP,
			&act.StartedTick, &act.DueTick, &act.CompletedTick, &act.ResultJSON, &act.Reason, &act.SourceSeq, &act.DecisionID); err != nil {
			rows.Close()
			return err
		}
		out.Actions[act.ID] = act
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	// V2.2 explainability and persistent effects
	rows, err = s.db.QueryContext(ctx, `SELECT id,actor_id,tick_no,chosen,waited,reason,needs_json,candidates_json,facts_json,goal_ids_json,result_json,cause_seq,created_ms
		FROM character_decision WHERE world_id = ? ORDER BY tick_no, id`, worldID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var rec DecisionRecord
		var needsJSON, candidatesJSON, factsJSON, goalsJSON, resultJSON string
		if err := rows.Scan(&rec.ID, &rec.ActorID, &rec.TickNo, &rec.Chosen, &rec.Waited, &rec.Reason,
			&needsJSON, &candidatesJSON, &factsJSON, &goalsJSON, &resultJSON, &rec.CauseSeq, &rec.CreatedMS); err != nil {
			rows.Close()
			return err
		}
		rec.WorldID = worldID
		_ = json.Unmarshal([]byte(needsJSON), &rec.Needs)
		_ = json.Unmarshal([]byte(candidatesJSON), &rec.Candidates)
		_ = json.Unmarshal([]byte(factsJSON), &rec.Facts)
		_ = json.Unmarshal([]byte(goalsJSON), &rec.GoalIDs)
		_ = json.Unmarshal([]byte(resultJSON), &rec.Result)
		out.Decisions[rec.ID] = rec
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx, `SELECT id,source_seq,kind,target_id,magnitude_bp,start_tick,until_tick,last_applied_tick,status,payload_json
		FROM active_effect WHERE world_id = ? ORDER BY id`, worldID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var eff ActiveEffect
		var payloadJSON string
		if err := rows.Scan(&eff.ID, &eff.SourceSeq, &eff.Kind, &eff.TargetID, &eff.MagnitudeBP,
			&eff.StartTick, &eff.UntilTick, &eff.LastAppliedTick, &eff.Status, &payloadJSON); err != nil {
			rows.Close()
			return err
		}
		eff.WorldID = worldID
		eff.Payload = decodeObject(payloadJSON)
		out.Effects[eff.ID] = eff
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx, `SELECT id,tick_no,src_id,dst_id,kind,motive,outcome,result_json,source_seq
		FROM social_interaction WHERE world_id = ? ORDER BY tick_no, id`, worldID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var si SocialInteraction
		var resultJSON string
		if err := rows.Scan(&si.ID, &si.TickNo, &si.SrcID, &si.DstID, &si.Kind, &si.Motive, &si.Outcome, &resultJSON, &si.SourceSeq); err != nil {
			rows.Close()
			return err
		}
		si.WorldID = worldID
		si.Result = decodeObject(resultJSON)
		out.Social[si.ID] = si
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	// metrics
	metrics := WorldMetrics{
		WorldID: worldID, Produced: map[string]int64{}, Consumed: map[string]int64{},
		Spoiled: map[string]int64{}, Imported: map[string]int64{}, Exported: map[string]int64{},
		Special: map[string]int64{}, Unmet: map[string]int64{}, Prices: map[string]int64{},
	}
	var producedJSON, consumedJSON, spoiledJSON, importedJSON, exportedJSON, specialJSON, unmetJSON, pricesJSON string
	err = s.db.QueryRowContext(ctx, `SELECT produced_json,consumed_json,spoiled_json,imported_json,exported_json,special_json,unmet_json,prices_json,trades,migrations,actions_total,actions_succeeded,actions_failed,relation_changes,crises_started,crises_resolved,effective_events,updated_tick FROM world_metrics WHERE world_id = ?`, worldID).
		Scan(&producedJSON, &consumedJSON, &spoiledJSON, &importedJSON, &exportedJSON, &specialJSON, &unmetJSON, &pricesJSON, &metrics.Trades, &metrics.Migrations, &metrics.ActionsTotal, &metrics.ActionsSucceeded,
			&metrics.ActionsFailed, &metrics.RelationChanges, &metrics.CrisesStarted, &metrics.CrisesResolved, &metrics.EffectiveEvents, &metrics.UpdatedTick)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		_ = json.Unmarshal([]byte(producedJSON), &metrics.Produced)
		_ = json.Unmarshal([]byte(consumedJSON), &metrics.Consumed)
		_ = json.Unmarshal([]byte(spoiledJSON), &metrics.Spoiled)
		_ = json.Unmarshal([]byte(importedJSON), &metrics.Imported)
		_ = json.Unmarshal([]byte(exportedJSON), &metrics.Exported)
		_ = json.Unmarshal([]byte(specialJSON), &metrics.Special)
		_ = json.Unmarshal([]byte(unmetJSON), &metrics.Unmet)
		_ = json.Unmarshal([]byte(pricesJSON), &metrics.Prices)
		if metrics.Produced == nil {
			metrics.Produced = map[string]int64{}
		}
		if metrics.Consumed == nil {
			metrics.Consumed = map[string]int64{}
		}
		if metrics.Spoiled == nil {
			metrics.Spoiled = map[string]int64{}
		}
		if metrics.Unmet == nil {
			metrics.Unmet = map[string]int64{}
		}
		if metrics.Prices == nil {
			metrics.Prices = map[string]int64{}
		}
		if metrics.Imported == nil {
			metrics.Imported = map[string]int64{}
		}
		if metrics.Exported == nil {
			metrics.Exported = map[string]int64{}
		}
		if metrics.Special == nil {
			metrics.Special = map[string]int64{}
		}
	}
	out.Metrics = metrics

	// 修复状态：若 character_state 声明的当前行动不在 active 集合里，清空悬挂引用
	for _, cs := range out.Characters {
		if cs.CurrentActionID != "" {
			if _, ok := out.Actions[cs.CurrentActionID]; !ok {
				cs.CurrentActionID = ""
			}
		}
	}
	return nil
}

func configInt(rule Rule, key string, fallback int64) int64 {
	if rule.Config == nil {
		return fallback
	}
	value, ok := rule.Config[key]
	if !ok {
		return fallback
	}
	return anyInt(value, fallback)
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

// adjust 修改库存并写入本次运行的变更账本（Before 始终是运行开始时的值）。
func (st *SimState) adjust(entityID, resource string, delta int64, unit string) int64 {
	key := stockKey{entityID, resource}
	cur := st.Stocks[key]
	before := cur.Amount
	after := before + delta
	if after < 0 {
		after = 0
	}
	applied := after - before
	if applied == 0 {
		return 0
	}
	if cur.EntityID == "" {
		cur.EntityID = entityID
		cur.ResourceKey = resource
		cur.WorldID = st.World.ID
		if cur.Unit == "" {
			cur.Unit = unit
		}
	}
	cur.Amount = after
	st.Stocks[key] = cur
	change, ok := st.Changes[key]
	if !ok {
		change = stockChange{EntityID: entityID, Resource: resource, Before: before}
	}
	change.After = after
	st.Changes[key] = change
	return applied
}

func (st *SimState) setAmount(entityID, resource string, value int64) {
	cur := st.amount(entityID, resource)
	if value > cur {
		st.adjust(entityID, resource, value-cur, "")
	} else if value < cur {
		st.adjust(entityID, resource, value-cur, "")
	}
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
		if k.ExpiresTick > 0 && k.ExpiresTick <= tick {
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
	TickNo       int64
	ActorID      string
	Kind         string
	Summary      string
	Class        string
	Level        string
	Participants []string
	LocationID   string
	Related      []string
	Trigger      string
	CauseIdx     int
	CauseSeqs    []int64
	GoalID       string
	StateBefore  map[string]any
	StateAfter   map[string]any
	Impact       map[string]any
	Payload      map[string]any
	Seq          int64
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
	SourceIdx int
	Salience  int64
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
	Utility    int64          `json:"utility,omitempty"`
	Reason     string         `json:"reason,omitempty"`
	GoalID     string         `json:"goalId,omitempty"`
	DecisionID string         `json:"decisionId,omitempty"`
}

type pendingCandidate struct {
	cand     candidate
	explicit bool
	strategy string
	choice   *actorChoice
}

// dayRun 收集一天的结算副作用，并按日合并到整次 Run 的事件/持久化列表。
type dayRun struct {
	st            *SimState
	tick          int64
	dailyIdx      int
	events        []eventSpec
	memories      []memoryAdd
	knowledge     []Knowledge
	proposals     []proposalRecord
	actionLog     map[string]*CharacterAction
	actionSeq     int
	relationDirty map[string]bool
	goalDirty     map[string]bool
	decisions     []DecisionRecord
	effects       []ActiveEffect
	social        []SocialInteraction
}

func (d *dayRun) emit(ev eventSpec) int {
	ev.TickNo = d.tick
	if ev.Payload == nil {
		ev.Payload = map[string]any{}
	}
	d.events = append(d.events, ev)
	return len(d.events) - 1
}

func (d *dayRun) memory(ownerID, summary string, salience int64, causeIdx int) {
	id := fmt.Sprintf("mem_%d_%d_%s", d.tick, len(d.memories)+1, ownerID)
	d.memories = append(d.memories, memoryAdd{
		ID: id, OwnerID: ownerID, AtTick: d.tick, Summary: summary, SourceIdx: causeIdx, Salience: salience,
	})
}

func (d *dayRun) recordAction(act *CharacterAction) {
	if act == nil {
		return
	}
	if d.actionLog == nil {
		d.actionLog = map[string]*CharacterAction{}
	}
	d.actionLog[act.ID] = act
}

func (d *dayRun) newCompletedAction(actorID, kind, targetID string, args, result map[string]any) *CharacterAction {
	act := &CharacterAction{
		ID: fmt.Sprintf("act_%d_%d_%s", d.tick, d.actionSeq, actorID), WorldID: d.st.World.ID,
		ActorID: actorID, Kind: kind, TargetID: targetID, ArgsJSON: mustJSON(args),
		Status: "completed", ProgressBP: 100, StartedTick: d.tick, DueTick: d.tick, CompletedTick: d.tick,
		ResultJSON: mustJSON(result),
	}
	d.actionSeq++
	d.recordAction(act)
	return act
}

func (d *dayRun) newActiveAction(actorID, kind, targetID string, args map[string]any, startedTick, dueTick int64) *CharacterAction {
	act := &CharacterAction{
		ID: fmt.Sprintf("act_%d_%d_%s", d.tick, d.actionSeq, actorID), WorldID: d.st.World.ID,
		ActorID: actorID, Kind: kind, TargetID: targetID, ArgsJSON: mustJSON(args),
		Status: "active", ProgressBP: 0, StartedTick: startedTick, DueTick: dueTick, ResultJSON: "{}",
	}
	d.actionSeq++
	d.recordAction(act)
	if d.st.Actions == nil {
		d.st.Actions = map[string]*CharacterAction{}
	}
	d.st.Actions[act.ID] = act
	if cs := d.st.Characters[actorID]; cs != nil {
		cs.CurrentActionID = act.ID
		cs.UpdatedTick = d.tick
		cs.Strategy = strategyForKind(kind)
		cs.StrategyJSON = mustJSON(map[string]any{"action": kind, "status": "active", "targetId": targetID, "dueTick": dueTick})
	}
	return act
}

func (d *dayRun) addKnowledge(ownerID, factKey, claim, class string, confidence int64) Knowledge {
	k := Knowledge{
		ID: fmt.Sprintf("know_%d_%d_%s", d.tick, len(d.knowledge)+1, ownerID), WorldID: d.st.World.ID,
		OwnerID: ownerID, FactKey: factKey, Claim: claim, Class: class, ConfidenceBP: confidence, KnownTick: d.tick,
	}
	if d.st.Knowledge == nil {
		d.st.Knowledge = map[string][]Knowledge{}
	}
	d.st.Knowledge[ownerID] = append(d.st.Knowledge[ownerID], k)
	return k
}

func (d *dayRun) revokeKnowledge(ownerID, factKey string, tick int64) {
	list := d.st.Knowledge[ownerID]
	for i := range list {
		if list[i].FactKey != factKey || list[i].RevokedTick != 0 {
			continue
		}
		list[i].RevokedTick = tick
		d.st.Knowledge[ownerID] = list
		d.knowledge = append(d.knowledge, list[i])
	}
}

// witnessAction 让同城人物目击行动，让目标城市人物得知结果（仅记录记忆，不泄露全局库存）。
func (d *dayRun) witnessAction(cand candidate, summary string, causeIdx int) {
	st := d.st
	actorCity := ""
	if ent, ok := st.Entities[cand.ActorID]; ok && ent.Kind == "character" {
		actorCity = actorCityID(st, cand.ActorID)
	}
	if actorCity != "" {
		for _, id := range actorsAt(st, actorCity) {
			if id == cand.ActorID {
				continue
			}
			d.memory(id, "目击："+summary, 70, causeIdx)
		}
	}
	if target, ok := st.Entities[cand.TargetID]; ok && target.Kind == "city" && target.ID != actorCity {
		for _, id := range actorsAt(st, target.ID) {
			d.memory(id, "得知："+summary, 65, causeIdx)
		}
	}
}

// Engine 编排日 Tick、规则、提案校验与事件提交。
type Engine struct {
	store    *Store
	log      *slog.Logger
	nextID   func() string
	provider DecisionProvider
}

func NewEngine(store *Store, logger *slog.Logger) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	return &Engine{store: store, log: logger, nextID: newV2ID}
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
	allEvents := []eventSpec{}
	allMemories := []memoryAdd{}
	allKnowledge := []Knowledge{}
	allProposals := []proposalRecord{}
	actionLog := map[string]*CharacterAction{}
	relationDirty := map[string]bool{}
	goalDirty := map[string]bool{}
	executed, rejected := 0, 0
	degraded := false
	modelState := &modelRunState{}
	processedProposals := map[string]bool{}

	for i := 0; i < cmd.Count; i++ {
		tickNo := fromTick + int64(i) + 1
		if state.World.Status == "ended" {
			// 文明终局后停止无意义结算与时间推进：批量推进的剩余天数直接结束。
			break
		}
		d := &dayRun{
			st: &state, tick: tickNo, actionLog: map[string]*CharacterAction{},
			relationDirty: relationDirty, goalDirty: goalDirty,
		}
		ex, rj, deg := e.simulateDay(ctx, d, issuer, modelState, processedProposals)
		executed += ex
		rejected += rj
		degraded = degraded || deg

		shift := len(allEvents)
		for idx := range d.events {
			if d.events[idx].CauseIdx >= 0 {
				d.events[idx].CauseIdx += shift
			}
		}
		for idx := range d.memories {
			if d.memories[idx].SourceIdx >= 0 {
				d.memories[idx].SourceIdx += shift
			}
		}
		allEvents = append(allEvents, d.events...)
		allMemories = append(allMemories, d.memories...)
		allKnowledge = append(allKnowledge, d.knowledge...)
		allProposals = append(allProposals, d.proposals...)
		for id, act := range d.actionLog {
			actionLog[id] = act
		}
		state.World.TickNo = tickNo
		state.Metrics.UpdatedTick = tickNo
	}
	for idx := range allEvents {
		allEvents[idx].Seq = fromSeq + int64(idx) + 1
		if allEvents[idx].CauseIdx >= 0 && allEvents[idx].CauseIdx < len(allEvents) {
			allEvents[idx].Payload["causeSeq"] = allEvents[allEvents[idx].CauseIdx].Seq
		}
		delete(allEvents[idx].Payload, "_causeIndex")
	}
	for idx := range allMemories {
		if allMemories[idx].SourceIdx >= 0 && allMemories[idx].SourceIdx < len(allEvents) {
			allMemories[idx].SourceSeq = allEvents[allMemories[idx].SourceIdx].Seq
		}
		allMemories[idx].SourceIdx = -1
	}

	toSeq := fromSeq + int64(len(allEvents))
	toTick := state.World.TickNo
	// 有效事件：排除每日结算标记与日内例行资源账本（保留在库中供审计，但不算作世界实质变化）
	for _, ev := range allEvents {
		if ev.Kind == "DailySettled" {
			continue
		}
		if ev.Kind == "ResourceChanged" && anyString(ev.Payload["reason"], "daily_settlement") == "daily_settlement" {
			continue
		}
		state.Metrics.EffectiveEvents++
	}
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
		for _, ev := range allEvents {
			if _, err := tx.ExecContext(ctx, `INSERT INTO world_event(seq,world_id,tick_no,minute,actor_id,kind,summary,class,event_level,
				participants_json,location_id,related_json,trigger,cause_seq,cause_seqs_json,goal_id,state_before_json,state_after_json,impact_json,payload_json,created_ms)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, ev.Seq, cmd.WorldID, ev.TickNo, 1440, ev.ActorID, ev.Kind, ev.Summary,
				ev.Class, ev.Level, mustJSON(ev.Participants), ev.LocationID, mustJSON(ev.Related), ev.Trigger,
				int64FromPayload(ev.Payload, "causeSeq"), mustJSON(ev.CauseSeqs), ev.GoalID, mustJSON(ev.StateBefore),
				mustJSON(ev.StateAfter), mustJSON(ev.Impact), mustJSON(ev.Payload), now); err != nil {
				return err
			}
		}
		// 库存 upsert：实体首次获得某种资源时也能写入
		keys := make([]stockKey, 0, len(state.Changes))
		for key := range state.Changes {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].entity != keys[j].entity {
				return keys[i].entity < keys[j].entity
			}
			return keys[i].resource < keys[j].resource
		})
		for _, key := range keys {
			change := state.Changes[key]
			stock := state.Stocks[key]
			unit := stock.Unit
			if unit == "" {
				unit = unitFor(key.resource)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO resource_stock(world_id,entity_id,resource_key,amount,unit) VALUES(?,?,?,?,?)
				ON CONFLICT(world_id,entity_id,resource_key) DO UPDATE SET amount = excluded.amount,
				unit = CASE WHEN resource_stock.unit = '' THEN excluded.unit ELSE resource_stock.unit END`,
				cmd.WorldID, change.EntityID, change.Resource, change.After, unit); err != nil {
				return err
			}
		}
		for _, mem := range allMemories {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO character_memory(id,world_id,owner_id,at_tick,summary,source_seq,salience_bp) VALUES(?,?,?,?,?,?,?)`,
				mem.ID, cmd.WorldID, mem.OwnerID, mem.AtTick, mem.Summary, mem.SourceSeq, mem.Salience); err != nil {
				return err
			}
		}
		for _, know := range allKnowledge {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO character_knowledge(id,world_id,owner_id,fact_key,claim,class,confidence_bp,source_memory_id,known_tick,revoked_tick,last_checked_tick,expires_tick) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
				know.ID, cmd.WorldID, know.OwnerID, know.FactKey, know.Claim, know.Class, know.ConfidenceBP, know.SourceMemoryID, know.KnownTick, know.RevokedTick, know.LastCheckedTick, know.ExpiresTick); err != nil {
				return err
			}
		}
		for _, p := range allProposals {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO proposal(id,world_id,actor_id,issuer,kind,target_id,args_json,facts_json,status,reason,base_seq,created_ms) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
				p.ID, cmd.WorldID, p.ActorID, p.Issuer, p.Kind, p.TargetID, mustJSON(p.Args), mustJSON(p.Facts), p.Status, p.Reason, p.BaseSeq, p.CreatedMS); err != nil {
				return err
			}
		}
		if err := e.persistDynamics(ctx, tx, cmd.WorldID, &state, actionLog); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sim_run(id,world_id,status,mode,target_tick,completed_tick) VALUES(?,?,?,?,?,?)`,
			runID, cmd.WorldID, result.Status, cmd.Mode, toTick, toTick); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO command_receipt(principal,idem_key,first_seq,last_seq,result_json) VALUES(?,?,?,?,?)`,
			principal, cmd.IdempotencyKey, fromSeq+1, toSeq, receiptJSON); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE world SET tick_no = ?, head_seq = ?, status = ? WHERE id = ?`, toTick, toSeq, state.World.Status, cmd.WorldID)
		return err
	})
	if err != nil {
		return RunResult{}, err
	}
	return result, nil
}

func (e *Engine) persistDynamics(ctx context.Context, tx *sql.Tx, worldID string, state *SimState, actionLog map[string]*CharacterAction) error {
	// environment
	env := state.Env
	if _, err := tx.ExecContext(ctx, `INSERT INTO world_env(world_id,day_index,season,drought_bp,rainfall_bp,weather,last_reported_drought_bp,updated_tick)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(world_id) DO UPDATE SET day_index=excluded.day_index, season=excluded.season, drought_bp=excluded.drought_bp,
		rainfall_bp=excluded.rainfall_bp, weather=excluded.weather, last_reported_drought_bp=excluded.last_reported_drought_bp, updated_tick=excluded.updated_tick`,
		worldID, env.DayIndex, env.Season, env.DroughtBP, env.RainfallBP, env.Weather, env.LastReportedDroughtBP, env.UpdatedTick); err != nil {
		return err
	}
	// cities
	cityIDs := make([]string, 0, len(state.Cities))
	for id := range state.Cities {
		cityIDs = append(cityIDs, id)
	}
	sort.Strings(cityIDs)
	for _, id := range cityIDs {
		cs := state.Cities[id]
		if cs == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO city_state(world_id,entity_id,population,initial_population,stability_bp,order_bp,productivity_bp,
			crisis_level,crisis_started_tick,crisis_good_days,crisis_worse_days,decline_days,status,unmet_grain,unmet_water,
			last_grain_prod,last_grain_cons,last_water_prod,last_water_cons,last_charcoal_prod,last_charcoal_cons,
			birth_acc,death_acc,rationing_until_tick,rationing_reduction_bp,boost_until_tick,boost_bp,updated_tick)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(world_id,entity_id) DO UPDATE SET population=excluded.population, initial_population=excluded.initial_population,
			stability_bp=excluded.stability_bp, order_bp=excluded.order_bp, productivity_bp=excluded.productivity_bp,
			crisis_level=excluded.crisis_level, crisis_started_tick=excluded.crisis_started_tick, crisis_good_days=excluded.crisis_good_days,
			crisis_worse_days=excluded.crisis_worse_days, decline_days=excluded.decline_days, status=excluded.status, unmet_grain=excluded.unmet_grain, unmet_water=excluded.unmet_water,
			last_grain_prod=excluded.last_grain_prod, last_grain_cons=excluded.last_grain_cons, last_water_prod=excluded.last_water_prod,
			last_water_cons=excluded.last_water_cons, last_charcoal_prod=excluded.last_charcoal_prod, last_charcoal_cons=excluded.last_charcoal_cons,
			birth_acc=excluded.birth_acc, death_acc=excluded.death_acc, rationing_until_tick=excluded.rationing_until_tick,
			rationing_reduction_bp=excluded.rationing_reduction_bp, boost_until_tick=excluded.boost_until_tick, boost_bp=excluded.boost_bp,
			updated_tick=excluded.updated_tick`,
			worldID, id, cs.Population, cs.InitialPopulation, cs.StabilityBP, cs.OrderBP, cs.ProductivityBP,
			cs.CrisisLevel, cs.CrisisStartedTick, cs.CrisisGoodDays, cs.CrisisWorseDays, cs.DeclineDays, cs.Status, cs.UnmetGrain, cs.UnmetWater,
			cs.LastGrainProd, cs.LastGrainCons, cs.LastWaterProd, cs.LastWaterCons, cs.LastCharcoalProd, cs.LastCharcoalCons,
			cs.BirthAcc, cs.DeathAcc, cs.RationingUntilTick, cs.RationingReduction, cs.BoostUntilTick, cs.BoostBP, cs.UpdatedTick); err != nil {
			return err
		}
		if ent, ok := state.Entities[id]; ok {
			attrs := map[string]any{}
			for k, v := range ent.Attrs {
				attrs[k] = v
			}
			attrs["population"] = cs.Population
			attrs["crisisLevel"] = cs.CrisisLevel
			attrs["cityStatus"] = cs.Status
			if _, err := tx.ExecContext(ctx, `UPDATE entity SET status = ?, attrs_json = ? WHERE world_id = ? AND id = ?`,
				cs.Status, mustJSON(attrs), worldID, id); err != nil {
				return err
			}
		}
	}
	// characters
	chars := make([]string, 0, len(state.Characters))
	for id := range state.Characters {
		chars = append(chars, id)
	}
	sort.Strings(chars)
	for _, id := range chars {
		cs := state.Characters[id]
		if cs == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO character_state(world_id,entity_id,status,location_id,cooldown_until,last_action_tick,last_action_kind,
			last_failure_reason,consecutive_failures,current_action_id,strategy_json,model_last_tick,updated_tick,
			last_goal_tick,last_failure_tick,traits_json,needs_json)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(world_id,entity_id) DO UPDATE SET status=excluded.status, location_id=excluded.location_id,
			cooldown_until=excluded.cooldown_until, last_action_tick=excluded.last_action_tick, last_action_kind=excluded.last_action_kind,
			last_failure_reason=excluded.last_failure_reason, consecutive_failures=excluded.consecutive_failures,
			current_action_id=excluded.current_action_id, strategy_json=excluded.strategy_json,
			model_last_tick=excluded.model_last_tick, updated_tick=excluded.updated_tick,
			last_goal_tick=excluded.last_goal_tick, last_failure_tick=excluded.last_failure_tick,
			traits_json=excluded.traits_json, needs_json=excluded.needs_json`,
			worldID, id, cs.Status, cs.LocationID, cs.CooldownUntil, cs.LastActionTick, cs.LastActionKind,
			cs.LastFailureReason, cs.ConsecutiveFailures, cs.CurrentActionID, cs.StrategyJSON, cs.ModelLastTick, cs.UpdatedTick,
			cs.LastGoalTick, cs.LastFailureTick, cs.TraitsJSON, cs.NeedsJSON); err != nil {
			return err
		}
		if ent, ok := state.Entities[id]; ok && ent.Kind == "character" {
			status := "active"
			if cs.Status == "displaced" {
				status = "displaced"
			}
			if _, err := tx.ExecContext(ctx, `UPDATE entity SET location_id = ?, status = ? WHERE world_id = ? AND id = ?`,
				cs.LocationID, status, worldID, id); err != nil {
				return err
			}
		}
	}
	// factions
	facs := make([]string, 0, len(state.Factions))
	for id := range state.Factions {
		facs = append(facs, id)
	}
	sort.Strings(facs)
	for _, id := range facs {
		fs := state.Factions[id]
		if fs == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO faction_state(world_id,entity_id,status,last_action_tick,strategy_json,updated_tick,policy_json)
			VALUES(?,?,?,?,?,?,?)
			ON CONFLICT(world_id,entity_id) DO UPDATE SET status=excluded.status, last_action_tick=excluded.last_action_tick,
			strategy_json=excluded.strategy_json, updated_tick=excluded.updated_tick, policy_json=excluded.policy_json`,
			worldID, id, fs.Status, fs.LastActionTick, fs.StrategyJSON, fs.UpdatedTick, fs.PolicyJSON); err != nil {
			return err
		}
	}
	// actions
	actIDs := make([]string, 0, len(actionLog))
	for id := range actionLog {
		actIDs = append(actIDs, id)
	}
	sort.Strings(actIDs)
	for _, id := range actIDs {
		act := actionLog[id]
		if act == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO character_action(id,world_id,actor_id,kind,target_id,args_json,status,progress_bp,started_tick,due_tick,completed_tick,result_json,reason,source_seq,decision_id)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			act.ID, worldID, act.ActorID, act.Kind, act.TargetID, act.ArgsJSON, act.Status, act.ProgressBP,
			act.StartedTick, act.DueTick, act.CompletedTick, act.ResultJSON, act.Reason, act.SourceSeq, act.DecisionID); err != nil {
			return err
		}
	}
	// relations & goals
	for _, rel := range state.Relations {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO relation(id,world_id,src_id,dst_id,kind,strength,note,updated_tick,source_seq,reason) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			rel.ID, worldID, rel.SrcID, rel.DstID, rel.Kind, rel.Strength, rel.Note, rel.UpdatedTick, rel.SourceSeq, rel.Reason); err != nil {
			return err
		}
	}
	goals := []Goal{}
	for _, list := range state.Goals {
		goals = append(goals, list...)
	}
	sort.Slice(goals, func(i, j int) bool { return goals[i].ID < goals[j].ID })
	for _, g := range goals {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO character_goal(id,world_id,owner_id,target_id,description,priority,progress_bp,deadline_tick,status,
			kind,created_tick,updated_tick,reason,source_seq,completion_json,failure_json) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			g.ID, worldID, g.OwnerID, g.TargetID, g.Description, g.Priority, g.ProgressBP, g.DeadlineTick, g.Status,
			g.Kind, g.CreatedTick, g.UpdatedTick, g.Reason, g.SourceSeq, g.CompletionJSON, g.FailureJSON); err != nil {
			return err
		}
	}
	// metrics
	m := state.Metrics
	if _, err := tx.ExecContext(ctx, `INSERT INTO world_metrics(world_id,produced_json,consumed_json,spoiled_json,unmet_json,prices_json,trades,migrations,actions_total,actions_succeeded,actions_failed,relation_changes,crises_started,crises_resolved,effective_events,updated_tick,
		imported_json,exported_json,special_json)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(world_id) DO UPDATE SET produced_json=excluded.produced_json, consumed_json=excluded.consumed_json, spoiled_json=excluded.spoiled_json, unmet_json=excluded.unmet_json,
		prices_json=excluded.prices_json, trades=excluded.trades, migrations=excluded.migrations, actions_total=excluded.actions_total,
		actions_succeeded=excluded.actions_succeeded, actions_failed=excluded.actions_failed, relation_changes=excluded.relation_changes,
		crises_started=excluded.crises_started, crises_resolved=excluded.crises_resolved, effective_events=excluded.effective_events, updated_tick=excluded.updated_tick,
		imported_json=excluded.imported_json, exported_json=excluded.exported_json, special_json=excluded.special_json`,
		worldID, mustJSON(m.Produced), mustJSON(m.Consumed), mustJSON(m.Spoiled), mustJSON(m.Unmet), mustJSON(m.Prices), m.Trades, m.Migrations,
		m.ActionsTotal, m.ActionsSucceeded, m.ActionsFailed, m.RelationChanges, m.CrisesStarted, m.CrisesResolved, m.EffectiveEvents, m.UpdatedTick,
		mustJSON(m.Imported), mustJSON(m.Exported), mustJSON(m.Special)); err != nil {
		return err
	}
	// V2.2 决策记录、持续影响与社交互动
	decIDs := make([]string, 0, len(state.Decisions))
	for id := range state.Decisions {
		decIDs = append(decIDs, id)
	}
	sort.Strings(decIDs)
	for _, id := range decIDs {
		rec := state.Decisions[id]
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO character_decision(id,world_id,actor_id,tick_no,chosen,waited,reason,
			needs_json,candidates_json,facts_json,goal_ids_json,result_json,cause_seq,created_ms) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			rec.ID, worldID, rec.ActorID, rec.TickNo, rec.Chosen, rec.Waited, rec.Reason,
			mustJSON(rec.Needs), mustJSON(rec.Candidates), mustJSON(rec.Facts), mustJSON(rec.GoalIDs),
			mustJSON(rec.Result), rec.CauseSeq, rec.CreatedMS); err != nil {
			return err
		}
	}
	effIDs := make([]string, 0, len(state.Effects))
	for id := range state.Effects {
		effIDs = append(effIDs, id)
	}
	sort.Strings(effIDs)
	for _, id := range effIDs {
		eff := state.Effects[id]
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO active_effect(id,world_id,source_seq,kind,target_id,magnitude_bp,
			start_tick,until_tick,last_applied_tick,status,payload_json) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
			eff.ID, worldID, eff.SourceSeq, eff.Kind, eff.TargetID, eff.MagnitudeBP,
			eff.StartTick, eff.UntilTick, eff.LastAppliedTick, eff.Status, mustJSON(eff.Payload)); err != nil {
			return err
		}
	}
	socIDs := make([]string, 0, len(state.Social))
	for id := range state.Social {
		socIDs = append(socIDs, id)
	}
	sort.Strings(socIDs)
	for _, id := range socIDs {
		si := state.Social[id]
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO social_interaction(id,world_id,tick_no,src_id,dst_id,kind,motive,outcome,result_json,source_seq) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			si.ID, worldID, si.TickNo, si.SrcID, si.DstID, si.Kind, si.Motive, si.Outcome, mustJSON(si.Result), si.SourceSeq); err != nil {
			return err
		}
	}
	return nil
}

// simulateDay 推进一天：环境 → 经济 → 人口 → 城市危机 → 价格 → 行动进度 → 自主决策 → 规则校验执行。
func (e *Engine) simulateDay(ctx context.Context, d *dayRun, issuer string, modelState *modelRunState, processedProposals map[string]bool) (executed, rejected int, degraded bool) {
	st := d.st
	tick := d.tick
	d.dailyIdx = d.emit(eventSpec{
		Kind: "DailySettled", Class: "Ledger", CauseIdx: -1,
		Summary: fmt.Sprintf("第 %d 日结算开始", tick),
		Payload: map[string]any{"tick": tick, "season": st.Env.Season, "droughtBp": st.Env.DroughtBP},
	})
	d.ensureV22Actors()
	for _, actorID := range sortedActors(st) {
		d.updateNeeds(actorID)
	}
	d.applyActiveEffects()
	d.updateGoalProgress()
	for _, ev := range updateEnvironment(st, tick) {
		d.emit(ev)
	}
	for _, ev := range settleEconomy(st, tick, d.dailyIdx) {
		d.emit(ev)
	}
	d.settlePopulation()
	d.evaluateCities()
	for _, ev := range updatePrices(st, tick, d.dailyIdx) {
		d.emit(ev)
	}
	d.checkWorldEnd()
	if st.World.Status == "ended" {
		return 0, 0, false
	}
	d.processActiveActions()

	pending := []pendingCandidate{}
	for _, ready := range e.readyProposals(ctx, st.World.ID) {
		// 批量推进时数据库中的提案状态只在 Run 结束时落库；同一 Run 内同一提案只处理一次。
		if processedProposals[ready.ID] {
			continue
		}
		processedProposals[ready.ID] = true
		pending = append(pending, pendingCandidate{
			cand: candidate{
				ActorID: ready.ActorID, Issuer: ready.Issuer, Kind: ready.Kind, TargetID: ready.TargetID,
				Args: decodeObject(ready.ArgsJSON), Facts: decodeStringSlice(ready.FactsJSON), Level: 2, ProposalID: ready.ID,
			},
			explicit: true,
		})
	}
	aiActors := map[string]bool{}
	if e.provider != nil && !modelState.circuitOpen {
		if policy, ok := st.Rules["MODEL_POLICY"]; ok && policy.Enabled {
			maxCalls := configInt(policy, "maxCallsPerDay", 1)
			if maxCalls < 1 {
				maxCalls = 1
			}
			timeoutMs := configInt(policy, "timeoutMs", 8000)
			if timeoutMs <= 0 {
				timeoutMs = 8000
			}
			maxFailures := int(configInt(policy, "maxConsecutiveFailures", 2))
			for call := int64(0); call < maxCalls; call++ {
				actorID, eligible := e.selectModelActor(st, tick, policy)
				if !eligible {
					break
				}
				view := e.buildActorView(st, actorID, tick)
				callCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
				cand, err := e.provider.Decide(callCtx, view)
				cancel()
				if err != nil {
					degraded = true
					modelState.consecutiveFailures++
					if maxFailures > 0 && modelState.consecutiveFailures >= maxFailures {
						modelState.circuitOpen = true
					}
					reason := err.Error()
					if errors.Is(err, context.DeadlineExceeded) {
						reason = "timeout"
					}
					d.emit(eventSpec{
						TickNo: tick, ActorID: actorID, Kind: "AgentDegraded", Class: "Canon",
						CauseIdx: -1, Summary: fmt.Sprintf("%s 的模型决策失败（%s），降级为 L1 规则", actorName(st, actorID), reason),
						Payload: map[string]any{
							"reason": reason, "actorId": actorID, "fallback": "L1", "tick": tick,
							"consecutiveFailures": modelState.consecutiveFailures, "circuitOpen": modelState.circuitOpen,
						},
					})
					// 同一模型本轮已不可用，停止继续尝试，避免无意义成本
					break
				}
				modelState.consecutiveFailures = 0
				cand.ActorID = actorID
				if cand.Issuer == "" {
					cand.Issuer = "agent"
				}
				cand.Level = 3
				if cs := st.Characters[actorID]; cs != nil {
					cs.ModelLastTick = tick
					cs.UpdatedTick = tick
				}
				aiActors[actorID] = true
				if cand.Kind == "Wait" {
					// 模型判断当前无需行动：主动等待，不产生行动事件
					if cs := st.Characters[actorID]; cs != nil {
						cs.Strategy = "观望"
						cs.StrategyJSON = mustJSON(map[string]any{"strategy": "wait", "source": "model", "tick": tick})
					}
					continue
				}
				pending = append(pending, pendingCandidate{cand: cand, explicit: true})
			}
		}
	}
	for _, fc := range d.decideFactions() {
		pending = append(pending, pendingCandidate{cand: fc.cand, explicit: false, strategy: fc.strategy, choice: fc})
	}
	for _, actorID := range sortedActors(st) {
		if aiActors[actorID] {
			continue
		}
		choice := d.decideActor(actorID)
		if choice == nil {
			if cs := st.Characters[actorID]; cs != nil && cs.CurrentActionID == "" && cs.CooldownUntil <= tick && cs.LastFailureReason == "" {
				if cs.Strategy != "观望" && cs.Strategy != "寻求外援" && cs.Strategy != "经营贸易" && cs.Strategy != "调查粮仓" && cs.Strategy != "节食度荒" && cs.Strategy != "组织生产" {
					cs.Strategy = "观望"
					cs.StrategyJSON = mustJSON(map[string]any{"strategy": "wait", "reason": "当前没有值得执行的行动"})
					cs.UpdatedTick = tick
				}
			}
			continue
		}
		pending = append(pending, pendingCandidate{cand: choice.cand, explicit: false, strategy: choice.strategy, choice: choice})
	}

	limitRule := st.Rules["ACTION_LIMIT"]
	maxActions := int(configInt(limitRule, "maxActionsPerTick", 3))
	if maxActions <= 0 {
		maxActions = 1
	}
	perActorMax := int(configInt(limitRule, "perActorPerTick", 1))
	if perActorMax <= 0 {
		perActorMax = 1
	}
	actionsThisTick := 0
	perActor := map[string]int{}
	for _, item := range pending {
		cand := item.cand
		if !item.explicit && skipStaleCandidate(st, cand, tick) {
			continue
		}
		if perActor[cand.ActorID] >= perActorMax || actionsThisTick >= maxActions {
			if item.explicit {
				idx := d.emit(eventSpec{
					Kind: "ActionRejected", Class: "Canon", ActorID: cand.ActorID, CauseIdx: -1,
					Summary: fmt.Sprintf("%s 被拒绝：ACTION_LIMIT", cand.Kind),
					Payload: map[string]any{"kind": cand.Kind, "reason": "ACTION_LIMIT", "level": cand.Level, "actorId": cand.ActorID, "targetId": cand.TargetID},
				})
				rejected++
				d.onActionRejected(cand, "ACTION_LIMIT", idx)
				pid := cand.ProposalID
				if pid == "" {
					pid = "prop_" + e.nextID() + "_" + cand.ActorID
				}
				d.proposals = append(d.proposals, proposalRecord{
					ID: pid, ActorID: cand.ActorID, Issuer: cand.Issuer, Kind: cand.Kind, TargetID: cand.TargetID,
					Args: cand.Args, Facts: cand.Facts, Status: "rejected", Reason: "ACTION_LIMIT",
					BaseSeq: st.World.HeadSeq, CreatedMS: time.Now().UnixMilli(),
				})
			}
			continue
		}
		res := d.validateCandidate(cand)
		pid := cand.ProposalID
		if pid == "" {
			pid = "prop_" + e.nextID() + "_" + cand.ActorID
		}
		record := proposalRecord{
			ID: pid, ActorID: cand.ActorID, Issuer: cand.Issuer, Kind: cand.Kind, TargetID: cand.TargetID,
			Args: cand.Args, Facts: cand.Facts, Status: "rejected", Reason: res.reason,
			BaseSeq: st.World.HeadSeq, CreatedMS: time.Now().UnixMilli(),
		}
		if res.ok {
			d.finalizeDecision(cand, "", true)
			record.Status = "executed"
			record.Reason = ""
			executed++
			actionsThisTick++
			perActor[cand.ActorID]++
			d.onActionAccepted(cand, res)
			if item.choice != nil && item.choice.strategy != "" {
				if cs := st.Characters[cand.ActorID]; cs != nil && cand.Issuer == "character" {
					cs.Strategy = item.choice.strategy
					cs.StrategyJSON = mustJSON(map[string]any{"action": cand.Kind, "status": "active_or_done", "strategy": item.choice.strategy, "utility": item.choice.utility})
				}
			}
			if cand.Kind != "FactionAid" && cand.Kind != "OpenGranary" && res.primary >= 0 && res.primary < len(d.events) {
				d.witnessAction(cand, d.events[res.primary].Summary, res.primary)
			}
		} else {
			d.finalizeDecision(cand, res.reason, false)
			rejected++
			record.Reason = res.reason
			idx := d.emit(eventSpec{
				Kind: "ActionRejected", Class: "Canon", ActorID: cand.ActorID, CauseIdx: -1,
				Summary: fmt.Sprintf("%s 被拒绝：%s", cand.Kind, res.reason),
				Payload: map[string]any{"kind": cand.Kind, "reason": res.reason, "level": cand.Level, "actorId": cand.ActorID, "targetId": cand.TargetID},
			})
			d.onActionRejected(cand, res.reason, idx)
		}
		d.proposals = append(d.proposals, record)
	}
	d.replanStalledGoals()
	d.reevaluateGoals()
	d.expireGoals()
	return executed, rejected, degraded
}

// skipStaleCandidate 丢弃因当天更早的行动而已经失效的自主候选（不记为失败，也不产生拒绝事件）。
func skipStaleCandidate(st *SimState, cand candidate, tick int64) bool {
	switch cand.Kind {
	case "Rationing":
		if cs := st.Cities[cand.TargetID]; cs != nil && cs.RationingUntilTick >= tick {
			return true
		}
	case "OrganizeProduction":
		if cs := st.Cities[cand.TargetID]; cs != nil && cs.BoostUntilTick >= tick {
			return true
		}
	case "Trade":
		rule := st.Rules["ALLOW_TRADE"]
		traderID := configString(rule, "traderId", "")
		giveResource := anyString(cand.Args["giveResource"], configString(rule, "giveResource", "horse"))
		giveAmount := int64FromPayload(cand.Args, "giveAmount")
		if giveAmount <= 0 {
			giveAmount = configInt(rule, "giveAmount", 0)
		}
		if traderID != "" && st.amount(traderID, giveResource) < giveAmount+configInt(rule, "minTraderStock", 0) {
			return true
		}
	case "FactionAid":
		rule := st.Rules["FACTION_POLICY"]
		cfg := asMap(configMap(rule, "factions")[cand.ActorID])
		if cfg == nil {
			return true
		}
		resource := mapStringValue(cfg, "resource", "grain")
		reserve := mapIntValue(cfg, "reserve", 0)
		amount := int64FromPayload(cand.Args, "amount")
		if amount <= 0 || st.amount(cand.ActorID, resource)-amount < reserve {
			return true
		}
	}
	return false
}

func decodeStringSlice(raw string) []string {
	out := []string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

func decodeInt64Slice(raw string) []int64 {
	out := []int64{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []int64{}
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
	if payload == nil {
		return 0
	}
	if value, ok := payload[key]; ok {
		return anyInt(value, 0)
	}
	return 0
}
