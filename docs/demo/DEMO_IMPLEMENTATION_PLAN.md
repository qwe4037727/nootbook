# The World V2 · Demo 实施计划

> 状态：**仅分析与计划，未修改任何业务代码、数据库或前端页面**。等待确认后再进入编码。
> 基准：仓库 `nootbook-main`，git HEAD `b95e57c`（2026-12-14，`docs: update README for The World V2`）。
> 定位：Demo 验证，不是商业化产品。优先跑通 `Create → Understand → Simulate → Observe → Intervene` 闭环，不追求架构完整。

---

## 1. Demo 目标和范围

### 1.1 一句话目标

在现有 Go + Web + SQLite 单进程工作台旁边，加一个**默认关闭、可独立开关的 V2 Demo**，用「灰烬王国」这个示例世界跑通：**创建世界 → 定义实体与规则 → 按 Tick 推进 → NPC 自主行动 → 规则校验 → 生成事件 → 查看状态与干预**。

### 1.2 必须实现（Demo 闭环）

| 环节 | Demo 要求 |
| --- | --- |
| Create | 一键从种子数据创建「灰烬王国」；包含国家、城市、势力、人物、资源、世界规则 |
| Understand | 人物有目标、记忆、知识；人物只能看到自己可见的信息 |
| Simulate | 以 1 Tick = 1 世界日推进；支持单步与批量 N 天；L0 数值规则 + L1 行为规则必做 |
| NPC 行动 | 每个 Tick 人物依据目标与认知自主提出行动；重点人物可调用模型做复杂决策 |
| 规则校验 | 行动经过权限、前置条件、资源、冲突检查；失败产生带原因码的拒绝事件 |
| Observe | 查看世界状态、资源变化、人物关系、事件时间线（含因果 Seq） |
| Intervene | 作者可提交受限编辑/行动提案、调整规则，影响下一 Tick 结果 |
| 可追溯 | 每次重要状态变化都有 World Event；同一幂等键重复提交只执行一次 |

### 1.3 明确不在本 Demo 范围（避免过早复杂化）

| 暂缓项 | 原因 | 后续对应 |
| --- | --- | --- |
| 多 Universe、多 World、独立分支 fork/diff/采纳 | Demo 只需一个世界主线；分支是最复杂的隔离工程 | 路线图 T02、T05 |
| 分钟级日内分段、定时器、持续效果积分、暂停后续跑 | 需要完整租约/恢复协议；Demo 用日 Tick 足够验证闭环 | T06 |
| 快照、哈希链、事件重放、投影水位 | 事件表已留 seq/cause，先不做恢复与校验 | T04 |
| 完整 L2/L3 预算账本、调用预留与退费 | 只做「可选模型调用 + 失败降级 L1 + 降级事件」 | T09 |
| 旧作品资料迁移（knowledge.json / 记忆 / 章节导入） | 与闭环无关，且会污染旧数据 | T10、T11 |
| 生产级权限、费用、性能与灰度发布 | Demo 本机可信单用户 | T12、T15 |
| 3D 地图、World Map 坐标系统 | 现有 3D 图谱是词条关系图，不是地理图 | Phase 5 |

---

## 2. 当前代码真实状态（已核查，非文档假设）

### 2.1 已经存在、可直接复用的能力

