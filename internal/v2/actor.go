package v2

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"

	"novelagent/internal/llm"
)

// FactView 是人物可见的一条知识，只含主张与出处，不含全局实体目录。
type FactView struct {
	FactKey   string `json:"factKey"`
	Claim     string `json:"claim"`
	Class     string `json:"class"`
	KnownTick int64  `json:"knownTick"`
}

// ActorView 是模型唯一能看到的角色切片。
type ActorView struct {
	WorldID        string           `json:"worldId"`
	TickNo         int64            `json:"tickNo"`
	HeadSeq        int64            `json:"headSeq"`
	ActorID        string           `json:"actorId"`
	Role           string           `json:"role"`
	Persona        string           `json:"persona"`
	Traits         CharacterTraits  `json:"traits,omitempty"`
	Needs          map[string]int64 `json:"needs,omitempty"`
	LocationID     string           `json:"locationId,omitempty"`
	City           *CityView        `json:"city,omitempty"`
	ActiveAction   *CharacterAction `json:"activeAction,omitempty"`
	Goals          []Goal           `json:"goals"`
	Facts          []FactView       `json:"facts"`
	Memories       []Memory         `json:"memories"`
	AllowedActions []string         `json:"allowedActions"`
	DeadlineTick   int64            `json:"deadlineTick,omitempty"`
}

// actorCityView 构造人物所在城市的可见切片（只含本地库存与预测，不含他城私有信息）。
func actorCityView(st *SimState, cityID string) *CityView {
	cs := st.Cities[cityID]
	if cs == nil {
		return nil
	}
	ent := st.Entities[cityID]
	stocks := []Stock{}
	current := map[string]int64{}
	for _, res := range resourceKeys {
		amt := st.amount(cityID, res)
		current[res] = amt
		if cur, ok := st.Stocks[stockKey{cityID, res}]; ok && cur.EntityID != "" {
			stocks = append(stocks, Stock{WorldID: st.World.ID, EntityID: cityID, ResourceKey: res, Amount: amt, Unit: cur.Unit})
		} else if amt != 0 {
			stocks = append(stocks, Stock{WorldID: st.World.ID, EntityID: cityID, ResourceKey: res, Amount: amt, Unit: unitFor(res)})
		}
	}
	return &CityView{
		EntityID: cityID, Name: ent.Name, LocationID: ent.LocationID, Role: mapStringValue(ent.Attrs, "role", ""),
		Population: cs.Population, InitialPopulation: cs.InitialPopulation, Status: cs.Status,
		CrisisLevel: cs.CrisisLevel, CrisisName: crisisName(cs.CrisisLevel), StabilityBP: cs.StabilityBP,
		OrderBP: cs.OrderBP, ProductivityBP: cs.ProductivityBP, UnmetGrain: cs.UnmetGrain, UnmetWater: cs.UnmetWater,
		RationingUntilTick: cs.RationingUntilTick, BoostUntilTick: cs.BoostUntilTick,
		CrisisStartedTick: cs.CrisisStartedTick, UpdatedTick: cs.UpdatedTick,
		Stocks: stocks, Forecast: forecastFor(cs, current),
	}
}

