(function (root) {
  "use strict";
  // SceneGraph：REV3 §6 —— SceneEntity(source:{kind,id} + 判别式 geometry)，assetRef 只在 base 定义一次。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});

  const SOURCE_KINDS = ["entity", "relation", "event", "terrain", "config", "none"];
  const GEOMETRY_KINDS = ["Point", "Path", "Polygon", "Model", "Terrain"];

  function makeSource(kind, id) {
    if (SOURCE_KINDS.indexOf(kind) < 0) throw new Error("未知 source.kind: " + kind);
    return Object.freeze({ kind, id: id == null ? null : String(id) });
  }

  // 稳定 ID 派生（禁止数组下标/UUID）；支持 stableId(type, [a,b]) 与 stableId(type,a,b)
  function stableId(type, a, b) {
    const parts = Array.isArray(a) ? a : Array.prototype.slice.call(arguments, 1);
    return String(type) + "#" + parts.map(p => String(p)).join("#");
  }

  // 创建 SceneEntity：assetRef 只在 base，几何不含 assetRef。
  function makeEntity(base, geometry) {
    if (!base || !base.id) throw new Error("SceneEntity 缺少稳定 id");
    if (!base.source) throw new Error("SceneEntity " + base.id + " 缺少 source");
    if (GEOMETRY_KINDS.indexOf(geometry.kind) < 0) throw new Error("未知 geometry.kind: " + geometry.kind);
    const e = {
      id: base.id,
      source: base.source,
      type: base.type,
      visible: base.visible !== false,
      tags: (base.tags || []).slice(),
      meta: base.meta || {},
      assetRef: (typeof base.assetRef === "string") ? base.assetRef : null,
      coordVersion: base.coordVersion,
      geometry
    };
    return Object.freeze(e);
  }

  function point(position, rotation) {
    return Object.freeze({ kind: "Point", position, rotation: rotation || undefined });
  }

  function path(points, width, closed) {
    return Object.freeze({ kind: "Path", points, width: width || undefined, closed: false });
  }

  function polygon(ring, holes, elevation) {
    return Object.freeze({ kind: "Polygon", ring, holes: holes || undefined, elevation: elevation || undefined });
  }

  function model(anchor, scale, rotation) {
    // 注意：geometry(Model) 不定义 assetRef（REV3 修 REV2 重复定义问题）。
    return Object.freeze({ kind: "Model", anchor, scale: scale || undefined, rotation: rotation || undefined });
  }

  function terrain(terrainId) {
    return Object.freeze({ kind: "Terrain", terrainId });
  }

  function isDecor(e) {
    return e.source.kind === "none" || e.tags.indexOf("decor") >= 0;
  }

  // 零伪造校验：装饰项不可返回业务 entityId；带坐标的实体必须能追溯来源。
  function validate(graph) {
    const errs = [];
    const ids = new Set();
    (graph.entities || []).forEach(e => {
      if (ids.has(e.id)) errs.push("重复 id: " + e.id);
      ids.add(e.id);
      if (!e.id) errs.push("空 id");
      if (!e.source || SOURCE_KINDS.indexOf(e.source.kind) < 0) errs.push(e.id + " source 非法");
      if (e.geometry && e.geometry.assetRef !== undefined) errs.push(e.id + " geometry 重复定义 assetRef");
      // 只有 source.kind==="none" 是纯装饰，不得携带业务 source.id；
      // schematic（config/terrain 来源的示意区）可拾取返回其来源 id（REV3 §9.3）。
      if (e.source.kind === "none" && e.source.id) errs.push(e.id + " 纯装饰项(none)不应携带业务 source.id");
    });
    if (!graph.provenance) errs.push("SceneGraph 缺少 provenance");
    return errs;
  }

  function makeGraph(entities, provenance) {
    return Object.freeze({ entities: Object.freeze(entities.slice()), provenance: Object.freeze(provenance) });
  }

  const api = Object.freeze({
    SOURCE_KINDS, GEOMETRY_KINDS,
    makeSource, stableId, makeEntity, point, path, polygon, model, terrain,
    isDecor, validate, makeGraph
  });
  core.sceneGraph = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
