(function () {
  "use strict";
  // P1 引导层：把 core 模块装配到 window.TW，并在每次数据加载后构建 WorldSnapshot + SceneGraph。
  // 严格不改变现有渲染路径：TW.mapHtml / TW.render / layoutMap 全部保持原样；P1 默认 SVG Legacy。
  const TW = window.TW;
  if (!TW) return;
  const C = TW.core;

  const cfg = C.worldConfig.createWorldConfig();
  const terrain = C.terrainModel.buildGrayKingdomTerrain(cfg);
  const migrationLog = C.coord.createMigrationLog();

  TW.p1 = {
    config: cfg,
    terrain,
    migrationLog,
    snapshot: null,
    graph: null,
    renderer: "svg25d",
    version: "V2.4-P1",
    ready: false
  };

  // 用真实 state.js 产物构建快照与场景；失败只记诊断，不影响页面。
  function refresh() {
    try {
      const snapshot = C.worldSnapshot.buildWorldSnapshot(TW.S);
      const headErrs = C.worldSnapshot.validateHead(snapshot);
      if (headErrs.length) { TW.p1.lastError = headErrs.join("; "); return; }
      const graph = C.projection.projectWorld({ snapshot, terrainModel: terrain, worldConfig: cfg });
      TW.p1.snapshot = snapshot;
      TW.p1.graph = graph;
      TW.p1.ready = true;
      TW.p1.lastError = null;
    } catch (err) {
      TW.p1.lastError = String(err && err.message || err);
    }
  }

  // 包装 TW.update：app.js 结尾通过 TW.update() 触发首载，且它是挂在 TW 上的公开入口。
  // （注意：app.js 内部直接调用闭包变量 load()，因此包装 TW.load 无效。）
  // 仅在其 Promise 成功后刷新 P1 投影；保留原函数行为与返回值。
  const originalUpdate = TW.update;
  if (typeof originalUpdate === "function") {
    TW.update = async function p1WrappedUpdate() {
      const result = await originalUpdate.apply(this, arguments);
      refresh();
      return result;
    };
  }

  // 渲染器选择开关（默认 svg25d；P2 接入 webgl）。reduced-motion 不改变渲染器选择。
  TW.p1.selectRenderer = function selectRenderer(pref) {
    const cap = C.rendererContract.capability(window);
    const chosen = cap.chooseRenderer(pref || "auto");
    if (chosen === "webgl" && !TW.renderers.webgl) return "svg25d"; // P1 尚无 WebGL 实现
    TW.p1.renderer = chosen;
    return chosen;
  };

  TW.p1.refresh = refresh;
  TW.p1.capability = () => C.rendererContract.capability(window);
})();
