package v2

// World 是 Demo 的世界头。Demo 只有一个世界、一条主线。
type World struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Seed      string `json:"seed"`
	TickNo    int64  `json:"tickNo"`
	HeadSeq   int64  `json:"headSeq"`
	Status    string `json:"status"`
	CreatedMS int64  `json:"createdAt"`
}

// Entity 是世界中的实体：nation / city / faction / character / resource。
type Entity struct {
	ID         string         `json:"id"`
	WorldID    string         `json:"worldId"`
	Kind       string         `json:"kind"`
	Name       string         `json:"name"`
	LocationID string         `json:"locationId,omitempty"`
	Status     string         `json:"status"`
	Attrs      map[string]any `json:"attrs"`
}

// Relation 是有向实体关系。
type Relation struct {
	ID          string `json:"id"`
	WorldID     string `json:"worldId"`
	SrcID       string `json:"srcId"`
	DstID       string `json:"dstId"`
	Kind        string `json:"kind"`
	Strength    int64  `json:"strength"`
	Note        string `json:"note,omitempty"`
	UpdatedTick int64  `json:"updatedTick,omitempty"`
	SourceSeq   int64  `json:"sourceSeq,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// Stock 是实体持有的一项资源。
type Stock struct {
	WorldID     string `json:"worldId"`
	EntityID    string `json:"entityId"`
	ResourceKey string `json:"resourceKey"`
	Amount      int64  `json:"amount"`
	Unit        string `json:"unit"`
}

// Rule 是一条可执行规则；Config 按 opcode 解释。
type Rule struct {
	ID       string         `json:"id"`
	WorldID  string         `json:"worldId"`
	Opcode   string         `json:"opcode"`
	Priority int64          `json:"priority"`
	Enabled  bool           `json:"enabled"`
	Config   map[string]any `json:"config"`
}

// CharacterProfile 是人物的私有自我描述与可见范围。
type CharacterProfile struct {
	EntityID   string `json:"entityId"`
	Persona    string `json:"persona"`
	Role       string `json:"role"`
	Visibility string `json:"visibility"`
}

// Goal 是人物目标。
type Goal struct {
	ID               string         `json:"id"`
	WorldID          string         `json:"worldId"`
	OwnerID          string         `json:"ownerId"`
	Kind             string         `json:"kind,omitempty"`
	TargetID         string         `json:"targetId,omitempty"`
	Description      string         `json:"description"`
	Priority         int64          `json:"priority"`
	ProgressBP       int64          `json:"progressBp"`
	DeadlineTick     int64          `json:"deadlineTick,omitempty"`
	Status           string         `json:"status"`
	CreatedTick      int64          `json:"createdTick,omitempty"`
	UpdatedTick      int64          `json:"updatedTick,omitempty"`
	Reason           string         `json:"reason,omitempty"`
	SourceSeq        int64          `json:"sourceSeq,omitempty"`
	CompletionJSON   string         `json:"completionJson,omitempty"`
	FailureJSON      string         `json:"failureJson,omitempty"`
	CompletionChecks map[string]any `json:"-"`
	FailureChecks    map[string]any `json:"-"`
}

// Memory 是人物观察到的经历。
type Memory struct {
	ID         string `json:"id"`
	WorldID    string `json:"worldId"`
	OwnerID    string `json:"ownerId"`
	AtTick     int64  `json:"atTick"`
	Summary    string `json:"summary"`
	SourceSeq  int64  `json:"sourceSeq,omitempty"`
	SalienceBP int64  `json:"salienceBp"`
}

// Knowledge 是从记忆形成的可失效主张。
type Knowledge struct {
	ID              string `json:"id"`
	WorldID         string `json:"worldId"`
	OwnerID         string `json:"ownerId"`
	FactKey         string `json:"factKey"`
	Claim           string `json:"claim"`
	Class           string `json:"class"`
	ConfidenceBP    int64  `json:"confidenceBp"`
	SourceMemoryID  string `json:"sourceMemoryId,omitempty"`
	KnownTick       int64  `json:"knownTick"`
	RevokedTick     int64  `json:"revokedTick,omitempty"`
	LastCheckedTick int64  `json:"lastCheckedTick,omitempty"`
	ExpiresTick     int64  `json:"expiresTick,omitempty"`
}

// Event 是追加式的世界事件。
type Event struct {
	Seq          int64          `json:"seq"`
	WorldID      string         `json:"worldId"`
	TickNo       int64          `json:"tickNo"`
	Minute       int64          `json:"minute"`
	ActorID      string         `json:"actorId,omitempty"`
	Kind         string         `json:"kind"`
	Summary      string         `json:"summary"`
	Class        string         `json:"class"`
	Level        string         `json:"level,omitempty"`
	Participants []string       `json:"participants,omitempty"`
	LocationID   string         `json:"locationId,omitempty"`
	Related      []string       `json:"related,omitempty"`
	Trigger      string         `json:"trigger,omitempty"`
	CauseSeq     int64          `json:"causeSeq,omitempty"`
	CauseSeqs    []int64        `json:"causeSeqs,omitempty"`
	GoalID       string         `json:"goalId,omitempty"`
	StateBefore  map[string]any `json:"stateBefore,omitempty"`
	StateAfter   map[string]any `json:"stateAfter,omitempty"`
	Impact       map[string]any `json:"impact,omitempty"`
	Payload      map[string]any `json:"payload"`
	CreatedMS    int64          `json:"createdAt"`
}

// Proposal 是一次行动候选。
type Proposal struct {
	ID        string `json:"id"`
	WorldID   string `json:"worldId"`
	ActorID   string `json:"actorId,omitempty"`
	Issuer    string `json:"issuer"`
	Kind      string `json:"kind"`
	TargetID  string `json:"targetId,omitempty"`
	ArgsJSON  string `json:"argsJson"`
	FactsJSON string `json:"factsJson"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
	BaseSeq   int64  `json:"baseSeq"`
	CreatedMS int64  `json:"createdAt"`
}

