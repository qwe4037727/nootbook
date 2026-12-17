(function () {
  "use strict";
  const TW = window.TW, $ = TW.$, esc = TW.esc, list = TW.list, api = TW.api;

  const capital = "city_ash_capital", port = "city_gray_port", fort = "city_wasteland_fort";
  TW.capital = capital;
  TW.port = port;
  TW.fort = fort;

  // 世界地图视觉锚点（百分比坐标，对应 map-ash-kingdom.jpg）。为示意位置，不代表真实测绘坐标。
  TW.geo = {
    map: { w: 2240, h: 1280 },
    cities: { [capital]: [47, 48.5], [port]: [22, 73.5], [fort]: [83.5, 20.5] },
    factions: { fac_royal_court: [53.5, 62], fac_caravan_league: [10.5, 63], fac_northern_warlords: [93, 31], fac_ash_church: [79, 60] },
    people: {
      char_han_jin: [48.2, 45.5], char_su_he: [45.5, 45.6], char_zhu_shuang: [49.3, 46.2],
      char_luo_sha: [23.2, 70.4], char_tuoba: [82.2, 18.2]
    }
  };

  TW.S = {
    data: null, entities: [], relations: [], rules: [], people: [], proposals: [],
    events: [], lastRun: null, changes: [], runEvents: [], newProposals: [], crisis: null,
    route: "world", person: "char_han_jin", focus: capital, settlement: capital,
    overviewCity: "", atlasSel: capital, atlasEvent: 0, relSelected: "", selected: 0,
    layers: { terrain: true, cities: true, factions: true, trade: true, events: true, people: true },
    camera: { x: 0, y: 0, z: 1 }, speed: 1, playing: false, busy: false,
    timer: null, notice: null, missing: false,
    delta: null, deltaDismissed: false, socialCache: null,
    recentMajor: [], tickChanged: false, eventsTruncated: false, scrollChron: false, resetDock: false,
    chron: { mode: "major", char: "", city: "", kind: "", q: "", page: 0, day: "" },
    personTab: "overview", personData: {}, knowledgeCache: {},
    draft: {
      kind: "OpenGranary", actorId: "char_han_jin", targetId: capital,
      amount: "50", subject: "granary", giveResource: "horse", giveAmount: "10",
      takeResource: "grain", takeAmount: "30", facts: [], advanced: false
    }
  };
  const S = TW.S;

  TW.notify = function notify(message, error = false) {
    clearTimeout(S.notice);
    const node = $("#status");
    if (!node) return;
    if (!message) { node.textContent = ""; node.className = "toast"; return; }
    node.textContent = message;
    node.className = error ? "toast error show" : "toast show";
    clearTimeout(S.noticeTimer);
    S.noticeTimer = setTimeout(() => { node.className = "toast"; }, 4200);
  };

  // ---------- 实体与派生查询 ----------
  TW.entityOf = id => S.entities.find(x => x.id === id);
  TW.rawName = id => TW.entityOf(id)?.name || TW.cityOf(id)?.name || id || "未记录";
  TW.nameOf = id => esc(TW.rawName(id));
  TW.ofKind = kind => S.entities.filter(x => x.kind === kind);
  TW.ruleByOpcode = opcode => S.rules.find(x => x.opcode === opcode);
  TW.cityOf = id => (S.data?.cities || []).find(c => c.entityId === id);
  TW.forecastOf = id => TW.cityOf(id)?.forecast || {};
  TW.activeActionsOf = id => (S.data?.activeActions || []).filter(a => a.actorId === id);
  TW.charStateOf = id => (S.people.find(p => p.entity.id === id)?.state) || null;
  TW.personOf = id => S.people.find(p => p.entity.id === id) || null;
  TW.residentsOf = id => S.people.filter(p => (p.state?.locationId || p.entity.locationId) === id);
  TW.relatedOf = id => S.relations.filter(r => r.srcId === id || r.dstId === id);
  TW.stocksOf = id => {
    const city = TW.cityOf(id);
    if (city?.stocks?.length) return city.stocks;
    return (S.data?.stocks || []).filter(s => s.entityId === id);
  };
  TW.stockOf = (id, key) => TW.stocksOf(id).find(s => s.resourceKey === key);
  TW.grainOf = id => TW.stockOf(id, "grain");
  TW.waterOf = id => TW.stockOf(id, "water");

  // 城市状态直接取自后端持续演化的城市状态与预测。
  TW.cityStates = function cityStates(id) {
    const states = [];
    const city = TW.cityOf(id);
    if (city) {
      if (city.status === "abandoned" || city.crisisLevel >= 7) states.push({ key: "abandon", label: "城市废弃" });
      else if (city.status === "declining") states.push({ key: "decline", label: "城市衰败" });
      else if (city.crisisLevel > 0) states.push({
        key: city.crisisLevel >= 4 ? "danger" : "crisis",
        label: city.crisisName || TW.crisisLevels[city.crisisLevel] || ("危机 " + city.crisisLevel)
      });
      if (city.unmetGrain > 0) states.push({ key: "empty", label: `缺粮 ${city.unmetGrain} 石` });
      if (city.unmetWater > 0) states.push({ key: "dry", label: `缺水 ${city.unmetWater} 桶` });
      if (!states.length) states.push({ key: "calm", label: "正常" });
      return states;
    }
    const g = TW.grainOf(id);
    if (g && g.amount <= 0) states.push({ key: "empty", label: "粮食耗尽" });
    return states.length ? states : [{ key: "calm", label: "正常" }];
  };

  TW.cityTone = function cityTone(id) {
    const city = TW.cityOf(id);
    if (!city) return "calm";
    if (city.status === "abandoned" || city.crisisLevel >= 7) return "abandon";
    if (city.status === "declining" || city.crisisLevel >= 4) return "danger";
    if (city.crisisLevel >= 2) return "shortage";
    if (city.crisisLevel >= 1) return "tense";
    const g = city.forecast?.grain;
    if (g && ["耗尽", "短缺"].includes(g.risk)) return "tense";
    return "calm";
  };
  TW.cityDanger = id => ["abandon", "danger", "shortage"].includes(TW.cityTone(id));

  // 事件辅助
  TW.eventTarget = e => e?.payload?.entityId || e?.payload?.targetId || e?.payload?.cityId || e?.payload?.to || "";
  TW.bySeq = n => S.events.find(e => e.seq === Number(n));
  TW.causeOf = e => {
    const seq = Number(e?.causeSeq || e?.payload?.causeSeq || 0);
    return seq ? TW.bySeq(seq) : null;
  };
  TW.effectsOf = e => S.events.filter(x => Number(x.causeSeq || x.payload?.causeSeq || 0) === e.seq || (e.seq && (x.causeSeqs || []).includes(e.seq)));
  TW.major = e => {
    if (!e || e.class === "Ledger") return false;
    if (["DailySettled", "ActionRejected", "AgentDegraded", "ResourceChanged"].includes(e.kind)) return false;
    if (e.kind === "FoodShortageAlert" && e.payload?.severity === "milestone") return false;
    if (e.kind === "GoalUpdated" && e.payload?.status === "active") return false;
    return true;
  };
  TW.isLedger = e => e?.class === "Ledger";
  TW.recentMajorEvents = (n = 4) => S.events.filter(TW.major).slice(0, n);

  TW.summaryOf = function summaryOf(e) {
    if (!e) return "";
    if (e.kind === "ActionRejected") {
      const kind = TW.actions[e.payload?.kind] || e.payload?.kind || "行动";
      return esc(`${TW.rawName(e.actorId)} · ${kind}受阻 · ${TW.reasons[e.payload?.reason] || e.payload?.reason || "原因未记录"}`);
    }
    return esc(e.summary || "未记录");
  };
  TW.entry = function entry(e) {
    if (!e) return "";
    const alert = ["FoodShortageAlert", "CityDeclining", "CivilizationEnded"].includes(e.kind);
    const participants = (e.participants || []).filter(p => p && p !== e.actorId);
    const extra = participants.length ? `　·　参与 ${esc(participants.map(TW.rawName).join("、"))}` : "";
    const causeTag = e.causeSeq ? `　·　起因 #${e.causeSeq}` : "";
    return `<button class="entry ${alert ? "warn-text" : ""} ${e.class === "Ledger" ? "ledger-entry" : ""}" data-event="${e.seq}">
      <small>第 ${e.tickNo} 日　·　${esc(TW.kinds[e.kind] || e.kind)}${e.class === "Ledger" ? " · 账本" : ""}</small>${TW.summaryOf(e)}<small>${extra}${causeTag}</small></button>`;
  };
  TW.avatar = function avatar(id, cls) {
    return TW.portrait(id, cls);
  };
  TW.jump = function jump(id, cls) {
    if (!id) return "未记录";
    const kind = TW.entityOf(id)?.kind || (TW.cityOf(id) ? "city" : "");
    if (kind === "character") return `<button class="link ${cls || ""}" data-person="${esc(id)}">${TW.nameOf(id)} ↗</button>`;
    if (kind === "city") return `<button class="link ${cls || ""}" data-city-open="${esc(id)}">${TW.nameOf(id)} ↗</button>`;
    return `<button class="link ${cls || ""}" data-city-open="${esc(id)}">${TW.nameOf(id)} ↗</button>`;
  };

  // 相邻且同类型的事件做展示层聚合；展开后仍是原始记录。
  TW.groupEvents = function groupEvents(source) {
    const groups = [];
    for (const e of [...source].sort((a, b) => a.seq - b.seq)) {
      const last = groups.at(-1);
      if (last && last.kind === e.kind && last.tick === e.tickNo) last.items.push(e);
      else groups.push({ kind: e.kind, tick: e.tickNo, items: [e] });
    }
    return groups.reverse();
  };

  // 指标：世界时间与季节。yearLength 来自旱灾规则配置（缺省 360）。
  TW.timeInfo = function timeInfo() {
    const env = S.data?.environment || {};
    const tick = S.data?.world?.tickNo || 0;
    const rule = TW.ruleByOpcode("DROUGHT_EFFECT")?.config || {};
    const seasonLength = Number(rule.seasonLength || 90);
    const yearLength = Number(rule.yearLength || seasonLength * 4);
    const seasonKey = env.season || "spring";
    const seasonIdx = Math.max(0, TW.seasonOrder.indexOf(seasonKey));
    const dayOfYear = seasonIdx * seasonLength + Math.max(0, (Number(env.seasonDay || 1) - 1));
    const year = tick > 0 ? Math.floor((tick - 1) / yearLength) + 1 : 1;
    return {
      tick, seasonKey, season: TW.seasons[seasonKey] || seasonKey, seasonDay: env.seasonDay || 0,
      seasonLength, yearLength, seasonIdx, year, dayOfYear,
      yearProgress: Math.min(100, Math.max(0, dayOfYear / yearLength * 100)),
      seasonProgress: Math.min(100, Math.max(0, ((Number(env.seasonDay || 1) - 1) / seasonLength) * 100)),
      weather: env.weather || "未记录", droughtBp: env.droughtBp || 0, rainfallBp: env.rainfallBp || 0
    };
  };

  // 一句话世界摘要（紧凑，只归纳当前数据）。
  TW.overviewDigest = function overviewDigest() {
    if (!S.data) return "";
    const t = TW.timeInfo();
    const cities = S.data.cities || [];
    const m = S.data.metrics || {};
    const crisis = cities.filter(c => c.crisisLevel > 0 || c.status !== "active");
    const parts = [];
    parts.push(`第 ${t.tick} 日 · ${t.season}季 · ${t.weather}。`);
    if (crisis.length) {
      parts.push(cities.map(c => `${c.name}${c.status === "abandoned" ? "已废弃" : c.status === "declining" ? "衰败中" : c.crisisLevel > 0 ? "处于" + (c.crisisName || "危机") : "安宁"}`).join("，") + "。");
    } else {
      parts.push("三城目前运转正常。");
    }
    parts.push(`累计贸易 ${TW.num(m.trades || 0)} 次，迁徙 ${TW.num(m.migrations || 0)} 人，关系变化 ${TW.num(m.relationChanges || 0)} 次。`);
    return parts.join("");
  };

  // ---------- 加载数据（与 V2.2 相同：增量读取事件） ----------
  async function load() {
    const snapshot = await api("state");
    S.missing = false;
    const [all, links, policy, cast, queue] = await Promise.all(
      ["entities", "relations", "rules", "characters", "proposals"].map(path => api(path))
    );
    const sameWorld = S.data?.world.createdAt === snapshot.world.createdAt;
    const history = sameWorld ? S.events.slice() : [];
    let after = history[0]?.seq || 0;
    const tail = [];
    let pages = 0;
    while (after < snapshot.world.headSeq && pages++ < 100) {
      const page = await api(`events?after=${after}&limit=200`);
      if (!page?.length) break;
      tail.push(...page.filter(e => e.seq <= snapshot.world.headSeq));
      after = page.at(-1).seq;
    }
    const previous = S.data;
    const previousProposals = S.proposals;
    S.data = snapshot;
    S.entities = all;
    S.relations = links || [];
    S.rules = policy || [];
    S.people = cast || [];
    S.proposals = queue || [];
    // tail 是按 seq 升序取回的分页；缓存统一按"最新在前"保存。
    const fresh = tail.reverse();
    S.events = fresh.concat(history);
    S.eventsTruncated = false;
    if (S.events.length > 5000) {
      S.events = S.events.slice(0, 5000);
      S.eventsTruncated = true;
    }
    S.tickChanged = !!previous && previous.world.tickNo !== snapshot.world.tickNo;
    if (previous && previous.world.headSeq < snapshot.world.headSeq) {
      S.runEvents = fresh.filter(e => e.seq > previous.world.headSeq).sort((a, b) => b.seq - a.seq);
      S.newProposals = S.proposals.filter(p => !previousProposals.some(x => x.id === p.id));
      S.recentMajor = S.runEvents.filter(TW.major).map(e => TW.eventTarget(e)).filter(Boolean);
    } else if (!previous) {
      S.runEvents = [];
      S.newProposals = [];
      S.recentMajor = [];
    }
    if (S.tickChanged && previous) {
      S.changes = snapshot.stocks.map(s => ({
        ...s,
        old: previous.stocks.find(t => t.entityId === s.entityId && t.resourceKey === s.resourceKey)?.amount
      })).filter(s => s.old !== undefined && s.old !== s.amount);
      S.delta = buildDelta(previous, snapshot, S.runEvents);
      S.deltaDismissed = false;
      S.personData = {};
      S.knowledgeCache = {};
      S.socialCache = null;
    } else if (!previous) {
      S.changes = [];
      S.delta = null;
    }
  }
  TW.load = load;

  // 对比前后快照 + 新事件，生成"世界变化"条目。
  function buildDelta(previous, snapshot, newEvents) {
    const items = [];
    const prevCities = previous.cities || [];
    for (const c of snapshot.cities || []) {
      const p = prevCities.find(x => x.entityId === c.entityId);
      if (!p) continue;
      if (p.status !== c.status) {
        items.push({ type: "status", city: c.entityId, from: p.status, to: c.status, tone: c.status === "active" ? "good" : "bad" });
      }
      if (p.crisisLevel !== c.crisisLevel) {
        const up = c.crisisLevel > p.crisisLevel;
        items.push({
          type: "crisis", city: c.entityId, from: p.crisisLevel, to: c.crisisLevel,
          label: c.crisisName || TW.crisisLevels[c.crisisLevel] || "危机",
          fromLabel: p.crisisName || TW.crisisLevels[p.crisisLevel] || "正常",
          tone: up ? "bad" : "good", event: newEvents.find(e => ["FoodShortageAlert", "CrisisRelieved"].includes(e.kind) && (e.payload?.entityId === c.entityId || TW.eventTarget(e) === c.entityId))
        });
      }
      if (p.population !== c.population) {
        items.push({ type: "pop", city: c.entityId, from: p.population, to: c.population, tone: c.population >= p.population ? "good" : "bad" });
      }
      for (const res of ["grain", "water", "charcoal", "horse"]) {
        const a = p.stocks?.find(s => s.resourceKey === res);
        const b = c.stocks?.find(s => s.resourceKey === res);
        if (a && b && a.amount !== b.amount) {
          items.push({ type: "res", city: c.entityId, res, from: a.amount, to: b.amount, tone: b.amount >= a.amount ? "good" : "warn" });
        }
      }
    }
    const rel = (newEvents || []).filter(e => e.kind === "RelationChanged").slice(0, 12).map(e => {
      const p = e.payload || {};
      return {
        type: "rel", seq: e.seq, srcId: p.srcId, dstId: p.dstId, kind: p.kind,
        from: p.before, to: p.after, delta: p.delta, reason: p.reason || "", tone: (p.delta ?? 0) >= 0 ? "good" : "bad"
      };
    });
    const actions = (newEvents || []).filter(e => ["ActionStarted", "ActionCompleted", "ActionRejected", "SocialInteractionOccurred", "TradeExecuted", "GranaryOpened", "FactionAid", "AidRequested"].includes(e.kind)).slice(0, 8).map(e => {
      const p = e.payload || {};
      return {
        type: "action", seq: e.seq, kind: e.kind, actorId: e.actorId, actionKind: p.kind || e.kind,
        targetId: p.targetId || TW.eventTarget(e) || "", summary: e.summary || "", tone: e.kind === "ActionRejected" ? "bad" : "good"
      };
    });
    const ordered = [
      ...items.filter(i => i.type === "status" || i.type === "crisis"),
      ...items.filter(i => i.type === "pop"),
      ...rel,
      ...actions,
      ...items.filter(i => i.type === "res"),
    ];
    return { fromTick: previous.world.tickNo, toTick: snapshot.world.tickNo, items: ordered };
  }

  // 保留滚动位置与输入焦点，避免自动推进时打断操作。
  TW.preserve = function preserve(fn) {
    const scrolls = {};
    TW.$$("[data-scroll]").forEach(el => { scrolls[el.dataset.scroll] = el.scrollTop; });
    const field = document.activeElement;
    const info = field && field.name && field.type !== "checkbox"
      ? { name: field.name, start: field.selectionStart, end: field.selectionEnd } : null;
    fn();
    TW.$$("[data-scroll]").forEach(el => {
      if (scrolls[el.dataset.scroll] !== undefined) el.scrollTop = scrolls[el.dataset.scroll];
    });
    if (info) {
      const replacement = $(`[name="${CSS.escape(info.name)}"]`);
      if (replacement) {
        replacement.focus();
        if (info.start != null && replacement.setSelectionRange) {
          try { replacement.setSelectionRange(info.start, info.end); } catch { /* 非文本输入忽略 */ }
        }
      }
    }
  };

  function schedule() {
    clearTimeout(S.timer);
    S.timer = null;
    if (S.playing && !S.busy && !S.missing && S.data) {
      S.timer = setTimeout(() => {
        if (S.playing && !S.busy) TW.run(1);
      }, 4000 / S.speed);
    }
  }
  TW.stopAuto = function stopAuto(message) {
    S.playing = false;
    clearTimeout(S.timer);
    S.timer = null;
    if (message) TW.notify(message);
  };
  TW.schedule = schedule;

  TW.update = async function update(command) {
    if (S.busy) { TW.notify("正在同步，请稍后再操作"); return; }
    clearTimeout(S.timer);
    S.timer = null;
    S.busy = true;
    TW.renderTimebar();
    TW.notify("");
    try {
      const message = await command?.();
      await load();
      if (message) TW.notify(message);
    } catch (err) {
      // 请求失败必须停止自动推进，避免持续重试造成状态覆盖。
      TW.stopAuto();
      if (!S.missing) TW.notify(err.message, true);
    } finally {
      S.busy = false;
      TW.preserve(TW.render);
      schedule();
    }
  };

  TW.run = function run(count) {
    return TW.update(async () => {
      S.lastRun = await api("runs", { mode: count === 1 ? "step" : "batch", count });
      return S.playing ? "" :
        `第 ${S.lastRun.fromTick} → ${S.lastRun.toTick} 日 · 执行 ${S.lastRun.executed} · 拒绝 ${S.lastRun.rejected}${S.lastRun.degraded ? " · 决策降级" : ""}`;
    });
  };

  TW.go = function go(page) {
    if (location.hash === "#" + page) TW.preserve(TW.render);
    else location.hash = page;
  };

  // 把 data-portrait / data-x / data-y / data-v 转成样式，避免 CSP 拦截 HTML style 属性。
  TW.decorate = function decorate() {
    TW.$$("[data-portrait]").forEach(el => { el.style.backgroundPosition = el.dataset.portrait; });
    TW.$$("[data-x]").forEach(el => {
      el.style.left = el.dataset.x + "%";
      el.style.top = el.dataset.y + "%";
    });
    TW.$$("[data-v]").forEach(el => {
      el.style.setProperty("--v", el.dataset.v + "%");
    });
    TW.$$("[data-cv]").forEach(el => {
      // 圆环进度：--cv 0..100
      el.style.setProperty("--cv", el.dataset.cv);
    });
    TW.$$("[data-color]").forEach(el => {
      el.style.setProperty("--fc", el.dataset.color);
      el.style.setProperty("--tc", el.dataset.color);
    });
  };
})();
