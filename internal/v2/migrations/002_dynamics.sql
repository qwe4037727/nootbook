-- The World V2.1: persistent economy, population, crisis, actions and world metrics.
-- Additive only: existing V2 tables and rows are preserved.

CREATE TABLE IF NOT EXISTS world_env (
    world_id TEXT PRIMARY KEY,
    day_index INTEGER NOT NULL DEFAULT 0,
    season TEXT NOT NULL DEFAULT 'spring',
    drought_bp INTEGER NOT NULL DEFAULT 0,
    rainfall_bp INTEGER NOT NULL DEFAULT 10000,
    weather TEXT NOT NULL DEFAULT 'clear',
    last_reported_drought_bp INTEGER NOT NULL DEFAULT -1,
    updated_tick INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS city_state (
    world_id TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    population INTEGER NOT NULL DEFAULT 0,
    initial_population INTEGER NOT NULL DEFAULT 0,
    stability_bp INTEGER NOT NULL DEFAULT 7000,
    order_bp INTEGER NOT NULL DEFAULT 7500,
    productivity_bp INTEGER NOT NULL DEFAULT 10000,
    crisis_level INTEGER NOT NULL DEFAULT 0,
    crisis_started_tick INTEGER NOT NULL DEFAULT 0,
    crisis_good_days INTEGER NOT NULL DEFAULT 0,
    crisis_worse_days INTEGER NOT NULL DEFAULT 0,
    decline_days INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    unmet_grain INTEGER NOT NULL DEFAULT 0,
    unmet_water INTEGER NOT NULL DEFAULT 0,
    last_grain_prod INTEGER NOT NULL DEFAULT 0,
    last_grain_cons INTEGER NOT NULL DEFAULT 0,
    last_water_prod INTEGER NOT NULL DEFAULT 0,
    last_water_cons INTEGER NOT NULL DEFAULT 0,
    last_charcoal_prod INTEGER NOT NULL DEFAULT 0,
    last_charcoal_cons INTEGER NOT NULL DEFAULT 0,
    birth_acc INTEGER NOT NULL DEFAULT 0,
    death_acc INTEGER NOT NULL DEFAULT 0,
    rationing_until_tick INTEGER NOT NULL DEFAULT 0,
    rationing_reduction_bp INTEGER NOT NULL DEFAULT 0,
    boost_until_tick INTEGER NOT NULL DEFAULT 0,
    boost_bp INTEGER NOT NULL DEFAULT 0,
    updated_tick INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, entity_id)
);

CREATE TABLE IF NOT EXISTS character_state (
    world_id TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    location_id TEXT NOT NULL DEFAULT '',
    cooldown_until INTEGER NOT NULL DEFAULT 0,
    last_action_tick INTEGER NOT NULL DEFAULT 0,
    last_action_kind TEXT NOT NULL DEFAULT '',
    last_failure_reason TEXT NOT NULL DEFAULT '',
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    current_action_id TEXT NOT NULL DEFAULT '',
    strategy_json TEXT NOT NULL DEFAULT '{}',
    model_last_tick INTEGER NOT NULL DEFAULT 0,
    updated_tick INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, entity_id)
);

CREATE TABLE IF NOT EXISTS character_action (
    id TEXT NOT NULL,
    world_id TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    target_id TEXT NOT NULL DEFAULT '',
    args_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'active',
    progress_bp INTEGER NOT NULL DEFAULT 0,
    started_tick INTEGER NOT NULL DEFAULT 0,
    due_tick INTEGER NOT NULL DEFAULT 0,
    completed_tick INTEGER NOT NULL DEFAULT 0,
    result_json TEXT NOT NULL DEFAULT '{}',
    reason TEXT NOT NULL DEFAULT '',
    source_seq INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, id)
);
CREATE INDEX IF NOT EXISTS idx_v2_action_actor ON character_action(world_id, actor_id, status);

CREATE TABLE IF NOT EXISTS faction_state (
    world_id TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    last_action_tick INTEGER NOT NULL DEFAULT 0,
    strategy_json TEXT NOT NULL DEFAULT '{}',
    updated_tick INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (world_id, entity_id)
);

CREATE TABLE IF NOT EXISTS world_metrics (
    world_id TEXT PRIMARY KEY,
    produced_json TEXT NOT NULL DEFAULT '{}',
    consumed_json TEXT NOT NULL DEFAULT '{}',
    spoiled_json TEXT NOT NULL DEFAULT '{}',
    unmet_json TEXT NOT NULL DEFAULT '{}',
    prices_json TEXT NOT NULL DEFAULT '{}',
    trades INTEGER NOT NULL DEFAULT 0,
    migrations INTEGER NOT NULL DEFAULT 0,
    actions_total INTEGER NOT NULL DEFAULT 0,
    actions_succeeded INTEGER NOT NULL DEFAULT 0,
    actions_failed INTEGER NOT NULL DEFAULT 0,
    relation_changes INTEGER NOT NULL DEFAULT 0,
    crises_started INTEGER NOT NULL DEFAULT 0,
    crises_resolved INTEGER NOT NULL DEFAULT 0,
    effective_events INTEGER NOT NULL DEFAULT 0,
    updated_tick INTEGER NOT NULL DEFAULT 0
);
