-- The World V2.2: character attributes, dynamic goals, explainable decisions,
-- social interactions, causal event metadata and persistent effects.
-- Additive only: all existing tables and rows are preserved.

CREATE TABLE IF NOT EXISTS character_decision (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    tick_no INTEGER NOT NULL DEFAULT 0,
    chosen TEXT NOT NULL DEFAULT '',
    waited INTEGER NOT NULL DEFAULT 0,
    reason TEXT NOT NULL DEFAULT '',
    needs_json TEXT NOT NULL DEFAULT '{}',
    candidates_json TEXT NOT NULL DEFAULT '[]',
    facts_json TEXT NOT NULL DEFAULT '[]',
    goal_ids_json TEXT NOT NULL DEFAULT '[]',
    result_json TEXT NOT NULL DEFAULT '{}',
    cause_seq INTEGER NOT NULL DEFAULT 0,
    created_ms INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v22_decision_actor ON character_decision(world_id, actor_id, tick_no);

CREATE TABLE IF NOT EXISTS active_effect (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    source_seq INTEGER NOT NULL DEFAULT 0,
    kind TEXT NOT NULL,
    target_id TEXT NOT NULL DEFAULT '',
    magnitude_bp INTEGER NOT NULL DEFAULT 0,
    start_tick INTEGER NOT NULL DEFAULT 0,
    until_tick INTEGER NOT NULL DEFAULT 0,
    last_applied_tick INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    payload_json TEXT NOT NULL DEFAULT '{}',
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v22_effect_active ON active_effect(world_id, status, until_tick);

CREATE TABLE IF NOT EXISTS social_interaction (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    tick_no INTEGER NOT NULL DEFAULT 0,
    src_id TEXT NOT NULL,
    dst_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    motive TEXT NOT NULL DEFAULT '',
    outcome TEXT NOT NULL DEFAULT '',
    result_json TEXT NOT NULL DEFAULT '{}',
    source_seq INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v22_social_pair ON social_interaction(world_id, src_id, dst_id, tick_no);
