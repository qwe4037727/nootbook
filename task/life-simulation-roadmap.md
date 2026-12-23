# 人生模拟实现路线

[产品要求](../README.md) · [现状盘点及详细设计](../docs/life-simulation-design.md) · [文档索引](../docs/README.md)

以下阶段为拟议工作。代码落点按现有模块列出，新增数据结构沿用 `internal/v2` 的迁移机制。每阶段在独立数据目录记录种子、操作步骤、时钟与事件序列及预期，先用确定性规则或模型桩验收链路。

| 阶段 | 依赖与开发顺序 | 主要代码落点 | 通过条件 |
| --- | --- | --- | --- |
| 0 基线与兼容 | 记录新库、旧 V2 库与写作库的加载行为；制作两聚落、家庭和短寿命夹具；锁定首期数据契约 | [seed.go](../internal/v2/seed.go)、[store.go](../internal/v2/store.go)、[路由](../internal/app/router.go)、[测试入口](../internal/v2/api_test.go) | 新旧夹具可分别启动，V2 默认关闭时写作入口可用；备份可恢复；日级世界样例已有基线输出 |
| 1 人生内核 | 依赖 0。先迁移分钟基线、个人身份和行动记录，再建立单写者结算；复用日规则作为跨日结算边界 | [migrations](../internal/v2/migrations)、[sim.go](../internal/v2/sim.go)、[store.go](../internal/v2/store.go)、[actor.go](../internal/v2/actor.go) | 相同种子重复运行产生同一结果；跨日生产只结算一次；同分钟死亡优先于行动完成；重试、重启与并发不产生重复工资、死亡或出生事件 |
| 2 第一段可玩人生 | 依赖 1。接入局部角色页面、手动 1:1 和人物知识查询；串联出生、成长、探索、工作休息、NPC 交谈和死亡回顾 | [V2 API](../internal/v2/api.go)、[决策](../internal/v2/decisions.go)、[V2 前端](../web/v2/index.html)、[客户端 API](../web/v2/api.js) | 新玩家从随机家庭开始，沿路步行后才可到达邻镇，资格不足有明确反馈；工资、关系、身体状态与事件吻合；死后停止身体操作，回顾能定位事件，NPC 继续生活 |
| 3 三种控制与调速 | 依赖 1，联调依赖 2。接入模型意图、规则自主决策、倍率及目标时长；实现切换版本和计划中断 | [decisions.go](../internal/v2/decisions.go)、[v22_decisions.go](../internal/v2/v22_decisions.go)、[api.go](../internal/v2/api.go)、[模拟界面](../web/v2/simulation.js) | 手动 60 秒推进 1 分钟；加速与逐步推进在相同意图和随机输入下有相同事实与余额；行动在三种方式切换中保持进度；旧模型响应、凭空物品及无路传送被拒绝 |
| 4 灵魂与未来重生 | 依赖 2、3。完善魂档与带出处的回顾，追加随机出生窗口及第二世启动 | [migrations](../internal/v2/migrations)、[store.go](../internal/v2/store.go)、[api.go](../internal/v2/api.go)、[时间线界面](../web/v2/timeline.js) | 故人后续随世界推进可见；重复发起重生只生成一个新人物；验证知识、语言、技能经验可查，财产和关系按新身体生成；无候选时可恢复，源世界历史可追溯 |
| 5 可恢复历史与过去重生 | 依赖 4 和过去重生产品决策。先验证检查点与事件重放，再实现获准的历史模型与出生抽样 | [store.go](../internal/v2/store.go)、[sim.go](../internal/v2/sim.go)、[migrations](../internal/v2/migrations)、[时间线界面](../web/v2/timeline.js) | 同一时点快照重放与原投影相同；损坏版本或缺失事件拒绝恢复；若采用分支，父谱系历史保持完整，新生家属、年龄、经济条件及两世重叠可追溯到目标时点 |
| 6 扩展世界生活 | 依赖 4 的可玩及数据稳定性；跨时代功能依赖 5。分批深化家庭、职业、信息传播、地理和长期社会变化 | [经济](../internal/v2/economy.go)、[危机](../internal/v2/crisis.go)、[环境](../internal/v2/environment.go)、[地图舞台](../web/v2/mapstage.js) | 每批扩展提供玩家可操作场景、长期回归数据及资源和事件一致性证据；3D 表现以实际交互需求验收 |

## 验收执行

- 基线和每阶段先运行 `go test ./...`。涉及角色视图、地图或前端依赖时运行 `node --test web/v2/tests/p1.test.cjs` 和 `node --expose-internals web/v2/tools/check-layer-deps.cjs`。
- 阶段 1 至 5 用独立存档测试正常链路、旧库打开、事务失败、重复提交和进程重启。事件验收至少对照时钟、事件序号和因果、人物位置与年龄、资源守恒、当前行动以及可见知识。
- 从阶段 2 起使用真实 HTTP 与浏览器操作形成验收记录，保存种子、夹具版本、操作和结果。阶段 3 使用模型桩覆盖超时、非法意图和过期结果，模型体验另用真实服务验证。
- 每阶段把结果写入对应验收记录。运行开关沿用 [milestone.yaml 样例](../milestone.yaml)管理；玩家入口的发布策略由阶段验收决定。