// Receipt 保证同一主体同一幂等键只执行一次命令。
type Receipt struct {
	Principal  string `json:"principal"`
	Key        string `json:"key"`
	FirstSeq   int64  `json:"firstSeq"`
	LastSeq    int64  `json:"lastSeq"`
	ResultJSON string `json:"resultJson"`
}

// Run 是一次单步或批量模拟。
type Run struct {
	ID            string `json:"id"`
	WorldID       string `json:"worldId"`
	Status        string `json:"status"`
	Mode          string `json:"mode"`
	TargetTick    int64  `json:"targetTick"`
	CompletedTick int64  `json:"completedTick"`
}

// SeedData 是创建世界时一次性写入的初始数据。
type SeedData struct {
	World     World              `json:"world"`
	Entities  []Entity           `json:"entities"`
	Relations []Relation         `json:"relations"`
	Stocks    []Stock            `json:"stocks"`
	Rules     []Rule             `json:"rules"`
	Profiles  []CharacterProfile `json:"profiles"`
	Goals     []Goal             `json:"goals"`
	Memories  []Memory           `json:"memories"`
	Knowledge []Knowledge        `json:"knowledge"`
}

// StateView 是前端首屏需要的当前世界视图。
type StateView struct {
	World          World             `json:"world"`
	Stocks         []Stock           `json:"stocks"`
	EntityCount    int               `json:"entityCount"`
	RelationCount  int               `json:"relationCount"`
	RuleCount      int               `json:"ruleCount"`
	CharacterCount int               `json:"characterCount"`
	EventCount     int               `json:"eventCount"`
	Environment    Environment       `json:"environment"`
	Cities         []CityView        `json:"cities"`
	Metrics        WorldMetrics      `json:"metrics"`
	ActiveActions  []CharacterAction `json:"activeActions"`
}

