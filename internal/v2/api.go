package v2

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// HTTP 是 V2 Demo 的 Application API。所有写入口在 P2/P3 才开放。
type HTTP struct {
	store      *Store
	engine     *Engine
	log        *slog.Logger
	fileServer http.Handler
	mux        *http.ServeMux
}

func (h *HTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'")
	h.mux.ServeHTTP(w, r)
}

// NewHTTP 组装 V2 路由。static 来自主程序的 embed web 根目录，V2 页面位于 web/v2/。
// SetProvider 可选注册模型决策器；未注册时闭环完全由本地规则驱动。
func (h *HTTP) SetProvider(provider DecisionProvider) {
	h.engine.SetProvider(provider)
}

func NewHTTP(store *Store, static fs.FS, logger *slog.Logger) *HTTP {
	if logger == nil {
		logger = slog.Default()
	}
	mux := http.NewServeMux()
	h := &HTTP{store: store, engine: NewEngine(store, logger), log: logger, mux: mux}
	if sub, err := fs.Sub(static, "v2"); err == nil {
		h.fileServer = http.FileServer(http.FS(sub))
	}

	mux.HandleFunc("POST /api/v2/worlds", h.handleCreateWorld)
	mux.HandleFunc("GET /api/v2/worlds/{w}/state", h.handleState)
	mux.HandleFunc("GET /api/v2/worlds/{w}/entities", h.handleEntities)
	mux.HandleFunc("GET /api/v2/worlds/{w}/relations", h.handleRelations)
	mux.HandleFunc("GET /api/v2/worlds/{w}/rules", h.handleRules)
	mux.HandleFunc("GET /api/v2/worlds/{w}/characters", h.handleCharacters)
	mux.HandleFunc("POST /api/v2/worlds/{w}/runs", h.handleCreateRun)
	mux.HandleFunc("GET /api/v2/worlds/{w}/runs/{r}", h.handleGetRun)
	mux.HandleFunc("GET /api/v2/worlds/{w}/proposals", h.handleProposals)
	mux.HandleFunc("POST /api/v2/worlds/{w}/proposals", h.handleCreateProposal)
	mux.HandleFunc("PUT /api/v2/worlds/{w}/rules/{rid}", h.handleSetRule)
	mux.HandleFunc("GET /api/v2/worlds/{w}/characters/{cid}/view", h.handleActorView)
	mux.HandleFunc("GET /api/v2/worlds/{w}/characters/{cid}/goals", h.handleCharacterGoals)
	mux.HandleFunc("GET /api/v2/worlds/{w}/characters/{cid}/memory", h.handleCharacterMemory)
	mux.HandleFunc("GET /api/v2/worlds/{w}/characters/{cid}/knowledge", h.handleCharacterKnowledge)
	mux.HandleFunc("GET /api/v2/worlds/{w}/characters/{cid}/decisions", h.handleCharacterDecisions)
	mux.HandleFunc("GET /api/v2/worlds/{w}/social", h.handleSocial)
	mux.HandleFunc("GET /api/v2/worlds/{w}/events", h.handleEvents)
	mux.HandleFunc("GET /v2", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/v2/", http.StatusFound)
	})
	mux.HandleFunc("/v2/", h.handleStatic)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h.writeError(w, http.StatusNotFound, "not_found", "V2 资源不存在")
	})
	return h
}

func (h *HTTP) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (h *HTTP) writeError(w http.ResponseWriter, status int, code, message string) {
	h.writeJSON(w, status, map[string]any{"code": code, "error": message})
}

func (h *HTTP) worldOrError(w http.ResponseWriter, r *http.Request, id string) (World, bool) {
	world, err := h.store.GetWorld(r.Context(), id)
	if errors.Is(err, ErrWorldNotFound) {
		h.writeError(w, http.StatusNotFound, "world_not_found", "世界不存在")
		return World{}, false
	}
	if err != nil {
		h.log.Error("v2 load world", "err", err)
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取世界失败")
		return World{}, false
	}
	return world, true
}

func decodeV2JSON(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("multiple JSON values")
	}
	return nil
}

func (h *HTTP) handleCreateWorld(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	if err := decodeV2JSON(w, r, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid_request", "请求体必须为单个 JSON 对象")
		return
	}
	if req.Key != "ash-kingdom" {
		h.writeError(w, http.StatusBadRequest, "unsupported_seed", "Demo 仅支持灰烬王国种子")
		return
	}
	seed := AshKingdomSeed()
	if strings.TrimSpace(req.Name) != "" {
		seed.World.Name = strings.TrimSpace(req.Name)
	}
	if err := h.store.CreateWorld(r.Context(), seed); err != nil {
		if errors.Is(err, ErrWorldExists) {
			h.writeError(w, http.StatusConflict, "world_exists", "世界已存在")
			return
		}
		h.log.Error("v2 create world", "err", err)
		h.writeError(w, http.StatusInternalServerError, "internal_error", "创建世界失败")
		return
	}
	world, _ := h.store.GetWorld(r.Context(), seed.World.ID)
	h.writeJSON(w, http.StatusCreated, world)
}

