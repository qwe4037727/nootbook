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
	WorldID        string     `json:"worldId"`
	TickNo         int64      `json:"tickNo"`
	HeadSeq        int64      `json:"headSeq"`
	ActorID        string     `json:"actorId"`
	Role           string     `json:"role"`
	Persona        string     `json:"persona"`
	Goals          []Goal     `json:"goals"`
	Facts          []FactView `json:"facts"`
	Memories       []Memory   `json:"memories"`
	AllowedActions []string   `json:"allowedActions"`
	DeadlineTick   int64      `json:"deadlineTick,omitempty"`
}

// buildActorView 先按时点、撤销和可见范围过滤，再做文本截断。
func (e *Engine) buildActorView(state *SimState, actorID string, tick int64) ActorView {
	profile := state.Profiles[actorID]
	view := ActorView{
		WorldID: state.World.ID, TickNo: tick, HeadSeq: state.World.HeadSeq,
		ActorID: actorID, Role: profile.Role, Persona: profile.Persona,
		Goals: []Goal{}, Facts: []FactView{}, Memories: []Memory{}, AllowedActions: []string{},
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
		if k.KnownTick > tick || (k.RevokedTick != 0 && k.RevokedTick <= tick) {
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

	view.AllowedActions = []string{"Investigate"}
	for _, opcode := range []string{"ALLOW_REQUEST_AID", "ALLOW_TRADE", "ALLOW_OPEN_GRANARY"} {
		if rule, ok := state.Rules[opcode]; ok && rule.Enabled {
			switch opcode {
			case "ALLOW_REQUEST_AID":
				view.AllowedActions = append(view.AllowedActions, "RequestAid")
			case "ALLOW_TRADE":
				view.AllowedActions = append(view.AllowedActions, "Trade")
			case "ALLOW_OPEN_GRANARY":
				view.AllowedActions = append(view.AllowedActions, "OpenGranary")
			}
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
		{Role: "system", Content: "你是世界模拟中的人物决策器。只输出一个 JSON 对象，字段为 kind、targetId、args、facts、reason；不得输出解释文字。kind 必须来自 allowedActions。"},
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
	allowed := false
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
