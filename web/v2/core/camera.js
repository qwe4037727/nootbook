(function (root) {
  "use strict";
  // CameraController：REV3 §5.4 —— P1 只提供基础接口与状态，strategic 为唯一基础模式。
  // P1 不实现 free/city/firstPerson/thirdPerson 的行为（只枚举）。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});

  const MODES = Object.freeze(["strategic", "free", "city", "firstPerson", "thirdPerson"]);
  const P1_IMPLEMENTED = Object.freeze(["strategic"]);

  function createState(worldConfig) {
    const wc = worldConfig || (core.worldConfig && core.worldConfig.createWorldConfig()) ||
      (typeof require !== "undefined" ? require("./worldConfig.js").createWorldConfig() : null);
    const size = wc.mapSize;
    return Object.freeze({
      mode: "strategic",
      position: { x: size.w / 2, y: 900, z: size.h / 2 + 600 },
      target: { x: size.w / 2, y: 0, z: size.h / 2 },
      fov: 45,
      up: { x: 0, y: 1, z: 0 },
      zoom: 1,
      worldW: size.w,
      worldH: size.h,
      panX: 0,
      panY: 0
    });
  }

  function createController(worldConfig) {
    let state = createState(worldConfig);
    const log = [];
    return {
      getState() { return Object.assign({}, state); },
      applyState(next) { state = Object.freeze(Object.assign({}, state, next)); return state; },
      setMode(mode) {
        if (MODES.indexOf(mode) < 0) throw new Error("未知相机模式: " + mode);
        if (P1_IMPLEMENTED.indexOf(mode) < 0) {
          // P1 只定义接口：记录但不改变实际行为，避免提前实现漫游。
          log.push({ mode, at: Date.now(), note: "P1 只定义接口" });
          return { deferred: true, mode };
        }
        state = Object.freeze(Object.assign({}, state, { mode }));
        return state;
      },
      focus() { return { deferred: true, note: "focus 在 P2 WebGL Renderer 中实现" }; },
      project(pos) { return core.coord ? core.coord.worldToScreen(pos, state) : pos; },
      unproject(screen) { return core.coord ? core.coord.screenToWorld(screen.x, screen.y, state) : null; },
      modes: () => MODES.slice(),
      migrationLog: () => log.slice()
    };
  }

  const api = Object.freeze({ MODES, createController });
  core.camera = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
