(function (root) {
  "use strict";
  // Entity Interaction Interface：REV3 §6 —— DOM 委托与 WebGL 射线同构，返回稳定 entityId。
  // 纯装饰项（source.kind="none" 或 tags 含 decor）不可返回业务 entityId。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});
  const SG = core.sceneGraph || (typeof require !== "undefined" ? require("./sceneGraph.js") : null);

  function indexEntities(graph) {
    const map = new Map();
    (graph.entities || []).forEach(e => {
      if (map.has(e.id) && map.get(e.id) !== e) return;
      map.set(e.id, e);
    });
    return map;
  }

  // 从 DOM dataset 拾取：与 app.js 的 data-city-select/data-person/data-faction-select 对齐。
  function pickFromDataset(graph, dataset) {
    const map = indexEntities(graph);
    let id = dataset.citySelect || dataset.person || dataset.factionSelect || dataset.entityId || null;
    if (!id) return null;
    let e = map.get(id);
    // 回退：示意区等实体以 source.id（业务 ID）为键（REV3 §9.3：示意势力区可返回 factionId 供查看信息）
    if (!e) {
      e = (graph.entities || []).find(x => !SG.isDecor(x) && x.source && x.source.id === id) || null;
    }
    if (!e) return null;
    if (SG.isDecor(e)) return null; // 纯装饰项不返回业务 ID
    // 返回稳定业务 ID：示意区返回其 source.id（factionId），其余返回实体 id。
    const businessId = (e.source.kind === "config" && e.source.id) ? e.source.id : e.id;
    return {
      entityId: businessId,
      entityType: e.type,
      worldPos: centerOf(e),
      distance: 0
    };
  }

  function centerOf(e) {
    const g = e.geometry;
    if (g.kind === "Point") return g.position;
    if (g.kind === "Model") return g.anchor;
    if (g.kind === "Polygon") {
      const n = g.ring.length || 1;
      let x = 0, z = 0;
      g.ring.forEach(p => { x += p[0]; z += p[1]; });
      return { x: x / n, y: 0, z: z / n };
    }
    if (g.kind === "Path") {
      const n = g.points.length || 1;
      let x = 0, y = 0, z = 0;
      g.points.forEach(p => { x += p.x; y += p.y; z += p.z; });
      return { x: x / n, y: y / n, z: z / n };
    }
    return { x: 0, y: 0, z: 0 };
  }

  // WebGL 射线拾取接口：P2 实现，P1 只定义契约（由 Renderer 注入实现）。
  function createPickContract(raycastImpl) {
    return function pick(screenX, screenY) {
      if (typeof raycastImpl !== "function") throw new Error("pick: 射线拾取实现未注入（P2 提供）");
      return raycastImpl(screenX, screenY);
    };
  }

  const api = Object.freeze({ indexEntities, pickFromDataset, centerOf, createPickContract });
  core.interaction = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