// Environment 是世界日历与环境状态（季节、干旱、降雨）。
type Environment struct {
	WorldID               string `json:"worldId"`
	DayIndex              int64  `json:"dayIndex"`
	Season                string `json:"season"`
	SeasonDay             int64  `json:"seasonDay"`
	DroughtBP             int64  `json:"droughtBp"`
	RainfallBP            int64  `json:"rainfallBp"`
	Weather               string `json:"weather"`
	LastReportedDroughtBP int64  `json:"lastReportedDroughtBp"`
	UpdatedTick           int64  `json:"updatedTick"`
}

// CityState 是城市参与模拟的持久状态。
type CityState struct {
	WorldID            string `json:"worldId"`
	EntityID           string `json:"entityId"`
	Population         int64  `json:"population"`
	InitialPopulation  int64  `json:"initialPopulation"`
	StabilityBP        int64  `json:"stabilityBp"`
	OrderBP            int64  `json:"orderBp"`
	ProductivityBP     int64  `json:"productivityBp"`
	CrisisLevel        int64  `json:"crisisLevel"`
	CrisisStartedTick  int64  `json:"crisisStartedTick"`
	CrisisGoodDays     int64  `json:"crisisGoodDays"`
	CrisisWorseDays    int64  `json:"crisisWorseDays"`
	DeclineDays        int64  `json:"declineDays"`
	Status             string `json:"status"`
	UnmetGrain         int64  `json:"unmetGrain"`
	UnmetWater         int64  `json:"unmetWater"`
	LastGrainProd      int64  `json:"lastGrainProd"`
	LastGrainCons      int64  `json:"lastGrainCons"`
	LastWaterProd      int64  `json:"lastWaterProd"`
	LastWaterCons      int64  `json:"lastWaterCons"`
	LastCharcoalProd   int64  `json:"lastCharcoalProd"`
	LastCharcoalCons   int64  `json:"lastCharcoalCons"`
	BirthAcc           int64  `json:"-"`
	DeathAcc           int64  `json:"-"`
	RationingUntilTick int64  `json:"rationingUntilTick"`
	RationingReduction int64  `json:"rationingReductionBp"`
	BoostUntilTick     int64  `json:"boostUntilTick"`
	BoostBP            int64  `json:"boostBp"`
	UpdatedTick        int64  `json:"updatedTick"`
}

// ResourceForecast 是基于上一日生产/消耗记录的资源预测。
type ResourceForecast struct {
	Resource         string `json:"resource"`
	Current          int64  `json:"current"`
	DailyProduction  int64  `json:"dailyProduction"`
	DailyConsumption int64  `json:"dailyConsumption"`
	Net              int64  `json:"net"`
	DaysLeft         *int64 `json:"daysLeft"`
	Risk             string `json:"risk"`
	Basis            string `json:"basis"`
}

// CityView 是城市状态与资源预测的组合视图。
type CityView struct {
	EntityID           string                      `json:"entityId"`
	Name               string                      `json:"name"`
	LocationID         string                      `json:"locationId,omitempty"`
	Role               string                      `json:"role,omitempty"`
	Population         int64                       `json:"population"`
	InitialPopulation  int64                       `json:"initialPopulation"`
	Status             string                      `json:"status"`
	CrisisLevel        int64                       `json:"crisisLevel"`
	CrisisName         string                      `json:"crisisName"`
	StabilityBP        int64                       `json:"stabilityBp"`
	OrderBP            int64                       `json:"orderBp"`
	ProductivityBP     int64                       `json:"productivityBp"`
	UnmetGrain         int64                       `json:"unmetGrain"`
	UnmetWater         int64                       `json:"unmetWater"`
	RationingUntilTick int64                       `json:"rationingUntilTick"`
	BoostUntilTick     int64                       `json:"boostUntilTick"`
	CrisisStartedTick  int64                       `json:"crisisStartedTick"`
	UpdatedTick        int64                       `json:"updatedTick"`
	Stocks             []Stock                     `json:"stocks"`
	Forecast           map[string]ResourceForecast `json:"forecast"`
}

