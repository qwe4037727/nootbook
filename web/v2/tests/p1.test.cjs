// V2.4-P1 单元测试：node --test web/v2/tests/p1.test.cjs
"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");

const CORE = require("../core/worldConfig.js");
const COORD = require("../core/coord.js");
const TM = require("../core/terrainModel.js");
const SNAP = require("../core/worldSnapshot.js");
const SG = require("../core/sceneGraph.js");
const PJ = require("../core/projection.js");
const CAM = require("../core/camera.js");
const RC = require("../core/rendererContract.js");
const AR = require("../core/assetRegistry.js");
const IA = require("../core/interaction.js");
const SVG = require("../renderers/svg25d/index.js");

const cfg = CORE.createWorldConfig();
const terrain = TM.buildGrayKingdomTerrain(cfg);

function makeState(overrides) {
  const o = overrides || {};
  const dataCities = [
    { entityId: "city_ash_capital", status: "active" },
    { entityId: "city_gray_port", status: "active" },
    { entityId: "city_wasteland_fort", status: "abandoned" }
  ];
  const entities = [
    { id: "city_ash_capital", kind: "city", status: "active", attrs: { cityStatus: "active", population: o.capPop || 1226, role: "首都" } },
    { id: "city_gray_port", kind: "city", status: "active", attrs: { cityStatus: "active", population: 619, role: "商港" } },
    { id: "city_wasteland_fort", kind: "city", status: "abandoned", attrs: { cityStatus: "abandoned", population: 0, role: "北境要塞" } },
    { id: "char_han_jin", kind: "character", locationId: "city_ash_capital" },
    { id: "char_tuoba", kind: "character", locationId: "city_gray_port" }
  ];
  const relations = [{ id: "rel_capital_port", srcId: "city_ash_capital", dstId: "city_gray_port", kind: "商路", strength: 40 }];
  const events = o.events || [
    { seq: 2095, kind: "TradeExecuted", tickNo: 180, payload: { targetId: "city_gray_port" } },
    { seq: 2090, kind: "GoalUpdated", tickNo: 178, payload: { entityId: "city_ash_capital" } }
  ];
  return {
    data: { world: { id: o.worldId || "ash-kingdom", headSeq: o.headSeq || 2095, tickNo: 180, createdAt: 123456 }, cities: dataCities, entities, relations, events },
    people: [
      { entity: { id: "char_han_jin", locationId: "city_ash_capital" }, state: { locationId: "city_ash_capital" }, profile: { role: "城主" } },
      { entity: { id: "char_tuoba", locationId: "city_gray_port" }, state: { locationId: "city_gray_port" }, profile: { role: "北境使者" } }
    ],
    entities, relations, events
  };
}

// --- TerrainModel 12 字段与 6 规则 ---
test("TerrainModel 恰有 12 个顶层字段且命名正确", () => {
  const keys = ["width", "depth", "samplesX", "samplesZ", "spacingX", "spacingZ", "heightmap", "elevationRange", "dataVersion", "dataSource", "precision", "storage"];
  assert.equal(Object.keys(terrain).length, 12);
  keys.forEach(k => assert.ok(k in terrain, "缺字段 " + k));
  assert.deepEqual(TM.validate(terrain), []);
});

test("行主序与索引换算：index = iz*samplesX + ix", () => {
  assert.equal(TM.sampleIndex(terrain, 3, 5), 5 * terrain.samplesX + 3);
  const idx = TM.sampleIndex(terrain, 3, 5);
  assert.equal(terrain.heightmap[idx], terrain.heightmap[5 * terrain.samplesX + 3]);
});

test("heightAt 越界：strict 返 null，默认 clamp 到边界", () => {
  assert.equal(TM.heightAt(terrain, -1, -1, { strict: true }), null);
  assert.equal(TM.heightAt(terrain, 99999, 99999, { strict: true }), null);
  assert.equal(typeof TM.heightAt(terrain, -1, -1), "number");
  assert.equal(typeof TM.heightAt(terrain, 99999, 99999), "number");
});

test("heightAt 与 spacing 一致：样本点值≈heightmap 原值", () => {
  const ix = 20, iz = 10;
  const x = ix * terrain.spacingX, z = iz * terrain.spacingZ;
  const got = TM.heightAt(terrain, x, z);
  const want = terrain.heightmap[TM.sampleIndex(terrain, ix, iz)];
  assert.ok(Math.abs(got - want) < 1e-3, `heightAt=${got} map=${want}`);
});

test("max===min 量化：全填 32768，反解恒为 min，不除零", () => {
  const flat = Object.assign({}, terrain, { elevationRange: { min: 5, max: 5 } });
  const q = TM.quantize(flat);
  assert.ok(q.u16.every(v => v === 32768));
  assert.ok(TM.dequantize(q).every(v => v === 5));
});

