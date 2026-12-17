(function () {
  "use strict";
  const TW = window.TW, S = TW.S, esc = TW.esc, list = TW.list;

  function seasonAt(tick) {
    const t = TW.timeInfo();
    if (!tick || tick < 1) return "";
    const idx = Math.floor((tick - 1) / t.seasonLength) % 4;
    const year = Math.floor((tick - 1) / t.yearLength) + 1;
    return `第 ${year} 年 · ${TW.seasons[TW.seasonOrder[idx]]}季`;
  }

  const eventTargets = e => {
    const p = e.payload || {};
    const out = new Set();
    [p.entityId, p.targetId, p.cityId, p.from, p.to, p.factionId, p.srcId, p.dstId, p.traderId, e.locationId].forEach(v => {
      if (typeof v === "string" && v) out.add(v);
    });
    for (const dest of (p.to instanceof Array ? p.to : [])) if (dest?.cityId) out.add(dest.cityId);
    return out;
  };

  function filtered() {
    const f = S.chron;
    const q = f.q.trim().toLowerCase();
    return S.events.filter(e => {
      if (f.day && e.tickNo !== Number(f.day)) return false;
      if (f.mode === "major" && !TW.major(e)) return false;
      if (f.mode === "all" && e.class === "Ledger") return false;
      if (f.char) {
        const actors = [e.actorId, e.payload?.actorId, e.payload?.factionId, e.payload?.ownerId, e.payload?.srcId, e.payload?.dstId, e.payload?.traderId, ...(e.participants || [])];
        if (!actors.includes(f.char) && !eventTargets(e).has(f.char)) return false;
      }
      if (f.city && !eventTargets(e).has(f.city) && e.actorId !== f.city) return false;
      if (f.kind && e.kind !== f.kind) return false;
      if (q) {
        const targets = [...eventTargets(e)].map(id => TW.rawName(id)).join(" ");
        const hay = [e.seq, e.summary, TW.kinds[e.kind] || e.kind, TW.rawName(e.actorId), targets].join(" ").toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    }).sort((a, b) => b.seq - a.seq);
  }
  TW.chronHas = seq => filtered().some(e => e.seq === seq);

  function controls(items) {
    const f = S.chron;
    const people = S.people.map(p => p.entity);
    const kinds = [...new Set(S.events.map(e => e.kind))];
    const ledgerCount = S.events.filter(e => e.class === "Ledger").length;
    return `<div class="chron-filters">
      <div class="seg" role="group" aria-label="事件范围">
        <button class="${f.mode === "major" ? "on" : ""}" data-chron-mode="major">重大事件</button>
        <button class="${f.mode === "all" ? "on" : ""}" data-chron-mode="all">非账本事件</button>
        <button class="${f.mode === "ledger" ? "on" : ""}" data-chron-mode="ledger">含账本 ${ledgerCount}</button>
      </div>
      <label class="fld"><small>人物</small><select name="eventChar"><option value="">全部</option>${list(people, p => `<option value="${esc(p.id)}" ${f.char === p.id ? "selected" : ""}>${TW.nameOf(p.id)}</option>`)}</select></label>
      <label class="fld"><small>城市</small><select name="eventCity"><option value="">全部</option>${list(TW.ofKind("city"), c => `<option value="${esc(c.id)}" ${f.city === c.id ? "selected" : ""}>${TW.nameOf(c.id)}</option>`)}</select></label>
      <label class="fld"><small>类型</small><select name="eventKind"><option value="">全部</option>${list(kinds, k => `<option value="${esc(k)}" ${f.kind === k ? "selected" : ""}>${esc(TW.kinds[k] || k)}</option>`)}</select></label>
      <label class="fld search"><span class="s-icon">⌕</span><input name="eventQuery" type="search" placeholder="搜索摘要 / 人物 / 序号" value="${esc(f.q)}"></label>
      <button class="link" data-chron-reset>重置</button>
    </div>
    <div class="chron-count">
      <span>筛选出 <b>${items.length}</b> 条</span>
      <span>缓存 ${S.events.length} 条${S.eventsTruncated ? "（仅最近 5000 条）" : ""}</span>
      ${f.day ? `<span class="day-chip">仅看第 ${esc(f.day)} 日 <button data-chron-day-clear>×</button></span>` : ""}
    </div>`;
  }

  function chainSvg(up, e, down) {
    const nodes = [...up, e, ...down];
    if (nodes.length <= 1) return "";
    const w = Math.min(640, 120 + nodes.length * 108);
    const step = w / nodes.length;
    return `<div class="chain-strip">
      ${up.map(x => `<button class="chain-node up" data-event="${x.seq}"><small>起因 #${x.seq}</small><b>${esc(TW.kinds[x.kind] || x.kind)}</b><i>第 ${x.tickNo} 日</i></button>`).join('<span class="chain-arrow">→</span>')}
      ${up.length ? '<span class="chain-arrow">→</span>' : ""}
      <span class="chain-node cur"><small>当前 #${e.seq}</small><b>${esc(TW.kinds[e.kind] || e.kind)}</b><i>第 ${e.tickNo} 日</i></span>
      ${down.map(x => `<span class="chain-arrow">→</span><button class="chain-node down" data-event="${x.seq}"><small>后果 #${x.seq}</small><b>${esc(TW.kinds[x.kind] || x.kind)}</b><i>第 ${x.tickNo} 日</i></button>`).join("")}
    </div>`;
  }

  function resourceFlow(p) {
    const before = Number(p.before ?? 0), after = Number(p.after ?? 0);
    const reason = {
      daily_settlement: "每日生产/损耗/消费结算", organize_production_cost: "组织生产消耗",
      investigation_recovered: "调查发现账外余粮", drought: "旱灾影响"
    }[p.reason] || p.reason || "未记录原因";
    const diff = after - before;
    return `<div class="flow"><strong>${esc(before)}</strong><span class="flow-arrow">→</span><strong>${esc(after)}</strong>
      <span>${esc(TW.resourceName(p.resourceKey))}</span><span class="pill ${diff < 0 ? "neg" : "pos"}">${diff > 0 ? "+" : ""}${diff}</span>
      <small>${esc(reason)}</small></div>
      <div class="kv-row"><span>产量 ${TW.num(p.produced ?? 0)}</span><span>实际消费 ${TW.num(p.consumed ?? 0)}</span>
      <span>损耗 ${TW.num(p.spoil ?? 0)}</span><span>溢出 ${TW.num(p.overflow ?? 0)}</span><span>未满足 ${TW.num(p.unmet ?? 0)}</span></div>`;
  }

  function crisisBlock(e) {
    const p = e.payload || {};
    const from = TW.crisisLevels[p.previousLevel] ?? p.previousLevel ?? "—";
    const to = p.levelName || TW.crisisLevels[p.level] || p.level;
    const sev = { entered: "首次进入", escalated: "升级", relieved: "缓解", resolved: "解除", milestone: "持续里程碑" }[p.severity] || p.severity || "状态变化";
    return `<div class="flow"><strong>${esc(from)}</strong><span class="flow-arrow">→</span><strong>${esc(to)}</strong><small>${esc(sev)}</small></div>
      <div class="kv-row"><span>粮食 ${TW.num(p.amount)}</span><span>水 ${TW.num(p.waterAmount)}</span>
      <span>未满足 粮 ${TW.num(p.unmetGrain)} / 水 ${TW.num(p.unmetWater)}</span>
      <span>预计耗尽 粮 ${p.daysLeftGrain >= 0 ? p.daysLeftGrain + " 日" : "可覆盖"} / 水 ${p.daysLeftWater >= 0 ? p.daysLeftWater + " 日" : "可覆盖"}</span>
      <span>人口 ${TW.num(p.population)}</span><span>稳定度 ${TW.pct(p.stabilityBp, 0)}</span><span>压力 ${esc(p.stress ?? "—")}</span></div>`;
  }

  function blocks(e) {
    const p = e.payload || {};
    const out = [];
    switch (e.kind) {
      case "ResourceChanged": out.push(resourceFlow(p)); break;
      case "FoodShortageAlert":
      case "CrisisRelieved": out.push(crisisBlock(e)); break;
      case "CityDeclining":
        out.push(`<p>人口 ${TW.num(p.population)}（立国时 ${TW.num(p.initialPopulation)}），稳定度 ${TW.pct(p.stabilityBp, 0)}。连续衰败达到阈值后将废弃。</p>`); break;
      case "PopulationDied":
      case "PopulationChanged":
        out.push(`<div class="flow"><strong>${TW.num(p.before)}</strong><span class="flow-arrow">→</span><strong>${TW.num(p.after)}</strong></div>
          <div class="kv-row"><span>出生 ${TW.num(p.births)}</span><span>自然死亡 ${TW.num(p.naturalDeaths)}</span>
          <span>饥荒死亡 ${TW.num(p.famineDeaths ?? 0)}</span><span>缺水死亡 ${TW.num(p.thirstDeaths ?? 0)}</span></div>`); break;
      case "MigrationOccurred":
        out.push(`<div class="flow"><strong>${TW.jump(p.from)}</strong><span class="flow-arrow">→</span>${list(p.to || [], d => `<span>${TW.jump(d.cityId)} ${TW.num(d.count)} 人</span>`)}<small>合计迁出 ${TW.num(p.total)} 人</small></div>`); break;
      case "CharacterRelocated":
      case "CharacterDisplaced":
        out.push(`<p>${TW.jump(p.actorId || e.actorId)}：${TW.jump(p.from)} → ${p.to ? TW.jump(p.to) : "无处安置"}（${esc(p.reason || "未记录原因")}）</p>`); break;
      case "ActionStarted":
      case "ActionCompleted":
      case "ActionCancelled": {
        const result = p.result ? Object.entries(p.result).map(([k, v]) => `${esc(k)}: ${esc(typeof v === "object" ? JSON.stringify(v) : v)}`).join("，") : "";
        out.push(`<p>行动 ${esc(TW.actions[p.kind] || p.kind)} · 目标 ${p.targetId ? TW.jump(p.targetId) : "未记录"}
          ${p.durationTicks ? ` · 持续 ${p.durationTicks} 日` : ""}${p.dueTick ? ` · 截止第 ${p.dueTick} 日` : ""}
          ${p.progressBp !== undefined ? ` · 进度 ${p.progressBp}%` : ""}${p.reason ? ` · 原因 ${esc(p.reason)}` : ""}</p>
          ${result ? `<p class="preview-line">${result}</p>` : ""}`); break;
      }
      case "ActionRejected":
        out.push(`<p>行动 ${esc(TW.actions[p.kind] || p.kind)} 被拒绝：${esc(TW.reasons[p.reason] || p.reason || "原因未记录")}
          ${p.targetId ? ` · 目标 ${TW.jump(p.targetId)}` : ""}</p>`); break;
      case "AidRequested":
        out.push(`<div class="flow"><strong>${TW.jump(p.from || p.targetId)}</strong><span class="flow-arrow">→</span>${TW.num(p.amount)} 石粮食<span class="flow-arrow">→</span><strong>${TW.jump(p.to || e.actorId)}</strong></div>`); break;
      case "GranaryOpened":
        out.push(`<div class="flow"><strong>${TW.jump(p.from || TW.port)}</strong><span class="flow-arrow">→</span>${TW.num(p.amount)} 石粮食<span class="flow-arrow">→</span><strong>${TW.jump(p.to || p.targetId)}</strong></div>
          ${p.politicalCost ? `<p>政治代价记录 · ${esc(p.politicalCost)}</p>` : ""}`); break;
      case "TradeExecuted": {
        const trader = p.traderId || e.actorId, tgt = p.targetId;
        const give = TW.resourceName(p.giveResource), take = TW.resourceName(p.takeResource);
        const sb = e.stateBefore || {}, sa = e.stateAfter || {};
        out.push(`<div class="flow"><strong>${TW.jump(trader)}</strong><span>付出 ${TW.num(p.giveAmount)} ${esc(give)}</span><span class="flow-arrow">⇄</span><strong>${TW.jump(tgt)}</strong><span>付出 ${TW.num(p.takeAmount)} ${esc(take)}</span></div>`);
        const rows = [];
        if (sb.targetGive !== undefined) rows.push(`<span>${TW.nameOf(tgt)} ${esc(take)} ${TW.num(sb.targetGive)} → ${TW.num(sa.targetGive)}</span><span>${TW.nameOf(tgt)} ${esc(give)} ${TW.num(sb.targetTake)} → ${TW.num(sa.targetTake)}</span>`);
        if (sb.traderGive !== undefined) rows.push(`<span>${TW.nameOf(trader)} ${esc(give)} ${TW.num(sb.traderGive)} → ${TW.num(sa.traderGive)}</span><span>${TW.nameOf(trader)} ${esc(take)} ${TW.num(sb.traderTake)} → ${TW.num(sa.traderTake)}</span>`);
        if (rows.length) out.push(`<div class="kv-row">${rows.join("")}</div>`);
        break;
      }
      case "FactionAid":
        out.push(`<div class="flow"><strong>${TW.jump(p.factionId || e.actorId)}</strong><span class="flow-arrow">→</span>${TW.num(p.amount)} ${esc(TW.resourceUnit(p.resourceKey))}${esc(TW.resourceName(p.resourceKey))}<span class="flow-arrow">→</span><strong>${TW.jump(p.targetId)}</strong></div>`); break;
      case "GoalUpdated":
        out.push(`<p>目标 ${esc(p.goalId || "")}：${esc(TW.statusName[p.previousStatus] || p.previousStatus || "进行中")} → ${esc(TW.statusName[p.status] || p.status)}
          · 进度 ${TW.pct(p.progressBp, 0)}${p.deadlineTick ? ` · 期限第 ${p.deadlineTick} 日` : ""} · 原因 ${esc(p.reason || "未记录")}</p>`); break;
      case "GoalCreated":
        out.push(`<p>新目标「${esc(p.description || "")}」· 优先级 ${esc(p.priority ?? "—")}${p.deadlineTick ? ` · 期限第 ${p.deadlineTick} 日` : ""}${p.reason ? ` · 原因 ${esc(p.reason)}` : ""}</p>`); break;
      case "RelationChanged":
        out.push(`<div class="flow"><strong>${TW.jump(p.srcId)}</strong><span class="flow-arrow">→</span>${TW.jump(p.dstId)}<span>${esc(p.kind)}</span>
          <strong class="${(p.delta ?? 0) < 0 ? "neg" : "pos"}">${esc(p.before)} → ${esc(p.after)}</strong>
          <small>${esc(p.reason || "原因未记录")}</small></div>`); break;
      case "SocialInteractionOccurred":
        out.push(`<p>${TW.jump(p.srcId || e.actorId)} 对 ${TW.jump(p.dstId)} 发起「${esc(TW.actions[p.kind] || p.kind)}」，结果：${esc(p.outcome || "未记录")}${p.factKey ? ` · 话题 ${esc(p.factKey)}` : ""}${p.trustDelta ? ` · 信任 ${p.trustDelta > 0 ? "+" : ""}${p.trustDelta}` : ""}</p>`); break;
      case "MarketPriceChanged":
        out.push(`<div class="flow"><strong>${TW.pct(p.before, 0)}</strong><span class="flow-arrow">→</span><strong>${TW.pct(p.after, 0)}</strong>
          <span>${esc(TW.resourceName(p.resourceKey))}</span><small>库存 ${TW.num(p.stock)} · 日需求 ${TW.num(p.dailyNeed)} · 日产量 ${TW.num(p.dailyProduction)}</small></div>`); break;
      case "SeasonChanged":
      case "DroughtBegan":
      case "DroughtEnded":
      case "DroughtChanged":
        out.push(`<div class="kv-row"><span>${esc(TW.seasons[p.season] || p.season || "—")}季 · 第 ${esc(p.year ?? "—")} 年 · 第 ${esc(p.dayIndex ?? "—")} 日</span>
          <span>旱情 ${TW.pct(p.droughtBp, 0)}</span><span>降雨 ${TW.pct(p.rainfallBp, 0)}</span><span>天气 ${esc(p.weather || "—")}</span></div>`); break;
      case "AgentDegraded":
        out.push(`<p>${TW.nameOf(p.actorId || e.actorId)} 的模型决策失败，原因 ${esc(p.reason || "未记录")}，降级为 ${esc(p.fallback || "L1")} 规则决策${p.circuitOpen ? "（本轮已熔断）" : ""}。</p>`); break;
      case "CivilizationEnded":
        out.push(`<p>第 ${esc(p.tick)} 日，所有城市均已废弃，世界进入终局并停止无意义结算。</p>`); break;
      case "CharacterDisplaced":
        out.push(`<p>${TW.jump(p.actorId || e.actorId)} 流离失所。</p>`); break;
      default: break;
    }
    return out.join("");
  }

  const reasonLabels = {
    faction_market_shortage: "势力市场短缺，主动以余粮换取紧缺物资",
    faction_market_trade: "势力市场常规互利贸易",
    faction_market_opportunity: "势力市场套利机会",
    market_shortage: "城内市场短缺触发",
    dynamic_trade: "动态贸易决策",
    market_opportunity: "市场机会触发"
  };

  function impactBlock(e) {
    const p = e.payload || {};
    const bits = [];
    if ((e.stateBefore || e.stateAfter) && e.kind !== "TradeExecuted") {
      bits.push(`<div class="kv-row"><span>状态前 ${esc(JSON.stringify(e.stateBefore || {}))}</span><span>状态后 ${esc(JSON.stringify(e.stateAfter || {}))}</span></div>`);
    }
    if (e.impact && Object.keys(e.impact).length && e.kind !== "TradeExecuted" && e.kind !== "RelationChanged") {
      bits.push(`<div class="kv-row">${Object.entries(e.impact).map(([k, v]) => `<span>${esc(k)} ${esc(typeof v === "object" ? JSON.stringify(v) : v)}</span>`).join("")}</div>`);
    }
    if (p.reason && !["RelationChanged"].includes(e.kind)) bits.push(`<p class="soft-note">触发/原因：${esc(reasonLabels[p.reason] || p.reason)}</p>`);
    return bits.join("");
  }

  function detail(e) {
    if (!e) return `<section class="chron-detail glass" data-scroll="detail"><div class="det-empty"><p>暂无可查看的事件。</p></div></section>`;
    const p = e.payload || {};
    const cause = TW.causeOf(e);
    const effects = TW.effectsOf(e).filter(x => x.seq !== e.seq);
    const up = [];
    let cur = e, guard = 0;
    while (cur && guard++ < 5) { cur = TW.causeOf(cur); if (cur && !up.some(x => x.seq === cur.seq)) up.unshift(cur); }
    const down = []; cur = e; guard = 0;
    while (cur && guard++ < 5) {
      const next = TW.effectsOf(cur).find(x => x.seq !== cur.seq && (x.class !== "Ledger" || x.kind === "ResourceChanged") && !down.some(y => y.seq === x.seq));
      if (!next) break;
      down.push(next); cur = next;
    }
    const relatedPeople = [...new Set([e.actorId, p.actorId, p.factionId, p.srcId, p.dstId, p.ownerId, ...(e.participants || [])])]
      .filter(id => id && (TW.entityOf(id)?.kind === "character" || TW.entityOf(id)?.kind === "faction"));
    const cityRefs = [...eventTargets(e)].filter(id => TW.entityOf(id)?.kind === "city");
    const cat = TW.eventCategory(e.kind);
    return `<section class="chron-detail glass" data-scroll="detail">
      <div class="det-cover ${TW.eventArt(e.kind)}">
        <div class="det-cover-shade"></div>
        <div class="det-cover-title">
          <small>${seasonAt(e.tickNo)} · 第 ${e.tickNo} 日 · 事件 #${e.seq}</small>
          <h1>${esc(TW.kinds[e.kind] || e.kind)}</h1>
          <p>${esc(e.summary || "")}</p>
        </div>
        <span class="det-cat cat-${cat}">${TW.catGlyph[cat] || "·"} ${esc(TW.catLabel[cat] || cat)}</span>
      </div>
      <div class="det-body">
        <div class="det-meta">
          <div><small>发起者</small>${e.actorId ? TW.jump(e.actorId) : "系统结算"}</div>
          <div><small>涉及地点</small>${cityRefs.length ? cityRefs.map(id => `<button class="link" data-map-event="${e.seq}">${TW.nameOf(id)} ↗</button>`).join("　") : (p.from || p.to ? `${p.from ? TW.jump(p.from) : ""}${p.to ? ` → ${TW.jump(p.to)}` : ""}` : "未记录")}</div>
          <div><small>类别</small>${e.class === "Ledger" ? "内部账本" : e.class === "Canon" ? "正史事件" : esc(e.class || "记录")}</div>
        </div>
        ${relatedPeople.length ? `<p class="det-parts">关联人物与势力　${relatedPeople.map(id => TW.jump(id)).join("　")}</p>` : ""}
        ${e.kind !== "DailySettled" ? `<h5>经过与结果</h5><div class="det-blocks">${blocks(e) || `<p>${esc(e.summary || "")}</p>`}</div>` : ""}
        ${impactBlock(e)}
        <h5>因果链</h5>
        ${chainSvg(up, e, down) || `<p class="muted">没有通过 causeSeq 字段记录的前因或后果。时间相邻不作为因果依据。</p>`}
        <div class="det-causal">
          <div><small>直接前因</small>${cause ? `<button class="mini-event" data-event="${cause.seq}">${TW.catChip(cause.kind)}<span class="me-body"><span class="me-top"><b>${esc(TW.kinds[cause.kind] || cause.kind)}</b><small>第 ${cause.tickNo} 日 #${cause.seq}</small></span><span class="me-text">${esc(cause.summary || "")}</span></span></button>` : `<p class="muted">未记录前因事件。</p>`}</div>
          <div><small>直接引发（${effects.filter(x => x.class !== "Ledger").length}）</small>
            ${list(effects.filter(x => x.class !== "Ledger").slice(0, 6), x => `<button class="mini-event" data-event="${x.seq}">${TW.catChip(x.kind)}<span class="me-body"><span class="me-top"><b>${esc(TW.kinds[x.kind] || x.kind)}</b><small>第 ${x.tickNo} 日 #${x.seq}</small></span><span class="me-text">${esc(x.summary || "")}</span></span></button>`) || `<p class="muted">暂无关联后果。</p>`}
          </div>
        </div>
        <div class="det-links">
          ${cityRefs[0] ? `<button class="btn-ghost" data-map-event="${e.seq}">在地图上查看 →</button>` : ""}
          ${cityRefs[0] ? `<button class="btn-ghost" data-city-open="${esc(cityRefs[0])}">进入城市观察 →</button>` : ""}
          ${e.actorId && TW.entityOf(e.actorId)?.kind === "character" ? `<button class="btn-ghost" data-person="${esc(e.actorId)}">查看人物 →</button>` : ""}
        </div>
      </div>
    </section>`;
  }

  TW.eventDetail = detail;

  function card(e, selected) {
    const major = TW.major(e);
    const cat = TW.eventCategory(e.kind);
    const sel = e.seq === selected?.seq ? "on" : "";
    if (e.class === "Ledger" && !major) {
      return `<button class="chron-card ledger ${sel}" data-event="${e.seq}">
        <span class="cc-dot"></span>
        <span class="cc-body"><span class="cc-top"><b>${esc(TW.kinds[e.kind] || e.kind)}</b><small>#${e.seq}</small></span><span class="cc-summary">${esc(e.summary || "")}</span></span>
      </button>`;
    }
    if (!major) {
      return `<button class="chron-card minor cat-${cat} ${sel}" data-event="${e.seq}">
        <span class="cc-dot cat-${cat}">${TW.catGlyph[cat] || "·"}</span>
        <span class="cc-body"><span class="cc-top"><b>${esc(TW.kinds[e.kind] || e.kind)}</b><small>#${e.seq}</small></span><span class="cc-summary">${esc(e.summary || "")}</span></span>
      </button>`;
    }
    const parts = (e.participants || []).slice(0, 3);
    return `<button class="chron-card major cat-${cat} ${sel}" data-event="${e.seq}">
      <span class="cc-thumb ${TW.eventArt(e.kind)}"><i>${TW.catGlyph[cat] || "·"}</i></span>
      <span class="cc-body">
        <span class="cc-top"><b>${esc(TW.kinds[e.kind] || e.kind)}</b><small>第 ${e.tickNo} 日 · #${e.seq}</small></span>
        <span class="cc-summary">${esc(e.summary || "")}</span>
        <span class="cc-meta">${parts.length ? `参与 ${esc(parts.map(TW.rawName).join("、"))}` : ""}${e.causeSeq ? `${parts.length ? " · " : ""}起因 #${e.causeSeq}` : ""}</span>
      </span>
    </button>`;
  }

  TW.chronicle = function chronicle() {
    if (!S.events.length) {
      return `<section class="page chronicle-page"><article class="empty"><h1>世界历史</h1><p>尚无事件记录，推进 1 日后开始书写编年史。</p></article></section>`;
    }
    const items = filtered();
    const pageSize = 40;
    const maxPage = Math.max(0, Math.ceil(items.length / pageSize) - 1);
    if (S.chron.page > maxPage) S.chron.page = maxPage;
    const start = S.chron.page * pageSize;
    const slice = items.slice(start, start + pageSize);
    let selected = S.selected ? TW.bySeq(S.selected) : null;
    if (!selected || !items.some(e => e.seq === selected.seq)) selected = items[0] || null;

    const rows = [];
    let lastTick = null;
    for (const e of slice) {
      if (e.tickNo !== lastTick) {
        rows.push(`<div class="day-divider"><span>第 ${e.tickNo} 日</span><small>${seasonAt(e.tickNo)}</small></div>`);
        lastTick = e.tickNo;
      }
      rows.push(card(e, selected));
    }

    return `<section class="page chronicle-page">
      <div class="chron-left">
        <header class="chron-head glass">
          <div class="ch-title"><div><span class="eyebrow">WORLD CHRONICLE</span><h2>世界历史</h2></div></div>
          ${controls(items)}
        </header>
        <div class="chron-list" data-scroll="chron">
          ${rows.join("") || `<div class="empty-inline"><p>没有符合筛选条件的事件。</p></div>`}
          <div class="chron-pager">
            ${start > 0 ? `<button class="btn-ghost" data-chron-page="${S.chron.page - 1}">↑ 更晚的事件</button>` : ""}
            <small>第 ${items.length ? start + 1 : 0}–${Math.min(start + pageSize, items.length)} 条 / 共 ${items.length} 条</small>
            ${start + pageSize < items.length ? `<button class="btn-ghost" data-chron-page="${S.chron.page + 1}">更早的事件 ↓</button>` : ""}
          </div>
        </div>
      </div>
      ${detail(selected)}
    </section>`;
  };
})();
