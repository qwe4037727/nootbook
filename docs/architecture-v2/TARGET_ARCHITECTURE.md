# 目标架构与依赖

单进程 Go，嵌入 Web，SQLite 本地存储。以下包均为拟建，路径省略 internal/v2/。现有接线证据见 E8–E11。

|模块 / 包|承担的契约|允许的依赖|
|---|---|---|
|Universe / World Core · core|作用域、ID、值对象、分类、不变量、版本化规则定义|标准库|
|World Event Engine · event|事件信封、版本解码、纯 Apply、快照编码、投影游标|core|
|Character Engine · character|可见事实、记忆检索、目标评分、知识验证|core，只读视图|
|Simulation Engine · simulation|命令授权复核、时钟、规则、冲突裁决、生成事件、提交|core、event、character，定义事务和决策端口|
|Agent Orchestrator · orchestrator|调度、预算、结构化提案|core、character，定义模型和预算端口|
|Model Provider · provider|一次请求、超时、用量归一|orchestrator 的端口类型、internal/llm|
|Repository / Storage · sqlite|实现事务、读视图、租约、预算、投影存储|core、event、simulation 和 orchestrator 的端口类型|
|Application API · api|身份、作用域、参数、错误映射|core、simulation、只读查询接口|
|Web Presentation · web/v2|展示与提交命令|仅 HTTP 契约|

main.go 为装配入口，internal/app/router.go 只分发。接口由使用者定义，决策输入输出放 core，具体适配器在入口注入。legacy 离线工具只产候选包，交给引擎导入。禁止 core 反向引用，禁止 API、Agent 取得数据库句柄。用 Go 导入图测试并检查构造器暴露类型。

## 三条路径

1. 命令从 API 进入 Engine。读取一致视图后释放连接，调用决策端口。短写事务内复核版本，追加事件并归约，提交后返回序列范围。
2. 查询从 API 走只读端口。当前值查 State，历史查 Replay，列表可查带水位的投影。通知只提示重新拉取。
3. 运行控制与费用记录可独立提交，但无权推进时钟。恢复器取得新代次后重放已提交段，未完成工作按 Tick 协议续跑。

每个 Universe 一个独立文件，内含多个 World。显式 Universe ID 由本地注册目录解析，拒绝路径片段。跨宇宙无事务。单文件单写队列，模型等待在队列外。首版只支持本机可信进程，包隔离不构成第三方代码沙箱。