// CharacterState 是人物参与模拟的持久状态。
type CharacterState struct {
	WorldID             string          `json:"worldId"`
	EntityID            string          `json:"entityId"`
	Status              string          `json:"status"`
	LocationID          string          `json:"locationId"`
	CooldownUntil       int64           `json:"cooldownUntil"`
	LastActionTick      int64           `json:"lastActionTick"`
	LastActionKind      string          `json:"lastActionKind,omitempty"`
	LastFailureReason   string          `json:"lastFailureReason,omitempty"`
	LastFailureTick     int64           `json:"lastFailureTick,omitempty"`
	ConsecutiveFailures int64           `json:"consecutiveFailures"`
	CurrentActionID     string          `json:"currentActionId,omitempty"`
	StrategyJSON        string          `json:"strategyJson"`
	Strategy            string          `json:"strategy,omitempty"`
	ModelLastTick       int64           `json:"modelLastTick,omitempty"`
	LastGoalTick        int64           `json:"lastGoalTick,omitempty"`
	TraitsJSON          string          `json:"traitsJson,omitempty"`
	NeedsJSON           string          `json:"needsJson,omitempty"`
	Traits              CharacterTraits `json:"traits,omitempty"`
	Needs               CharacterNeeds  `json:"needs,omitempty"`
	UpdatedTick         int64           `json:"updatedTick"`
}

// CharacterAction 是人物行动实例（含长时行动的进度）。
type CharacterAction struct {
	ID            string `json:"id"`
	WorldID       string `json:"worldId"`
	ActorID       string `json:"actorId"`
	Kind          string `json:"kind"`
	TargetID      string `json:"targetId,omitempty"`
	ArgsJSON      string `json:"argsJson"`
	Status        string `json:"status"`
	ProgressBP    int64  `json:"progressBp"`
	StartedTick   int64  `json:"startedTick"`
	DueTick       int64  `json:"dueTick"`
	CompletedTick int64  `json:"completedTick"`
	ResultJSON    string `json:"resultJson"`
	Reason        string `json:"reason,omitempty"`
	SourceSeq     int64  `json:"sourceSeq,omitempty"`
	DecisionID    string `json:"decisionId,omitempty"`
}

// FactionState 是势力策略与行动冷却状态。
type FactionState struct {
	WorldID        string `json:"worldId"`
	EntityID       string `json:"entityId"`
	Status         string `json:"status"`
	LastActionTick int64  `json:"lastActionTick"`
	StrategyJSON   string `json:"strategyJson"`
	Strategy       string `json:"strategy,omitempty"`
	PolicyJSON     string `json:"policyJson,omitempty"`
	UpdatedTick    int64  `json:"updatedTick"`
}

// WorldMetrics 累计世界级统计，供控制台与长期验收使用。
type WorldMetrics struct {
	WorldID          string           `json:"worldId"`
	Produced         map[string]int64 `json:"produced"`
	Consumed         map[string]int64 `json:"consumed"`
	Spoiled          map[string]int64 `json:"spoiled,omitempty"`
	Imported         map[string]int64 `json:"imported,omitempty"`
	Exported         map[string]int64 `json:"exported,omitempty"`
	Special          map[string]int64 `json:"special,omitempty"`
	Unmet            map[string]int64 `json:"unmet"`
	Prices           map[string]int64 `json:"prices"`
	Trades           int64            `json:"trades"`
	Migrations       int64            `json:"migrations"`
	ActionsTotal     int64            `json:"actionsTotal"`
	ActionsSucceeded int64            `json:"actionsSucceeded"`
	ActionsFailed    int64            `json:"actionsFailed"`
	RelationChanges  int64            `json:"relationChanges"`
	CrisesStarted    int64            `json:"crisesStarted"`
	CrisesResolved   int64            `json:"crisesResolved"`
	EffectiveEvents  int64            `json:"effectiveEvents"`
	UpdatedTick      int64            `json:"updatedTick"`
}

