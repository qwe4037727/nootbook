(function () {
  "use strict";
  const TW = window.TW, S = TW.S, esc = TW.esc;

  const VW = 1000, VH = 571.43;
  const X = p => +(p * 10).toFixed(1);
  const Y = p => +(p * 5.7143).toFixed(1);

  // 地图区域标注（地理示意；坐标对应灰烬王国世界地图的固定位置）。
  const REGIONS = [
    { t: "北境群山", x: 37, y: 13.5, cls: "peak", size: 17, sp: 6 },
    { t: "灰脊山脉", x: 15.5, y: 25, cls: "peak", size: 14, sp: 5 },
    { t: "焚炉高地", x: 90, y: 8.5, cls: "ash", size: 14, sp: 5 },
    { t: "银水河", x: 41.4, y: 30, cls: "water", size: 13, sp: 3, rot: -74 },
    { t: "灰语森林", x: 70.5, y: 47.5, cls: "wood", size: 15, sp: 5 },
    { t: "西林", x: 30.5, y: 34, cls: "wood", size: 12, sp: 4 },
    { t: "王畿平原", x: 55.5, y: 64, cls: "plain", size: 14, sp: 6 },
    { t: "灰港海湾", x: 7.5, y: 83, cls: "sea", size: 13, sp: 4 },
    { t: "南岭", x: 68, y: 91, cls: "peak", size: 15, sp: 6 },
    { t: "东汐海", x: 95, y: 72, cls: "sea", size: 12, sp: 4 }
  ];
  // 地图装饰性聚落（仅地名视觉锚点，不参与模拟）。
  const PLACES = [
    { t: "石桥村", x: 33.2, y: 61.2 },
    { t: "麦坡村", x: 54.6, y: 71.6 },
    { t: "林口村", x: 72.6, y: 67.2 },
    { t: "北道哨塔", x: 61.4, y: 34.8, tower: true }
  ];
  const TERRITORY = [
    { id: "fac_royal_court", c: [50.2, 53.5], rx: 15.5, ry: 13.2, color: "#e8c27f" },
    { id: "fac_caravan_league", c: [25.5, 73.5], rx: 12.5, ry: 11.2, color: "#6fd3e6" },
    { id: "fac_northern_warlords", c: [83.5, 22], rx: 12.5, ry: 11.5, color: "#ff8574" },
    { id: "fac_ash_church", c: [77.5, 58], rx: 10.5, ry: 10.2, color: "#b3a0ff" }
  ];

  function capacity(key) {
    const rule = TW.ruleByOpcode("RESOURCE_PRODUCTION");
    const cap = rule?.config?.capacity?.[key];
    return Number(cap) > 0 ? Number(cap) : (key === "grain" ? 1500 : key === "water" ? 1000 : 200);
  }
  TW.capacity = capacity;

  // 实体在战略地图上的锚点（百分比坐标）。
  function anchor(id) {
    if (!id) return null;
    if (TW.geo.cities[id]) return TW.geo.cities[id];
    if (TW.geo.factions[id]) return TW.geo.factions[id];
    const ent = TW.entityOf(id);
    if (ent?.kind === "character") {
      const loc = TW.charStateOf(id)?.locationId || ent.locationId;
      if (TW.geo.cities[loc]) return TW.geo.cities[loc];
    }
    if (ent?.kind === "city" && TW.geo.cities[ent.id]) return TW.geo.cities[ent.id];
    return null;
  }
  TW.anchor = anchor;
  TW.factionColor = id => (TERRITORY.find(t => t.id === id) || {}).color || "#a9b6ff";

  // ---------- SVG 片段 ----------
  function blob(cx, cy, rx, ry, seed) {
    const n = 14;
    const wobble = [1, .9, 1.06, .94, 1.02, .88, 1.08, .95, 1.0, .9, 1.05, .93, 1.03, .9];
    const pts = [];
    for (let i = 0; i < n; i++) {
      const a = (i / n) * Math.PI * 2;
      const r = wobble[(i + seed) % wobble.length];
      pts.push([cx + Math.cos(a) * rx * r * 10, cy + Math.sin(a) * ry * r * 5.7143]);
    }
    let d = `M${pts[0][0].toFixed(1)},${pts[0][1].toFixed(1)}`;
    for (let i = 0; i < n; i++) {
      const p0 = pts[i], p1 = pts[(i + 1) % n], p2 = pts[(i + 2) % n];
      const c1 = [p1[0] + (p2[0] - p0[0]) / 6, p1[1] + (p2[1] - p0[1]) / 6];
      const c2 = [p2[0] - (p2[0] - p1[0]) / 6, p2[1] - (p2[1] - p1[1]) / 6];
      d += ` C${c1[0].toFixed(1)},${c1[1].toFixed(1)} ${c2[0].toFixed(1)},${c2[1].toFixed(1)} ${p2[0].toFixed(1)},${p2[1].toFixed(1)}`;
    }
    return d + "Z";
  }

  function terrainSvg() {
    const labels = REGIONS.map(r => {
      const x = X(r.x), y = Y(r.y);
      const rot = r.rot ? ` transform="rotate(${r.rot} ${x} ${y})"` : "";
      return `<text class="region-label ${r.cls}" x="${x}" y="${y}" font-size="${r.size}" letter-spacing="${r.sp}" text-anchor="middle"${rot}>${esc(r.t)}</text>`;
    }).join("");
    const places = PLACES.map(p => {
      const x = X(p.x), y = Y(p.y);
      return `<g class="place-mark">
        <circle cx="${x}" cy="${y}" r="2.1"/>
        ${p.tower ? `<path d="M${x - 3.4},${y - 5} h6.8 M${x - 2.6},${y - 5} v5 h5.2 v-5" fill="none" stroke="currentColor" stroke-width="1.1"/>` : ""}
        <text x="${x + 4.5}" y="${y + 3.2}">${esc(p.t)}</text>
      </g>`;
    }).join("");
    return `<g class="layer-terrain">${labels}${places}</g>`;
  }

  function factionSvg() {
    const defs = TERRITORY.map((t, i) => `<radialGradient id="terr-${i}" cx="50%" cy="50%" r="50%">
        <stop offset="0%" stop-color="${t.color}" stop-opacity=".26"/>
        <stop offset="62%" stop-color="${t.color}" stop-opacity=".13"/>
        <stop offset="100%" stop-color="${t.color}" stop-opacity="0"/>
      </radialGradient>`).join("");
    const fills = TERRITORY.map((t, i) =>
      `<path class="territory-fill" d="${blob(t.c[0], t.c[1], t.rx, t.ry, i + 2)}" fill="url(#terr-${i})"/>`).join("");
    const outlines = TERRITORY.map((t, i) =>
      `<path class="territory-line" d="${blob(t.c[0], t.c[1], t.rx * 0.86, t.ry * 0.84, i + 2)}" data-color="${t.color}"/>`).join("");
    // 势力间外交关系（来自真实关系记录）
    const dipl = [];
    for (const r of S.relations) {
      if (!["敌对", "紧张", "援助", "互助"].includes(r.kind)) continue;
      const a = anchor(r.srcId), b = anchor(r.dstId);
      if (!a || !b || (a[0] === b[0] && a[1] === b[1])) continue;
      const [d, m] = curve(a, b, r.strength < 0 ? -28 : 22);
      const bad = r.kind === "敌对" || r.kind === "紧张";
      dipl.push(`<path class="dipl-line ${bad ? "bad" : "good"}" d="${d}"><title>${esc(TW.rawName(r.srcId))} → ${esc(TW.rawName(r.dstId))} · ${esc(r.kind)} ${r.strength}</title></path>`);
    }
    return `<defs>${defs}</defs><g class="layer-factions">${fills}${outlines}${dipl.join("")}</g>`;
  }

  function curve(a, b, bend, labelT) {
    const x1 = X(a[0]), y1 = Y(a[1]), x2 = X(b[0]), y2 = Y(b[1]);
    const mx = (x1 + x2) / 2, my = (y1 + y2) / 2;
    const dx = x2 - x1, dy = y2 - y1;
    const len = Math.hypot(dx, dy) || 1;
    const nx = -dy / len, ny = dx / len;
    const cx = mx + nx * bend, cy = my + ny * bend;
    // 贝塞尔曲线上指定比例处的点（默认中点）
    const t = labelT === undefined ? 0.5 : labelT;
    const u = 1 - t;
    const qx = u * u * x1 + 2 * u * t * cx + t * t * x2;
    const qy = u * u * y1 + 2 * u * t * cy + t * t * y2;
    return [`M${x1.toFixed(1)},${y1.toFixed(1)} Q${cx.toFixed(1)},${cy.toFixed(1)} ${x2.toFixed(1)},${y2.toFixed(1)}`, [qx, qy]];
  }

  function routesSvg() {
    const out = [];
    // 1) 固定商路关系
    for (const r of S.relations) {
      if (r.kind !== "商路") continue;
      const a = anchor(r.srcId), b = anchor(r.dstId);
      if (!a || !b) continue;
      const [d, m] = curve(a, b, 30);
      out.push(`<path class="route route-trade" d="${d}"><title>${esc(TW.rawName(r.srcId))} ↔ ${esc(TW.rawName(r.dstId))} · 商路（关系强度 ${r.strength}）</title></path>`);
      out.push(`<text class="route-label trade" x="${m[0].toFixed(1)}" y="${(m[1] - 4).toFixed(1)}" text-anchor="middle">商路</text>`);
    }
    // 2) 近 45 日真实发生的物资/人口流动
    const since = (S.data?.world?.tickNo || 0) - 45;
    const flows = [];
    for (const e of S.events) {
      if (e.tickNo < since) break;
      const p = e.payload || {};
      let from, to, label, cls = "flow";
      if (e.kind === "TradeExecuted") {
        from = p.traderId || "fac_caravan_league"; to = p.targetId;
        label = `贸易 ${TW.num(p.takeAmount)} ${TW.resourceName(p.takeResource)}`;
      } else if (e.kind === "FactionAid") {
        from = p.factionId || e.actorId; to = p.targetId;
        label = `赈济 ${TW.num(p.amount)} ${TW.resourceUnit(p.resourceKey || "grain")}`;
      } else if (e.kind === "AidRequested") {
        from = p.from; to = p.to;
        label = `求援 ${TW.num(p.amount)} 石`;
      } else if (e.kind === "GranaryOpened") {
        from = p.from || TW.port; to = p.to || p.targetId;
        label = `开仓 ${TW.num(p.amount)} 石`;
      } else if (e.kind === "MigrationOccurred") {
        const dest = (p.to || [])[0];
        from = p.from; to = dest?.cityId;
        label = `迁徙 ${TW.num(p.total)} 人`;
      } else continue;
      if (!from || !to || from === to) continue;
      // 同一条流向的同类事件只保留最近一条，避免标注重叠
      const flowKey = from + ">" + to + ":" + e.kind;
      if (flows.some(x => x.key === flowKey)) continue;
      flows.push({ e, from, to, label, key: flowKey });
      if (flows.length >= 5) break;
    }
    for (const f of flows) {
      const a = anchor(f.from), b = anchor(f.to);
      if (!a || !b) continue;
      const [d, m] = curve(a, b, -34, 0.3);
      out.push(`<path class="route route-flow" d="${d}" marker-end="url(#arrow-flow)" data-event="${f.e.seq}"><title>第 ${f.e.tickNo} 日 · ${esc(f.e.summary || "")} · 点击查看事件</title></path>`);
      out.push(`<text class="route-label flow" x="${m[0].toFixed(1)}" y="${(m[1] - 4).toFixed(1)}" text-anchor="middle">${esc(f.label)}</text>`);
    }
    return `<defs>
        <marker id="arrow-flow" markerWidth="7" markerHeight="7" refX="5" refY="3" orient="auto"><path d="M0 0L6 3L0 6z" fill="#ffe1a6"/></marker>
      </defs><g class="layer-routes">${out.join("")}</g>`;
  }

  function ripplesSvg() {
    const out = [];
    const seen = new Set();
    let n = 0;
    for (const e of S.events) {
      if (!TW.major(e)) continue;
      const target = TW.eventTarget(e);
      const a = anchor(target) || anchor(e.actorId);
      if (!a) continue;
      const cat = TW.eventCategory(e.kind);
      if (cat === "social" || cat === "action") continue;
      const key = target + cat;
      if (seen.has(key)) continue;
      seen.add(key);
      out.push(`<g class="ev-ripple cat-${cat}" data-event="${e.seq}" transform="translate(${X(a[0])},${Y(a[1])})">
        <title>第 ${e.tickNo} 日 · ${esc(TW.kinds[e.kind] || e.kind)} · ${esc(e.summary || "")}</title>
        <circle class="rip r1" r="9"/><circle class="rip r2" r="9"/><circle class="rip-hit" r="22"/>
      </g>`);
      if (++n >= 4) break;
    }
    // 最近重大事件的事件钉（最多 3 个）
    const pins = [];
    const used = {};
    n = 0;
    for (const e of S.events) {
      if (!TW.major(e)) continue;
      const target = TW.eventTarget(e) || (TW.entityOf(e.actorId)?.locationId);
      const a = anchor(target) || anchor(e.actorId);
      if (!a) continue;
      const k = target || e.actorId;
      used[k] = (used[k] || 0) + 1;
      const off = used[k] - 1;
      const cat = TW.eventCategory(e.kind);
      const px = X(a[0]) + 60 + off * 15, py = Y(a[1]) - 52 + off * 10;
      pins.push(`<g class="ev-pin cat-${cat}" data-event="${e.seq}" transform="translate(${px.toFixed(1)},${py.toFixed(1)})">
        <title>第 ${e.tickNo} 日 · ${esc(TW.kinds[e.kind] || e.kind)} · ${esc(e.summary || "")}</title>
        <rect x="-5.2" y="-5.2" width="10.4" height="10.4" transform="rotate(45)"/>
        <text y="2.8" text-anchor="middle">${TW.catGlyph[cat] || "·"}</text>
      </g>`);
      if (++n >= 3) break;
    }
    return `<g class="layer-events">${out.join("")}${pins.join("")}</g>`;
  }

  function cityMarker(c, mode) {
    const id = c.entityId;
    const [x, y] = TW.geo.cities[id] || [50, 50];
    const city = TW.cityOf(id) || c;
    const tone = TW.cityTone(id);
    const g = city.forecast?.grain || {}, w = city.forecast?.water || {};
    const gp = TW.clamp((g.current || 0) / capacity("grain") * 100, 0, 100);
    const wp = TW.clamp((w.current || 0) / capacity("water") * 100, 0, 100);
    const riskCls = r => ["耗尽", "短缺"].includes(r) ? "danger" : r === "紧张" ? "tense" : "ok";
    const label = city.status === "abandoned" ? "已废弃" : city.status === "declining" ? "衰败中" : (city.crisisLevel > 0 ? (city.crisisName || "危机") : "安宁");
    const picked = mode === "atlas" ? (S.atlasSel === id) : (S.overviewCity === id);
    const glyph = TW.cityRoleGlyph[city.role] || "◆";
    return `<button class="m-city tone-${tone} ${picked ? "picked" : ""}" data-city-select="${id}" data-x="${x.toFixed(2)}" data-y="${y.toFixed(2)}" title="${esc(c.name)} · ${esc(city.role || "")} · ${esc(label)}">
      <span class="m-core"><b>${glyph}</b><i class="m-pulse"></i></span>
      <span class="m-plate">
        <span class="m-name">${esc(c.name)}${city.role === "首都" ? `<em>王都</em>` : ""}</span>
        <span class="m-state">${tone !== "calm" ? `<i class="warn-dot"></i>` : ""}${esc(label)}</span>
        <span class="m-bars">
          <i class="mb grain ${riskCls(g.risk)}" title="粮食 ${TW.num(g.current ?? 0)} 石 · ${esc(g.risk || "")}"><b data-v="${gp.toFixed(0)}"></b></i>
          <i class="mb water ${riskCls(w.risk)}" title="水 ${TW.num(w.current ?? 0)} 桶 · ${esc(w.risk || "")}"><b data-v="${wp.toFixed(0)}"></b></i>
        </span>
      </span>
    </button>`;
  }

  function peopleMarkers(layers) {
    if (!layers.people) return "";
    const cityOffsets = [[-2.6, -1.8], [2.6, -1.9], [0, -3.4], [-3.0, 1.0], [3.0, 1.0], [0, 2.2]];
    const counts = {};
    const items = [];
    for (const ent of TW.ofKind("character")) {
      const p = TW.personOf(ent.id);
      const loc = p?.state?.locationId || ent.locationId;
      const city = TW.geo.cities[loc];
      if (!city) continue;
      const k = counts[loc] = (counts[loc] || 0);
      counts[loc]++;
      const off = cityOffsets[k % cityOffsets.length];
      const x = city[0] + off[0], y = city[1] + off[1];
      const name = TW.rawName(ent.id);
      items.push(`<button class="m-person" data-person="${esc(ent.id)}" data-x="${x.toFixed(2)}" data-y="${y.toFixed(2)}" title="${esc(name)} · ${esc(p?.profile?.role || "")} · ${esc(TW.rawName(loc))}">
        ${TW.portrait(ent.id)}
      </button>`);
    }
    return items.join("");
  }

  function factionMarkersHtml(layers) {
    if (!layers.factions) return "";
    return TW.ofKind("faction").map(f => {
      const pos = TW.geo.factions[f.id];
      if (!pos) return "";
      const color = TW.factionColor(f.id);
      const picked = S.atlasSel === f.id ? "picked" : "";
      const stance = f.attrs?.stance || "";
      return `<button class="m-faction ${picked}" data-faction-select="${esc(f.id)}" data-x="${pos[0]}" data-y="${pos[1]}" data-color="${color}" title="${esc(TW.rawName(f.id))} · ${esc(stance)}">
        <span class="mf-seal">${TW.factionGlyph[f.id] || "✦"}</span>
        <span class="mf-name">${esc(TW.rawName(f.id))}</span>
      </button>`;
    }).join("");
  }

  function placesHtml(layers) {
    if (!layers.terrain) return "";
    return PLACES.map(p => `<div class="m-place ${p.tower ? "tower" : ""}" data-x="${p.x}" data-y="${p.y}"><i></i><span>${esc(p.t)}</span></div>`).join("");
  }

  TW.mapHtml = function mapHtml(mode) {
    const layers = mode === "atlas" ? S.layers : { terrain: true, cities: true, factions: true, trade: true, events: true, people: true };
    const cities = (S.data?.cities || []).map(c => cityMarker(c, mode)).join("");
    return `<div class="map-stage ${mode}" data-map-stage data-mode="${mode}">
      <div class="map-plane" data-map-plane>
        <div class="map-img" aria-hidden="true"></div>
        <div class="map-tint" aria-hidden="true"></div>
        <svg class="map-svg" viewBox="0 0 ${VW} ${VH}" preserveAspectRatio="none" aria-hidden="true">
          ${layers.terrain ? terrainSvg() : ""}
          ${layers.factions ? factionSvg() : ""}
          ${layers.trade ? routesSvg() : ""}
          ${layers.events ? ripplesSvg() : ""}
        </svg>
        ${placesHtml(layers)}
        <div class="m-people">${peopleMarkers(layers)}</div>
        <div class="m-factions">${factionMarkersHtml(layers)}</div>
        <div class="m-cities">${layers.cities ? cities : ""}</div>
      </div>
      <div class="map-vignette" aria-hidden="true"></div>
      ${S.tickChanged ? `<div class="tick-sweep" aria-hidden="true"></div>` : ""}
    </div>`;
  };

  // ---------- 尺寸与相机 ----------
  TW.layoutMap = function layoutMap() {
    const stage = TW.$("[data-map-stage]");
    const plane = TW.$("[data-map-plane]");
    if (!stage || !plane) return;
    const r = stage.getBoundingClientRect();
    if (!r.width || !r.height) return;
    const mode = stage.dataset.mode;
    if (mode === "overview") {
      const s = Math.max(r.width / 2240, r.height / 1280);
      const pw = 2240 * s, ph = 1280 * s;
      plane.style.width = pw + "px"; plane.style.height = ph + "px";
      plane.style.left = ((r.width - pw) / 2) + "px";
      plane.style.top = ((r.height - ph) / 2) + "px";
      plane.style.transform = "";
      TW._mapRect = { w: r.width, h: r.height };
    } else {
      // 地图页：在地图侧栏左侧的可用区域内完整居中显示整张地图
      const dock = TW.$(".atlas-dock");
      const dockW = dock ? dock.getBoundingClientRect().width + 36 : 0;
      const availW = Math.max(320, r.width - dockW);
      const s = Math.min(availW / 2240, r.height / 1280) * 0.965;
      const pw = 2240 * s, ph = 1280 * s;
      const left = Math.max(0, (availW - pw) / 2);
      const top = (r.height - ph) / 2;
      plane.style.width = pw + "px"; plane.style.height = ph + "px";
      plane.style.left = left + "px";
      plane.style.top = top + "px";
      TW._mapBase = { w: pw, h: ph, sw: r.width, sh: r.height, ox: left, oy: top };
      TW._mapRect = { w: r.width, h: r.height };
      TW.applyCamera();
    }
  };

  TW.applyCamera = function applyCamera() {
    const plane = TW.$("[data-map-plane]");
    const base = TW._mapBase;
    if (!plane || !base) return;
    const z = S.camera.z;
    const hw = base.w * z / 2, hh = base.h * z / 2;
    const cx = base.ox + base.w / 2, cy = base.oy + base.h / 2;
    const maxX = Math.max(0, hw - cx), maxY = Math.max(0, hh - cy);
    S.camera.x = Math.max(-maxX, Math.min(maxX, S.camera.x));
    S.camera.y = Math.max(-maxY, Math.min(maxY, S.camera.y));
    plane.style.transform = `translate(${S.camera.x.toFixed(1)}px, ${S.camera.y.toFixed(1)}px) scale(${z.toFixed(3)})`;
    plane.style.setProperty("--inv", (1 / z).toFixed(3));
    const label = TW.$(".zoom-level");
    if (label) label.textContent = z.toFixed(2) + "×";
  };

  TW.zoomAt = function zoomAt(z2, sx, sy) {
    const base = TW._mapBase;
    if (!base) return;
    z2 = Math.max(1, Math.min(4.5, z2));
    const cx = base.ox + base.w / 2, cy = base.oy + base.h / 2;
    const pcx = cx + S.camera.x, pcy = cy + S.camera.y;
    const k = z2 / S.camera.z;
    S.camera.x = sx + (pcx - sx) * k - cx;
    S.camera.y = sy + (pcy - sy) * k - cy;
    S.camera.z = z2;
    TW.applyCamera();
  };

  TW.focusMapOn = function focusMapOn(id) {
    const base = TW._mapBase;
    const a = anchor(id);
    if (!base || !a) return;
    const z = Math.max(S.camera.z, 2.1);
    S.camera.z = z;
    S.camera.x = base.sw / 2 - (base.ox + base.w / 2) - ((a[0] / 100) - 0.5) * base.w * z;
    S.camera.y = base.sh / 2 - (base.oy + base.h / 2) - ((a[1] / 100) - 0.5) * base.h * z;
    TW.applyCamera();
    const marker = TW.$(`.m-city[data-city-select="${CSS.escape(id)}"]`);
    if (marker) {
      marker.classList.add("located");
      setTimeout(() => marker.classList.remove("located"), 4000);
    }
  };

  TW.bindAtlas = function bindAtlas() {
    const stage = TW.$("[data-map-stage]");
    if (!stage) return;
    S._mapBase = null;
    TW.layoutMap();
    const zoomLabel = TW.$(".zoom-level");
    if (zoomLabel) zoomLabel.textContent = S.camera.z.toFixed(2) + "×";
    stage.addEventListener("wheel", e => {
      if (e.target.closest(".atlas-dock") || e.target.closest(".atlas-top")) return;
      e.preventDefault();
      const rect = stage.getBoundingClientRect();
      const factor = e.deltaY < 0 ? 1.18 : 1 / 1.18;
      TW.zoomAt(S.camera.z * factor, e.clientX - rect.left, e.clientY - rect.top);
    }, { passive: false });
    stage.addEventListener("dblclick", e => {
      if (e.target.closest(".atlas-dock") || e.target.closest("button")) return;
      S.camera.z = 1; S.camera.x = 0; S.camera.y = 0; TW.applyCamera();
    });
    stage.addEventListener("pointerdown", e => {
      if (e.target.closest(".atlas-dock") || e.target.closest(".atlas-top") || e.target.closest(".atlas-zoom") || e.target.closest("button, a")) return;
      if (S.camera.z <= 1.001) return;
      stage.setPointerCapture(e.pointerId);
      stage.classList.add("dragging");
      let lx = e.clientX, ly = e.clientY;
      const move = ev => {
        S.camera.x += ev.clientX - lx;
        S.camera.y += ev.clientY - ly;
        lx = ev.clientX; ly = ev.clientY;
        TW.applyCamera();
      };
      const up = () => {
        stage.removeEventListener("pointermove", move);
        stage.removeEventListener("pointerup", up);
        stage.removeEventListener("pointercancel", up);
        stage.classList.remove("dragging");
      };
      stage.addEventListener("pointermove", move);
      stage.addEventListener("pointerup", up);
      stage.addEventListener("pointercancel", up);
    });
  };

  // 兼容旧接口命名
  TW.zoom = function zoom(factor) {
    const rect = TW._mapRect || { w: 1000, h: 600 };
    const z2 = factor === 0 ? 1 : S.camera.z * factor;
    if (factor === 0) { S.camera.z = 1; S.camera.x = 0; S.camera.y = 0; TW.applyCamera(); return; }
    TW.zoomAt(z2, rect.w / 2, rect.h / 2);
  };
})();
