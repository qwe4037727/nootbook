# 离线迁移与恢复手册（未来执行）

## 物理布局与版本

在旧项目目录树以外配置独立根，按 universe ID 建文件。单独的目录清单通过扫描已发布文件的不可变标识重建，创建使用独占临时文件、校验和原子发布，创建回执与文件一起保存。每库 schema_migration(version INTEGER PRIMARY KEY,checksum TEXT,applied_ms INTEGER)。仅新库顺序升级，逐版事务核对校验和，未知较新版本拒写。升级前保留可验证副本，回退运行旧兼容版本或恢复独立副本，禁止破坏性降表。

## 采集顺序

1. 由 E2 projects.dir 定位每个来源，涵盖默认项目，去重规范路径。停止旧运行时和外部写入，确认无活动写者。复制整个数据根和外置项目目录，包含 projects.db、各 agent.db、存在的 WAL/SHM、JSON、章节、图片、备份及未知文件。敏感配置仅受限备份，不进模型。逐文件记录相对路径、长度、SHA-256，复制前后源摘要变化即作废。
2. 保留不可变备份和第二份演练副本。仅在演练副本恢复 SQLite 一致状态并做 integrity_check，比较索引与目录、文件清单和可读性。禁止启动可能初始化文件的旧服务。坏文件、缺目录、未知版本输出阻塞报告。实际备份大小、遗留版本待确认。
3. 预检只写独立报告。建议每旧项目对应一个新 World，由作者选择归属 Universe。暂存 import_batch(id,project_id,manifest_hash,mapping_rev,status,cursor)，唯一项目、摘要、版本。import_item(batch_id,source_kind,source_key,raw_hash,target_id,disposition,reason) 以前三列为键。原始定位含文件与数组下标或表与主键。目标 ID 由来源项目、类型、稳定旧 ID 派生，无 ID 记录冻结定位待核。跨批同 ID 不同内容报告差异，不覆盖。
4. 先建身份映射，再解引用。隔离缺端点、同名异人和锁冲突。所有候选默认 Draft。审核清单冻结来源摘要、字段映射、排除理由和版本。审批后引擎在未发布世界按依赖顺序分批发出导入事件，每批命令键为批次加区间，游标同事务。提交完成后全量回放比对，最后发布。源已变化则重新预检。

## 字段处理清单

|来源（证据编号）|目标与异常处理|
|---|---|
|knowledge.json 的 Characters、World 与 kb_entry（E1、E7、E12）|角色建 entity/profile，设定先作 evidence，扩展按 kind 建实体。setting 影子行只归档，禁止复活。别名、来源、未知 fields 保留原文索引|
|kb_field_lock、kb_relation（E12）|按新 ID 恢复锁及有向边，起止章保留出处，未确认世界分钟不造有效区间|
|kb_timeline_event、memory/events.json（E12）|用 source_event_id 对照，保留两个出处。仅确有主体和观察依据时生成 Memory，叙述顺序不充当事件序列|
|memory/states.json（E6、E12）|以 SubjectID、Category、Attribute 匹配白名单，Value 逐单位解析，保留 ValidFromEvent 和 LastConfirmedChapter。无法定型仅作证据|
|memory/cognitions.json（E6、E12）|按 SubjectID 私有建记忆，Content 作 claim，KnowledgeItemID 与 KnownSinceEvent 追源。旧状态逐值审核，无法证实默认 Hypothesis，主体或时间不明隔离|
|threads、plans、drafts、changesets、commits、entity_candidates（E12）|归档并保留链路，计划可单独提议 Goal，不执行旧草稿|
|章节、project.json、StyleProfile、任务、报告（E3、E5–E7）|留在旧工作区和备份，仅挂只读来源引用，不作为运行输入|

## 切换与撤回

按来源逐类验证原始条数 = 已映射 + 仅归档 + 隔离，按源行计而非目标行。必需锁、主体、边端点未决数须为零。逐项核对中文、别名、原文定位和摘要。恢复副本实读成功后才启用。旧端重新开放后独立演进，无双写。撤回先暂停 V2 并封存新增日志、数据库和清单，关入口，复核旧源后回旧工作区。V2 新进展仅在重新挂载兼容库后可见，不反向覆盖旧资料。