| 模块 | 证据 | Demo 复用方式 |
| --- | --- | --- |
| Go 1.25.4 + `net/http` + `embed` | `go.mod`、`main.go:21` 的 `//go:embed web` | 复用单进程与嵌入交付；新增 `web/v2/` 会被现有 embed 自动包含，**不需要改 embed 指令** |
| 项目隔离与目录定位 | `internal/project/manager.go` 的 `NewManager` / `Runtime` / `projects.db` | 借鉴「独立数据根」思路；Demo 另建 `data/v2/demo.db`，**不进 projects.db，不动 agent.db** |
| SQLite（modernc.org/sqlite v1.34.5） | `internal/store/agent_db.go` 的 `agentDatabase()`：WAL、busy_timeout、单连接、迁移列表 | 复用驱动与连接配置模式，另写独立 Repository |
| 词条 / 关系 / 时间线读写 | `internal/world/service.go`、`internal/server/world.go`、`internal/store/migrations/0002_m2_world.sql` | 复用实体分类思路（character / faction / location / item / setting）与关系结构；**不直接复用表**，因其绑定章节与作品项目 |
| 3D 词条图谱 | `web/world-atlas.js`（Canvas，按 kind 分区，Fibonacci 布局） | 可作为后续 World Graph 的输入适配；Demo 先用表格关系，避免把关系布局误当地理坐标 |
| Agent 运行时与权限档位 | `internal/agentruntime/runtime.go`：`Input`、`Report`、`Proposal`、`observe/propose/autonomous`、熔断 | 复用「提案不自动落地」「权限档位」「失败熔断」的契约思路；不复用旧队列与旧 Input（它直接暴露 Store，见架构文档 E4） |
| 提案审阅闭环 | `internal/server/agents.go` 的 `/api/agents/proposals`、`PATCH /api/agents/proposals/{id}`；`internal/server/memory_review.go` 的 changeset accept/reject/rebase | 复用「先提案后审核」交互范式；Demo 的干预入口照此设计 |
| 任务暂停/恢复 | `internal/task/service.go` 的 `POST /api/tasks/{id}/pause|resume` | 借鉴控制状态与幂等交互，不复用其 batch 语义（不是 Tick） |
| 模型传输 | `internal/llm/client.go`：`NewClient`、`CompleteChat`、重试、usage | 复用为模型 Provider 底座；Demo 不复制密钥配置，禁止隐式重试叠加计费 |
| 里程碑开关 | `internal/milestone/milestone.go` + `milestone.yaml`（M1–M7 当前全 enabled） | 新增独立 `v2.enabled`，**默认 false**，缺字段即关闭 |

### 2.2 确认不存在的能力（不要假设已实现）

- 无 `internal/v2/` 目录，无 `docs/demo/`（本文件为首次创建）。
- 无 Simulation Engine、World State、World Event Engine、规则引擎、Tick、Action Proposal 领域实现。搜索 `Simulation|Tick|WorldEvent|RuleEngine|ActionProposal` 在 `internal/**/*.go` 零命中。
- 无 Universe / World / Branch 作用域与分支表；`kb_timeline_event` 是人工时间线，按章节排序，不是事件溯源日志。
- 无 `/api/v2/` 路由；`internal/app/router.go` 在项目解析后把所有请求交给项目 Handler，V2 必须在其之前分流。
- 无地图与地理坐标；`world-atlas.js` 明确只是词条关系图。
- 无前端 V2 页面；`web/` 全部属于 V1 工作台。

### 2.3 当前阻塞与工程前提

1. **编译阻塞（真实存在）**：`internal/task/service.go:446` 中 `committed, err := s.commitBatchDraft(ctx, draft)` 的 `committed` 声明后未使用（同函数第 451–463 行未引用），`go build ./...` 会失败。该错误在 README「快速开始」中也有记录。
2. **本机未找到 Go 工具链**：PATH 中没有 `go`，常见安装目录也未发现 `go.exe`。因此本轮**没有运行编译或测试**；进入编码前需安装/配置 Go 1.25.4。
3. 工作树有大量未跟踪的草稿/日志 JSON（不影响 Demo，但应避免把 V2 产物混入）。
4. 现有 `milestone.yaml` 中 M1–M7 全开；V2 必须使用**独立开关**，不得借用 M2。

---

## 3. 最小目标架构

### 3.1 结构

沿用模块化单体，新增一个 `internal/v2/` 包群和一个 `web/v2/` 静态页面；旧 Handler、旧 API、旧数据全部保持不变。

