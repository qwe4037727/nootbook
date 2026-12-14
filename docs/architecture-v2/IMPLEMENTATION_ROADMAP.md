# 阶段 B · 实施任务单

均为未来任务。P0 基础 T01–03，P1 历史隔离 T04–05，P2 模拟 T06–09，P3 数据 T10–11（预检可提前），P4 应用 T12–14，P5 发布 T15。每项独立提交，依赖验收后开始，禁止顺带删除旧功能。

路径相对仓库。core、sqlite、simulation、event、character、provider、legacy、orchestrator、api 目录统一加 internal/v2/。新增文件范围还包括每项对应 Go 包的 tNN_test.go、internal/v2/integration/tNN_test.go，Web 任务另加 tests/web/v2/tNN.test.js。有编号迁移另增 internal/v2/sqlite/migrations/NNN.sql，由 schema.go 嵌入目录。新增表按数据模型执行，扩表同时更新状态编码、分支复制、回放和版本兼容用例。回滚均保留已写数据。

## T01 开关与路由隔离

- **任务目标**　在项目解析前拦截新请求，确保关闭功能不改变旧路径

- **依赖任务**　无
- **修改文件范围**　internal/milestone/milestone.go、internal/app/router.go、main.go
- **新增文件范围**　api/router.go
- **数据库迁移要求**　无
- **API 变化**　预留 V2 前缀，关闭时 404
- **前端影响**　无
- **单元测试**　缺开关默认关
- **集成测试**　带旧 Cookie 访问新前缀
- **验收标准**　不进入默认项目，旧接口响应不变
- **回滚策略**　撤销分流
- **风险**　误走旧 Handler

## T02 建立作用域与独立库

- **任务目标**　按宇宙创建独立文件并验证分支复合键

- **依赖任务**　01
- **修改文件范围**　无
- **新增文件范围**　core/types.go、sqlite/open.go、sqlite/schema.go
- **数据库迁移要求**　001 建 universe/world/branch、版本表和目录回执
- **API 变化**　无
- **前端影响**　无
- **单元测试**　非法 ID、重复主支
- **集成测试**　重复建库与中断升级
- **验收标准**　版本一致且旧库摘要不变
- **回滚策略**　隔离未发布库
- **风险**　目录冲突

## T03 创世与事件原子提交

- **任务目标**　让创世和编辑使用同一幂等事务

- **依赖任务**　02
- **修改文件范围**　sqlite/schema.go
- **新增文件范围**　event/apply.go、simulation/command.go、sqlite/commit.go
- **数据库迁移要求**　002 建 state_head、event_log、command、entity、metric、relation、position、rule、evidence、field_lock、event_subject
- **API 变化**　内部创建与编辑命令
- **前端影响**　无
- **单元测试**　前值与单位
- **集成测试**　并发同键和事务断点
- **验收标准**　同键仅一个结果，失败零半写
- **回滚策略**　关闭提交端口
- **风险**　事务跨连接

## T04 快照与投影重放

- **任务目标**　从任意合法提交点恢复领域状态并重建时间线

- **依赖任务**　03
- **修改文件范围**　event/apply.go
- **新增文件范围**　event/replay.go、sqlite/snapshot.go、sqlite/project.go
- **数据库迁移要求**　003 建 snapshot、projection_cursor、timeline_index
- **API 变化**　内部历史查询
- **前端影响**　无
- **单元测试**　未知版本、摘要校验
- **集成测试**　破坏最近快照再恢复
- **验收标准**　创世重放与快照恢复一致
- **回滚策略**　禁用快照改全量重放
- **风险**　旧解码器丢失

## T05 隔离分支与差异

- **任务目标**　从固定父序列派生可写副本并输出三方差异

- **依赖任务**　04
- **修改文件范围**　sqlite/commit.go
- **新增文件范围**　simulation/fork.go、sqlite/fork.go
- **数据库迁移要求**　无，使用 001 分支键
- **API 变化**　内部 fork、diff
- **前端影响**　无
- **单元测试**　谱系与边界
- **集成测试**　父子并发写同实体
- **验收标准**　互不影响且可回查父前缀
- **回滚策略**　封存子支
- **风险**　复制遗漏私有行

## T06 时间推进与恢复

- **任务目标**　支持日内跳时、分段积分及暂停后续跑

- **依赖任务**　05
- **修改文件范围**　simulation/command.go、event/apply.go、sqlite/fork.go
- **新增文件范围**　simulation/clock.go、simulation/run.go、sqlite/run.go
- **数据库迁移要求**　004 建 run、tick、effect、timer、control_audit
- **API 变化**　内部 step、batch、pause、resume
- **前端影响**　无
- **单元测试**　跨日及余数
- **集成测试**　各阶段中断、旧租约提交
- **验收标准**　恢复结果等同连续运行
- **回滚策略**　暂停并保留游标
- **风险**　重复结算

## T07 人物知识与记忆

- **任务目标**　只向角色提供当时已知且仍获授权的事实

- **依赖任务**　06
- **修改文件范围**　event/apply.go、sqlite/fork.go
- **新增文件范围**　character/view.go、character/knowledge.go、sqlite/character.go
- **数据库迁移要求**　005 建 profile、goal、knowledge、memory
- **API 变化**　内部角色切片
- **前端影响**　无
- **单元测试**　撤销与转述
- **集成测试**　两人两支交换查询
- **验收标准**　未授权片段出现零次
- **回滚策略**　停用角色决策
- **风险**　缓存串支

