# Cosmic Odyssey 信息架构

复用 E10 的主题和嵌入交付。新入口 /v2/，原站保持独立。共用顶部 Universe / World / Branch 选择器、世界日期、当前序列及历史只读标记。分支用文字、图标和颜色同时区分。左侧导航，中区工作面，右侧证据与动作抽屉。窄屏抽屉变全屏。

|页面与 hash|主要数据和任务|交互边界|
|---|---|---|
|Universe Hub #hub|宇宙、世界列表、导入报告|创建、预检、查看隔离明细|
|World Workspace #world|state、entities、branches|查看规则及锁，发起编辑提案、分叉和采纳差异|
|Character Lab #characters|人物、目标、memory、knowledge|区分观察与推断，切换本人视角清空缓存|
|World Graph #graph|实体和有向关系|筛选边、聚焦邻居，Canvas 拖动只保存布局偏好|
|World Map #map|positions、mapId、图层与地点|按世界坐标显示，缺坐标进未定位列表，移动须提案|
|World Timeline #timeline|events、序列、分钟、因果|拖至已提交边界再读历史，按实体反查，历史另开支|
|Simulation Control #simulation|runs、ticks、预算|默认模拟支，单步、批量、暂停、恢复，区分暂停中与已暂停|
|Agent Command Center #agents|proposals、attempts|按权限查看依据、费用、拒绝原因、审核队列|

## 端到端行为

选中图节点后以 S、entityId、asOfSeq 跳地图或时间线。地图无位置时展示空态，禁止从关系布局推断经纬度。进入历史禁写，返回当前先刷新头。切换支取消请求、清空选区，丢弃迟到的旧作用域响应。提交时锁定按钮复用幂等键，409 展示差异，断线保留未提交草稿，禁止自动重发新键。

主支正式运行和采纳需显示世界名、基线序列、影响范围及费用上限。预算不足展示实际降级层级。图形提供键盘焦点、表格替代和减少动效选项。加载、无数据、无权、投影延迟、服务离线分开呈现。