```
浏览器 /v2/#...
      │  HTTP（仅走 /api/v2/）
      ▼
internal/app/router.go  ← 在 resolveProjectID 之前按 v2.enabled 分流（关闭时 404）
      ▼
internal/v2/api.go          参数校验 / 幂等键 / 错误码
      ▼
internal/v2/sim.go          Tick 编排 / 提案裁决 / 事件提交（唯一领域写入口）
   ├── rules.go             L0 数值 + L1 条件 + 行动校验（确定性，不调模型）
   ├── agent.go             ActorView 组装 / 可选模型调用 / 失败降级 L1
   ├── store.go             独立 SQLite：状态表 + 事件表同事务提交
   ├── seed.go              灰烬王国初始数据
   └── model.go             领域类型
      ▼
data/v2/demo.db             ← 新文件；与 projects.db / agent.db 完全隔离
```

### 3.2 依赖边界（Demo 版简化原则）

- `api` 只调 `sim` 与只读查询；不持有 DB 句柄。
- `sim` 是唯一写入口；先读一致视图、释放读连接，再在**一个短写事务**里校验、写状态、写事件、写幂等回执。
- `rules` 纯函数优先：输入状态快照，输出事件差量/拒绝原因；便于测试确定性。
- `agent` 只接收 `ActorView`（人物切片 + 允许动作枚举 + 事实引用 + 截止时间），**不接收 Store / Client 裸句柄**；模型输出只当候选提案。
- 模型等待在写事务之外；事务内禁止任何网络调用。

### 3.3 与完整架构的取舍对照

| 完整设计 | Demo 实现 | 说明 |
| --- | --- | --- |
| Universe → World → Branch 三级作用域 | 单个 `world_id = ash_kingdom`，单条 `main` 时间线 | 表结构预留 `world_id` 列，方便以后加分支 |
| 事件溯源 + 快照 + Replay + 哈希链 | 追加式 `world_event` + 当前状态表同事务写入 | 有 seq 与 cause_seq 可画时间线；不做重放 |
| 分钟精度 + 日内分段 + 租约恢复 | 1 Tick = 1 日，`minute` 固定写 1440 | 保留列，避免以后改 schema |
| L0–L3 + 预算账本 | L0/L1 必做；L2/L3 为一次可选结构化模型调用，失败降级 L1 并记录 `AgentDegraded` | 无预留/退费，模型不可用时闭环仍完整 |
| 8 页面 + 权限审计 | 5 个只读/轻交互视图 | 复用 Cosmic Odyssey 主题资源 |

---

## 4. 数据模型（Demo 表，独立库）

库位置：`data/v2/demo.db`（由 `-data` 路径派生），单写连接 + WAL + busy_timeout，迁移表 `schema_migration(version, applied_ms)`。

| 表 | 关键字段 | 用途 |
| --- | --- | --- |
| `world` | `id`, `name`, `seed`, `tick_no`, `head_seq`, `status`, `created_at` | 单行世界头；head_seq 即最新事件序号 |
| `entity` | `id`, `world_id`, `kind`, `name`, `location_id?`, `status`, `attrs_json` | kind = nation / city / faction / character / resource；资源也可只作 stock 的 key |
| `relation` | `id`, `world_id`, `src_id`, `dst_id`, `kind`, `strength`, `note` | 人物关系、隶属、敌对、统治 |
| `resource_stock` | `world_id`, `entity_id`, `resource_key`, `amount`, `unit` | 城市粮食/水/木炭，势力马匹；`amount >= 0` 约束 |
| `rule` | `id`, `world_id`, `opcode`, `priority`, `enabled`, `config_json` | 可执行规则，按 opcode 校验参数 |
| `character_profile` | `entity_id`, `persona`, `role`, `visibility` | 人物自我认知与可见范围 |
| `character_goal` | `id`, `owner_id`, `target_id?`, `description`, `priority`, `status`, `progress_bp` | 目标与进度 |
| `character_memory` | `id`, `owner_id`, `at_tick`, `summary`, `source_seq?`, `salience_bp` | 观察经历，带来源事件 |
| `character_knowledge` | `id`, `owner_id`, `fact_key`, `claim`, `confidence_bp`, `source_memory_id?`, `known_tick`, `revoked_tick?`, `class` | class = Observed / Hypothesis；可失效 |
| `proposal` | `id`, `actor_id`, `kind`, `target_id?`, `args_json`, `facts_json`, `status`, `base_seq`, `reason?`, `issuer`, `created_at` | status = ready / executed / rejected / pending_review |
| `world_event` | `seq` 主键, `world_id`, `tick_no`, `minute`, `actor_id?`, `kind`, `summary`, `class`, `cause_seq?`, `payload_json`, `created_ms` | 追加式事件日志，禁止 UPDATE/DELETE |
| `command_receipt` | `principal`, `idempotency_key`, `first_seq`, `last_seq`, `result_json` | 唯一 `(principal, key)`，保证重复提交幂等 |
| `sim_run` | `id`, `world_id`, `status`, `mode`, `target_tick`, `completed_tick` | 控制单步/批量执行与进度查询 |

