(function (root) {
  "use strict";
  // 世界坐标系统：WU / WorldScale / 百分比→WU / 三类迁移（reproject/rescale/resample）。
  // P1 实现基础 reproject 与 resample；rescale 只留接口签名（REV3 §5.3 / §13.1）。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});
  const cfgMod = core.worldConfig || (typeof require !== "undefined" ? require("./worldConfig.js") : null);

  const COORD_V0 = 0; // 百分比示意坐标
  const COORD_V1 = 1; // WU 世界坐标

  function pctToWorld(pct, worldConfig) {
    const size = worldConfig.mapSize;
    return { x: +(pct[0] / 100 * size.w).toFixed(2), z: +(pct[1] / 100 * size.h).toFixed(2) };
  }

  function geoPercentToWorld(pct, worldConfig) {
    return pctToWorld(pct, worldConfig);
  }

  function toMeters(wu, worldScale) {
    const m = worldScale && worldScale.metersPerWU;
    return (m === null || m === undefined) ? null : +(wu * m).toFixed(4);
  }

  function clampToWorld(pos, worldConfig) {
    const size = worldConfig.mapSize;
    return {
      x: Math.min(size.w, Math.max(0, pos.x)),
      y: pos.y,
      z: Math.min(size.h, Math.max(0, pos.z))
    };
  }

  // 基础 reproject：v0 百分比 → v1 WU。仅支持单次 v0→v1；其余版本组合留待扩展。
  function reproject(pos, fromVersion, toVersion, worldConfig, heightAt) {
    if (fromVersion === toVersion) return Object.assign({}, pos);
    if (fromVersion === COORD_V0 && toVersion === COORD_V1) {
      const p = Array.isArray(pos) ? pos : [pos.x, pos.z];
      const world = pctToWorld(p, worldConfig);
      return { x: world.x, y: heightAt ? heightAt(world.x, world.z) : (pos.y || 0), z: world.z };
    }
    throw new Error("reproject: 不支持的坐标版本组合 " + fromVersion + "->" + toVersion);
  }

  // 基础 resample：仅重算 Y（平面 X/Z 保持不变）。地形精度升级时使用。
  function resample(pos, heightAt, dataVersion) {
    if (typeof heightAt !== "function") throw new Error("resample: 需要 heightAt");
    return { x: pos.x, y: heightAt(pos.x, pos.z, dataVersion), z: pos.z, resampledAt: dataVersion };
  }

  // rescale：P1 只定义接口签名，不实现完整数学（REV3 §13.1）。
  function rescale() {
    throw new Error("rescale: 复杂重缩放在 P1 只定义接口，未实现");
  }

  function worldToScreen(pos, cameraState, view) {
    // 基础实现：正交俯视投影，供 UI 展示。真实透视投影在 P2 WebGL Renderer 中提供。
    const v = view || { w: 1, h: 1 };
    const z = cameraState.zoom || 1;
    return {
      x: (pos.x / cameraState.worldW) * v.w * z + (cameraState.panX || 0),
      y: (pos.z / cameraState.worldH) * v.h * z + (cameraState.panY || 0)
    };
  }

  function screenToWorld(x, y, cameraState, view) {
    const v = view || { w: 1, h: 1 };
    const z = cameraState.zoom || 1;
    return {
      x: ((x - (cameraState.panX || 0)) / (v.w * z)) * cameraState.worldW,
      z: ((y - (cameraState.panY || 0)) / (v.h * z)) * cameraState.worldH
    };
  }

  // 轻量 MigrationRecord：P1 只追加日志，不做链式组合与历史回放。
  function createMigrationLog() {
    const records = [];
    return {
      append(rec) {
        records.push(Object.assign({
          at: Date.now(),
          fromVersion: null, toVersion: null,
          dataVersion: null, snapshotHead: null, changedAxes: []
        }, rec));
        return records[records.length - 1];
      },
      list() { return records.slice(); },
      clear() { records.length = 0; }
    };
  }

  const api = Object.freeze({
    COORD_V0, COORD_V1,
    pctToWorld, geoPercentToWorld, toMeters, clampToWorld,
    reproject, resample, rescale,
    worldToScreen, screenToWorld, createMigrationLog
  });
  core.coord = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
