# Application API 目标契约

E9 旧路由保持。下表 U 为 /api/v2/universes，W 为 U/{u}/worlds/{w}，B 为 W/branches/{b}。路径参数必须逐层验证归属，禁止默认项目补齐。仅允许本机受信来源，写请求验证会话和防跨站令牌，角色和能力来自服务端。会话发放方式待确认，未配置拒写。

|方法和路径|请求|结果与权限|
|---|---|---|
|GET / POST U|分页 / name|可见宇宙 / 作者创建 201|
|GET / POST U/{u}/worlds|分页 / name,epochLabel,seed,ruleRev|目录 / 作者创建世界与 main，返回创世序列|
|GET / POST W/branches|列表 / parentId,forkSeq,expectedSeq|谱系 / 作者创建隔离支 201|
|GET B/state|asOfSeq 可选|头、摘要、阶段、统计。指定历史只读|
|GET B/entities、B/relations、B/positions|kind、entityId、mapId 按资源选用|分页实体、边或空间点|
|GET B/rules、B/characters/{id}、B/characters/{id}/goals|asOfSeq|授权规则、人物及目标|
|GET B/characters/{id}/memory 或 /knowledge|asOfSeq,cursor|本人或有审阅权作者的切片|
|GET B/events|afterSeq,throughSeq,entityId,limit|升序可见事件、nextCursor、projectionSeq|
|GET B/diff|sourceBranch,sourceSeq,baseSeq|作者读三方差异|
|POST B/proposals|expectedSeq,kind,targetId,args,facts|202 proposalId,status，支持 EditEntity、Move、AdoptSelection 等受限类型|
|GET B/proposals 或 B/proposals/{id}|status 或 ID|按提交者或审核权过滤|
|POST B/proposals/{id}/review|expectedSeq,decision,reason|作者拒绝或批准，返回终态或排队号|
|POST B/runs|expectedSeq,mode,count,policyRev,formal|操作员创建 202，主支另需作者授权|
|GET B/runs/{r}、其 /ticks 与 /attempts|cursor|进度、控制版本、可恢复阶段、脱敏调用账|
|POST B/runs/{r}/pause 或 /resume|controlRev|202 请求已记录，轮询至目标状态|
|GET / POST U/{u}/imports|批次列表 / 已登记副本 ID|作者查看或生成离线预检报告，禁止任意文件路径|
|POST U/{u}/imports/{i}/approve|manifestHash,selectionHash|作者确认冻结清单，202，GET 同一批次查进度|

## 幂等与分页

所有 POST 必带 Idempotency-Key。目录命令按父资源、主体和键持久化，控制命令按 Run 和版本，领域命令见事件协议。序列、分钟和费用等 64 位整数在 Web JSON 中用十进制字符串。列表默认 50、最大 200，游标绑定 S、权限、过滤和固定上界，过期重新读取。私有响应 no-store。

~~~http
POST /api/v2/universes/u1/worlds/w1/branches/b2/runs
Idempotency-Key: play-47
Content-Type: application/json

{"expectedSeq":"42","mode":"batch","count":3,"policyRev":"1","formal":false}
~~~

认证头省略。成功 202 返回 {"runId":"r9","status":"ready","controlRev":"1"}。重复请求返回同一 runId。单步 mode=step 固定一天，continuous 无 count。错误统一含 code、requestId、retryable 和获准查看的 currentSeq。400 非法结构，401 未认证，403 无能力，404 不可见资源，409 版本或键冲突，422 规则拒绝，429 限额，503 存储忙。409 先重读再以新键提交新意图。超时原样重试。