约束与约定：

- 所有表带 `world_id`（世界头除外），为将来分支留位；Demo 只有 `main`。
- 事件 seq 由 `world.head_seq + 1..n` 分配，不用全库自增；`cause_seq` 指向本批或先前事件。
- `amount`、`confidence_bp`、`progress_bp` 非负；bp 限 0–10000。
- 事件 `class`：Canon（规则正式结果）/ Observed（个人观察）/ Hypothesis（传闻推断）/ Simulation（Demo 暂不用）。
- JSON 只用于异构规则参数、事件差量、动作参数与事实引用；热点字段（tick、seq、amount）保持列。

---

## 5. 核心模拟流程（一个 Tick）

```
POST /api/v2/worlds/{w}/runs  (Idempotency-Key)
   │
   ├─1 读 world 头，校验 run 状态；打开单一写事务（BEGIN IMMEDIATE）
   │
   ├─2 L0 确定性结算（rules.go，无模型）
   │     - 每日口粮：人口 × rate → resource_stock 扣减
   │     - 持续效果：旱灾每日额外扣减
   │     - 越界检查：amount < 0 立即失败回退
   │     → 事件 DailySettled / ResourceChanged
   │
   ├─3 L1 行为规则（rules.go）
   │     按 priority、deadline、wait_rounds、entity_id 稳定排序
   │     每人最多一个主动作；无可行项则 Wait
   │
   ├─4 L2/L3 可选模型（agent.go，事务外）
   │     仅重点人物 / L1 受阻时触发；无模型配置或失败 → L1 + AgentDegraded 事件
   │     输出结构化候选 JSON，不直接改状态
   │
   ├─5 提案校验（rules.go，七步简化版）
   │     Schema → Knowledge → Rule → Permission → 临时状态试算 → 冲突裁决 → 落事件
   │     拒绝写 ActionRejected{reasonCode}，不改变状态
   │
   ├─6 观察者传播
   │     按位置/参与者判定谁能看到事件 → MemoryRecorded → 派生 Knowledge(Observed/Hypothesis)
   │
   ├─7 提交：world.tick_no+1、head_seq、状态差量、world_event、proposal 终态、command_receipt
   │     任一步失败整体回滚；COMMIT 后返回 {fromSeq, toSeq, tickNo}
   └─8 前端轮询 state / events 刷新
```

裁决规则：同资源竞争时按「规则优先级降序 → 主动值降序 → actor_id 升序 → proposal_id 升序」在临时状态上逐个复查；胜者生成领域事件，败者记 `RESOURCE_TAKEN`。每批提交前检查守恒与非负。

确定性：同一 seed、同一初始数据、同一规则版本，L0/L1 结果必须完全一致；模型选中结果一旦落库即固化，回放时绝不重新调用模型。

---

## 6. NPC 决策流程

### 6.1 人物认知切片（ActorView）

服务端按固定顺序组装，**先过滤再召回文本**：

1. 固定 `world_id / head_seq / actor_id / 当前 tick / 授权范围`；
2. 只取本人 `profile`、自己的 `goal`（active）、`known_tick <= 当前分钟` 且未撤销的 `knowledge`；
3. 按 salience、时间、稳定 ID 取前 K 条 `memory`；
4. 附上 `allowedActions` 枚举与每条动作所需 `fact_key`；
5. 输出脱敏 JSON，**不传全局实体目录、不传原始事件全文、不传他人私有记忆**。

