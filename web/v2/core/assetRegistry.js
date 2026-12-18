(function (root) {
  "use strict";
  // AssetRegistry：REV3 §10 —— P1 只做引用/清单/路径/校验，不加载 GLB。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});

  function createRegistry() {
    const refs = new Map();
    return {
      register(ref, spec) {
        if (!ref || typeof ref !== "string") throw new Error("assetRef 必须为非空字符串");
        refs.set(ref, Object.freeze(Object.assign({
          path: null, kind: "legacy", coordVersion: null, lod: null, license: null, runtime: false
        }, spec || {})));
        return refs.get(ref);
      },
      resolve(ref) { return refs.get(ref) || null; },
      has(ref) { return refs.has(ref); },
      list() { return Array.from(refs.entries()).map(([ref, spec]) => Object.assign({ ref }, spec)); },
      validateRefs(graph) {
        const errs = [];
        (graph.entities || []).forEach(e => {
          if (e.assetRef && !refs.has(e.assetRef)) errs.push({ id: e.id, ref: e.assetRef, error: "悬空资产引用" });
        });
        return errs;
      }
    };
  }

  // 登记现有静态资产（来自 api.js:116-168 的视觉映射与 3d-terrain 展示级资源）。
  function registerBuiltins(registry) {
    [
      ["scene-capital", { path: "/v2/assets/scene-capital.jpg", kind: "legacy", runtime: true }],
      ["scene-port", { path: "/v2/assets/scene-port.jpg", kind: "legacy", runtime: true }],
      ["scene-fort", { path: "/v2/assets/scene-fort.jpg", kind: "legacy", runtime: true }],
      ["map-ash-kingdom", { path: "/v2/assets/map-ash-kingdom.jpg", kind: "legacy-backdrop", runtime: true }],
      ["portraits", { path: "/v2/portraits.png", kind: "legacy", runtime: true }],
      ["kingdom", { path: "/v2/kingdom.png", kind: "legacy-backdrop", runtime: true }],
      ["terrain-source-glb", { path: "/v2/assets/models/ash-kingdom-terrain.glb", kind: "source", runtime: false, license: "display-only" }]
    ].forEach(([ref, spec]) => { if (!registry.has(ref)) registry.register(ref, spec); });
    return registry;
  }

  const api = Object.freeze({ createRegistry, registerBuiltins });
  core.assetRegistry = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
