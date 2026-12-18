(function (root) {
  "use strict";
  // SVG Legacy / Compatibility Renderer（P1）：实现 WorldRenderer 契约。
  // 关键约束：DOM 生成继续委托给现有的 TW.mapHtml（mapstage.js 不改），保证画面像素级不变；
  // 几何与拾取改为从 SceneGraph 读取（WU→SVG 投影，比例与 mapstage.js 的 X=p*10/Y=p*5.7143 完全一致）。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});
  const IA = core.interaction;

  const SVG_W = 1000, SVG_H = 571.43;

  // SceneGraph(WU) → SVG 视口坐标。2240 WU→1000, 1280 WU→571.43，
  // 即对百分比锚点 p：x = p*22.4*1000/2240 = p*10；y = p*12.8*571.43/1280 = p*5.7143。
  function sceneToSvg(graph, worldConfig) {
    const sx = SVG_W / worldConfig.mapSize.w;
    const sz = SVG_H / worldConfig.mapSize.h;
    const cities = {}, anchors = {};
    (graph.entities || []).forEach(e => {
      let pos = null;
      if (e.geometry.kind === "Model") pos = e.geometry.anchor;
      else if (e.geometry.kind === "Point") pos = e.geometry.position;
      else if (e.geometry.kind === "Polygon") {
        const ring = e.geometry.ring;
        let x = 0, z = 0;
        ring.forEach(p => { x += p[0]; z += p[1]; });
        pos = { x: x / ring.length, z: z / ring.length };
      }
      if (!pos) return;
      const svg = { x: +(pos.x * sx).toFixed(1), y: +(pos.z * sz).toFixed(1) };
      if (e.type === "Settlement") cities[e.id] = svg;
      anchors[e.id] = svg;
    });
    return { cities, anchors, sx, sz };
  }

  function createSvgRenderer(worldConfig) {
    let graph = null;
    let view = null;
    return {
      name: "svg25d",
      mount(container) { view = container || null; return true; },
      render(sceneGraph) {
        graph = sceneGraph;
        // DOM 生成委托给未改动的 Legacy 实现，保证像素级一致。
        if (typeof TW.mapHtml === "function") return TW.mapHtml("atlas");
        return "";
      },
      // 从 SceneGraph 投影的锚点（供外部校验与拾取使用）
      project: () => (graph && worldConfig) ? sceneToSvg(graph, worldConfig) : null,
      pick(screenX, screenY) {
        if (!graph || !IA) return null;
        // P1 的 DOM 路径拾取由 app.js 事件委托完成；此处提供基于投影锚点的语义拾取。
        const proj = sceneToSvg(graph, worldConfig);
        let best = null, bestD = 22; // 22px 命中半径，与 mapstage.js 的 rip-hit 一致
        Object.keys(proj.cities).forEach(id => {
          const a = proj.cities[id];
          const d = Math.hypot(a.x - screenX, a.y - screenY);
          if (d < bestD) { bestD = d; best = id; }
        });
        return best ? IA.pickFromDataset(graph, { citySelect: best }) : null;
      },
      resize() { return true; },
      setRendererPreference() { return "svg25d"; },
      dispose() { graph = null; view = null; }
    };
  }

  const api = Object.freeze({ sceneToSvg, createSvgRenderer, SVG_W, SVG_H });
  TW.renderers = TW.renderers || {};
  TW.renderers.svg25d = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