防泄漏测试用「金丝雀事实」：把只有某人物知道的标记放进 knowledge，换主体/换时间查询必须零命中。

### 6.2 决策层级

| 层级 | 触发 | 执行 |
| --- | --- | --- |
| L0 | 每 Tick 必跑 | 数值结算与硬约束，不消耗模型预算 |
| L1 | 常规日程、低关注人物 | 条件规则匹配；库存低于阈值 → 求援；目标受阻 → 调查/等待 |
| L2/L3 | 重点人物（如城主）或 L1 无可行项 / 重大不可逆选择 | 一次结构化模型调用；失败、超时、非法 JSON → 降级 L1 并写 `AgentDegraded` |

### 6.3 提案七步校验（Demo 简化版）

```
{model|rules} → {kind, targetId, args, facts}
  1 Schema Validation      限字节/枚举/必填，拒绝未知字段
  2 Knowledge Validation   逐条核对 fact_key 的 owner / 时间 / 撤销 / 可见目标
  3 Rule Validation        前置条件、资源、位置、冷却
  4 Permission Validation  作者/人物/操作员能力，分支与期限（Demo 仅 main）
  5 Simulation Execution   临时状态试算，记录 before/after
  6 Conflict Resolution    按稳定顺序裁决，失败原因码入事件
  7 Event Persistence      与状态更新同事务提交
```

统一拒绝码：`KNOWLEDGE_DENIED`、`RULE_REJECTED`、`PERMISSION_DENIED`、`RESOURCE_TAKEN`、`EXPIRED`。拒绝不改变 head_seq，也不泄露被隐藏目标是否存在。

---

## 7. 示例世界：灰烬王国（验证用种子）

### 7.1 设定

- 世界：`ash_kingdom` / 灰烬王国，seed `20261214`，1 Tick = 1 日，起始第 1 日。
- 背景：连续旱灾第三年，王廷威信衰退，北境军阀索要粮草，商队垄断余粮。世界从「粮食紧张但尚可维持」开始，前几个 Tick 必然触发求援与开仓抉择。

### 7.2 初始实体

| 类型 | 实体 | 关键属性 |
| --- | --- | --- |
| 国家 | 灰烬王国 | 统治：王廷；状态：旱灾 |
| 城市 | 烬城（首都） | 人口 1200，粮食 600，水 260 |
| 城市 | 灰港 | 人口 500，粮食 320，水 400 |
| 城市 | 荒原堡 | 人口 300，粮食 180，水 120 |
| 势力 | 王廷 / 灰烬教会 / 商队联盟 / 北境军阀 | 立场：正统 / 神秘 / 中立 / 敌对 |
| 资源 | 粮食、水、木炭、马匹 | 单位：石 / 桶 / 车 / 匹 |
| 人物 | 城主 韩烬 | 角色：烬城城主；目标：让烬城撑过旱季（priority 90，deadline tick 15） |
| 人物 | 粮官 苏禾 | 目标：查明粮仓亏空（priority 70） |
| 人物 | 商队首领 罗砂 | 目标：完成灰港—烬城交易获利（priority 60） |
| 人物 | 北境使者 拓跋严守 | 目标：为北境争取粮草（priority 80） |
| 人物 | 祭司 祝霜 | 目标：维持教会对赈济的影响力（priority 50） |

### 7.3 初始关系与知识

- 关系：韩烬 → 烬城（统治）；苏禾 → 韩烬（效忠）；罗砂 → 商队联盟（隶属）；拓跋严守 → 北境军阀（隶属）；灰烬教会 ↔ 王廷（紧张）。
- 韩烬（Observed）：「灰港仍有余粮」。
- 苏禾（Observed）：「粮账缺口 80 石」。
- 罗砂（Hypothesis）：「北境缺马，可接受换粮」。
- 祝霜（Observed）：「祭坛可在三日内动员民众」。

### 7.4 初始规则