func (h *HTTP) handleState(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, id); !ok {
		return
	}
	state, err := h.store.State(r.Context(), id)
	if err != nil {
		h.log.Error("v2 state", "err", err)
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取世界状态失败")
		return
	}
	h.writeJSON(w, http.StatusOK, state)
}

func (h *HTTP) handleEntities(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, id); !ok {
		return
	}
	items, err := h.store.ListEntities(r.Context(), id, strings.TrimSpace(r.URL.Query().Get("kind")))
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取实体失败")
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *HTTP) handleRelations(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, id); !ok {
		return
	}
	items, err := h.store.ListRelations(r.Context(), id)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取关系失败")
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *HTTP) handleRules(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, id); !ok {
		return
	}
	items, err := h.store.ListRules(r.Context(), id)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取规则失败")
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *HTTP) handleCharacters(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, id); !ok {
		return
	}
	items, err := h.store.ListCharacters(r.Context(), id)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取人物失败")
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *HTTP) handleCharacterGoals(w http.ResponseWriter, r *http.Request) {
	h.serveCharacterSlice(w, r, "goals")
}

func (h *HTTP) handleCharacterMemory(w http.ResponseWriter, r *http.Request) {
	h.serveCharacterSlice(w, r, "memory")
}

func (h *HTTP) handleCharacterKnowledge(w http.ResponseWriter, r *http.Request) {
	h.serveCharacterSlice(w, r, "knowledge")
}

func (h *HTTP) handleCharacterDecisions(w http.ResponseWriter, r *http.Request) {
	h.serveCharacterSlice(w, r, "decisions")
}

func (h *HTTP) handleSocial(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, id); !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.store.SocialInteractions(r.Context(), id, limit)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取人物互动失败")
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *HTTP) serveCharacterSlice(w http.ResponseWriter, r *http.Request, section string) {
	worldID, owner := r.PathValue("w"), r.PathValue("cid")
	if _, ok := h.worldOrError(w, r, worldID); !ok {
		return
	}
	var (
		items any
		err   error
	)
	switch section {
	case "goals":
		items, err = h.store.Goals(r.Context(), worldID, owner)
	case "memory":
		items, err = h.store.Memories(r.Context(), worldID, owner)
	case "decisions":
		items, err = h.store.DecisionsOf(r.Context(), worldID, owner, 30)
	default:
		items, err = h.store.Knowledge(r.Context(), worldID, owner)
	}
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取人物资料失败")
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *HTTP) handleEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, id); !ok {
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.store.Events(r.Context(), id, after, limit)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取事件失败")
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *HTTP) handleCreateRun(w http.ResponseWriter, r *http.Request) {
	worldID := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, worldID); !ok {
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		h.writeError(w, http.StatusBadRequest, "missing_idempotency_key", "缺少 Idempotency-Key")
		return
	}
	var req struct {
		Mode   string `json:"mode"`
		Count  int    `json:"count"`
		Issuer string `json:"issuer"`
	}
	if err := decodeV2JSON(w, r, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid_request", "请求体必须为单个 JSON 对象")
		return
	}
	principal := strings.TrimSpace(req.Issuer)
	if principal == "" {
		principal = "operator"
	}
	result, err := h.engine.Run(r.Context(), RunCommand{
		WorldID: worldID, Principal: principal, IdempotencyKey: key,
		Mode: req.Mode, Count: req.Count, Issuer: req.Issuer,
	})
	if errors.Is(err, ErrMissingIdemKey) {
		h.writeError(w, http.StatusBadRequest, "missing_idempotency_key", err.Error())
		return
	}
	if errors.Is(err, ErrInvalidRunCount) {
		h.writeError(w, http.StatusBadRequest, "invalid_count", "count 必须在 1 到 30 之间")
		return
	}
	if errors.Is(err, ErrWorldChanged) {
		h.writeError(w, http.StatusConflict, "version_conflict", "世界头已变化，请重新读取后提交")
		return
	}
	if err != nil {
		h.log.Error("v2 run failed", "err", err)
		h.writeError(w, http.StatusInternalServerError, "internal_error", "模拟失败")
		return
	}
	h.writeJSON(w, http.StatusAccepted, result)
}

