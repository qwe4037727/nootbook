(function () {
  "use strict";
  const TW = window.TW, S = TW.S, esc = TW.esc, list = TW.list;

  const eventTargets = e => {
    const p = e.payload || {};
    const out = new Set();
    [p.entityId, p.targetId, p.cityId, p.from, p.to, p.actorId, p.factionId, p.srcId, p.dstId, p.traderId].forEach(v => { if (typeof v === "string" && v) out.add(v); });
    for (const dest of (p.to instanceof Array ? p.to : [])) if (dest?.cityId) out.add(dest.cityId);
    return out;
  };

  function filtered() {
    const f = S.tf;
    const q = f.q.trim().toLowerCase();
    return S.events.filter(e => {
      if (f.mode === "major" && !TW.major(e)) return false;
      if (f.mode === "all" && e.class === "Ledger") return false;
      if (f.char) {
        const actors = [e.actorId, e.payload?.actorId, e.payload?.factionId, e.payload?.ownerId, e.payload?.srcId, e.payload?.dstId];
        if (!actors.includes(f.char) && !eventTargets(e).has(f.char)) return false;
      }
      if (f.city && !eventTargets(e).has(f.city)) return false;
      if (f.kind && e.kind !== f.kind) return false;
      if (q) {
        const targets = [...eventTargets(e)].map(id => TW.rawName(id)).join(" ");
        const hay = [e.seq, e.summary, TW.kinds[e.kind] || e.kind, TW.rawName(e.actorId), targets].join(" ").toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    }).sort((a, b) => b.seq - a.seq);
  }

  function controls(items) {
    const f = S.tf;
    const people = [...S.people.map(p => p.entity), ...S.entities.filter(e => e.kind === "character")];
    const uniquePeople = people.filter((p, i) => people.findIndex(x => x.id === p.id) === i);
    const kinds = [...new Set(S.events.map(e => e.kind))];
    const ledgerCount = S.events.filter(e => e.class === "Ledger").length;
    return `<div class="filters">
      <div class="mode">
        <button data-mode="major" aria-pressed="${f.mode === "major"}">重大事件</button>
        <button data-mode="all" aria-pressed="${f.mode === "all"}">非账本事件</button>
        <button data-mode="ledger" aria-pressed="${f.mode === "ledger"}">含账本(${ledgerCount})</button>
      </div>
      <label>人物<select name="eventChar"><option value="">全部</option>${list(uniquePeople, p => `<option value="${esc(p.id)}" ${f.char === p.id ? "selected" : ""}>${TW.nameOf(p.id)}</option>`)}</select></label>
      <label>城市<select name="eventCity"><option value="">全部</option>${list(TW.ofKind("city"), c => `<option value="${esc(c.id)}" ${f.city === c.id ? "selected" : ""}>${TW.nameOf(c.id)}</option>`)}</select></label>
      <label>类型<select name="eventKind"><option value="">全部</option>${list(kinds, k => `<option value="${esc(k)}" ${f.kind === k ? "selected" : ""}>${esc(TW.kinds[k] || k)}</option>`)}</select></label>
      <label>搜索<input name="eventQuery" type="search" placeholder="摘要 / 人物 / 序号" value="${esc(f.q)}"></label>
      <button class="link" data-action="filter-reset">重置筛选</button>
      <small>筛选出 ${items.length} 条 / 缓存 ${S.events.length} 条${S.eventsTruncated ? "（仅缓存最近 5000 条，更早记录请通过 API 分页读取）" : ""}　·　账本为每日结算审计记录</small>
    </div>`;
  }

  function chain(e) {
    const up = [], down = [];
    let cur = e, guard = 0;
    while (cur && guard++ < 6) {
      cur = TW.causeOf(cur);
      if (cur) up.unshift(cur);
    }
    cur = e; guard = 0;
    while (cur && guard++ < 6) {
      const next = TW.effectsOf(cur).find(x => x.seq !== cur.seq && x.class !== "Ledger" || x.kind === "ResourceChanged");
      if (!next || next.seq === e.seq) break;
      down.push(next);
      cur = next;
    }
    if (!up.length && !down.length) return `<p>没有通过 causeSeq 字段记录的前因或后果。</p>`;
    return `<div class="causal-chain">${list(up, x => `<button class="chain-node" data-event="${x.seq}">${esc(TW.kinds[x.kind] || x.kind)} · #${x.seq}</button>`)}
      <span class="chain-current">${esc(TW.kinds[e.kind] || e.kind)} · #${e.seq}</span>
      ${list(down, x => `<button class="chain-node" data-event="${x.seq}">${esc(TW.kinds[x.kind] || x.kind)} · #${x.seq}</button>`)}</div>`;
  }

  function resourceFlow(p) {
    const before = Number(p.before ?? 0), after = Number(p.after ?? 0);
    const reason = {
      daily_settlement: "每日生产/损耗/消费结算", organize_production_cost: "组织生产消耗",
      investigation_recovered: "调查发现账外余粮", drought: "旱灾影响"
    }[p.reason] || p.reason || "未记录原因";
    return `<div class="flow"><strong>${esc(before)}</strong> → <strong>${esc(after)}</strong>
      ${esc(TW.resourceName(p.resourceKey))}　<span class="${after < before ? "warn" : "live"}">${after - before > 0 ? "+" : ""}${after - before}</span>
      <small>${esc(reason)}</small></div>
      <div class="row"><span>产量 ${TW.num(p.produced ?? 0)}</span><span>实际消费 ${TW.num(p.consumed ?? 0)}</span>
      <span>损耗 ${TW.num(p.spoil ?? 0)}</span><span>溢出 ${TW.num(p.overflow ?? 0)}</span><span>未满足 ${TW.num(p.unmet ?? 0)}</span></div>`;
  }

  function crisisBlock(e) {
    const p = e.payload || {};
    const from = TW.crisisLevels[p.previousLevel] ?? p.previousLevel ?? "—";
    const to = p.levelName || TW.crisisLevels[p.level] || p.level;
    const sev = { entered: "首次进入", escalated: "升级", relieved: "缓解", resolved: "解除", milestone: "持续里程碑" }[p.severity] || p.severity || "状态变化";
    return `<div class="flow"><strong>${esc(from)}</strong> → <strong>${esc(to)}</strong><small>${esc(sev)}</small></div>
      <div class="row"><span>粮食 ${TW.num(p.amount)}</span><span>水 ${TW.num(p.waterAmount)}</span>
      <span>未满足 粮 ${TW.num(p.unmetGrain)} / 水 ${TW.num(p.unmetWater)}</span>
      <span>预计耗尽 粮 ${p.daysLeftGrain >= 0 ? p.daysLeftGrain + " 日" : "可覆盖"} / 水 ${p.daysLeftWater >= 0 ? p.daysLeftWater + " 日" : "可覆盖"}</span>
      <span>人口 ${TW.num(p.population)}</span><span>稳定度 ${TW.pct(p.stabilityBp, 0)}</span><span>压力 ${esc(p.stress ?? "—")}</span></div>`;
  }

  function detail(e) {
    if (!e) return `<section class="scroll"><h2>事件详情</h2><p>暂无事件。</p></section>`;
    const p = e.payload || {};
    const cause = TW.causeOf(e);
    const effects = TW.effectsOf(e);
    const relatedPeople = [...new Set([e.actorId, p.actorId, p.factionId, p.srcId, p.dstId, p.ownerId])]
      .filter(id => TW.entityOf(id)?.kind === "character" || TW.ofKind("faction").some(f => f.id === id));
    const cityRefs = [...eventTargets(e)].filter(id => TW.cityOf(id) || TW.entityOf(id)?.kind === "city");
    const extra = [];
    switch (e.kind) {
      case "ResourceChanged": extra.push(resourceFlow(p)); break;
      case "FoodShortageAlert":
      case "CrisisRelieved": extra.push(crisisBlock(e)); break;
      case "CityDeclining":
        extra.push(`<p>人口 ${TW.num(p.population)}（立国时 ${TW.num(p.initialPopulation)}），稳定度 ${TW.pct(p.stabilityBp, 0)}。连续衰败达到阈值后将废弃。</p>`); break;
      case "PopulationDied":
      case "PopulationChanged":
        extra.push(`<div class="flow"><strong>${TW.num(p.before)}</strong> → <strong>${TW.num(p.after)}</strong></div>
          <div class="row"><span>出生 ${TW.num(p.births)}</span><span>自然死亡 ${TW.num(p.naturalDeaths)}</span>
          <span>饥荒死亡 ${TW.num(p.famineDeaths ?? 0)}</span><span>缺水死亡 ${TW.num(p.thirstDeaths ?? 0)}</span></div>`); break;
      case "MigrationOccurred":
        extra.push(`<div class="flow"><strong>${TW.jump(p.from)}</strong> → ${list(p.to || [], d => `<span>${TW.jump(d.cityId)} ${TW.num(d.count)} 人</span>`)}<small>合计迁出 ${TW.num(p.total)} 人</small></div>`); break;
      case "CharacterRelocated":
      case "CharacterDisplaced":
        extra.push(`<p>${TW.jump(p.actorId)}：${TW.jump(p.from)} → ${p.to ? TW.jump(p.to) : "无处安置"}（${esc(p.reason || "未记录原因")}）</p>`); break;
      case "ActionStarted":
      case "ActionCompleted":
      case "ActionCancelled": {
        const result = p.result ? Object.entries(p.result).map(([k, v]) => `${esc(k)}: ${esc(typeof v === "object" ? JSON.stringify(v) : v)}`).join("，") : "";
        extra.push(`<p>行动 ${esc(TW.actions[p.kind] || p.kind)} · 目标 ${p.targetId ? TW.jump(p.targetId) : "未记录"}
          ${p.durationTicks ? ` · 持续 ${p.durationTicks} 日` : ""}${p.dueTick ? ` · 截止第 ${p.dueTick} 日` : ""}
          ${p.progressBp !== undefined ? ` · 进度 ${p.progressBp}%` : ""}${p.reason ? ` · 原因 ${esc(p.reason)}` : ""}</p>
          ${result ? `<p class="preview">${result}</p>` : ""}`); break;
      }
      case "ActionRejected":
        extra.push(`<p>行动 ${esc(TW.actions[p.kind] || p.kind)} 被拒绝：${esc(TW.reasons[p.reason] || p.reason || "原因未记录")}
          ${p.targetId ? ` · 目标 ${TW.jump(p.targetId)}` : ""}</p>`); break;
      case "AidRequested":
        extra.push(`<div class="flow"><strong>${TW.jump(p.from || p.targetId)}</strong> → ${TW.num(p.amount)} 石粮食 → <strong>${TW.jump(p.to || e.actorId)}</strong></div>`); break;
      case "GranaryOpened":
        extra.push(`<div class="flow"><strong>${TW.jump(p.from || TW.port)}</strong> → ${TW.num(p.amount)} 石粮食 → <strong>${TW.jump(p.to || p.targetId)}</strong></div>
          <p>政治代价记录 · ${p.politicalCost ? esc(p.politicalCost) : "未记录"}</p>`); break;
      case "TradeExecuted":
        extra.push(`<p>${TW.jump(p.traderId)} 付出 ${TW.num(p.giveAmount)} ${esc(TW.resourceName(p.giveResource))}，向 ${TW.jump(p.targetId)} 换回 ${TW.num(p.takeAmount)} ${esc(TW.resourceName(p.takeResource))}。</p>`); break;
      case "FactionAid":
        extra.push(`<div class="flow"><strong>${TW.jump(p.factionId || e.actorId)}</strong> → ${TW.num(p.amount)} ${esc(TW.resourceUnit(p.resourceKey))}${esc(TW.resourceName(p.resourceKey))} → <strong>${TW.jump(p.targetId)}</strong></div>`); break;
      case "GoalUpdated":
        extra.push(`<p>目标 ${esc(p.goalId)}：${esc(TW.statusName[p.previousStatus] || p.previousStatus || "进行中")} → ${esc(TW.statusName[p.status] || p.status)}
          · 进度 ${TW.pct(p.progressBp, 0)}${p.deadlineTick ? ` · 期限第 ${p.deadlineTick} 日` : ""} · 原因 ${esc(p.reason || "未记录")}</p>`); break;
      case "RelationChanged":
        extra.push(`<div class="flow"><strong>${TW.jump(p.srcId)}</strong> → ${TW.jump(p.dstId)}　${esc(p.kind)}
          <strong class="${(p.delta ?? 0) < 0 ? "warn" : "live"}">${esc(p.before)} → ${esc(p.after)}</strong>
          <small>${esc(p.reason || "原因未记录")}</small></div>`); break;
      case "MarketPriceChanged":
        extra.push(`<div class="flow"><strong>${TW.pct(p.before, 0)}</strong> → <strong>${TW.pct(p.after, 0)}</strong>
          ${esc(TW.resourceName(p.resourceKey))}<small>库存 ${TW.num(p.stock)} · 日需求 ${TW.num(p.dailyNeed)} · 日产量 ${TW.num(p.dailyProduction)}</small></div>`); break;
      case "SeasonChanged":
      case "DroughtBegan":
      case "DroughtEnded":
      case "DroughtChanged":
        extra.push(`<div class="row"><span>${esc(TW.seasons[p.season] || p.season)}季 · 第 ${esc(p.year ?? "—")} 年 · 第 ${esc(p.dayIndex ?? "—")} 日</span>
          <span>旱情 ${TW.pct(p.droughtBp, 0)}</span><span>降雨 ${TW.pct(p.rainfallBp, 0)}</span><span>天气 ${esc(p.weather || "—")}</span></div>`); break;
      case "AgentDegraded":
        extra.push(`<p>${TW.nameOf(p.actorId || e.actorId)} 的模型决策失败，原因 ${esc(p.reason || "未记录")}，降级为 ${esc(p.fallback || "L1")} 规则决策${p.circuitOpen ? "（本轮已熔断）" : ""}。</p>`); break;
      case "CivilizationEnded":
        extra.push(`<p>第 ${esc(p.tick)} 日，所有城市均已废弃，世界进入终局并停止无意义结算。</p>`); break;
      default: break;
    }
    return `<section class="scroll">
      <div class="banner"><small>第 ${e.tickNo} 日　/　事件 #${e.seq}　/　${e.class === "Ledger" ? "内部账本（Ledger）" : esc(e.class || "未记录类别")}</small>
        <h1>${esc(TW.kinds[e.kind] || e.kind)}</h1>${TW.summaryOf(e)}</div>
      <div class="row"><span>发起者　${e.actorId ? TW.jump(e.actorId) : "系统结算"}</span>
        <span>关联目标　${cityRefs.length ? cityRefs.map(id => `<button class="link" data-focus="${esc(id)}" data-locate="${e.seq}">${TW.nameOf(id)} ↗</button>`).join("　") : "未记录"}</span></div>
      ${relatedPeople.length ? `<p>关联人物　${list(relatedPeople, id => `<button class="link" data-timeline-person="${esc(id)}">${TW.nameOf(id)} ↗</button>`)}</p>` : ""}
      <h3>经过与结果</h3>
      ${extra.join("") || `<p>${TW.summaryOf(e)}</p>`}
      ${e.kind !== "DailySettled" && e.class !== "Ledger" && e.tickNo ? `<p>同日结算　${list(S.events.filter(v => v.tickNo === e.tickNo && v.kind === "DailySettled"), TW.entry) || "不在缓存中"}</p>` : ""}
      <h3>直接前因（causeSeq）</h3>${cause ? TW.entry(cause) : `<p>未记录前因事件。时间先后不作为因果依据。</p>`}
      <h3>完整因果链</h3>${chain(e)}
      <h3>直接引发</h3><div class="stream">${list(effects.filter(x => x.class !== "Ledger").slice(0, 12), TW.entry) || `<p>暂无关联后果。</p>`}</div>
    </section>`;
  }

  TW.timeline = function timeline() {
    if (!S.events.length) return `<article class="empty"><h1>世界演变</h1><p>尚无事件，推进 1 日开始记录。</p></article>`;
    const items = filtered();
    const pageSize = 100;
    const start = Math.min(S.tf.page * pageSize, Math.max(0, items.length - 1));
    const slice = items.slice(start, start + pageSize);
    const rows = [];
    let lastTick = null;
    for (const e of slice) {
      if (e.tickNo !== lastTick) {
        rows.push(`<h3 class="date-heading">世界第 ${e.tickNo} 日</h3>`);
        lastTick = e.tickNo;
      }
      rows.push(`<div class="${e.seq === S.selected ? "selected" : ""}">${TW.entry(e)}</div>`);
    }
    const selected = TW.bySeq(S.selected) || items.find(e => e.seq === S.selected) || items[0];
    return `<article>${controls(items)}
      <div class="stream">${rows.join("") || `<p>没有符合筛选条件的事件。</p>`}</div>
      <div class="pager">
        ${start > 0 ? `<button class="link" data-page="${S.tf.page - 1}">↑ 更晚的事件</button>` : ""}
        <small>第 ${start + 1}–${Math.min(start + pageSize, items.length)} 条</small>
        ${start + pageSize < items.length ? `<button class="link" data-page="${S.tf.page + 1}">更早的事件 ↓</button>` : ""}
      </div></article>
      ${detail(selected)}`;
  };
})();
