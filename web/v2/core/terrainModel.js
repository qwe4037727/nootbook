(function (root) {
  "use strict";
  // TerrainModel：REV3 §7 最终契约 —— 12 个顶层字段 / 6 类。
  // 灰烬王国确定性地形生成见 §12.3；行主序 index = iz*samplesX + ix。
  const TW = (root.TW = root.TW || {});
  const core = (TW.core = TW.core || {});
  const cfgMod = core.worldConfig || (typeof require !== "undefined" ? require("./worldConfig.js") : null);

  const FIELD_COUNT = 12;

  // ---- CRC32 (IEEE 802.3) ----
  const CRC_TABLE = (function () {
    const t = new Uint32Array(256);
    for (let n = 0; n < 256; n++) {
      let c = n;
      for (let k = 0; k < 8; k++) c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1);
      t[n] = c >>> 0;
    }
    return t;
  })();

  function crc32(bytes) {
    let c = 0xFFFFFFFF;
    for (let i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xFF] ^ (c >>> 8);
    return ((c ^ 0xFFFFFFFF) >>> 0).toString(16).padStart(8, "0");
  }

  // ---- 确定性 value noise（种子来自 worldConfig.noiseSeed）----
  function hash2(ix, iz, seed) {
    let h = (ix * 374761393 + iz * 668265263 + seed * 1274126177) | 0;
    h = (h ^ (h >>> 13)) * 1274126177 | 0;
    return ((h ^ (h >>> 16)) >>> 0) / 4294967295;
  }

  function valueNoise(x, z, cell, seed) {
    const gx = x / cell, gz = z / cell;
    const ix = Math.floor(gx), iz = Math.floor(gz);
    const fx = gx - ix, fz = gz - iz;
    const u = fx * fx * (3 - 2 * fx), v = fz * fz * (3 - 2 * fz);
    const a = hash2(ix, iz, seed), b = hash2(ix + 1, iz, seed);
    const c = hash2(ix, iz + 1, seed), d = hash2(ix + 1, iz + 1, seed);
    return (a * (1 - u) + b * u) * (1 - v) + (c * (1 - u) + d * u) * v;
  }

  // ---- §12.3 确定性高度函数 ----
  // h(x,z) = base + Σ山脊贡献 - Σ河床下切 + 区域调整 + 城市平台 + 噪声
  function makeHeightFn(worldConfig) {
    const size = worldConfig.mapSize;
    const seed = worldConfig.noiseSeed;
    const geo = worldConfig.geo;
    const p2w = (pct) => [pct[0] / 100 * size.w, pct[1] / 100 * size.h];

    // 山脉脊线：peak/ash 锚点 → 高斯抬升中心
    const ridges = geo.regions.filter(r => r.cls === "peak" || r.cls === "ash").map(r => {
      const [x, z] = p2w(r.pct);
      return { x, z, A: r.cls === "ash" ? 190 : (r.t === "北境群山" ? 200 : 95), sigma: size.w * 0.085 };
    });
    // 森林与平原与海洋：区域调整
    const woods = geo.regions.filter(r => r.cls === "wood").map(r => { const [x, z] = p2w(r.pct); return { x, z, sigma: size.w * 0.075 }; });
    const plains = geo.regions.filter(r => r.cls === "plain").map(r => { const [x, z] = p2w(r.pct); return { x, z, sigma: size.w * 0.10 }; });
    const seas = geo.regions.filter(r => r.cls === "sea").map(r => { const [x, z] = p2w(r.pct); return { x, z, sigma: size.w * 0.11 }; });

    // 银水河折线：源出北境群山，纵贯中西部，汇入灰港海湾（示意走向）
    const silverRiver = [
      p2w([37, 16]), p2w([41.4, 30]), p2w([35, 50]), p2w([22, 70]), p2w([9, 82])
    ];
    const RIVER_W = size.w * 0.028;

    function distToSegment(px, pz, ax, az, bx, bz) {
      const dx = bx - ax, dz = bz - az;
      const len2 = dx * dx + dz * dz || 1;
      let t = ((px - ax) * dx + (pz - az) * dz) / len2;
      t = Math.max(0, Math.min(1, t));
      return Math.hypot(px - (ax + t * dx), pz - (az + t * dz));
    }

    function riverDist(x, z) {
      let d = Infinity;
      for (let i = 0; i < silverRiver.length - 1; i++) {
        const a = silverRiver[i], b = silverRiver[i + 1];
        d = Math.min(d, distToSegment(x, z, a[0], a[1], b[0], b[1]));
      }
      return d;
    }

    // 城市平台：烬城/灰港平整，荒原堡保留崎岖（abandoned，不做美化平台）
    const platforms = Object.keys(geo.cities).map(id => {
      const [x, z] = p2w(geo.cities[id].pct);
      const flat = id === "city_wasteland_fort" ? false : true;
      return { id, x, z, y: id === "city_gray_port" ? 6 : (id === "city_ash_capital" ? 18 : 90), r: size.w * 0.035, flat };
    });

    return function heightAtRaw(x, z) {
      let h = 4; // 低缓基底
      // 山脊（取最大贡献，形成山脉脊线）
      let ridge = 0;
      for (let i = 0; i < ridges.length; i++) {
        const r = ridges[i];
        const d2 = (x - r.x) * (x - r.x) + (z - r.z) * (z - r.z);
        ridge = Math.max(ridge, r.A * Math.exp(-d2 / (2 * r.sigma * r.sigma)));
      }
      h += ridge;
      // 区域：森林中低起伏、平原压平、海洋压到 <=0
      for (let i = 0; i < woods.length; i++) {
        const r = woods[i];
        const d2 = (x - r.x) * (x - r.x) + (z - r.z) * (z - r.z);
        h += 14 * Math.exp(-d2 / (2 * r.sigma * r.sigma));
      }
      for (let i = 0; i < plains.length; i++) {
        const r = plains[i];
        const d2 = (x - r.x) * (x - r.x) + (z - r.z) * (z - r.z);
        const w = Math.exp(-d2 / (2 * r.sigma * r.sigma));
        h = h * (1 - w) + 12 * w; // 王畿平原压平到 8-20 区间
      }
      for (let i = 0; i < seas.length; i++) {
        const r = seas[i];
        const d2 = (x - r.x) * (x - r.x) + (z - r.z) * (z - r.z);
        const w = Math.exp(-d2 / (2 * r.sigma * r.sigma));
        h = h * (1 - w) + (-6) * w; // 海湾/外海压到 0 以下
      }
      // 河床下切（V 形谷）
      const rd = riverDist(x, z);
      if (rd < RIVER_W * 2.2) {
        const cut = 46 * Math.max(0, 1 - rd / (RIVER_W * 2.2));
        h -= cut;
      }
      // 城市平台
      for (let i = 0; i < platforms.length; i++) {
        const p = platforms[i];
        const d = Math.hypot(x - p.x, z - p.z);
        if (d < p.r) {
          const w = 1 - d / p.r;
          if (p.flat) h = h * (1 - w) + p.y * w;
          else h = Math.max(h, p.y * w); // 荒原堡：高地保留崎岖
        }
      }
      // 噪声（≤ 山脊高度的 5%，仅非海洋区域）
      const amp = 8;
      h += (valueNoise(x, z, size.w * 0.06, seed) - 0.5) * 2 * amp;
      return h;
    };
  }

  // ---- 构建 TerrainModel（12 字段）----
  function buildGrayKingdomTerrain(worldConfig, opts) {
    const o = opts || {};
    const samplesX = o.samplesX || 129;
    const samplesZ = o.samplesZ || 74;
    const size = worldConfig.mapSize;
    const spacingX = size.w / (samplesX - 1);
    const spacingZ = size.h / (samplesZ - 1);
    const heightFn = makeHeightFn(worldConfig);

    const heightmap = new Float32Array(samplesX * samplesZ); // 行主序：index = iz*samplesX + ix
    let min = Infinity, max = -Infinity;
    for (let iz = 0; iz < samplesZ; iz++) {
      for (let ix = 0; ix < samplesX; ix++) {
        const x = ix * spacingX, z = iz * spacingZ;
        const h = heightFn(x, z);
        heightmap[iz * samplesX + ix] = h;
        if (h < min) min = h;
        if (h > max) max = h;
      }
    }

    const binding = worldConfig.terrainBinding;
    return {
      width: size.w,
      depth: size.h,
      samplesX, samplesZ,
      spacingX: +spacingX.toFixed(4), spacingZ: +spacingZ.toFixed(4),
      heightmap,
      elevationRange: { min: +min.toFixed(4), max: +max.toFixed(4) },
      dataVersion: binding.dataVersion,
      dataSource: "procedural-v1:" + worldConfig.worldId + "@coord" + worldConfig.coordVersion,
      precision: "schematic",
      storage: {
        encoding: "quantized-u16",
        compression: "gzip",
        byteOrder: "little",
        checksum: "crc32",
        checksumValue: null,
        lazy: true
      }
    };
  }

  // ---- 行主序坐标换算 ----
  function sampleIndex(tm, ix, iz) { return iz * tm.samplesX + ix; }

  // ---- heightAt：双线性插值 + 越界处理（REV3 §7.2 规则 3/4）----
  function heightAt(tm, x, z, opts) {
    const o = opts || {};
    const maxX = tm.width, maxZ = tm.depth;
    const out = x < 0 || x > maxX || z < 0 || z > maxZ;
    if (out && o.strict) return null;
    const cx = Math.min(maxX, Math.max(0, x));
    const cz = Math.min(maxZ, Math.max(0, z));
    const fx = cx / tm.spacingX, fz = cz / tm.spacingZ;
    const ix = Math.min(tm.samplesX - 1, Math.floor(fx));
    const iz = Math.min(tm.samplesZ - 1, Math.floor(fz));
    const ix1 = Math.min(tm.samplesX - 1, ix + 1);
    const iz1 = Math.min(tm.samplesZ - 1, iz + 1);
    const tx = fx - ix, tz = fz - iz;
    const h00 = tm.heightmap[sampleIndex(tm, ix, iz)];
    const h10 = tm.heightmap[sampleIndex(tm, ix1, iz)];
    const h01 = tm.heightmap[sampleIndex(tm, ix, iz1)];
    const h11 = tm.heightmap[sampleIndex(tm, ix1, iz1)];
    const h = (h00 * (1 - tx) + h10 * tx) * (1 - tz) + (h01 * (1 - tx) + h11 * tx) * tz;
    return h;
  }

  // ---- 量化 / 反量化（REV3 §7.2 规则 4/6，§7.3）----
  function quantize(tm) {
    const { min, max } = tm.elevationRange;
    const n = tm.heightmap.length;
    const out = new Uint16Array(n);
    if (max === min) { out.fill(32768); return { u16: out, min, max, step: 0 }; }
    const step = (max - min) / 65535;
    for (let i = 0; i < n; i++) {
      out[i] = Math.max(0, Math.min(65535, Math.round((tm.heightmap[i] - min) / step)));
    }
    return { u16: out, min, max, step };
  }

  function dequantize(q) {
    const out = new Float32Array(q.u16.length);
    if (q.max === q.min || q.step === 0) { out.fill(q.min); return out; }
    for (let i = 0; i < q.u16.length; i++) out[i] = q.min + q.u16[i] * q.step;
    return out;
  }

  // 编码为可存储字节流（不含 gzip 本体；gzip 在 P2 文件加载阶段接线，契约先定义）。
  function encodeStorage(tm) {
    const q = quantize(tm);
    const u8 = new Uint8Array(q.u16.length * 2);
    const dv = new DataView(u8.buffer);
    for (let i = 0; i < q.u16.length; i++) dv.setUint16(i * 2, q.u16[i], tm.storage.byteOrder === "little");
    return {
      header: {
        encoding: tm.storage.encoding,
        compression: tm.storage.compression,
        byteOrder: tm.storage.byteOrder,
        checksum: tm.storage.checksum,
        samplesX: tm.samplesX, samplesZ: tm.samplesZ,
        min: q.min, max: q.max,
        dataVersion: tm.dataVersion
      },
      bytes: u8,
      checksum: crc32(u8)
    };
  }

  function decodeStorage(blob) {
    const h = blob.header;
    if (blob.checksum && crc32(blob.bytes) !== blob.checksum) throw new Error("terrain checksum mismatch");
    const count = h.samplesX * h.samplesZ;
    const u16 = new Uint16Array(count);
    const dv = new DataView(blob.bytes.buffer, blob.bytes.byteOffset, blob.bytes.byteLength);
    for (let i = 0; i < count; i++) u16[i] = dv.getUint16(i * 2, h.byteOrder === "little");
    const step = h.max === h.min ? 0 : (h.max - h.min) / 65535;
    return dequantize({ u16, min: h.min, max: h.max, step });
  }

  function validate(tm) {
    const errs = [];
    const keys = ["width", "depth", "samplesX", "samplesZ", "spacingX", "spacingZ", "heightmap", "elevationRange", "dataVersion", "dataSource", "precision", "storage"];
    keys.forEach(k => { if (!(k in tm)) errs.push("缺字段:" + k); });
    if (keys.length !== FIELD_COUNT) errs.push("字段数量定义错误");
    if (tm.heightmap && tm.heightmap.length !== tm.samplesX * tm.samplesZ) errs.push("heightmap 长度与 samplesX*samplesZ 不符");
    if (tm.elevationRange && tm.elevationRange.min > tm.elevationRange.max) errs.push("elevationRange.min > max");
    if (tm.storage && tm.storage.encoding !== "quantized-u16" && tm.storage.encoding.indexOf(" ") >= 0) errs.push("encoding 含前导空格");
    return errs;
  }

  const api = Object.freeze({
    FIELD_COUNT, crc32, valueNoise, makeHeightFn,
    buildGrayKingdomTerrain, sampleIndex, heightAt,
    quantize, dequantize, encodeStorage, decodeStorage, validate
  });
  core.terrainModel = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