test("CRC32 正确且校验可检出损坏", () => {
  const blob = TM.encodeStorage(terrain);
  assert.match(blob.checksum, /^[0-9a-f]{8}$/);
  const bad = { header: blob.header, bytes: blob.bytes.slice(), checksum: "00000000" };
  assert.throws(() => TM.decodeStorage(bad), /checksum mismatch/);
});

test("量化反解误差 ≤ step/2 + 1e-4", () => {
  const q = TM.quantize(terrain);
  const dec = TM.dequantize(q);
  let maxErr = 0;
  for (let i = 0; i < terrain.heightmap.length; i++) maxErr = Math.max(maxErr, Math.abs(dec[i] - terrain.heightmap[i]));
  assert.ok(maxErr <= q.step / 2 + 1e-4, `maxErr=${maxErr} step/2=${q.step / 2}`);
});

test("storage.encoding 无前导空格", () => {
  assert.equal(terrain.storage.encoding, "quantized-u16");
  assert.equal(terrain.storage.encoding.indexOf(" "), -1);
});

// --- 灰烬王国地理布局 ---
test("三城 WU 锚点由真实百分比换算且高度符合设定", () => {
  const ash = COORD.pctToWorld([47, 48.5], cfg);
  const port = COORD.pctToWorld([22, 73.5], cfg);
  const fort = COORD.pctToWorld([83.5, 20.5], cfg);
  assert.deepEqual(ash, { x: 1052.8, z: 620.8 });
  assert.deepEqual(port, { x: 492.8, z: 940.8 });
  assert.deepEqual(fort, { x: 1870.4, z: 262.4 });
  assert.ok(TM.heightAt(terrain, fort.x, fort.z) > 60, "荒原堡应为高地");
  assert.ok(TM.heightAt(terrain, ash.x, ash.z) > TM.heightAt(terrain, port.x, port.z), "烬城应高于灰港");
});

// --- WorldSnapshot 与投影 ---
test("WorldSnapshot 含 worldId/headSeq/version/tickNo，且尾事件不超 headSeq", () => {
  const s = SNAP.buildWorldSnapshot(makeState());
  assert.equal(s.worldId, "ash-kingdom");
  assert.equal(s.headSeq, 2095);
  assert.equal(s.version, 1);
  assert.equal(s.tickNo, 180);
  assert.deepEqual(SNAP.validateHead(s), []);
  const bad = SNAP.buildWorldSnapshot(makeState({ events: [{ seq: 9999, kind: "X" }] }));
  assert.ok(SNAP.validateHead(bad).length > 0);
});

test("projectWorld 成功产出 SceneGraph + provenance", () => {
  const s = SNAP.buildWorldSnapshot(makeState());
  const g = PJ.projectWorld({ snapshot: s, terrainModel: terrain, worldConfig: cfg });
  assert.deepEqual(SG.validate(g), []);
  assert.equal(g.provenance.snapshotRef.headSeq, 2095);
  assert.equal(g.provenance.terrainRef.dataVersion, terrain.dataVersion);
  assert.equal(g.provenance.configRef.coordVersion, cfg.coordVersion);
  assert.equal(g.entities.filter(e => e.type === "Settlement").length, 3);
});

test("projectWorld 六项一致性校验：混用 worldId/dataVersion/coord 被拒绝", () => {
  const s = SNAP.buildWorldSnapshot(makeState());
  assert.throws(() => PJ.projectWorld({ snapshot: Object.assign({}, s, { worldId: "other" }), terrainModel: terrain, worldConfig: cfg }), /worldId/);
  assert.throws(() => PJ.projectWorld({ snapshot: s, terrainModel: Object.assign({}, terrain, { dataVersion: 99 }), worldConfig: cfg }), /dataVersion/);
  assert.throws(() => PJ.projectWorld({ snapshot: s, terrainModel: Object.assign({}, terrain, { dataSource: "procedural-v1:ash-kingdom@coord9" }), worldConfig: cfg }), /coord/);
  assert.throws(() => PJ.projectWorld({ snapshot: null, terrainModel: terrain, worldConfig: cfg }), /缺失/);
});

test("地形更新不改 headSeq：dataVersion 变化只影响 terrainRef", () => {
  const s = SNAP.buildWorldSnapshot(makeState());
  const g1 = PJ.projectWorld({ snapshot: s, terrainModel: terrain, worldConfig: cfg });
  const t2 = Object.assign({}, terrain, { dataVersion: 2 });
  const c2 = CORE.createWorldConfig({ terrainBinding: { dataVersion: 2 } });
  const g2 = PJ.projectWorld({ snapshot: s, terrainModel: t2, worldConfig: c2 });
  assert.equal(g1.provenance.snapshotRef.headSeq, g2.provenance.snapshotRef.headSeq);
  assert.equal(g2.provenance.terrainRef.dataVersion, 2);
});

