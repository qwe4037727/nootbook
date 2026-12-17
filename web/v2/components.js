(function () {
  "use strict";
  const TW = window.TW, S = TW.S, esc = TW.esc, list = TW.list;

  // 城市状态标签
  TW.cityTag = function cityTag(id) {
    const city = TW.cityOf(id);
    if (!city) return "";
    const tone = TW.cityTone(id);
    const label = city.status === "abandoned" ? "城市废弃" : city.status === "declining" ? "衰败中" : (city.crisisLevel > 0 ? (city.crisisName || "危机") : "安宁");
    return `<span class="tag tone-${tone}">${esc(label)}</span>`;
  };

  TW.catChip = function catChip(kind) {
    const cat = TW.eventCategory(kind);
    return `<i class="cat-chip cat-${cat}" title="${esc(TW.catLabel[cat] || cat)}">${TW.catGlyph[cat] || "·"}</i>`;
  };

  // 紧凑事件条（侧栏/卡片用）
  TW.miniEvent = function miniEvent(e, extra) {
    if (!e) return "";
    const cat = TW.eventCategory(e.kind);
    return `<button class="mini-event cat-${cat} ${extra || ""}" data-event="${e.seq}">
      ${TW.catChip(e.kind)}
      <span class="me-body">
        <span class="me-top"><b>${esc(TW.kinds[e.kind] || e.kind)}</b><small>第 ${e.tickNo} 日${e.class === "Ledger" ? " · 账本" : ""}</small></span>
        <span class="me-text">${esc(e.summary || "")}</span>
      </span>
    </button>`;
  };

  // ---------- 资源与供需 ----------
  function reserveRows(id, compact) {
    const city = TW.cityOf(id);
    const forecast = city?.forecast || {};
    const rows = TW.stocksOf(id);
    if (!rows.length) return `<p class="muted">暂无资源记录</p>`;
    const order = ["grain", "water", "charcoal", "horse"];
    rows.sort((a, b) => order.indexOf(a.resourceKey) - order.indexOf(b.resourceKey));
    return rows.map(s => {
      const f = forecast[s.resourceKey];
      const cap = TW.capacity(s.resourceKey);
      const pct = TW.clamp(s.amount / cap * 100, 0, 100);
      const risk = f?.risk || "";
      const tone = ["耗尽", "短缺"].includes(risk) ? "danger" : risk === "紧张" ? "tense" : "ok";
      const days = f && f.daysLeft !== null && f.daysLeft !== undefined ? `约剩 ${f.daysLeft} 日` : (f && f.net >= 0 ? "可长期覆盖" : "");
      return `<div class="res-row ${tone}">
        <div class="res-head">
          <span class="res-name">${esc(TW.resourceName(s.resourceKey))}</span>
          <span class="res-val"><b>${TW.num(s.amount)}</b><small>${esc(s.unit || "")}</small></span>
          ${f ? `<span class="tag tone-${tone === "ok" ? "calm" : tone}">${esc(risk)}</span>` : ""}
        </div>
        <div class="res-bar"><i class="res-fill" data-v="${pct.toFixed(1)}"></i></div>
        ${f && !compact ? `<div class="res-meta"><span>日产 ${TW.num(f.dailyProduction)}</span><span>日耗 ${TW.num(f.dailyConsumption)}</span><span class="${f.net < 0 ? "neg" : "pos"}">净 ${f.net > 0 ? "+" : ""}${TW.num(f.net)}/日</span><span>${esc(days)}</span></div>` : ""}
      </div>`;
    }).join("");
  }
  TW.reserveRows = reserveRows;

  function cityPeople(id, limit) {
    const residents = TW.residentsOf(id);
    if (!residents.length) return `<p class="muted">城中暂无记录的人物。</p>`;
    return `<div class="people-list">${list(residents.slice(0, limit || 9), p => {
      const pid = p.entity.id;
      const active = TW.activeActionsOf(pid)[0];
      const live = active
        ? `进行中 · ${esc(TW.actions[active.kind] || active.kind)} ${active.progressBp}%`
        : (p.state?.lastFailureReason ? `受阻 · ${esc(TW.reasons[p.state.lastFailureReason] || p.state.lastFailureReason)}` : (p.state?.strategy || "观望"));
      return `<button class="person-chip" data-person="${esc(pid)}">
        ${TW.portrait(pid)}
        <span class="pc-body"><b>${esc(p.entity.name)}</b><small>${esc(p.profile.role || "")}${p.state?.status === "displaced" ? " · 流离" : ""}</small><em>${live}</em></span>
      </button>`;
    })}</div>`;
  }

  function cityEvents(id) {
    const rows = S.events.filter(e => TW.major(e) && (
      TW.eventTarget(e) === id || e.payload?.entityId === id || e.payload?.from === id || e.payload?.to === id ||
      (e.payload?.to instanceof Array && false) || e.locationId === id
    )).slice(0, 5);
    if (!rows.length) return `<p class="muted">尚无与该城相关的重大事件。</p>`;
    return `<div class="mini-list">${list(rows, e => TW.miniEvent(e))}</div>`;
  }

  function cityCrisis(id) {
    const city = TW.cityOf(id);
    if (!city) return "";
    const tone = TW.cityTone(id);
    if (tone === "calm") return "";
    const g = city.forecast?.grain || {}, w = city.forecast?.water || {};
    const details = [];
    if (city.unmetGrain > 0) details.push(`缺粮 ${TW.num(city.unmetGrain)} 石`);
    if (city.unmetWater > 0) details.push(`缺水 ${TW.num(city.unmetWater)} 桶`);
    if (g.daysLeft !== null && g.daysLeft !== undefined && g.net < 0) details.push(`粮食约剩 ${g.daysLeft} 日`);
    if (w.daysLeft !== null && w.daysLeft !== undefined && w.net < 0) details.push(`水约剩 ${w.daysLeft} 日`);
    const label = city.status === "abandoned" ? "城市已废弃" : city.status === "declining" ? "城市衰败中" : (city.crisisName || TW.crisisLevels[city.crisisLevel] || "危机");
    return `<div class="crisis-banner tone-${tone}">
      <span class="cr-icon">⚠</span>
      <div><b>${esc(label)}</b><small>${esc(details.join(" · ") || (city.status !== "active" ? "人口持续流失" : "储备低于安全线，请关注供需预测"))}</small></div>
      <small class="cr-since">第 ${city.crisisStartedTick || city.updatedTick} 日起</small>
    </div>`;
  }

  function marketBlock(id) {
    const city = TW.cityOf(id);
    if (!city) return "";
    const m = S.data?.metrics || {};
    const prices = m.prices || {};
    const chips = Object.entries(prices).map(([k, v]) =>
      `<span class="price-chip"><small>${esc(TW.resourceName(k))}</small><b>${TW.pct(v, 0)}</b></span>`).join("");
    const tradeEvents = S.events.filter(e => ["TradeExecuted", "AidRequested", "GranaryOpened", "FactionAid", "MarketScouted", "MarketPriceChanged"].includes(e.kind) &&
      (TW.eventTarget(e) === id || e.payload?.from === id || e.payload?.to === id || e.payload?.targetId === id || e.payload?.from === undefined && e.kind === "MarketPriceChanged")).slice(0, 4);
    const routes = S.relations.filter(r => r.kind === "商路" && (r.srcId === id || r.dstId === id));
    return `<div class="price-row">${chips || `<span class="muted">暂无市场报价</span>`}</div>
      ${routes.length ? `<div class="route-chips">${routes.map(r => `<span class="route-chip">↔ ${esc(TW.rawName(r.srcId === id ? r.dstId : r.srcId))} · 商路 ${r.strength}</span>`).join("")}</div>` : ""}
      ${tradeEvents.length ? `<div class="mini-list">${tradeEvents.map(e => TW.miniEvent(e)).join("")}</div>` : `<p class="muted">近期没有与本市直接相关的贸易记录。</p>`}`;
  }

  // ---------- 城市详情（地图侧栏 / 城市观察共用） ----------
  TW.cityCrisisHtml = cityCrisis;
  TW.marketBlockHtml = marketBlock;
  TW.cityPeopleHtml = cityPeople;

  TW.cityDock = function cityDock(id, opts) {
    opts = opts || {};
    const c = TW.cityOf(id);
    const ent = TW.entityOf(id);
    if (!c && !ent) return `<p class="muted">未找到城市。</p>`;
    const city = c || { entityId: id, name: TW.rawName(id) };
    const popDelta = c ? c.population - c.initialPopulation : 0;
    const nation = ent?.locationId ? TW.rawName(ent.locationId) : TW.rawName(S.data?.world?.name);
    const faction = (TW.relatedOf(id).find(r => r.kind === "统治" && r.dstId === id) || null);
    const ruler = faction ? TW.rawName(faction.srcId) : "";
    return `<div class="dock-scene ${TW.sceneClass(id)}">
        <div class="dock-scene-shade"></div>
        <button class="dock-scene-open" data-city-open="${esc(id)}" title="进入城市观察">进入城市观察 ↗</button>
        <div class="dock-scene-title">
          <small>${esc(nation)} · ${esc(ent?.attrs?.role || city.role || "城市")}${ruler ? ` · ${esc(ruler)}治下` : ""}</small>
          <h2>${esc(city.name)}</h2>
          <div class="tag-row">${TW.cityTag(id)}${c && c.rationingUntilTick > (S.data?.world?.tickNo || 0) ? `<span class="tag tone-tense">节粮至第 ${c.rationingUntilTick} 日</span>` : ""}${c && c.boostUntilTick > (S.data?.world?.tickNo || 0) ? `<span class="tag tone-calm">生产加成至第 ${c.boostUntilTick} 日</span>` : ""}</div>
        </div>
      </div>
      <div class="dock-body">
        <p class="dock-intro">${esc(TW.cityIntro[id] || "")}</p>
        ${cityCrisis(id)}
        ${c ? `<div class="vital-grid">
          <div class="vital"><small>人口</small><b>${TW.num(c.population)}</b><em class="${popDelta < 0 ? "neg" : popDelta > 0 ? "pos" : ""}">${popDelta > 0 ? "+" : ""}${TW.num(popDelta)} 较立国</em></div>
          <div class="vital"><small>稳定度</small><b>${TW.pct(c.stabilityBp, 0)}</b><span class="vbar"><i data-v="${TW.clamp(c.stabilityBp / 100, 0, 100).toFixed(0)}"></i></span></div>
          <div class="vital"><small>秩序</small><b>${TW.pct(c.orderBp, 0)}</b><span class="vbar"><i data-v="${TW.clamp(c.orderBp / 100, 0, 100).toFixed(0)}"></i></span></div>
          <div class="vital"><small>生产率</small><b>${TW.pct(c.productivityBp, 0)}</b><span class="vbar"><i data-v="${TW.clamp(c.productivityBp / 200, 0, 100).toFixed(0)}"></i></span></div>
        </div>` : ""}
        <h4>资源储备与供需预测</h4>
        ${reserveRows(id)}
        ${opts.full ? `<h4>城中人物</h4>${cityPeople(id)}<h4>市场与贸易</h4>${marketBlock(id)}` : `<h4>城中人物</h4>${cityPeople(id, 4)}`}
        <h4>重大事件</h4>
        ${cityEvents(id)}
        ${opts.full ? "" : `<div class="dock-links"><button class="btn-ghost" data-goto="map" data-map-focus="${esc(id)}">在地图定位</button><button class="btn-ghost" data-event-filter-city="${esc(id)}">在编年史中追溯</button></div>`}
      </div>`;
  };

  // ---------- 势力详情 ----------
  TW.factionDock = function factionDock(id) {
    const f = TW.entityOf(id);
    if (!f) return `<p class="muted">未找到势力。</p>`;
    const color = TW.factionColor(id);
    const members = S.relations.filter(r => r.kind === "隶属" && r.dstId === id).map(r => TW.personOf(r.srcId) || { entity: TW.entityOf(r.srcId) }).filter(x => x.entity);
    const cities = TW.ofKind("city").filter(c => members.some(m => (m.state?.locationId || m.entity.locationId) === c.id) || TW.relatedOf(id).some(r => [r.srcId, r.dstId].includes(c.id)));
    const rels = TW.relatedOf(id).filter(r => !["隶属"].includes(r.kind));
    const recent = S.events.filter(e => TW.major(e) && (e.actorId === id || e.payload?.factionId === id || e.payload?.srcId === id || e.payload?.dstId === id || TW.eventTarget(e) === id)).slice(0, 5);
    return `<div class="faction-head ${TW.sceneClass("city_ash_capital")}">
        <div class="dock-scene-shade"></div>
        <div class="dock-scene-title">
          <small>势力 · ${esc(f.attrs?.stance || "立场未记录")}</small>
          <h2><i class="f-glow" data-color="${color}">${TW.factionGlyph[id] || "✦"}</i> ${esc(f.name)}</h2>
          <p class="f-intro">${esc(TW.factionIntro[id] || "")}</p>
        </div>
      </div>
      <div class="dock-body">
        <p class="soft-note">势力范围在地图上以半透明色块示意，边界并非模拟数据；成员、关系与事件均来自真实记录。</p>
        <h4>核心人物</h4>
        <div class="people-list">${members.map(p => `<button class="person-chip" data-person="${esc(p.entity.id)}">${TW.portrait(p.entity.id)}<span class="pc-body"><b>${esc(p.entity.name)}</b><small>${esc(p.profile?.role || p.entity.attrs?.title || "")}</small></span></button>`).join("") || `<p class="muted">暂无隶属人物</p>`}</div>
        <h4>关联城市</h4>
        <div class="chip-row">${cities.map(c => `<button class="chip" data-city-select="${esc(c.id)}">${esc(c.name)}</button>`).join("") || `<span class="muted">暂无</span>`}</div>
        <h4>关系</h4>
        <div class="rel-list">${rels.map(r => {
          const other = r.srcId === id ? r.dstId : r.srcId;
          const neg = r.strength < 0;
          return `<div class="rel-row ${neg ? "neg" : "pos"}" title="${esc(r.note || r.reason || "")}">
            <span class="rel-kind">${esc(r.kind)}</span>
            <span class="rel-other">${r.srcId === id ? "→" : "←"} ${esc(TW.rawName(other))}</span>
            <span class="rel-bar"><i data-v="${TW.clamp(Math.abs(r.strength), 0, 100)}"></i></span>
            <b>${TW.signed(r.strength)}</b>
          </div>`;
        }).join("") || `<p class="muted">暂无关系记录</p>`}</div>
        <h4>库存</h4>
        ${reserveRows(id)}
        <h4>相关事件</h4>
        <div class="mini-list">${list(recent, e => TW.miniEvent(e)) || `<p class="muted">暂无相关事件。</p>`}</div>
      </div>`;
  };

  // ---------- 地图上的事件详情（轻量） ----------
  TW.eventDock = function eventDock(seq) {
    const e = TW.bySeq(seq);
    if (!e) return `<p class="muted">事件 #${esc(seq)} 不在本地缓存中。</p>`;
    const cat = TW.eventCategory(e.kind);
    const cause = TW.causeOf(e);
    return `<div class="event-dock">
      <div class="ev-cover ${TW.eventArt(e.kind)}"><div class="ev-cover-shade"></div>
        <div class="ev-cover-title"><small>第 ${e.tickNo} 日 · 事件 #${e.seq} · ${esc(TW.catLabel[cat] || cat)}</small><h2>${esc(TW.kinds[e.kind] || e.kind)}</h2></div>
      </div>
      <div class="dock-body">
        <p class="ev-summary">${TW.summaryOf(e)}</p>
        ${(e.participants || []).length ? `<p class="ev-parts">参与者　${e.participants.map(id => TW.jump(id)).join("　")}</p>` : ""}
        ${cause ? `<p class="ev-parts">起因　${esc(TW.kinds[cause.kind] || cause.kind)} · 第 ${cause.tickNo} 日 #${cause.seq}</p>` : ""}
        <div class="dock-links">
          <button class="btn-ghost" data-event="${e.seq}" data-event-go="1">在编年史中查看完整经过 →</button>
          <button class="btn-ghost" data-action="atlas-back">返回地图详情</button>
        </div>
      </div>
    </div>`;
  };

  // ---------- 世界变化条目（推进后 前后对比 + 新事件） ----------
  TW.deltaItemHtml = function deltaItemHtml(item) {
    const cname = id => esc(TW.rawName(id));
    if (item.type === "res") {
      const d = item.to - item.from;
      return `<button class="delta-chip tone-${item.tone}" data-city-open="${esc(item.city)}"><i></i><span><b>${cname(item.city)}</b> ${esc(TW.resourceName(item.res))} ${TW.num(item.from)} → <em>${TW.num(item.to)}</em> <small>${TW.signed(d)}</small></span></button>`;
    }
    if (item.type === "pop") {
      const d = item.to - item.from;
      return `<button class="delta-chip tone-${item.tone}" data-city-open="${esc(item.city)}"><i></i><span><b>${cname(item.city)}</b> 人口 ${TW.num(item.from)} → <em>${TW.num(item.to)}</em> <small>${TW.signed(d)}</small></span></button>`;
    }
    if (item.type === "crisis") {
      return `<button class="delta-chip tone-${item.tone}" data-city-open="${esc(item.city)}"><i>⚠</i><span><b>${cname(item.city)}</b> ${esc(item.fromLabel)} → <em>${esc(item.label)}</em></span></button>`;
    }
    if (item.type === "status") {
      return `<button class="delta-chip tone-${item.tone}" data-city-open="${esc(item.city)}"><i>⚠</i><span><b>${cname(item.city)}</b> ${esc(TW.statusName[item.from] || item.from)} → <em>${esc(TW.statusName[item.to] || item.to)}</em></span></button>`;
    }
    if (item.type === "rel") {
      return `<button class="delta-chip tone-${item.tone}" data-delta-rel="${esc(item.srcId)}|${esc(item.dstId)}|${esc(item.kind)}"><i>✦</i><span><b>${cname(item.srcId)}</b> ${esc(item.kind)} ${cname(item.dstId)}：${item.from} → <em>${item.to}</em> <small>${item.reason ? esc(item.reason) : ""}</small></span></button>`;
    }
    if (item.type === "action") {
      return `<button class="delta-chip tone-${item.tone}" data-event="${item.seq}"><i>${item.kind === "ActionRejected" ? "✕" : "➤"}</i><span>${esc(item.summary)}</span></button>`;
    }
    return "";
  };

  TW.deltaRailHtml = function deltaRailHtml() {
    const d = S.delta;
    if (!d || !d.items.length || S.deltaDismissed) return "";
    const shown = d.items.slice(0, 8);
    const rest = d.items.length - shown.length;
    return `<div class="delta-rail glass">
      <div class="dr-title"><i class="live-dot"></i><span>第 ${d.fromTick} → ${d.toTick} 日 · 世界变化</span><small>${d.items.length} 项</small></div>
      <div class="dr-chips">${shown.map(TW.deltaItemHtml).join("")}${rest > 0 ? `<span class="dr-more">+${rest} 项</span>` : ""}</div>
      <button class="dr-close" data-action="dismiss-delta" title="收起变化提示">×</button>
    </div>`;
  };

  // ---------- 世界首页：城市速览卡 ----------
  TW.cityQuick = function cityQuick(id) {
    const c = TW.cityOf(id);
    const ent = TW.entityOf(id);
    if (!c) return "";
    const tone = TW.cityTone(id);
    const g = c.forecast?.grain || {}, w = c.forecast?.water || {};
    const gp = TW.clamp((g.current || 0) / TW.capacity("grain") * 100, 0, 100);
    const wp = TW.clamp((w.current || 0) / TW.capacity("water") * 100, 0, 100);
    const population = TW.residentsOf(id).length;
    return `<div class="quick-card glass">
      <button class="quick-close" data-action="close-quick" aria-label="关闭">×</button>
      <div class="quick-scene ${TW.sceneClass(id)}"><span class="quick-role">${esc(ent?.attrs?.role || c.role || "城市")}</span></div>
      <div class="quick-body">
        <h3>${esc(c.name)} ${TW.cityTag(id)}</h3>
        <p class="quick-line">人口 <b>${TW.num(c.population)}</b> · 稳定 <b>${TW.pct(c.stabilityBp, 0)}</b> · 城中人物 ${population} 位</p>
        <div class="quick-res">
          <div><small>粮食 ${TW.num(g.current ?? 0)} 石</small><span class="qbar"><i class="${["耗尽", "短缺"].includes(g.risk) ? "danger" : ""}" data-v="${gp.toFixed(0)}"></i></span></div>
          <div><small>水 ${TW.num(w.current ?? 0)} 桶</small><span class="qbar"><i class="${["耗尽", "短缺"].includes(w.risk) ? "danger" : ""}" data-v="${wp.toFixed(0)}"></i></span></div>
        </div>
        <div class="quick-actions">
          <button class="btn-primary" data-city-open="${esc(id)}">进入城市观察 →</button>
          <button class="btn-ghost" data-goto="map" data-map-focus="${esc(id)}">地图定位</button>
        </div>
      </div>
    </div>`;
  };
})();
