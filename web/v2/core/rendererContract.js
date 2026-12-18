(function (root) {
  "use strict";
  // WorldRenderer Interface + capability()。P1 不做渲染，只定义契约与能力探测（REV3 §2.3）。
  // capability 决定 svg25d/webgl 与 motion 模式；reduced-motion 保留 WebGL 只关动效。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});

  // 能力探测：纯函数，可注入 env 便于测试。
  function capability(env) {
    const e = env || (typeof window !== "undefined" ? window : {});
    const doc = e.document || {};
    let webgl2 = false;
    try {
      const canvas = (typeof doc.createElement === "function") ? doc.createElement("canvas") : null;
      if (canvas && typeof canvas.getContext === "function") webgl2 = !!canvas.getContext("webgl2");
    } catch (_) { webgl2 = false; }
    let reducedMotion = false;
    try { reducedMotion = !!(doc.documentElement && e.matchMedia && e.matchMedia("(prefers-reduced-motion: reduce)").matches); }
    catch (_) { reducedMotion = false; }
    const perfHint = e.__twPerfHint || "unknown"; // 由运行时实测注入（P2）
    return {
      webgl2,
      reducedMotion,
      perfHint,
      motion: reducedMotion ? "reduced" : "full",
      chooseRenderer(preference) {
        // 仅无 WebGL2 / 用户手动选 SVG / 低性能降级到 SVG。
        if (preference === "svg") return "svg25d";
        if (!webgl2) return "svg25d";
        if (perfHint === "low" && preference === "auto") return "svg25d";
        return "webgl";
      }
    };
  }

  // 渲染器必须实现的接口签名（文档化校验）。
  const REQUIRED_METHODS = Object.freeze(["mount", "render", "pick", "resize", "dispose"]);

  function assertContract(renderer) {
    const errs = [];
    REQUIRED_METHODS.forEach(m => { if (typeof renderer[m] !== "function") errs.push("缺少方法:" + m); });
    if (errs.length) throw new Error("渲染器未实现 WorldRenderer 契约: " + errs.join(", "));
    return true;
  }

  const api = Object.freeze({ capability, assertContract, REQUIRED_METHODS });
  core.rendererContract = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
