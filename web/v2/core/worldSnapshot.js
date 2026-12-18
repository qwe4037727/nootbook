(function (root) {
  "use strict";
  // WorldSnapshot：REV3 §8.2 —— 只表达模拟状态，不携带任何地形数据。
  // 封装 state.js load() 的产物：state.data(world/cities/...) + entities/relations/events/characters。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});

  const SNAPSHOT_VERSION = 1;

  // 从 state.js 的 TW.S 快照产物构建 WorldSnapshot（纯函数，不改原对象）。
  function buildWorldSnapshot(state, opts) {
    const o = opts || {};
    const data = state.data || {};
    const world = data.world || {};
    const events = state.events || [];
    return Object.freeze({
      worldId: world.id || o.worldId || null,
      headSeq: world.headSeq != null ? world.headSeq : (o.headSeq || 0),
      version: SNAPSHOT_VERSION,
      tickNo: world.tickNo != null ? world.tickNo : (o.tickNo || 0),
      createdAt: world.createdAt != null ? world.createdAt : (o.createdAt || null),
      source: "/api/v2/worlds/{w}/state",
      entities: (state.entities || []).slice(),
      relations: (state.relations || []).slice(),
      events: events.slice(),
      characters: (state.people || []).slice(),
      cities: (data.cities || []).slice()
    });
  }

  // 事件水位一致性：headSeq 与已缓存事件最大 seq 一致（与后端 version_conflict 语义对齐）。
  function validateHead(snapshot) {
    const errs = [];
    if (!snapshot.worldId) errs.push("worldId 缺失");
    if (!(snapshot.headSeq >= 0)) errs.push("headSeq 非法");
    if (snapshot.version !== SNAPSHOT_VERSION) errs.push("version 不匹配");
    const maxSeq = snapshot.events.reduce((m, e) => Math.max(m, Number(e.seq) || 0), 0);
    if (maxSeq > snapshot.headSeq) errs.push("事件最大 seq(" + maxSeq + ") 超过 headSeq(" + snapshot.headSeq + ")");
    return errs;
  }

  function sameWorld(a, b) {
    return !!a && !!b && a.worldId === b.worldId && a.createdAt === b.createdAt;
  }

  const api = Object.freeze({ SNAPSHOT_VERSION, buildWorldSnapshot, validateHead, sameWorld });
  core.worldSnapshot = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
