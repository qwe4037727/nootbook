# 目标逻辑表与约束

以下为建表规格，未执行 SQL。每个 Universe 文件只含一个 universe。S 表示 world_id、branch_id 两列，所有分支表主键、唯一约束、索引和同域外键隐含 S 前缀。首列为局部主键，多列用 + 连写。默认 TEXT NOT NULL，# 为 INTEGER（有符号 64 位），? 可空，% 为 BLOB。枚举用 CHECK，ID 由服务生成且永不复用。每连接启用外键，引用默认 RESTRICT。

|对象 / 表|字段|附加约束和索引|
|---|---|---|
|Universe universe|id,name,created_ms#|单行约束|
|World world|id,universe_id,name,epoch_label,created_ms#|外键 universe，索引 universe_id,name|
|SimulationBranch branch|S,parent_id?,fork_seq#?,base_hash,kind,status,created_ms#|同世界父键，main 每世界唯一，子必须有父和分叉点|
|WorldState state_head|S,seq#,minute#,tick_no#,phase,rule_rev#,rng_counter#,state_hash,log_hash|每支一行，数值非负|
|WorldEntity entity|id,kind,name,status,location_id?,class,last_seq#|location 引 entity，索引 kind,status 和 location_id|
|EntityRelation relation|id,src,dst,kind,strength#,since_min#,until_min#?,class,last_seq#|两端引 entity，分别索引端点,kind,until_min，结束大于开始|
|WorldRule rule|id+rev#,opcode,priority#,effective_min#,enabled#,config_json|索引 enabled,effective_min,priority，参数按 opcode 校验|
|WorldEvent event_log|seq#,id,command_id,ordinal#,minute#,tick_id?,actor_id?,kind,class,schema_rev#,rule_rev#,cause_id?,payload_json,prev_hash,hash,created_ms#|唯一 id 和 command_id,ordinal，索引 minute,seq 与 actor_id,seq|
|WorldSnapshot snapshot|seq#,codec_rev#,state_hash,log_hash,body%,checksum,created_ms#|仅提交边界，按 seq 倒序|
|SimulationRun run|id,status,mode,target_tick#,seed#,epoch#,lease_ms#,control_rev#,policy_rev#|活动状态部分唯一 S|
|SimulationTick tick|id,run_id,no#,start_min#,end_min#,status,cursor_min#,stage,base_seq#,end_seq#?,attempt#,error_code?|唯一 no，索引 run_id,status，引用 run|
|CharacterProfile profile|entity_id,persona,role,visibility,last_seq#|引 character 类实体|
|CharacterGoal goal|id,owner_id,target_id?,kind,priority#,progress_bp#,deadline_min#?,status|索引 owner_id,status,priority|
|CharacterMemory memory|id,owner_id,source_branch,source_seq#,at_min#,salience_bp#,summary,visibility|索引 owner_id,at_min|
|CharacterKnowledge knowledge|id,owner_id,fact_key,claim,confidence_bp#,source_memory_id,known_min#,revoked_min#?,class|索引 owner_id,fact_key,known_min，联合外键校验同一 owner|
|ActionProposal proposal|id,actor_id,issuer,kind,target_id?,base_seq#,tick_id?,level#,priority#,args_json,status,reason?,input_hash,expires_min#|索引 status,base_seq 和 tick_id,actor_id|

## 配套表

- metric(entity_id+key,value#,unit,last_seq#)，索引 key,value。position(entity_id,map_id,x#,y#,layer#)，索引 map_id,layer,x,y。地图使用局部网格，缺坐标不生成行。
- effect(id,entity_id,key,start_min#,end_min#,rate_per_hour#,carry#,last_min#)，索引 end_min。timer(id,due_min#,priority#,opcode,status)，索引 status,due_min,priority,id。
- command(id,principal,key,digest,first_seq#?,last_seq#?,result_json)，唯一 principal,key。projection_cursor(name,seq#,version#)。event_subject(seq#+entity_id)，反向索引 entity_id,seq。
- evidence(id,source_ref,digest,class,excerpt)，field_lock(entity_id+field,evidence_id)，proposal_fact(proposal_id+knowledge_id)。人物 owner 引 profile，目标和位置引实体。跨支来源只能指向已验证的祖先前缀或显式审核来源，不提供跨支普通查询。
- budget(run_id,calls_left#,tokens_left#,cost_left_micro#)，attempt(id,run_id,tick_id,actor_id,level#,reserved_micro#,tokens#,actual_micro#?,status,input_hash,response_ref?)。索引 run_id,status。bp 限 0–10000，布尔限 0/1，余额不得为负。
- 业务主数据使用结构列。JSON 限版本化事件差量、异构规则参数、动作参数和响应回执，热点字段升列并回填索引。快照仅作恢复加速。
