(function (root) {
  "use strict";
  // Projection Adapter：REV3 §8 —— projectWorld({snapshot, terrainModel, worldConfig}) 唯一投影通道。
  // 6 项一致性校验；零伪造规则（§9）；provenance 可追溯；地形更新不改 headSeq。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});
  const SG = core.sceneGraph || (typeof require !== "undefined" ? require("./sceneGraph.js") : null);
  const COORD = core.coord || (typeof require !== "undefined" ? require("./coord.js") : null);
  const TM = core.terrainModel || (typeof require !== "undefined" ? require("./terrainModel.js") : null);

  // §8.2 六项一致性校验。任一失败拒绝投影。
  function checkConsistency(snapshot, terrainModel, worldConfig) {
    const errs = [];
    if (!snapshot || !terrainModel || !worldConfig) return ["三输入缺失"];
    if (snapshot.worldId !== worldConfig.worldId) errs.push("snapshot.worldId 与 worldConfig.worldId 不一致");
    const b = worldConfig.terrainBinding;
    if (!b || b.worldId !== worldConfig.worldId) errs.push("terrainBinding.worldId 与 worldId 不一致");
    if (b && b.coordVersion !== worldConfig.coordVersion) errs.push("terrainBinding.coordVersion 与 coordVersion 不一致");
    if (b && b.dataVersion !== terrainModel.dataVersion) errs.push("terrainBinding.dataVersion 与 terrainModel.dataVersion 不一致");
    const m = /@coord(\d+)/.exec(terrainModel.dataSource || "");
    if (!m || Number(m[1]) !== worldConfig.coordVersion) errs.push("terrainModel.dataSource 的 coord 与 coordVersion 不一致");
    const maxSeq = snapshot.events.reduce((x, e) => Math.max(x, Number(e.seq) || 0), 0);
    if (maxSeq > snapshot.headSeq) errs.push("事件 seq 超过 headSeq（写入竞态）");
    return errs;
  }

  function entityById(snapshot, id) {
    return snapshot.entities.find(e => e.id === id) || null;
  }

  // 事件目标锚点：优先 payload.entityId/targetId/cityId/to，回退 actorId。
  function eventAnchor(snapshot, event) {
    const p = event.payload || {};
    const target = p.entityId || p.targetId || p.cityId || (typeof p.to === "string" ? p.to : null);
    const candidate = target || event.actorId;
    const ent = entityById(snapshot, candidate);
    if (ent && ent.kind === "city") return { id: candidate, ent };
    if (ent && ent.kind === "character") {
      const loc = (snapshot.characters.find(c => c.entity && c.entity.id === candidate) || {}).state;
      const cityId = (loc && loc.locationId) || ent.locationId;
      const city = entityById(snapshot, cityId);
      if (city && city.kind === "city") return { id: cityId, ent: city };
    }
    return null;
  }

  function projectWorld(input) {
    const snapshot = input && input.snapshot;
    const terrainModel = input && input.terrainModel;
    const worldConfig = input && input.worldConfig;
    const errs = checkConsistency(snapshot, terrainModel, worldConfig);
    if (errs.length) throw new Error("projectWorld 一致性校验失败: " + errs.join("; "));

    const cfg = worldConfig;
    const geo = cfg.geo;
    const p2w = (pct) => COORD.pctToWorld(pct, cfg);
    const heightAt = (x, z, dv) => TM.heightAt(terrainModel, x, z, dv ? { dataVersion: dv } : undefined);
    const placed = (pct, lift) => {
      const w = p2w(pct);
      return { x: w.x, y: +(heightAt(w.x, w.z) + (lift || 0)).toFixed(2), z: w.z };
    };

    const entities = [];

    // 1) 地形单例（source.kind = terrain）
    entities.push(SG.makeEntity({
      id: "terrain#" + terrainModel.dataSource.split(":")[0],
      source: SG.makeSource("terrain", cfg.terrainBinding.terrainId),
      type: "Terrain", meta: { precision: terrainModel.precision }, coordVersion: cfg.coordVersion
    }, SG.terrain(cfg.terrainBinding.terrainId)));

    // 2) 城市（source.kind = entity；Model；状态来自快照 city attrs）
    (snapshot.cities || []).forEach(c => {
      const id = c.entityId;
      const anchorCfg = geo.cities[id];
      const pct = anchorCfg ? anchorCfg.pct : [50, 50];
      const ent = entityById(snapshot, id) || {};
      const attrs = ent.attrs || {};
      const status = attrs.cityStatus || ent.status || "active";
      const population = attrs.population || 0;
      entities.push(SG.makeEntity({
        id: id,
        source: SG.makeSource("entity", id),
        type: "Settlement",
        tags: status === "abandoned" ? ["abandoned"] : [],
        meta: { role: attrs.role || anchorCfg?.role || "", status, population, spatialBasis: "schematic-anchor" },
        coordVersion: cfg.coordVersion
      }, SG.model(placed(pct))));
    });

    // 3) 势力示意区（source.kind = config；B 类 schematic；不参与模拟）
    (geo.territory || []).forEach(t => {
      const ring = [];
      const n = 14;
      const wobble = [1, .9, 1.06, .94, 1.02, .88, 1.08, .95, 1.0, .9, 1.05, .93, 1.03, .9];
      for (let i = 0; i < n; i++) {
        const a = i / n * Math.PI * 2;
        const r = wobble[i % wobble.length];
        const cx = t.c[0] + Math.cos(a) * t.rx * r;
        const cy = t.c[1] + Math.sin(a) * t.ry * r;
        ring.push([+p2w([cx, cy]).x.toFixed(1), +p2w([cx, cy]).z.toFixed(1)]);
      }
      entities.push(SG.makeEntity({
        id: SG.stableId("faction-area", t.id, "schematic"),
        source: SG.makeSource("config", t.id),
        type: "FactionArea",
        tags: ["schematic"],
        meta: { spatialBasis: "schematic", positionSource: "procedural-decoration", color: t.color, factionId: t.id },
        coordVersion: cfg.coordVersion
      }, SG.polygon(ring)));
    });

    // 4) 商路（source.kind = relation；Path；仅连线，endpoint 来自真实 Relation）
    (snapshot.relations || []).forEach(r => {
      if (r.kind !== "商路") return;
      const a = geo.cities[r.srcId], b = geo.cities[r.dstId];
      if (!a || !b) return;
      const pa = placed(a.pct), pb = placed(b.pct);
      entities.push(SG.makeEntity({
        id: SG.stableId("road", r.srcId, r.dstId),
        source: SG.makeSource("relation", r.id || (r.srcId + ">" + r.dstId)),
        type: "Road",
        meta: { strength: r.strength, srcId: r.srcId, dstId: r.dstId, spatialBasis: "relation-endpoints" },
        coordVersion: cfg.coordVersion
      }, SG.path([pa, pb])));
    });

    // 5) 河流（source.kind = terrain；Path；银水河示意走向）
    const river = geo.regions.find(r => r.cls === "water");
    if (river) {
      const riverPcts = [[37, 16], [41.4, 30], [35, 50], [22, 70], [9, 82]];
      const pts = riverPcts.map(p => {
        const w = p2w(p);
        return { x: w.x, y: +heightAt(w.x, w.z).toFixed(2), z: w.z };
      });
      entities.push(SG.makeEntity({
        id: SG.stableId("river", "silverwater"),
        source: SG.makeSource("terrain", "silverwater"),
        type: "River", meta: { waterLevelOffset: 2, spatialBasis: "schematic" }, coordVersion: cfg.coordVersion
      }, SG.path(pts)));
    }

    // 6) 森林（source.kind = config；Polygon；示意）
    (geo.regions || []).filter(r => r.cls === "wood").forEach((w, i) => {
      const c = p2w(w.pct);
      const r = cfg.mapSize.w * 0.045;
      const ring = [[c.x - r, c.z - r], [c.x + r, c.z - r], [c.x + r, c.z + r], [c.x - r, c.z + r]];
      entities.push(SG.makeEntity({
        id: SG.stableId("forest", i, w.t),
        source: SG.makeSource("config", "forest#" + i),
        type: "Forest", tags: ["schematic"],
        meta: { name: w.t, spatialBasis: "schematic", positionSource: "procedural-decoration" },
        coordVersion: cfg.coordVersion
      }, SG.polygon(ring)));
    });

    // 7) 人物（source.kind = entity；Point；位置=locationId 城市锚点，真实快照优先）
    (snapshot.characters || []).forEach(c => {
      const ent = c.entity || {};
      const id = ent.id;
      if (!id) return;
      const stateLoc = (c.state && c.state.locationId) || ent.locationId;
      const cityCfg = geo.cities[stateLoc];
      const pct = cityCfg ? cityCfg.pct : null;
      let position;
      if (pct) {
        const w = p2w(pct);
        position = { x: w.x, y: +heightAt(w.x, w.z).toFixed(2), z: w.z };
      } else {
        // 无 locationId 真值：不伪造位置，标记 none/decor，置于原点但不可拾取为业务实体
        position = { x: 0, y: 0, z: 0 };
        entities.push(SG.makeEntity({
          id: id, source: SG.makeSource("none", null), type: "Character",
          tags: ["decor", "no-location"], meta: { spatialBasis: "unknown", reason: "missing locationId" }, coordVersion: cfg.coordVersion
        }, SG.point(position)));
        return;
      }
      entities.push(SG.makeEntity({
        id: id, source: SG.makeSource("entity", id), type: "Character",
        meta: { locationId: stateLoc, spatialBasis: "entity-anchor", role: (c.profile && c.profile.role) || ent.attrs?.title || "" },
        coordVersion: cfg.coordVersion
      }, SG.point(position)));
    });

    // 8) 事件锚点（source.kind = event；Point；挂 entity-anchor，无锚点不放置）
    const seenEvents = new Set();
    (snapshot.events || []).slice(0, 5000).forEach(e => {
      const a = eventAnchor(snapshot, e);
      if (!a) return;
      const key = a.id + "#" + e.kind;
      if (seenEvents.has(key)) return;
      seenEvents.add(key);
      const cfgCity = geo.cities[a.id];
      if (!cfgCity) return;
      const w = p2w(cfgCity.pct);
      entities.push(SG.makeEntity({
        id: SG.stableId("event", e.seq, a.id),
        source: SG.makeSource("event", String(e.seq)),
        type: "EventLocation",
        meta: { seq: e.seq, kind: e.kind, tickNo: e.tickNo, sourceEntityId: a.id, spatialBasis: "entity-anchor" },
        coordVersion: cfg.coordVersion
      }, SG.point({ x: w.x, y: +heightAt(w.x, w.z).toFixed(2), z: w.z })));
    });

    // provenance：场景可追溯到具体模拟状态 + 具体地形版本
    const provenance = Object.freeze({

      snapshotRef: Object.freeze({
        worldId: snapshot.worldId, headSeq: snapshot.headSeq,
        tickNo: snapshot.tickNo, version: snapshot.version
      }),
      terrainRef: Object.freeze({
        terrainId: cfg.terrainBinding.terrainId,
        dataVersion: terrainModel.dataVersion,
        dataSource: terrainModel.dataSource
      }),
      configRef: Object.freeze({
        coordVersion: cfg.coordVersion, worldScaleId: cfg.worldScale.id, schemaVersion: cfg.schemaVersion
      })
    });

    const graph = SG.makeGraph(entities, provenance);
    const graphErrs = SG.validate(graph);
    if (graphErrs.length) throw new Error("SceneGraph 校验失败: " + graphErrs.join("; "));
    return graph;
  }

  const api = Object.freeze({ checkConsistency, projectWorld, eventAnchor });
  core.projection = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