| opcode | 优先级 | 行为 |
| --- | --- | --- |
| `DAILY_CONSUMPTION` | 100 | 每城按人口 × 0.5 扣粮；按人口 × 0.2 扣水 |
| `DROUGHT_EFFECT` | 90 | 烬城每日额外扣粮 10 |
| `LOW_STOCK_ALERT` | 70 | 粮食 < 100 时发 `FoodShortageAlert` 事件 |
| `ALLOW_REQUEST_AID` | 60 | 允许请求目标城市余粮；要求目标库存 > 自身×1.2 且非敌对 |
| `ALLOW_OPEN_GRANARY` | 50 | 作者授权后允许开仓；一次性转移 80 石并记录政治代价 |
| `ALLOW_TRADE` | 40 | 商队可交易；要求双方库存非负 |
| `ACTION_LIMIT` | 30 | 每人每 Tick 至多一个主动作 |

### 7.5 可复现验证路径

1. 载入种子 → `GET state`：3 城、4 势力、5 人物、4 类资源、7 条规则，事件 seq=1（`WorldCreated`）。
2. 单步 1 Tick → 烬城粮食 = 600 − 600×0.5 − 10 = 290；水 = 260 − 240 = 20；出现 `DailySettled`、`ResourceChanged`、`FoodShortageAlert`。
3. 韩烬依据「灰港有余粮」提出 `RequestAid` → 规则通过 → 粮食转移 → `AidRequested` + `ResourceChanged` 事件，cause_seq 指向警报。
4. 作者干预：启用 `ALLOW_OPEN_GRANARY` → 下一步开仓 → 库存与政治关系变化，时间线可见因果链。
5. 未配置模型时上述流程仍全部完成；配置假模型后仅重点人物改走 L3，失败时降级事件可见。
6. 同一幂等键重复提交 step → 返回同一 seq 范围，库存不重复扣减。

---

## 8. 前端页面计划

入口 `/v2/`，复用 `/cosmic.css`、`/style.css`、星空背景与按钮样式；新建 `web/v2/` 只放结构、交互与少量 V2 样式。顶部固定 Universe（Demo 单值）/ World / Tick / headSeq 与「只读历史」标记（预留）。

| 视图 | hash | 主要数据 | 交互 |
| --- | --- | --- | --- |
| World Workspace | `#world` | world state、资源表、实体列表、关系摘要 | 查看；发起编辑/开仓提案（作者） |
| Character Lab | `#characters` | 人物、目标、memory、knowledge（区分 Observed / Hypothesis） | 切换人物视角；查看决策依据 |
| World Timeline | `#timeline` | world_event 列表：seq、tick、actor、kind、cause_seq | 按人物/类型筛选；点击查看差量 |
| Simulation Control | `#simulation` | run 状态、当前 tick、进度、降级次数 | 单步 / 批量 N / 暂停 / 恢复；轮询进度 |
| Intervention | `#intervene` | 提案列表与规则开关 | 提交受限提案、启用/停用规则、审核 |

约束：所有写操作禁用重复按钮并携带 Idempotency-Key；409 展示差异后重读；loading / empty / denied / offline 四种状态分开显示；不把关系图布局当成地理坐标。

---

## 9. 分阶段开发任务与验收标准

> 阶段严格串行；每阶段独立提交，验收通过后再进入下一阶段。禁止顺带删除旧功能。

### P0 · 编译修复与开关隔离（前置）

**任务**

1. 修复 `internal/task/service.go:446` 未使用变量：`committed, err := ...` → `_, err := ...`（最小改动）。
2. `milestone.go` 增加 `V2Enabled bool`，`milestone.yaml` 增加 `v2.enabled: false`（缺字段默认关）。
3. `internal/app/router.go` 在 `resolveProjectID` 之前拦截 `/api/v2/` 与 `/v2/`；关闭时 404，打开时不进入默认项目解析。
4. `main.go` 装配 V2 服务（仅开关打开时构造）；embed 沿用 `//go:embed web`。

**验收**

