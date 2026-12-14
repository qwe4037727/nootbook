# The World V2 · 工程实施基线

目标是让作者创建世界、设置规则、观察人物决策，在隔离分支推演并审核采纳。冻结 Go + Web + SQLite 模块化单体、日 Tick 与分钟事件、L0–L3 混合模拟。当前交付仅含设计和任务单。

## 阅读顺序

- [现状审计与迁移映射](CURRENT_CODE_MAPPING.md)
- [目标架构与依赖](TARGET_ARCHITECTURE.md)
- [目标逻辑表与约束](WORLD_DATA_MODEL.md)
- [World State 读写与不变量](WORLD_STATE_DESIGN.md)
- [事件存储、恢复与分叉](EVENT_SOURCING_DESIGN.md)
- [混合时间与恢复协议](HYBRID_TIME_ENGINE.md)
- [分层驱动与确定性裁决](HYBRID_SIMULATION_ENGINE.md)
- [角色记忆、知识和目标](CHARACTER_INTELLIGENCE.md)
- [Agent 编排、权限与费用](AGENT_ORCHESTRATION.md)
- [Application API 目标契约](API_DESIGN.md)
- [离线迁移与恢复手册（未来执行）](DATABASE_MIGRATION.md)
- [Cosmic Odyssey 信息架构](FRONTEND_INFORMATION_ARCHITECTURE.md)
- [阶段 B · 实施任务单](IMPLEMENTATION_ROADMAP.md)
- [测试与发布门槛](TESTING_AND_ACCEPTANCE.md)
- [决策记录与风险](RISKS_AND_DECISIONS.md)

## 首个可验证闭环

从 T01 开始，T03 完成后在临时库创建世界，提交一次编辑并重试同键，确认只有一组事件。T05 从已提交边界分叉，证明主支摘要不变。T09 在子支跑完一天并离线回放。T11 才在授权副本演练资料导入。T15 前不得将试验结果自动写成正式事实。

现状以 CURRENT_CODE_MAPPING 的 E1–E12 为依据，其余文档为目标规格。直接复用嵌入交付、视觉资源和模型传输基础。重构聚合查询、写入边界、角色上下文和调度。章节、续写任务和文风分析留在兼容工作区。未确认项见决策记录。
