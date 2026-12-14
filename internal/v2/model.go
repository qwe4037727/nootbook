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
	ID       string `json:"id"`
	WorldID  string `json:"worldId"`
	SrcID    string `json:"srcId"`
	DstID    string `json:"dstId"`
	Kind     string `json:"kind"`
	Strength int64  `json:"strength"`
	Note     string `json:"note,omitempty"`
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
	ID           string `json:"id"`
	WorldID      string `json:"worldId"`
	OwnerID      string `json:"ownerId"`
	TargetID     string `json:"targetId,omitempty"`
	Description  string `json:"description"`
	Priority     int64  `json:"priority"`
	ProgressBP   int64  `json:"progressBp"`
	DeadlineTick int64  `json:"deadlineTick,omitempty"`
	Status       string `json:"status"`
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
	ID             string `json:"id"`
	WorldID        string `json:"worldId"`
	OwnerID        string `json:"ownerId"`
	FactKey        string `json:"factKey"`
	Claim          string `json:"claim"`
	Class          string `json:"class"`
	ConfidenceBP   int64  `json:"confidenceBp"`
	SourceMemoryID string `json:"sourceMemoryId,omitempty"`
	KnownTick      int64  `json:"knownTick"`
	RevokedTick    int64  `json:"revokedTick,omitempty"`
}

// Event 是追加式的世界事件。
type Event struct {
	Seq       int64          `json:"seq"`
	WorldID   string         `json:"worldId"`
	TickNo    int64          `json:"tickNo"`
	Minute    int64          `json:"minute"`
	ActorID   string         `json:"actorId,omitempty"`
	Kind      string         `json:"kind"`
	Summary   string         `json:"summary"`
	Class     string         `json:"class"`
	CauseSeq  int64          `json:"causeSeq,omitempty"`
	Payload   map[string]any `json:"payload"`
	CreatedMS int64          `json:"createdAt"`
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
	World          World   `json:"world"`
	Stocks         []Stock `json:"stocks"`
	EntityCount    int     `json:"entityCount"`
	RelationCount  int     `json:"relationCount"`
	RuleCount      int     `json:"ruleCount"`
	CharacterCount int     `json:"characterCount"`
	EventCount     int     `json:"eventCount"`
}