// CharacterTraits 是影响行动评分的全部可计算人格/能力维度，均为 0..10000 万分比。
// 语义：数值越高越接近右侧描述（如 RiskBP 越高越冒险）。
type CharacterTraits struct {
	RiskBP         int64 `json:"riskBp"`
	SelfInterestBP int64 `json:"selfInterestBp"`
	AmbitionBP     int64 `json:"ambitionBp"`
	CooperationBP  int64 `json:"cooperationBp"`
	PrincipleBP    int64 `json:"principleBp"`
	GovernanceBP   int64 `json:"governanceBp"`
	CommerceBP     int64 `json:"commerceBp"`
	SocialBP       int64 `json:"socialBp"`
	ExecutionBP    int64 `json:"executionBp"`
}

// CharacterNeeds 是由真实世界状态计算出的需求满足度与动态状态。
// 所有 BP 字段为 0..10000；Wealth 是个人信用/私囊折价，不是库存资源，不参与城市/势力 resource_stock 守恒。
type CharacterNeeds struct {
	SurvivalBP   int64 `json:"survivalBp"`
	SecurityBP   int64 `json:"securityBp"`
	WealthBP     int64 `json:"wealthBp"`
	SocialBP     int64 `json:"socialBp"`
	ReputationBP int64 `json:"reputationBp"`
	InfluenceBP  int64 `json:"influenceBp"`
	DutyBP       int64 `json:"dutyBp"`
	PurposeBP    int64 `json:"purposeBp"`
	StressBP     int64 `json:"stressBp"`
	Wealth       int64 `json:"wealth"`
	Reputation   int64 `json:"reputation"`
	RecentGain   int64 `json:"recentGain"`
	UpdatedTick  int64 `json:"updatedTick"`
}

// DecisionRecord 是可审查的决策依据，不含内部思维过程。
type DecisionRecord struct {
	ID         string              `json:"id"`
	WorldID    string              `json:"worldId"`
	ActorID    string              `json:"actorId"`
	TickNo     int64               `json:"tickNo"`
	Chosen     string              `json:"chosen"`
	Waited     bool                `json:"waited"`
	Reason     string              `json:"reason"`
	Needs      map[string]int64    `json:"needs,omitempty"`
	Candidates []DecisionCandidate `json:"candidates,omitempty"`
	Facts      []string            `json:"facts,omitempty"`
	GoalIDs    []string            `json:"goalIds,omitempty"`
	Result     map[string]any      `json:"result,omitempty"`
	CauseSeq   int64               `json:"causeSeq,omitempty"`
	CreatedMS  int64               `json:"createdAt"`
}

type DecisionCandidate struct {
	Kind   string `json:"kind"`
	Score  int64  `json:"score"`
	Reason string `json:"reason,omitempty"`
}

// ActiveEffect 是来源于具体事件的、有开始/结束条件且不会重复套用的持续影响。
type ActiveEffect struct {
	ID              string         `json:"id"`
	WorldID         string         `json:"worldId"`
	SourceSeq       int64          `json:"sourceSeq"`
	Kind            string         `json:"kind"`
	TargetID        string         `json:"targetId"`
	MagnitudeBP     int64          `json:"magnitudeBp"`
	StartTick       int64          `json:"startTick"`
	UntilTick       int64          `json:"untilTick"`
	LastAppliedTick int64          `json:"lastAppliedTick"`
	Status          string         `json:"status"`
	Payload         map[string]any `json:"payload,omitempty"`
}

// SocialInteraction 记录人物之间一次真实互动的发起者、动机、结果与来源事件。
type SocialInteraction struct {
	ID        string         `json:"id"`
	WorldID   string         `json:"worldId"`
	TickNo    int64          `json:"tickNo"`
	SrcID     string         `json:"srcId"`
	DstID     string         `json:"dstId"`
	Kind      string         `json:"kind"`
	Motive    string         `json:"motive"`
	Outcome   string         `json:"outcome"`
	Result    map[string]any `json:"result,omitempty"`
	SourceSeq int64          `json:"sourceSeq"`
}
