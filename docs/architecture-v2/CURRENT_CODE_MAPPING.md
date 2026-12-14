# 现状审计与迁移映射

基准为工作树 HEAD 671235b，路径相对 nootbook-main。只审计源码，实际启用项、用户数据规模和历史格式分布待确认。下表首两列为现状，后两列为目标。下文 E 编号供其他文档引用。

|编号与模块|可定位的证据|保留、重构、退出与目标依赖|迁数、API 和兼容性|
|---|---|---|---|
|E1 internal/world|service.go 的 allEntries 合并 LoadKnowledge、字段锁和 ListKBEntries，跳过扩展 setting。SaveRelation 和 SaveTimelineEvent 调用存储。Snapshot(chapter) 按 introducedAt 筛选并读取 active 关系|保留旧浏览与证据，重写 Core 查询和 Engine 命令。章节视图不足以恢复指定序列|双源导入，快照不搬。旧 CRUD 留在旧库|
|E2 internal/project|manager.go 的 NewManager、initIndex、runtimeFor、Delete 使用 projects.db 的 projects.dir，删除流程停止服务并删除索引行|复用目录定位思路，项目降为来源。独立 Universe 目录管理生命周期|复制来源标识，不改项目接口，旧项目删除不得级联 V2|
|E3 internal/agents|context.go 的 loadProjectContext、chapterForAgent、canPropose；task_agent.go 的 TaskAgent.Run 读取 ListTasks 和 TaskStatusCounts|保留任务巡检，章节上下文退出模拟，重建角色视图供 Orchestrator|报告不转事实，旧 Agent 接口和记录留存|
|E4 internal/agentruntime|runtime.go 的 Input 暴露 Store 和 Client，Publish 的 seen 超过 4096 会重置，队满返回 false，PublishFromChange 接章节变化|保留旧通知，可参考 allowAgent 熔断。重写能力边界，Event Store 独立持久化|不搬队列，不用旧 Proposal 执行，旧调用者保持原契约|
|E5 internal/task|service.go 的 Create、Pause、Resume、validateBatchStart 使用任务与章节参数，824 行调用 bus.Publish|保留旧任务，借鉴暂停交互，Engine 新建 Run/Tick|任务不转 Tick，旧任务 API 继续服务原项目|
|E6 internal/novel|memory.go 的 StoryState.Value 是字符串，含 LastConfirmedChapter；Cognition 有 SubjectID、Content、KnowledgeItemID、KnownSinceEvent。project.go 的 Chapter.Meta、Knowledge.Style 和 StyleProfile|保留旧解析结构，章节与文风退出核心。Character 接管认知，Core 定义类型|分开迁移证据和信念，保留原始值，旧 DTO 不改|
|E7 internal/store|store.go 的 814–952 行处理 config/project/knowledge JSON 和章节路径，agent_db.go 的 158–162 行打开 agent.db，kb.go 的 SaveKBEntry、DeleteKBEntry 操作词条及锁和边|保留旧读写，仅在隔离副本提取，另建 SQLite Repository|不原位升级，不改变旧调用和文件格式|
|E8 internal/milestone|milestone.go 的 Load、defaults、apply、Validate 解析开关；internal/server/server.go 的 M2Enabled 控制 registerWorldRoutes|复用配置机制，单设 V2 总开关和写开关|无迁数，缺字段默认关，不借用 M2|
|E9 internal/server 与 internal/app|server/world.go 的 registerWorldRoutes 注册 /api/world/entries、relations、timeline、snapshot 等；app/router.go 的 ServeHTTP、resolveProjectID 按头、查询、Cookie、默认项目解析，有回退路径|保留旧 Handler，在解析项目之前独立分流 Application API|无迁数，新增 /api/v2/，缺作用域拒绝，旧 URL 不变|
|E10 web/ 与 main.go|main.go 的 go:embed web、app.NewRouter；web/index.html:9–14 引 cosmic.css 和 starfield；web/world-center.js:16 拼接旧地址；web/world-atlas.js:135–138 的 Canvas 标为词条 3D 关系图|直接复用静态资源与主题，适配 Graph 输入，另建 Map、Timeline 和 V2 客户端|不迁画布坐标，保留旧入口及请求|
|E11 internal/llm|client.go 的 NewClient、CompleteChat 和 357 行重试判断|复用传输，Provider 接管逐次计费|不复制配置密钥，旧调用保持|
|E12 internal/store 记忆与关系|memory.go 的 memoryDirName 和 commits.json；memory_init.go:512–519 列出记忆文件；memory_drafts.go:657–716 同时涉及多份文件；migrations/0002_m2_world.sql 定义 kb_entry、kb_field_lock、kb_relation、kb_timeline_event|按一致副本导入，Legacy Adapter 不参与运行时计算|锁、边、时间线、记忆逐项对账，原提交历史归档，无旧 API 变化|

## 容易遗漏的边界

E1 的查询结果已经过滤影子行，不能用返回条数当原始导入分母。E7 的 DeleteKBEntry 还会删除关联记录，迁移期间不能边改边扫。E4 的去重窗口不能提供跨重启恰好一次提交。E9 的默认项目回退必须在 V2 路由之前截断。