// buildActorView 先按时点、撤销和可见范围过滤，再做文本截断。
func (e *Engine) buildActorView(state *SimState, actorID string, tick int64) ActorView {
	profile := state.Profiles[actorID]
	location := ""
	if cs, ok := state.Characters[actorID]; ok && cs != nil {
		location = cs.LocationID
	}
	if location == "" {
		location = state.Entities[actorID].LocationID
	}
	view := ActorView{
		WorldID: state.World.ID, TickNo: tick, HeadSeq: state.World.HeadSeq,
		ActorID: actorID, Role: profile.Role, Persona: profile.Persona, LocationID: location,
		City:  actorCityView(state, location),
		Goals: []Goal{}, Facts: []FactView{}, Memories: []Memory{}, AllowedActions: []string{},
		Needs: map[string]int64{},
	}
	if cs, ok := state.Characters[actorID]; ok && cs != nil {
		view.Traits = cs.Traits
		view.Needs = map[string]int64{
			"survival": cs.Needs.SurvivalBP, "security": cs.Needs.SecurityBP, "wealth": cs.Needs.WealthBP,
			"social": cs.Needs.SocialBP, "reputation": cs.Needs.ReputationBP, "influence": cs.Needs.InfluenceBP,
			"duty": cs.Needs.DutyBP, "purpose": cs.Needs.PurposeBP, "stress": cs.Needs.StressBP,
		}
	}
	if cs, ok := state.Characters[actorID]; ok && cs != nil && cs.CurrentActionID != "" {
		if act, ok := state.Actions[cs.CurrentActionID]; ok && act != nil {
			copyAct := *act
			view.ActiveAction = &copyAct
		}
	}
	for _, goal := range state.Goals[actorID] {
		if goal.Status != "active" {
			continue
		}
		view.Goals = append(view.Goals, goal)
		if goal.DeadlineTick > view.DeadlineTick {
			view.DeadlineTick = goal.DeadlineTick
		}
	}
	sort.Slice(view.Goals, func(i, j int) bool { return view.Goals[i].Priority > view.Goals[j].Priority })

	knowledge := append([]Knowledge(nil), state.Knowledge[actorID]...)
	sort.Slice(knowledge, func(i, j int) bool {
		if knowledge[i].ConfidenceBP != knowledge[j].ConfidenceBP {
			return knowledge[i].ConfidenceBP > knowledge[j].ConfidenceBP
		}
		return knowledge[i].ID < knowledge[j].ID
	})
	for _, k := range knowledge {
		if k.KnownTick > tick || (k.RevokedTick != 0 && k.RevokedTick <= tick) || (k.ExpiresTick > 0 && k.ExpiresTick <= tick) {
			continue
		}
		view.Facts = append(view.Facts, FactView{FactKey: k.FactKey, Claim: k.Claim, Class: k.Class, KnownTick: k.KnownTick})
		if len(view.Facts) == 5 {
			break
		}
	}

	memories := append([]Memory(nil), state.MemoriesOf(actorID)...)
	sort.Slice(memories, func(i, j int) bool {
		if memories[i].SalienceBP != memories[j].SalienceBP {
			return memories[i].SalienceBP > memories[j].SalienceBP
		}
		return memories[i].ID < memories[j].ID
	})
	for _, mem := range memories {
		if mem.AtTick > tick {
			continue
		}
		view.Memories = append(view.Memories, mem)
		if len(view.Memories) == 5 {
			break
		}
	}

	view.AllowedActions = []string{}
	for _, opcode := range []string{"ALLOW_INVESTIGATE", "ALLOW_REQUEST_AID", "ALLOW_TRADE", "ALLOW_OPEN_GRANARY", "ALLOW_RATIONING", "ALLOW_ORGANIZE_PRODUCTION", "ALLOW_APPEASE", "ALLOW_GATHER_INFO", "ALLOW_SHARE_INFO", "ALLOW_OFFER_HELP"} {
		rule, ok := state.Rules[opcode]
		if !ok || !rule.Enabled {
			continue
		}
		switch opcode {
		case "ALLOW_INVESTIGATE":
			view.AllowedActions = append(view.AllowedActions, "Investigate")
		case "ALLOW_REQUEST_AID":
			view.AllowedActions = append(view.AllowedActions, "RequestAid")
		case "ALLOW_TRADE":
			view.AllowedActions = append(view.AllowedActions, "Trade")
		case "ALLOW_OPEN_GRANARY":
			if profile.Role == "城主" {
				view.AllowedActions = append(view.AllowedActions, "OpenGranary")
			}
		case "ALLOW_RATIONING":
			roles := configStrings(rule, "roles")
			if len(roles) == 0 || containsString(roles, profile.Role) {
				view.AllowedActions = append(view.AllowedActions, "Rationing")
			}
		case "ALLOW_ORGANIZE_PRODUCTION":
			roles := configStrings(rule, "roles")
			if len(roles) == 0 || containsString(roles, profile.Role) {
				view.AllowedActions = append(view.AllowedActions, "OrganizeProduction")
			}
		case "ALLOW_APPEASE":
			roles := configStrings(rule, "roles")
			if len(roles) == 0 || containsString(roles, profile.Role) {
				view.AllowedActions = append(view.AllowedActions, "Appease")
			}
		case "ALLOW_GATHER_INFO":
			view.AllowedActions = append(view.AllowedActions, "GatherMarketInfo")
		case "ALLOW_SHARE_INFO":
			view.AllowedActions = append(view.AllowedActions, "ShareInformation")
		case "ALLOW_OFFER_HELP":
			view.AllowedActions = append(view.AllowedActions, "OfferHelp")
		}
	}
	if profile.Role != "城主" {
		filtered := view.AllowedActions[:0]
		for _, action := range view.AllowedActions {
			if action != "OpenGranary" {
				filtered = append(filtered, action)
			}
		}
		view.AllowedActions = filtered
	}
	if view.AllowedActions == nil {
		view.AllowedActions = []string{}
	}
	return view
}

// MemoriesOf 供 ActorView 使用；SimState 不保存记忆，按需从 Store 读取后挂载。
func (st *SimState) MemoriesOf(actorID string) []Memory {
	return st.ActorMemories[actorID]
}

// DecisionProvider 只接收不可变 ActorView，并返回候选提案。
type DecisionProvider interface {
	Decide(ctx context.Context, view ActorView) (candidate, error)
}

// modelRunState 记录一次 Run 内的模型调用健康度；连续失败达到阈值后本轮熔断，全部退回 L1。
type modelRunState struct {
	consecutiveFailures int
	circuitOpen         bool
}