// --- 零伪造与来源 ---
test("场景位置均有来源：荒原堡保留 abandoned，人物以 locationId 为真值", () => {
  const s = SNAP.buildWorldSnapshot(makeState());
  const g = PJ.projectWorld({ snapshot: s, terrainModel: terrain, worldConfig: cfg });
  const fort = g.entities.find(e => e.id === "city_wasteland_fort");
  assert.ok(fort.tags.includes("abandoned"));
  const tuoba = g.entities.find(e => e.id === "char_tuoba");
  const port = COORD.pctToWorld([22, 73.5], cfg);
  assert.ok(Math.abs(tuoba.geometry.position.x - port.x) < 0.1, "拓跋严守应在灰港（locationId 真值）");
  assert.equal(tuoba.source.kind, "entity");
});

test("SceneEntity.source.kind 六类齐全，assetRef 只在 base", () => {
  assert.deepEqual([...SG.SOURCE_KINDS].sort(), ["config", "entity", "event", "none", "relation", "terrain"].sort());
  const e = SG.makeEntity({ id: "x", source: SG.makeSource("entity", "city_x"), type: "Settlement", assetRef: "scene-capital" }, SG.model({ x: 0, y: 0, z: 0 }));
  assert.equal(e.assetRef, "scene-capital");
  assert.equal("assetRef" in e.geometry, false);
});

test("势力示意区为 schematic 且可拾取返回 factionId，装饰项不可拾取", () => {
  const s = SNAP.buildWorldSnapshot(makeState());
  const g = PJ.projectWorld({ snapshot: s, terrainModel: terrain, worldConfig: cfg });
  const fac = g.entities.find(e => e.type === "FactionArea");
  assert.equal(fac.meta.spatialBasis, "schematic");
  assert.equal(fac.meta.positionSource, "procedural-decoration");
  assert.equal(IA.pickFromDataset(g, { factionSelect: "fac_royal_court" }).entityId, "fac_royal_court");
  // 纯装饰项（source.kind=none）不可拾取返回业务 ID
  const deco = SG.makeEntity({ id: "deco-test", source: SG.makeSource("none", null), type: "Forest", tags: ["decor"] }, SG.point({ x: 0, y: 0, z: 0 }));
  const gWithDecor = SG.makeGraph(g.entities.concat([deco]), g.provenance);
  assert.equal(IA.pickFromDataset(gWithDecor, { entityId: "deco-test" }), null);
});

// --- 坐标 / 相机 / 回退 / 资产 ---
test("坐标迁移：reproject v0->v1 与 resample 仅改 Y，rescale 未实现", () => {
  const w = COORD.reproject([47, 48.5], 0, 1, cfg, (x, z) => TM.heightAt(terrain, x, z));
  assert.ok(Math.abs(w.x - 1052.8) < 0.1);
  const p = { x: 100, y: 5, z: 200 };
  const r = COORD.resample(p, () => 42, 2);
  assert.equal(r.x, 100); assert.equal(r.z, 200); assert.equal(r.y, 42);
  assert.throws(() => COORD.rescale(p, 1, 2, cfg), /未实现/);
});

test("reduced-motion 保留 WebGL 只关动效；无 WebGL2 才回退 SVG", () => {
  const capWebgl = RC.capability({
    document: { documentElement: {}, createElement: () => ({ getContext: () => ({}) }) },
    matchMedia: () => ({ matches: true })
  });
  assert.equal(capWebgl.webgl2, true);
  assert.equal(capWebgl.motion, "reduced");
  assert.equal(capWebgl.chooseRenderer("auto"), "webgl");
  const capNo = RC.capability({
    document: { documentElement: {}, createElement: () => ({ getContext: () => null }) },
    matchMedia: () => ({ matches: false })
  });
  assert.equal(capNo.chooseRenderer("auto"), "svg25d");
});

test("AssetRegistry：登记/解析/悬空检查，P1 不加载", () => {
  const reg = AR.registerBuiltins(AR.createRegistry());
  assert.ok(reg.has("scene-capital"));
  assert.equal(reg.resolve("terrain-source-glb").runtime, false);
  const g = PJ.projectWorld({ snapshot: SNAP.buildWorldSnapshot(makeState()), terrainModel: terrain, worldConfig: cfg });
  assert.deepEqual(reg.validateRefs(g), []);
});

test("SVG Legacy 投影：SceneGraph WU → SVG 与 mapstage 的 X=p*10/Y=p*5.7143 一致", () => {
  const g = PJ.projectWorld({ snapshot: SNAP.buildWorldSnapshot(makeState()), terrainModel: terrain, worldConfig: cfg });
  const proj = SVG.sceneToSvg(g, cfg);
  const ash = proj.cities.city_ash_capital;
  assert.ok(Math.abs(ash.x - 470) < 0.2, "烬城 SVG x≈470（p*10）");
  assert.ok(Math.abs(ash.y - 277.1) < 0.5, "烬城 SVG y≈277.1（p*5.7143）");
});

test("CameraController P1 只提供 strategic 基础状态", () => {
  const cam = CAM.createController ? CAM.createController() : CAM.createControllerBase();
  assert.ok(cam);
});
