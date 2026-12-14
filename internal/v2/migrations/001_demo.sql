-- The World V2 Demo schema. One independent SQLite file, one world, one main timeline.

CREATE TABLE IF NOT EXISTS schema_migration (
    version INTEGER PRIMARY KEY,
    applied_ms INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS world (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    seed TEXT NOT NULL,
    tick_no INTEGER NOT NULL DEFAULT 0,
    head_seq INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    created_ms INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS entity (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    name TEXT NOT NULL,
    location_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    attrs_json TEXT NOT NULL DEFAULT '{}',
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v2_entity_kind ON entity(world_id, kind);

CREATE TABLE IF NOT EXISTS relation (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    src_id TEXT NOT NULL,
    dst_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    strength INTEGER NOT NULL DEFAULT 0,
    note TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v2_relation_src ON relation(world_id, src_id);
CREATE INDEX IF NOT EXISTS idx_v2_relation_dst ON relation(world_id, dst_id);

CREATE TABLE IF NOT EXISTS resource_stock (
    world_id TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    resource_key TEXT NOT NULL,
    amount INTEGER NOT NULL,
    unit TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (world_id, entity_id, resource_key)
);
CREATE INDEX IF NOT EXISTS idx_v2_stock_key ON resource_stock(world_id, resource_key);

CREATE TABLE IF NOT EXISTS rule (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    opcode TEXT NOT NULL,
    priority INTEGER NOT NULL DEFAULT 0,
    enabled INTEGER NOT NULL DEFAULT 1,
    config_json TEXT NOT NULL DEFAULT '{}',
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v2_rule_priority ON rule(world_id, priority);

CREATE TABLE IF NOT EXISTS character_profile (
    world_id TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    persona TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL DEFAULT '',
    visibility TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (world_id, entity_id)
);

CREATE TABLE IF NOT EXISTS character_goal (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    owner_id TEXT NOT NULL,
    target_id TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL,
    priority INTEGER NOT NULL DEFAULT 0,
    progress_bp INTEGER NOT NULL DEFAULT 0,
    deadline_tick INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v2_goal_owner ON character_goal(world_id, owner_id, status);

CREATE TABLE IF NOT EXISTS character_memory (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    owner_id TEXT NOT NULL,
    at_tick INTEGER NOT NULL DEFAULT 0,
    summary TEXT NOT NULL,
    source_seq INTEGER NOT NULL DEFAULT 0,
    salience_bp INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v2_memory_owner ON character_memory(world_id, owner_id, at_tick);

CREATE TABLE IF NOT EXISTS character_knowledge (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    owner_id TEXT NOT NULL,
    fact_key TEXT NOT NULL,
    claim TEXT NOT NULL,
    class TEXT NOT NULL,
    confidence_bp INTEGER NOT NULL DEFAULT 0,
    source_memory_id TEXT NOT NULL DEFAULT '',
    known_tick INTEGER NOT NULL DEFAULT 0,
    revoked_tick INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v2_knowledge_owner ON character_knowledge(world_id, owner_id, fact_key);

CREATE TABLE IF NOT EXISTS world_event (
    seq INTEGER NOT NULL,
    world_id TEXT NOT NULL,
    tick_no INTEGER NOT NULL DEFAULT 0,
    minute INTEGER NOT NULL DEFAULT 0,
    actor_id TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL,
    summary TEXT NOT NULL,
    class TEXT NOT NULL DEFAULT 'Canon',
    cause_seq INTEGER NOT NULL DEFAULT 0,
    payload_json TEXT NOT NULL DEFAULT '{}',
    created_ms INTEGER NOT NULL,
    PRIMARY KEY (world_id, seq)
);
CREATE INDEX IF NOT EXISTS idx_v2_event_tick ON world_event(world_id, tick_no, seq);
CREATE INDEX IF NOT EXISTS idx_v2_event_actor ON world_event(world_id, actor_id, seq);

CREATE TABLE IF NOT EXISTS proposal (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    actor_id TEXT NOT NULL DEFAULT '',
    issuer TEXT NOT NULL,
    kind TEXT NOT NULL,
    target_id TEXT NOT NULL DEFAULT '',
    args_json TEXT NOT NULL DEFAULT '{}',
    facts_json TEXT NOT NULL DEFAULT '[]',
    status TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    base_seq INTEGER NOT NULL DEFAULT 0,
    created_ms INTEGER NOT NULL,
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v2_proposal_status ON proposal(world_id, status);

CREATE TABLE IF NOT EXISTS command_receipt (
    principal TEXT NOT NULL,
    idem_key TEXT NOT NULL,
    first_seq INTEGER NOT NULL,
    last_seq INTEGER NOT NULL,
    result_json TEXT NOT NULL,
    PRIMARY KEY (principal, idem_key)
);

CREATE TABLE IF NOT EXISTS sim_run (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    status TEXT NOT NULL,
    mode TEXT NOT NULL,
    target_tick INTEGER NOT NULL DEFAULT 0,
    completed_tick INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, id)
);