## T08 动作验证与 L0/L1

- **任务目标**　在无模型条件下完成提案校验和资源裁决

- **依赖任务**　07
- **修改文件范围**　simulation/run.go、event/apply.go
- **新增文件范围**　simulation/validate.go、simulation/rules.go、simulation/resolve.go
- **数据库迁移要求**　006 建 proposal、proposal_fact 和审核记录
- **API 变化**　内部提交、审核和采纳
- **前端影响**　无
- **单元测试**　七步顺序、字段锁
- **集成测试**　争用席位、过期采纳
- **验收标准**　守恒且无越权事件
- **回滚策略**　禁用行动只读
- **风险**　审核后状态变化

## T09 预算及 L2/L3

- **任务目标**　将每次模型尝试纳入预算并支持本地降级

- **依赖任务**　08
- **修改文件范围**　simulation/run.go、internal/llm/client.go
- **新增文件范围**　orchestrator/plan.go、provider/chat.go、sqlite/budget.go
- **数据库迁移要求**　007 建 budget、attempt、策略版本表
- **API 变化**　内部决策端口
- **前端影响**　无
- **单元测试**　预留和退费
- **集成测试**　假模型超时、乱序、重启
- **验收标准**　上限不超，降级可解释
- **回滚策略**　关闭模型回 L1
- **风险**　隐式重试

## T10 离线预检与映射

- **任务目标**　对冻结副本逐行建立来源映射和隔离清单

- **依赖任务**　02
- **修改文件范围**　无
- **新增文件范围**　legacy/scan.go、legacy/map.go、cmd/v2check/main.go
- **数据库迁移要求**　无，仅副本报告
- **API 变化**　离线命令
- **前端影响**　无
- **单元测试**　旧 ID 与影子行
- **集成测试**　混合来源和缺损文件
- **验收标准**　每条有去向且源摘要不变
- **回滚策略**　封存报告
- **风险**　遗漏外置目录

## T11 审核导入与恢复演练

- **任务目标**　只发布经过审核且可回放的数据批次

- **依赖任务**　09、10
- **修改文件范围**　legacy/map.go、event/apply.go
- **新增文件范围**　simulation/import.go、sqlite/import.go
- **数据库迁移要求**　008 建 import_batch、import_item 及发布状态
- **API 变化**　内部预检批准
- **前端影响**　无
- **单元测试**　摘要变化拒绝
- **集成测试**　分批断电、重跑与恢复副本
- **验收标准**　零重复、零未解必需引用
- **回滚策略**　撤下发布标记留库
- **风险**　源端漂移

## T12 接入 HTTP 与权限

- **任务目标**　绑定认证主体与分支，将所有领域写请求交给引擎

- **依赖任务**　11
- **修改文件范围**　main.go、api/router.go
- **新增文件范围**　api/auth.go、api/read.go、api/write.go、api/import.go
- **数据库迁移要求**　009 建资源级幂等回执与授权审计
- **API 变化**　开放 API 文档全表，含控制和导入
- **前端影响**　提供新客户端契约
- **单元测试**　错误码与游标
- **集成测试**　httptest 验证越权、重试、旧路由
- **验收标准**　所有写入口经过授权，旧路径不变
- **回滚策略**　关闭写开关
- **风险**　身份边界待确认

## T13 只读工作区与三视图

- **任务目标**　用同一历史边界浏览人物、关系、空间和事件

- **依赖任务**　12
- **修改文件范围**　internal/app/router.go、web/index.html
- **新增文件范围**　web/v2/index.html、web/v2/client.js、web/v2/shell.js、web/v2/views.js、web/v2/theme.css
- **数据库迁移要求**　无
- **API 变化**　消费目录、状态、人物和历史 GET
- **前端影响**　Hub、Workspace、Lab、Graph、Map、Timeline
- **单元测试**　坐标与序列解析
- **集成测试**　嵌入资源、切支迟到响应
- **验收标准**　三视图联动且历史禁写
- **回滚策略**　隐藏入口
- **风险**　旧缓存污染

## T14 控制台与审核闭环

- **任务目标**　让作者完成从隔离试跑到显式采纳的全过程

- **依赖任务**　13
- **修改文件范围**　web/v2/shell.js、web/v2/client.js
- **新增文件范围**　web/v2/control.js、web/v2/agents.js、web/v2/import.js
- **数据库迁移要求**　无
- **API 变化**　消费 POST 及进度 GET
- **前端影响**　补齐运行、采纳、导入和 Agent 页
- **单元测试**　按钮去重与冲突
- **集成测试**　导入后分叉、暂停、恢复、审核
- **验收标准**　主支仅在显式授权后变化
- **回滚策略**　切回只读界面
- **风险**　误操作主支

## T15 灰度切换与撤回

- **任务目标**　验证撤回后能同时保留旧资料和新进展

- **依赖任务**　14
- **修改文件范围**　milestone.yaml
- **新增文件范围**　docs/architecture-v2/ROLLOUT.md
- **数据库迁移要求**　无，核验 001–009 和备份
- **API 变化**　按开关逐步启用
- **前端影响**　先只读后开放试点
- **单元测试**　配置组合
- **集成测试**　副本端到端与撤回演练
- **验收标准**　验收矩阵全部有记录后才放量
- **回滚策略**　封存 V2，回旧入口
- **风险**　新旧资料分化
