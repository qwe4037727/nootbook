# World State 读写与不变量

当前权威读取单元是同一 SQLite 读事务内的 state_head 加该 S 下的 entity、relation、metric、position、rule、profile、goal、memory、knowledge、effect、timer、field_lock 及其有效依据。身份目录与分支谱系为不可变元数据。运行租约、提案、费用、索引水位和导入暂存独立于世界真相。旧 StoryState 仅供提取（E6）。

## 分类与可见性

|分类|放置与准入|参与计算|
|---|---|---|
|Canon|主支经授权创建、审核或正式运行产生|主支规则依据|
|Observed|有观察主体和出处的记录|只影响该主体认知|
|Hypothesis|推断或传闻，保留置信度|可影响规划，不能证明客观前置条件|
|Simulation|子支推演结果，继承基线只读保留原出处|仅在该支有效|
|Draft|作者草稿、导入候选和未决提案|不入当前事实|

主支可以正式记录“甲相信某事”，其 claim 仍为 Hypothesis。分类与访问范围独立。分支新事件外层强制 Simulation，内层信念保留认识分类。分支不得更新继承行的来源，修改时写本支副本并记录新来源。

## 归约规则

- 初始空头 seq=0，首个 WorldCreated 固化日历、种子和规则集。每个事件都有唯一版本处理器，检查上一个值、同域引用、合法单位、边有效区间、锁及数值溢出。注销实体前同批关闭边、效果并清理位置引用，保留历史身份。
- 例如 MoveResolved v1 携带 entity、from、to、energyBefore、energyAfter。归约检查当前位置及体力前值，再更新 location_id 和 metric.last_seq。无位置网格时删除过时坐标。回放不重新计算路径消耗。
- 每次提交按表名、复合主键和列固定顺序编码，显式区分 null 与空串，整数用定长编码。state_hash 覆盖领域行及头部逻辑时间、规则和随机游标，排除物理分支键、哈希自身与墙钟。序列和日志摘要另验。首版全量计算，性能待测。
- 读请求返回 headSeq 和 stateHash。跨页固定 asOfSeq，旧版本走历史视图。发现头与日志末尾不一致即封写，旁路重建并核对后由引擎切换，禁止手改投影修复事实。
