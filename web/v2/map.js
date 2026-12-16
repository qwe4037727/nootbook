(function () {
  "use strict";
  const TW = window.TW, S = TW.S, $ = TW.$, esc = TW.esc, list = TW.list;

  function anchor(id) {
    if (!id) return null;
    if (TW.coords[id]) return TW.coords[id];
    const alias = {
      fac_caravan_league: TW.port, fac_northern_warlords: TW.fort,
      fac_royal_court: TW.capital, fac_ash_church: TW.capital
    }[id];
    return alias ? TW.coords[alias] : null;
  }

  TW.transform = function transform() {
    const plane = $(".plane");
    if (!plane) return;
    const { x, y, z } = S.camera;
    S.camera.x = Math.min(0, Math.max(plane.clientWidth * (1 - z), x));
    S.camera.y = Math.min(0, Math.max(plane.clientHeight * (1 - z), y));
    plane.style.transform = `translate(${S.camera.x}px, ${S.camera.y}px) scale(${z})`;
    plane.style.setProperty("--inverse", 1 / S.camera.z);
    const label = $(".zoom-level");
    if (label) label.textContent = `缩放 ${S.camera.z.toFixed(2)}×`;
  };

  TW.zoom = function zoom(factor, x, y) {
    const plane = $(".plane");
    if (!plane) return;
    x ??= plane.clientWidth / 2;
    y ??= plane.clientHeight / 2;
    const z = Math.max(1, Math.min(4, S.camera.z * factor));
    S.camera.x = x - (x - S.camera.x) * z / S.camera.z;
    S.camera.y = y - (y - S.camera.y) * z / S.camera.z;
    S.camera.z = z;
    TW.transform();
  };

  // 事件定位：把目标城市放到可视区中心，并短暂高亮。
  TW.focusCity = function focusCity(id) {
    const plane = $(".plane");
    if (!plane || !TW.coords[id]) return;
    const [x, y] = TW.coords[id];
    S.camera.x = plane.clientWidth / 2 - plane.clientWidth * x / 100 * S.camera.z;
    S.camera.y = plane.clientHeight / 2 - plane.clientHeight * y / 100 * S.camera.z;
    TW.transform();
    requestAnimationFrame(() => {
      const marker = $(`.marker[data-city="${CSS.escape(id)}"]`);
      if (!marker) return;
      marker.classList.add("located");
      setTimeout(() => marker.classList.remove("located"), 5000);
    });
  };

  TW.bindMap = function bindMap() {
    const scene = $(".scene.atlas");
    if (!scene) return;
    TW.transform();
    scene.onwheel = e => {
      e.preventDefault();
      const rect = scene.getBoundingClientRect();
      TW.zoom(e.deltaY < 0 ? 1.2 : 1 / 1.2, e.clientX - rect.left, e.clientY - rect.top);
    };
    scene.ondblclick = () => { Object.assign(S.camera, { x: 0, y: 0, z: 1 }); TW.transform(); };
    scene.onpointerdown = e => {
      if (e.target.closest("button")) return;
      scene.setPointerCapture(e.pointerId);
      scene.classList.add("dragging");
      let x = e.clientX, y = e.clientY;
      scene.onpointermove = ev => {
        S.camera.x += ev.clientX - x;
        S.camera.y += ev.clientY - y;
        x = ev.clientX; y = ev.clientY;
        TW.transform();
      };
      scene.onlostpointercapture = () => {
        scene.onpointermove = null;
        scene.classList.remove("dragging");
      };
    };
    if (S.located) TW.focusCity(S.focus);
  };

  function path(from, to, bend = 41) {
    return `M${anchor(from).join(",")} Q32 ${bend} ${anchor(to).join(",")}`;
  }

  // 路线只来自真实关系或事件记录，且明确区分商路、已执行转移、迁徙与被拒绝行动。
  TW.routes = function routes() {
    const lines = [];
    const label = (text, cls, at) =>
      `<text class="route-label ${cls}" x="${at[0]}" y="${at[1]}" text-anchor="middle">${esc(text)}</text>`;
    const midpoint = (a, b) => {
      const pa = anchor(a), pb = anchor(b);
      return [(pa[0] + pb[0]) / 2, (pa[1] + pb[1]) / 2 - 3];
    };
    const drawable = (a, b) => a && b && a !== b && anchor(a) && anchor(b);

    if (S.layers.商路) {
      lines.push(list(S.relations.filter(r => r.kind === "商路" && drawable(r.srcId, r.dstId)), r =>
        `<path class="route route-trade" d="${path(r.srcId, r.dstId)}" vector-effect="non-scaling-stroke"><title>商路（关系记录 ${esc(r.kind)} ${r.strength}）${esc(r.note || "原因未记录")}</title></path>` +
        label("商路", "trade", midpoint(r.srcId, r.dstId))));
    }

    if (S.layers.事件) {
      for (const e of S.events) {
        const p = e.payload || {};
        const args = p.args || {};
        let from, to, text, cls;
        if (e.kind === "AidRequested") {
          from = p.from || TW.eventTarget(e);
          to = p.to || TW.entityOf(e.actorId)?.locationId;
          text = `求援 ${p.amount ?? args.amount ?? "?"} 石`;
          cls = "done";
        } else if (e.kind === "GranaryOpened") {
          from = p.from || TW.port;
          to = p.to || TW.eventTarget(e);
          text = `开仓 ${p.amount ?? args.amount ?? "?"} 石`;
          cls = "done";
        } else if (e.kind === "TradeExecuted") {
          from = p.traderId || "fac_caravan_league";
          to = p.targetId || TW.eventTarget(e);
          text = `贸易 ${p.takeAmount ?? "?"} ${TW.resourceName(p.takeResource || "grain")}/${p.giveAmount ?? "?"} ${TW.resourceName(p.giveResource || "horse")}`;
          cls = "done";
        } else if (e.kind === "FactionAid") {
          from = p.factionId || e.actorId;
          to = p.targetId || TW.eventTarget(e);
          text = `赈济 ${p.amount ?? "?"} ${TW.resourceUnit(p.resourceKey || "grain")}`;
          cls = "done";
        } else if (e.kind === "MigrationOccurred") {
          for (const dest of (p.to || [])) {
            if (!drawable(p.from, dest.cityId)) continue;
            lines.push(`<path class="route route-migration" d="${path(p.from, dest.cityId, 51)}" vector-effect="non-scaling-stroke" data-event="${e.seq}">
              <title>第 ${e.tickNo} 日 · ${esc(e.summary || "")}</title></path>`);
            lines.push(label(`迁徙 ${dest.count} 人`, "migration", midpoint(p.from, dest.cityId)));
          }
          continue;
        }
        if (drawable(from, to)) {
          lines.push(`<path class="route route-${cls}" d="${path(from, to, 47)}" vector-effect="non-scaling-stroke" data-event="${e.seq}">
            <title>第 ${e.tickNo} 日 · ${esc(e.summary || "")} · 点击查看事件</title></path>`);
          lines.push(label(text, cls, midpoint(from, to)));
        }
      }
    }

    // 被拒绝的提案只画静态虚线：它从未形成物流。
    for (const p of S.proposals.filter(p => p.status === "rejected" && (TW.coords[p.targetId] || anchor(p.targetId)) && TW.actions[p.kind])) {
      const from = ["OpenGranary", "RequestAid"].includes(p.kind) ? TW.port :
        p.kind === "Trade" ? "fac_caravan_league" : TW.entityOf(p.actorId)?.locationId;
      if (!drawable(from, p.targetId)) continue;
      lines.push(`<path class="route route-rejected" d="${path(from, p.targetId, 33)}" vector-effect="non-scaling-stroke">
        <title>被拒绝 · 未执行：${esc(TW.actions[p.kind])} · ${esc(TW.reasons[p.reason] || p.reason || "原因未记录")}</title></path>`);
      lines.push(label("被拒绝", "rejected", midpoint(from, p.targetId)));
    }

    if (S.layers.势力 && TW.entityOf(S.focus)?.kind === "faction") {
      for (const r of TW.relatedOf(S.focus)) {
        const other = r.srcId === S.focus ? r.dstId : r.srcId;
        const a = anchor(S.focus), b = anchor(other);
        if (!a || !b) continue;
        lines.push(`<path class="route route-faction" d="M${a.join(",")} Q32 55 ${b.join(",")}" vector-effect="non-scaling-stroke">
          <title>势力关联（示意，不代表领土）${esc(r.kind)} ${r.strength} · ${esc(r.note || "原因未记录")}</title></path>`);
        lines.push(label("关联 · 示意", "faction", [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2 - 3]));
      }
    }
    return `<svg class="lines roads" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
      <defs>
        <marker id="arrow-done" markerWidth="6" markerHeight="6" refX="5" refY="3" orient="auto"><path d="M0 0L6 3L0 6z" fill="#8fd8ff"/></marker>
        <marker id="arrow-rejected" markerWidth="6" markerHeight="6" refX="5" refY="3" orient="auto"><path d="M0 0L6 3L0 6z" fill="#ff8c82"/></marker>
      </defs>${lines.join("")}</svg>`;
  };

  function reserves(id) {
    const city = TW.cityOf(id);
    const forecast = city?.forecast || {};
    const rows = TW.stocksOf(id);
    if (!rows.length) return "";
    return list(rows, s => {
      const change = S.changes.find(c => c.entityId === id && c.resourceKey === s.resourceKey);
      const f = forecast[s.resourceKey];
      return `<div class="reserve">
        <span>${esc(TW.resourceName(s.resourceKey))}　${change ? `${change.old} → ` : ""}<b>${TW.num(s.amount)}</b> ${esc(s.unit || "")}
          ${f ? `<i class="tag ${TW.forecastRiskClass(f.risk)}">${esc(f.risk)}</i>` : ""}</span>
        ${f ? `<small>产 ${TW.num(f.dailyProduction)} / 耗 ${TW.num(f.dailyConsumption)} · 净 ${f.net > 0 ? "+" : ""}${TW.num(f.net)}/日
          ${f.daysLeft === null || f.daysLeft === undefined ? " · 可覆盖" : ` · 约剩 ${f.daysLeft} 日`}　<em>${esc(f.basis || "")}</em></small>` : ""}
      </div>`;
    });
  }

  function cityDetail(f, city) {
    const items = TW.residentsOf(f.id);
    const recent = S.events.filter(e => TW.eventTarget(e) === f.id && TW.major(e)).slice(0, 8);
    const history = S.events.filter(e => TW.eventTarget(e) === f.id).slice(0, 12);
    const popDelta = city ? city.population - city.initialPopulation : 0;
    return `<small>${esc(S.data.world.name)}　/　城市 · ${esc(f.attrs?.role || "未记录角色")}</small>
      <h1>${TW.nameOf(f.id)}</h1>
      <p class="crisis-line">${list(TW.cityStates(f.id), s => `<span class="tag ${s.key}">${esc(s.label)}</span>`)}</p>
      ${city ? `<div class="identity-meta">
        <div><small>人口</small>${TW.num(city.population)} <em class="${popDelta < 0 ? "down" : popDelta > 0 ? "up" : ""}">${popDelta > 0 ? "+" : ""}${TW.num(popDelta)}</em>（初 ${TW.num(city.initialPopulation)}）</div>
        <div><small>稳定度 / 秩序</small>${TW.pct(city.stabilityBp, 0)} / ${TW.pct(city.orderBp, 0)}</div>
        <div><small>生产率</small>${TW.pct(city.productivityBp, 0)}</div>
        <div><small>未满足需求</small>粮 ${TW.num(city.unmetGrain)} · 水 ${TW.num(city.unmetWater)}</div>
      </div>
      <p>所属国家　${TW.jump(f.locationId)}　·　状态 ${esc(TW.statusName[city.status] || city.status)}
        ${city.rationingUntilTick > S.data.world.tickNo ? `　·　节粮至第 ${city.rationingUntilTick} 日` : ""}
        ${city.boostUntilTick > S.data.world.tickNo ? `　·　生产加成至第 ${city.boostUntilTick} 日` : ""}</p>` : `<p>所属国家　${TW.jump(f.locationId)}　·　人口 ${esc(f.attrs?.population ?? "未记录")}</p>`}
      <h3>当前资源与供需预测</h3>${reserves(f.id) || "暂无记录"}
      <h3>城中人物</h3>${list(items, p => {
        const active = TW.activeActionsOf(p.entity.id)[0];
        return `<button class="actor" data-person="${esc(p.entity.id)}">${TW.avatar(p.entity.id)}<span>${TW.nameOf(p.entity.id)}
          <small>${esc(p.profile.role)} · ${esc(p.state?.strategy || "观望")}</small>
          <em>${active ? `进行中：${esc(TW.actions[active.kind] || active.kind)} ${active.progressBp}%` : (p.state?.lastFailureReason ? `受阻：${esc(TW.reasons[p.state.lastFailureReason] || p.state.lastFailureReason)}` : "暂无进行中行动")}</em></span></button>`;
      }) || "暂无记录"}
      <h3>近期城市历史（重大）</h3>${list(recent, TW.entry) || "暂无记录"}
      <h3>最近记录</h3>${list(history.slice(0, 6), TW.entry) || "暂无记录"}
      <h3>关联势力与实体</h3>${TW.ties(f.id)}
      <button class="link" data-timeline-city="${esc(f.id)}">在事件时间线中追溯该城市 ↗</button>`;
  }

  function detail() {
    const f = TW.entityOf(S.focus);
    if (!f) return `<h1>未选择实体</h1><p>请从地图中选择城市、势力或人物。</p>`;
    const city = f.kind === "city";
    const current = TW.bySeq(S.located);
    const members = TW.relatedOf(S.focus).filter(r => r.kind === "隶属" && r.dstId === S.focus).map(r => TW.entityOf(r.srcId)).filter(Boolean);
    const relatedCities = TW.ofKind("city").filter(c =>
      members.some(m => TW.entityOf(m.id)?.locationId === c.id) ||
      TW.relatedOf(S.focus).some(r => [r.srcId, r.dstId].includes(c.id)) ||
      TW.relatedOf(S.focus).some(r => TW.residentsOf(r.srcId).some(p => (p.state?.locationId || p.entity.locationId) === c.id)));
    const recent = S.events.filter(e =>
      (TW.eventTarget(e) === S.focus || e.actorId === S.focus || e.payload?.factionId === S.focus ||
        e.payload?.srcId === S.focus || e.payload?.dstId === S.focus) && TW.major(e)).slice(0, 8);
    if (city) return cityDetail(f, TW.cityOf(f.id));
    return `<small>${esc(S.data.world.name)}　/　势力 · ${esc(f.attrs?.stance || "未记录立场")}</small>
      <h1>${TW.nameOf(S.focus)}</h1>
      ${current ? `<div class="located-event">${TW.entry(current)}</div>` : ""}
      <p>未记录领土边界，仅展示关联实体与真实事件。</p>
      <h3>关联人物</h3>${list(members, m => {
        const p = S.people.find(x => x.entity.id === m.id);
        return `<button class="link" data-person="${esc(m.id)}">${TW.nameOf(m.id)}（${esc(p?.profile.role || "成员")} · ${esc(p?.state?.strategy || "观望")}） ↗</button>`;
      }) || "暂无记录"}
      <h3>关联城市</h3>${list(relatedCities, c => TW.jump(c.id)) || "暂无记录"}
      <h3>资源与策略</h3>${reserves(S.focus) || "暂无记录"}
      <h3>关系与立场</h3>${TW.ties(S.focus)}
      <h3>近期相关重大事件</h3>${list(recent, TW.entry) || "暂无记录"}
      <button class="link" data-timeline-city="${esc(S.focus)}">在事件时间线中追溯该势力 ↗</button>`;
  }

  TW.mapView = function mapView() {
    const layerButtons = list(Object.keys(S.layers), key =>
      `<button data-layer="${esc(key)}" aria-pressed="${S.layers[key]}">${esc(key)}</button>`);
    return `<section class="scene atlas"><div class="plane">
      ${TW.routes()}
      ${S.layers.城市 ? TW.markers(true) : ""}
      </div>
      <div class="layers">图层 ${layerButtons}</div>
      <div class="zoom"><button data-zoom="1.25" title="放大">＋</button><button data-zoom="0.8" title="缩小">－</button><button data-zoom="0" title="复位">复位</button><small class="zoom-level"></small></div>
      <div class="caption"><small>示意地图 · 坐标为视觉锚点，不代表真实地理；路线来自真实事件记录</small>
      <span class="legend"><i class="trade"></i>商路　<i class="done"></i>已执行转移/贸易/赈济　<i class="rejected"></i>被拒绝　<i class="migration"></i>人口迁徙</span>
      ${S.layers.势力 ? TW.factions() : ""}</div></section>
      <aside>${detail()}</aside>`;
  };

  // 关系文本在人物页与地图页共用。
  TW.ties = function ties(id) {
    return list(TW.relatedOf(id), r => `<div class="tie ${r.strength < 0 ? "negative" : "positive"}">
      ${TW.jump(r.srcId)}　${esc(r.kind)} ${r.strength} → ${TW.jump(r.dstId)}
      <small>${esc(r.note || "关系原因未记录")}</small></div>`) || `<p>暂无关系记录</p>`;
  };
})();