- `go build ./...` 与 `go test ./...` 通过（需先具备 Go 1.25.4）。
- V2 关闭时：`GET /api/projects`、`GET /studio.html`、旧 `/api/world/*` 响应与基线一致；`/api/v2/*`、`/v2/` 返回 404。
- 带旧 `project_id` Cookie 访问 `/api/v2/*` 不会回落旧 Handler。

### P1 · 世界内核与灰烬王国种子（只读）

**任务**

1. 新建 `internal/v2/model.go`、`store.go`、`seed.go`；独立 `data/v2/demo.db` 与迁移。
2. 实现 `POST /api/v2/worlds`（从种子创建）与只读 `GET state / entities / relations / rules / characters / characters/{id}/memory|knowledge / events`。
3. 写 `seed.go` 中灰烬王国数据（第 7 节）。

**验收**

- 创建后 `state.head_seq = 1`，事件仅 `WorldCreated`；实体计数符合 7.2。
- `GET` 全部带 `world_id` 与 `asOfSeq` 支持（Demo 默认当前边界）；旧 `agent.db`、`projects.db` 文件 SHA-256 前后不变。
- 重复创建同 ID 世界返回 409，不产生第二条事件。

### P2 · 规则引擎与单 Tick 闭环

**任务**

1. `rules.go`：L0 结算、L1 条件、动作校验、冲突裁决、观察者传播。
2. `sim.go`：Tick 编排、写事务、事件提交、幂等回执；`POST /api/v2/worlds/{w}/runs`（step / batch）、`GET runs/{id}`。
3. `world_event` 与状态差量同事务；禁止事务内网络调用。

**验收**

- 按 7.5 前 3 步验证：粮食 290、水 20、三条事件、cause_seq 正确。
- 库存永远非负；被拒绝提案不改变 head_seq，且带稳定原因码。
- 同幂等键并发 20 次只有一个成功写入；重复请求返回原 seq 范围。
- 连续 10 Tick 结果与逐次单步结果一致。

### P3 · NPC 决策、干预与前端闭环

**任务**

1. `agent.go`：ActorView 组装、事实引用校验、结构化模型调用适配器、失败降级 L1 与 `AgentDegraded` 事件；重点人物（韩烬）走 L3，其余走 L1。
2. `api.go`：补齐 `POST proposals`、`GET proposals`、`POST proposals/{id}/review`、`PUT rules/{id}`（作者干预）。
3. `web/v2/index.html`、`app.js`、`theme.css`：第 8 节 5 个视图。
4. 金丝雀事实防泄漏测试、假模型超时/非法 JSON 测试、端到端种子验证测试。

**验收**

- 未配置模型：闭环完整跑通，韩烬仍会提出 `RequestAid`，无模型调用尝试。
- 配置假模型：只产生一条结构化候选提案；超时/非法 JSON 时降级 L1，事件时间线能看到降级原因；回放不重新调用模型。
- 换人物查询时金丝雀事实零命中。
- 作者启用 `ALLOW_OPEN_GRANARY` 后，下一 Tick 出现开仓事件且库存/关系按规则变化。
- 浏览器可访问 5 个视图，按钮不重复提交，409 有可读提示。

### 暂缓（不计入 Demo 验收）

- P4（可选）：分支快照对比、分钟级效果、完整预算账本、旧资料迁移、8 页面完整体验——按路线图 T04–T15 另行立项。

---

## 10. 预计修改文件清单

**修改（已有文件，共 5 个）**

| 文件 | 改动 |
| --- | --- |
| `internal/task/service.go` | 第 446 行未使用变量修复（编译阻塞） |
| `internal/milestone/milestone.go` | 新增 `V2Enabled` 字段、解析与默认值（false） |
| `milestone.yaml` | 新增 `v2.enabled: false` |
| `internal/app/router.go` | `/api/v2/`、`/v2/` 在项目解析前分流 |
| `main.go` | 开关打开时装配 V2 服务；不改 embed 指令 |

**新增（Go，位于 `internal/v2/`）**

`model.go`、`store.go`、`migrations/001_demo.sql`、`rules.go`、`agent.go`、`sim.go`、`seed.go`、`api.go`，以及对应 `*_test.go` 与 `integration_test.go`。