func (h *HTTP) handleGetRun(w http.ResponseWriter, r *http.Request) {
	worldID, runID := r.PathValue("w"), r.PathValue("r")
	if _, ok := h.worldOrError(w, r, worldID); !ok {
		return
	}
	run, err := h.store.Run(r.Context(), worldID, runID)
	if errors.Is(err, ErrRunNotFound) {
		h.writeError(w, http.StatusNotFound, "run_not_found", "运行记录不存在")
		return
	}
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取运行记录失败")
		return
	}
	h.writeJSON(w, http.StatusOK, run)
}

func (h *HTTP) handleProposals(w http.ResponseWriter, r *http.Request) {
	worldID := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, worldID); !ok {
		return
	}
	items, err := h.store.Proposals(r.Context(), worldID, strings.TrimSpace(r.URL.Query().Get("status")))
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取提案失败")
		return
	}
	h.writeJSON(w, http.StatusOK, items)
}

func (h *HTTP) handleCreateProposal(w http.ResponseWriter, r *http.Request) {
	worldID := r.PathValue("w")
	if _, ok := h.worldOrError(w, r, worldID); !ok {
		return
	}
	var req struct {
		ActorID  string         `json:"actorId"`
		Kind     string         `json:"kind"`
		TargetID string         `json:"targetId"`
		Args     map[string]any `json:"args"`
		Facts    []string       `json:"facts"`
	}
	if err := decodeV2JSON(w, r, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid_request", "请求体必须为单个 JSON 对象")
		return
	}
	kind := strings.TrimSpace(req.Kind)
	allowed := map[string]bool{"RequestAid": true, "Investigate": true, "Trade": true, "OpenGranary": true, "Rationing": true, "OrganizeProduction": true, "Appease": true}
	if !allowed[kind] {
		h.writeError(w, http.StatusBadRequest, "invalid_kind", "不支持的行动类型")
		return
	}
	actorID := strings.TrimSpace(req.ActorID)
	if actorID == "" {
		actorID = "char_han_jin"
	}
	_, head, err := h.store.Head(r.Context(), worldID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取世界头失败")
		return
	}
	proposal := Proposal{
		ID: "prop_author_" + fmt.Sprint(time.Now().UnixNano()), WorldID: worldID,
		ActorID: actorID, Issuer: "author", Kind: kind, TargetID: req.TargetID,
		ArgsJSON: mustJSON(req.Args), FactsJSON: mustJSON(req.Facts), Status: "ready",
		BaseSeq: head, CreatedMS: time.Now().UnixMilli(),
	}
	if err := h.store.SaveProposal(r.Context(), proposal); err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "保存提案失败")
		return
	}
	h.writeJSON(w, http.StatusAccepted, proposal)
}

func (h *HTTP) handleSetRule(w http.ResponseWriter, r *http.Request) {
	worldID, ruleID := r.PathValue("w"), r.PathValue("rid")
	if _, ok := h.worldOrError(w, r, worldID); !ok {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeV2JSON(w, r, &req); err != nil || req.Enabled == nil {
		h.writeError(w, http.StatusBadRequest, "invalid_request", "需要 enabled 布尔字段")
		return
	}
	if err := h.store.SetRuleEnabled(r.Context(), worldID, ruleID, *req.Enabled); err != nil {
		h.writeError(w, http.StatusNotFound, "rule_not_found", "规则不存在")
		return
	}
	rules, _ := h.store.ListRules(r.Context(), worldID)
	for _, rule := range rules {
		if rule.ID == ruleID {
			h.writeJSON(w, http.StatusOK, rule)
			return
		}
	}
	h.writeError(w, http.StatusNotFound, "rule_not_found", "规则不存在")
}

func (h *HTTP) handleActorView(w http.ResponseWriter, r *http.Request) {
	worldID, actorID := r.PathValue("w"), r.PathValue("cid")
	if _, ok := h.worldOrError(w, r, worldID); !ok {
		return
	}
	view, err := h.engine.ActorView(r.Context(), worldID, actorID)
	if errors.Is(err, ErrActorNotFound) {
		h.writeError(w, http.StatusNotFound, "actor_not_found", "人物不存在")
		return
	}
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "internal_error", "读取人物视角失败")
		return
	}
	h.writeJSON(w, http.StatusOK, view)
}

func (h *HTTP) handleStatic(w http.ResponseWriter, r *http.Request) {
	if h.fileServer == nil {
		h.writeError(w, http.StatusNotFound, "not_found", "V2 页面资源不存在")
		return
	}
	clone := r.Clone(r.Context())
	clone.URL.Path = strings.TrimPrefix(r.URL.Path, "/v2")
	if clone.URL.Path == "" {
		clone.URL.Path = "/"
	}
	clone.URL.RawPath = ""
	h.fileServer.ServeHTTP(w, clone)
}