// selectModelActor 依据重要性/触发条件与冷却时间选择一个值得调用模型的角色。
// 触发条件（任一）：所在城市危机等级达到阈值、世界旱情达到阈值、目标接近期限、本地粮水预测临近耗尽。
// 选择顺序：模型上次调用时间最早者优先，其次目标优先级高者，最后按 ID 保证确定性。
func (e *Engine) selectModelActor(st *SimState, tick int64, policy Rule) (string, bool) {
	cooldown := configInt(policy, "cooldownTicks", 15)
	if cooldown < 1 {
		cooldown = 1
	}
	crisisTrigger := configInt(policy, "crisisTriggerLevel", 2)
	droughtTrigger := configInt(policy, "droughtTriggerBp", 6000)
	criticalDays := configInt(policy, "criticalDays", 7)
	nearDeadline := configInt(policy, "nearDeadlineTicks", 10)

	bestID := ""
	var bestLast, bestPriority int64
	for _, actorID := range sortedActors(st) {
		cs := st.Characters[actorID]
		if cs == nil || cs.Status != "active" {
			continue
		}
		if cs.CurrentActionID != "" && st.Actions[cs.CurrentActionID] != nil {
			continue
		}
		if cs.CooldownUntil > tick {
			continue
		}
		if cs.ModelLastTick > 0 && tick-cs.ModelLastTick < cooldown {
			continue
		}
		city := st.Cities[cs.LocationID]
		if city == nil || city.Status == "abandoned" || city.Population <= 0 {
			continue
		}
		triggered := false
		if city.CrisisLevel >= crisisTrigger {
			triggered = true
		}
		if droughtTrigger > 0 && st.Env.DroughtBP >= droughtTrigger {
			triggered = true
		}
		if !triggered {
			for _, g := range st.Goals[actorID] {
				if g.Status == "active" && g.DeadlineTick > 0 && tick >= g.DeadlineTick-nearDeadline {
					triggered = true
					break
				}
			}
		}
		if !triggered && criticalDays > 0 {
			current := map[string]int64{
				"grain": st.amount(city.EntityID, "grain"), "water": st.amount(city.EntityID, "water"),
				"charcoal": st.amount(city.EntityID, "charcoal"),
			}
			fc := forecastFor(city, current)
			for _, key := range []string{"grain", "water"} {
				if f, ok := fc[key]; ok && f.DaysLeft != nil && *f.DaysLeft <= criticalDays {
					triggered = true
					break
				}
			}
		}
		if !triggered {
			continue
		}
		priority := actorPriority(st, actorID)
		if bestID == "" || cs.ModelLastTick < bestLast ||
			(cs.ModelLastTick == bestLast && priority > bestPriority) ||
			(cs.ModelLastTick == bestLast && priority == bestPriority && actorID < bestID) {
			bestID, bestLast, bestPriority = actorID, cs.ModelLastTick, priority
		}
	}
	return bestID, bestID != ""
}

// LLMProvider 通过 OpenAI 兼容接口调用模型。未配置时 Engine 不注册该 Provider。
type LLMProvider struct {
	client *llm.Client
	model  string
	log    *slog.Logger
}

// NewLLMProviderFromEnv 从环境变量读取模型配置；缺任一项时返回 nil。
func NewLLMProviderFromEnv(logger *slog.Logger) *LLMProvider {
	base := strings.TrimSpace(os.Getenv("V2_MODEL_BASE_URL"))
	key := strings.TrimSpace(os.Getenv("V2_MODEL_API_KEY"))
	model := strings.TrimSpace(os.Getenv("V2_MODEL_NAME"))
	if base == "" || key == "" || model == "" {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &LLMProvider{client: llm.NewClient(base, key, model), model: model, log: logger}
}

func (p *LLMProvider) Decide(ctx context.Context, view ActorView) (candidate, error) {
	input, err := json.Marshal(view)
	if err != nil {
		return candidate{}, err
	}
	messages := []llm.Message{
		{Role: "system", Content: "你是世界模拟中的人物决策器。只输出一个 JSON 对象，字段为 kind、targetId、args、facts、reason；不得输出解释文字。" +
			"kind 必须是 allowedActions 之一，或输出 Wait 表示主动等待。facts 只能引用输入中 facts 已列出的事实；不得凭空捏造资源、库存或他人私有知识。" +
			"你的决定只是提案，会由规则引擎校验合法性与资源约束后才可能生效。"},
		{Role: "user", Content: string(input)},
	}
	result, err := p.client.CompleteChat(ctx, messages, 0)
	if err != nil {
		return candidate{}, err
	}
	body := strings.TrimSpace(result.Content)
	body = strings.TrimPrefix(body, "```json")
	body = strings.TrimSuffix(body, "```")
	body = strings.TrimSpace(body)

	var parsed struct {
		Kind     string         `json:"kind"`
		TargetID string         `json:"targetId"`
		Args     map[string]any `json:"args"`
		Facts    []string       `json:"facts"`
		Reason   string         `json:"reason"`
	}
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		return candidate{}, fmt.Errorf("v2: invalid model output: %w", err)
	}
	allowed := parsed.Kind == "Wait"
	for _, action := range view.AllowedActions {
		if action == parsed.Kind {
			allowed = true
			break
		}
	}
	if !allowed {
		return candidate{}, fmt.Errorf("v2: model action %q not allowed", parsed.Kind)
	}
	return candidate{
		ActorID: view.ActorID, Issuer: "agent", Kind: parsed.Kind, TargetID: parsed.TargetID,
		Args: parsed.Args, Facts: parsed.Facts, Level: 3,
	}, nil
}
