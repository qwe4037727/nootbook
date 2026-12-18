(function (root) {
  "use strict";
  // L2 世界空间配置：WorldScale / coordVersion / 地形绑定 / 灰烬王国示意地理锚点。
  // 数据来源为真实仓库：state.js:11-19 (TW.geo) 与 mapstage.js:10-34 (REGIONS/PLACES/TERRITORY)。
  // 本模块不改变任何真实业务数据，只把它们登记为世界空间配置。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});

  const MAP_SIZE = { w: 2240, h: 1280 };
  const COORD_VERSION = 1;
  const SCHEMA_VERSION = 1;
  const WORLD_ID = "ash-kingdom";
  const NOISE_SEED = 20261214; // seed.go: World.Seed

  const WORLD_SCALE = Object.freeze({
    id: "relative-2240x1280",
    basis: "relative",
    unitsPerWU: 1,
    metersPerWU: null, // 当前为相对尺度，不宣称米/公里
    source: "illustrative-basemap",
    precision: "schematic",
    coordVersion: COORD_VERSION
  });

  const TERRAIN_BINDING = Object.freeze({
    terrainId: "ash-kingdom-schematic-v1",
    worldId: WORLD_ID,
    coordVersion: COORD_VERSION,
    dataVersion: 1
  });

  // 三城：百分比锚点为示意（非测绘坐标）；role/status 来自 seed.go 与真实快照。
  const CITIES = Object.freeze({
    city_ash_capital: Object.freeze({ pct: [47, 48.5], role: "首都", seedPopulation: 1200 }),
    city_gray_port: Object.freeze({ pct: [22, 73.5], role: "商港", seedPopulation: 500 }),
    city_wasteland_fort: Object.freeze({ pct: [83.5, 20.5], role: "北境要塞", seedPopulation: 300 })
  });

  // 示意地理要素（mapstage.js:10-21 REGIONS）：类型 peak/ash/water/wood/plain/sea。
  const REGIONS = Object.freeze([
    { t: "北境群山", pct: [37, 13.5], cls: "peak" },
    { t: "灰脊山脉", pct: [15.5, 25], cls: "peak" },
    { t: "焚炉高地", pct: [90, 8.5], cls: "ash" },
    { t: "银水河", pct: [41.4, 30], cls: "water", rot: -74 },
    { t: "灰语森林", pct: [70.5, 47.5], cls: "wood" },
    { t: "西林", pct: [30.5, 34], cls: "wood" },
    { t: "王畿平原", pct: [55.5, 64], cls: "plain" },
    { t: "灰港海湾", pct: [7.5, 83], cls: "sea" },
    { t: "南岭", pct: [68, 91], cls: "peak" },
    { t: "东汐海", pct: [95, 72], cls: "sea" }
  ]);

  // 示意村落/哨塔（mapstage.js:23-28 PLACES）。
  const PLACES = Object.freeze([
    { t: "石桥村", pct: [33.2, 61.2] },
    { t: "麦坡村", pct: [54.6, 71.6] },
    { t: "林口村", pct: [72.6, 67.2] },
    { t: "北道哨塔", pct: [61.4, 34.8], tower: true }
  ]);

  // 势力示意区（mapstage.js:29-34 TERRITORY）：c/rx/ry 为程序化视觉配置，非真实边界。
  const TERRITORY = Object.freeze([
    { id: "fac_royal_court", c: [50.2, 53.5], rx: 15.5, ry: 13.2, color: "#e8c27f" },
    { id: "fac_caravan_league", c: [25.5, 73.5], rx: 12.5, ry: 11.2, color: "#6fd3e6" },
    { id: "fac_northern_warlords", c: [83.5, 22], rx: 12.5, ry: 11.5, color: "#ff8574" },
    { id: "fac_ash_church", c: [77.5, 58], rx: 10.5, ry: 10.2, color: "#b3a0ff" }
  ]);

  // 人物静态锚点（state.js:15-18）：仅作 decor，不作为人物真值。
  const PEOPLE_ANCHORS = Object.freeze({
    char_han_jin: [48.2, 45.5], char_su_he: [45.5, 45.6], char_zhu_shuang: [49.3, 46.2],
    char_luo_sha: [23.2, 70.4], char_tuoba: [82.2, 18.2]
  });

  // 势力锚点（state.js:14）：同样为示意。
  const FACTION_ANCHORS = Object.freeze({
    fac_royal_court: [53.5, 62], fac_caravan_league: [10.5, 63],
    fac_northern_warlords: [93, 31], fac_ash_church: [79, 60]
  });

  function createWorldConfig(overrides) {
    const base = {
      worldId: WORLD_ID,
      mapSize: Object.assign({}, MAP_SIZE),
      coordVersion: COORD_VERSION,
      schemaVersion: SCHEMA_VERSION,
      worldScale: Object.assign({}, WORLD_SCALE),
      terrainBinding: Object.assign({}, TERRAIN_BINDING),
      noiseSeed: NOISE_SEED,
      geo: {
        cities: cloneCities(),
        regions: REGIONS.slice(),
        places: PLACES.slice(),
        territory: TERRITORY.slice(),
        people: Object.assign({}, PEOPLE_ANCHORS),
        factions: Object.assign({}, FACTION_ANCHORS)
      }
    };
    return overrides ? deepMerge(base, overrides) : base;
  }

  function cloneCities() {
    const out = {};
    Object.keys(CITIES).forEach(k => {
      out[k] = { pct: CITIES[k].pct.slice(), role: CITIES[k].role, seedPopulation: CITIES[k].seedPopulation };
    });
    return out;
  }

  function deepMerge(base, patch) {
    if (!patch || typeof patch !== "object") return base;
    Object.keys(patch).forEach(k => {
      const v = patch[k];
      if (v && typeof v === "object" && !Array.isArray(v) && base[k] && typeof base[k] === "object" && !Array.isArray(base[k])) {
        deepMerge(base[k], v);
      } else {
        base[k] = v;
      }
    });
    return base;
  }

  function validateWorldConfig(cfg) {
    const errs = [];
    if (!cfg || typeof cfg !== "object") return ["worldConfig 缺失"];
    if (!cfg.worldId) errs.push("worldId 缺失");
    if (!cfg.mapSize || !(cfg.mapSize.w > 0) || !(cfg.mapSize.h > 0)) errs.push("mapSize 非法");
    if (!(cfg.coordVersion >= 0)) errs.push("coordVersion 非法");
    if (!cfg.worldScale || typeof cfg.worldScale !== "object") errs.push("worldScale 缺失");
    else if (cfg.worldScale.basis === "metric" && !(cfg.worldScale.metersPerWU > 0)) errs.push("metric 尺度下 metersPerWU 必须为正");
    const b = cfg.terrainBinding;
    if (!b || b.worldId !== cfg.worldId) errs.push("terrainBinding.worldId 与 worldId 不一致");
    if (b && b.coordVersion !== cfg.coordVersion) errs.push("terrainBinding.coordVersion 与 coordVersion 不一致");
    return errs;
  }

  const api = Object.freeze({
    MAP_SIZE, COORD_VERSION, SCHEMA_VERSION, WORLD_ID, NOISE_SEED,
    WORLD_SCALE, TERRAIN_BINDING, CITIES, REGIONS, PLACES, TERRITORY,
    PEOPLE_ANCHORS, FACTION_ANCHORS,
    createWorldConfig, validateWorldConfig
  });
  core.worldConfig = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