**新增（前端，位于 `web/v2/`）**

`index.html`、`app.js`、`theme.css`。复用 `/cosmic.css`、`/style.css` 与背景图，不新增构建流程。

**新增（文档，可选）**

`docs/demo/ASH_KINGDOM_SEED.md`（若种子数据太大再拆出；本文件已含完整规格）。

**不改动**：`internal/world`、`internal/project`、`internal/store` 既有文件、`internal/llm/client.go`、`data/` 下任何现有文件、旧前端页面与旧 API。

---

## 11. 已知风险与简化方案

| 风险 | 影响 | 简化/缓解 |
| --- | --- | --- |
| 编译阻塞：`internal/task/service.go:446` | 任何阶段都无法构建 | P0 第一项最小修复；不重构任务服务 |
| 本机无 Go 工具链 | 本轮无法验证编译/测试 | 进入编码前安装 Go 1.25.4；否则只能静态审查 |
| 事件未做快照/重放/哈希链 | 无法做崩溃恢复与篡改检测 | Demo 用单事务原子提交；事件表保留 seq/cause_seq，具备将来升级路径 |
| 无分支隔离 | 不能做「灾前开仓」两条历史对比 | 用「重置 Demo 库 + 改规则重跑」演示差异；明确标为暂缓，不伪造分支 |
| 日内分钟分段暂缓 | 日末只能看到完整日状态 | 写死 minute=1440 并保留列；不做部分完成的日内视图 |
| 模型输出不确定/不可复现 | 同输入不同结果 | 固化已选提案；回放不重调模型；固定 seed；仅重点人物走模型 |
| 模型密钥与数据外发 | 隐私风险 | 未配置模型时全本地；配置时只传 ActorView 脱敏切片，不传全文与私有记忆 |
| 认知泄漏 | 人物用到未知事实 | ActorView 先过滤后召回；金丝雀事实测试；统一 `KNOWLEDGE_DENIED` 不暴露是否存在 |
| 与旧数据混淆 | 污染用户作品 | 独立 `data/v2/demo.db`，V2 开关默认 false，旧库摘要校验；不导入旧资料 |
| 前端 CSP / 嵌入 | V2 页面加载失败 | 沿用 `go:embed web` 与现有 CSP `script-src 'self'`，纯静态 JS，无内联脚本 |
| 幂等与重复提交 | 库存重复扣减 | `(principal, key)` 唯一回执，同键同摘要返回原结果；写事务内二次查重 |
| 工作树大量未跟踪草稿 | 误提交无关文件 | 提交时只显式 add 第 10 节列出的文件 |

---

## 12. 开发顺序（建议）

1. **P0** 修编译 → 加 V2 开关 → 路由隔离 → 验证旧功能不变。**这一步不做，后面任何验证都不可信。**
2. **P1** 独立库 + 种子 + 只读接口：先把「灰烬王国」看得见。
3. **P2** L0/L1 + 单 Tick + 事件闭环：让世界真正动起来，这是 Demo 的核心价值。
4. **P3** LLM 可选决策 + 干预 + 前端：让「AI 参与复杂决策」和「用户干预」可见。
5. 全部验收后再讨论 P4（分支、回放、迁移、生产化），不在本轮展开。

---

## 13. 待用户确认的关键决策

1. 是否接受「单世界、单分支、日 Tick、无快照回放」作为 Demo 边界？（建议接受）
2. V2 开关是否默认关闭、由 `milestone.yaml` 手动开启？（建议是）
3. 模型调用是否仅在未配置时静默降级 L1，配置后只限重点人物一次调用？（建议是）
4. 前端入口采用独立 `/v2/`，而不是改造现有 `/studio.html#world`？（建议是，避免污染 V1）
5. 是否同意 P0 先修复 `internal/task/service.go:446` 这一处与 V2 无关但阻塞构建的编译错误？（必须，否则无法验证）

> 确认以上后，再按 P0 → P3 顺序进入实际编码；本轮不修改任何业务代码。
