(function () {
  "use strict";
  const TW = window.TW, $ = TW.$, esc = TW.esc, list = TW.list, api = TW.api;

  const capital = "city_ash_capital", port = "city_gray_port", fort = "city_wasteland_fort";

  // 示意坐标只用于视觉锚点，不代表真实地理位置。
  const coords = { [capital]: [52, 48], [port]: [14, 68], [fort]: [85, 28] };
  const layout = {
    char_han_jin: [32, 29], char_su_he: [10, 29], char_luo_sha: [12, 77],
    char_tuoba: [86, 29], char_zhu_shuang: [87, 77],
    [capital]: [50, 52], [port]: [50, 80], [fort]: [69, 80],
    fac_royal_court: [68, 55], fac_caravan_league: [31, 77],
    fac_northern_warlords: [63, 29], fac_ash_church: [87, 55]
  };
  TW.coords = coords;
  TW.layout = layout;
  TW.capital = capital;
  TW.port = port;
  TW.fort = fort;

  TW.S = {
    data: null, entities: [], relations: [], rules: [], people: [], proposals: [],
    events: [], lastRun: null, changes: [], runEvents: [],
    route: "world", person: "char_han_jin", focus: capital, selected: 0, located: 0,
    layers: { 城市: true, 人物: true, 商路: true, 势力: true, 事件: true, 资源危机: true, 迁徙: true },
    camera: { x: 0, y: 0, z: 1 }, speed: 1, playing: false, busy: false,
    timer: null, notice: null, missing: false,
    feedOpen: {}, feedExpanded: false, relSelected: "", knowledgeCache: {},
    recentMajor: [], tickChanged: false,
    draft: {
      kind: "OpenGranary", actorId: "char_han_jin", targetId: capital,
      amount: "50", subject: "granary", giveResource: "horse", giveAmount: "10",
      takeResource: "grain", takeAmount: "30", facts: [], advanced: false
    },
    tf: { mode: "major", char: "", city: "", kind: "", q: "", page: 0 }
  };
  const S = TW.S;

  TW.notify = function notify(message, error = false) {
    clearTimeout(S.notice);
    const node = $("#status");
    if (!node) return;
    node.textContent = message;
    node.className = error ? "warn" : "";
    if (!error && message) S.notice = setTimeout(() => { node.textContent = ""; }, 5000);
  };

  TW.entityOf = id => S.entities.find(x => x.id === id);
  TW.rawName = id => TW.entityOf(id)?.name || TW.cityOf(id)?.name || id || "未记录";
  TW.nameOf = id => esc(TW.rawName(id));
  TW.ofKind = kind => S.entities.filter(x => x.kind === kind);
  TW.ruleByOpcode = opcode => S.rules.find(x => x.opcode === opcode);
  TW.cityOf = id => (S.data?.cities || []).find(c => c.entityId === id);
  TW.forecastOf = id => TW.cityOf(id)?.forecast || {};
  TW.activeActionsOf = id => (S.data?.activeActions || []).filter(a => a.actorId === id);
  TW.charStateOf = id => S.people.find(p => p.entity.id === id)?.state || null;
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

  // 城市状态直接取自后端持续演化的城市状态与预测，不再由前端自行推断。
  TW.low = function low(id) {
    const city = TW.cityOf(id);
    if (city) {
      const f = city.forecast?.grain;
      return city.crisisLevel >= 1 || city.status !== "active" || (f && ["耗尽", "短缺", "紧张"].includes(f.risk));
    }
    const rule = TW.ruleByOpcode("LOW_STOCK_ALERT");
    if (!rule?.enabled) return false;
    const threshold = Number(rule.config?.threshold ?? 100);
    const amount = TW.grainOf(id)?.amount;
    return amount !== undefined && amount < threshold;
  };
  TW.exhausted = (id, key) => {
    const stock = TW.stockOf(id, key);
    return stock !== undefined && stock.amount <= 0;
  };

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
    if (TW.exhausted(id, "grain")) states.push({ key: "empty", label: "粮食耗尽" });
    else if (TW.low(id)) states.push({ key: "danger", label: "粮食紧张" });
    if (TW.exhausted(id, "water")) states.push({ key: "dry", label: "水量为 0" });
    return states;
  };
  TW.cityDanger = id => {
    const city = TW.cityOf(id);
    if (city) return city.crisisLevel >= 2 || city.status !== "active";
    return TW.cityStates(id).some(s => ["danger", "empty", "dry"].includes(s.key));
  };

  // 后端已有容量参数；前端展示仍以“初始库存”做参考进度条，并标注上限来自预测数据。
  TW.initialOf = function initialOf(id, resource) {
    const city = TW.cityOf(id);
    if (city) {
      const event = S.events.findLast(e => e.kind === "ResourceChanged" &&
        e.payload?.entityId === id && e.payload?.resourceKey === resource && e.payload?.before !== undefined);
      return event ? Number(event.payload.before) : null;
    }
    const event = S.events.findLast(e => e.kind === "ResourceChanged" &&
      e.payload?.entityId === id && e.payload?.resourceKey === resource &&
      e.payload.before !== undefined);
    return event ? Number(event.payload.before) : null;
  };
  TW.noCapacityData = "进度条仅对照初始库存，不代表容量上限";

  TW.eventTarget = e => e?.payload?.entityId || e?.payload?.targetId || e?.payload?.cityId || e?.payload?.to || "";
  TW.bySeq = n => S.events.find(e => e.seq === n);
  // 只使用事件自带的 causeSeq 字段；时间相邻不作为因果依据。
  TW.causeOf = e => {
    const seq = Number(e?.causeSeq || e?.payload?.causeSeq || 0);
    return seq ? TW.bySeq(seq) : null;
  };
  TW.effectsOf = e => S.events.filter(x => Number(x.causeSeq || x.payload?.causeSeq || 0) === e.seq);
  TW.major = e => {
    if (!e || e.class === "Ledger") return false;
    if (["DailySettled", "ActionRejected", "AgentDegraded"].includes(e.kind)) return false;
    if (e.kind === "FoodShortageAlert" && e.payload?.severity === "milestone") return false;
    return true;
  };

  TW.summaryOf = function summaryOf(e) {
    if (e.kind === "ActionRejected") {
      const kind = TW.actions[e.payload?.kind] || e.payload?.kind || "行动";
      return esc(`${TW.rawName(e.actorId)} · ${kind}受阻 · ${TW.reasons[e.payload?.reason] || e.payload?.reason || "原因未记录"}`);
    }
    return esc(e.summary || "未记录");
  };
  TW.entry = function entry(e) {
    if (!e) return "";
    const alert = e.kind === "FoodShortageAlert" || e.kind === "CityDeclining" || e.kind === "CivilizationEnded";
    // V2.2：事件自带参与者与因果链字段，展示层直接呈现，不做推断。
    const participants = (e.participants || []).filter(p => p && p !== e.actorId);
    const extra = participants.length ? `　·　参与 ${esc(participants.map(TW.nameOf).join("、"))}` : "";
    const causes = (e.causeSeqs || []).filter(s => s && s !== e.causeSeq);
    const causeTag = e.causeSeq ? `　·　起因事件 #${e.causeSeq}` : causes.length ? `　·　起因 ${causes.map(s => "#" + s).join("、")}` : "";
    return `<button class="entry ${alert ? "warn-text" : ""} ${e.class === "Ledger" ? "ledger-entry" : ""}" data-event="${e.seq}">
      <small>第 ${e.tickNo} 日　·　${esc(TW.kinds[e.kind] || e.kind)}${e.class === "Ledger" ? " · 账本" : ""}</small>${TW.summaryOf(e)}<small>${extra}${causeTag}</small></button>`;
  };
  TW.avatar = function avatar(id) {
    const n = ["char_han_jin", "char_su_he", "char_luo_sha", "char_tuoba", "char_zhu_shuang"].indexOf(id);
    const index = n < 0 ? 5 : n;
    return `<i class="face" title="人物示意肖像" data-face="${index % 3 * 50}% ${index >= 3 ? 100 : 0}%"></i>`;
  };
  TW.jump = function jump(id) {
    if (!id) return "未记录";
    const kind = TW.entityOf(id)?.kind || (TW.cityOf(id) ? "city" : "");
    const attr = kind === "character" ? "person" : "focus";
    return `<button class="link" data-${attr}="${esc(id)}">${TW.nameOf(id)} ↗</button>`;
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

  // 自然语言摘要只归纳当前数据，不生成分析、心理或预测。
  TW.stateSummary = function stateSummary() {
    if (!S.data) return "尚未读取世界数据。";
    const env = S.data.environment || {};
    const cities = S.data.cities || [];
    const metrics = S.data.metrics || {};
    const season = TW.seasons[env.season] || env.season || "—";
    const parts = [];
    parts.push(`第 ${S.data.world.tickNo} 日 · ${season}季 · ${env.weather || "天气未记录"}，旱情 ${TW.pct(env.droughtBp || 0, 0)}，降雨 ${TW.pct(env.rainfallBp || 0, 0)}。`);
    if (cities.length) {
      parts.push(cities.map(c => `${c.name}${c.status === "abandoned" ? "已废弃" : c.status === "declining" ? "衰败中" : c.crisisLevel > 0 ? "处于" + (c.crisisName || "") : "正常"}（人口 ${TW.num(c.population)}）`).join("、") + "。");
    }
    const produced = Object.entries(metrics.produced || {}).map(([k, v]) => `${TW.resourceName(k)} ${TW.num(v)}`).join("、");
    const consumed = Object.entries(metrics.consumed || {}).map(([k, v]) => `${TW.resourceName(k)} ${TW.num(v)}`).join("、");
    if (produced) parts.push(`累计生产：${produced}；实际消费：${consumed || "无"}。`);
    const imported = Object.entries(metrics.imported || {}).filter(([, v]) => v > 0).map(([k, v]) => `${TW.resourceName(k)} ${TW.num(v)}`).join("、");
    const exported = Object.entries(metrics.exported || {}).filter(([, v]) => v > 0).map(([k, v]) => `${TW.resourceName(k)} ${TW.num(v)}`).join("、");
    if (imported || exported) parts.push(`累计贸易：换入 ${imported || "无"}，换出 ${exported || "无"}（共 ${TW.num(metrics.trades)} 次）。`);
    const unmet = Object.entries(metrics.unmet || {}).filter(([, v]) => v > 0).map(([k, v]) => `${TW.resourceName(k)} ${TW.num(v)}`).join("、");
    if (unmet) parts.push(`未满足需求：${unmet}。`);
    if (S.data.world.status === "ended") parts.push("世界已进入终局：所有城市均已废弃，模拟停止结算。");
    return parts.join("");
  };

  // 增量读取事件：世界创建时间不变时复用已有前缀，只请求新增序号。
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
    // tail 是按 seq 升序取回的分页；缓存统一按“最新在前”保存。
    S.events = tail.reverse().concat(history);
    // 缓存上限，避免超长世界在浏览器中无限累积。
    S.eventsTruncated = false;
    if (S.events.length > 5000) {
      S.events = S.events.slice(0, 5000);
      S.eventsTruncated = true;
    }
    S.tickChanged = !!previous && previous.world.tickNo !== snapshot.world.tickNo;
    if (previous && previous.world.headSeq < snapshot.world.headSeq) {
      S.runEvents = S.events.filter(e => e.seq > previous.world.headSeq);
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
      // 危机变化直接比较前后两次后端城市状态
      const prevCities = previous.cities || [];
      const nowCities = snapshot.cities || [];
      S.crisis = {
        added: nowCities.filter(c => c.crisisLevel > 0 && (prevCities.find(p => p.entityId === c.entityId)?.crisisLevel ?? 0) === 0).map(c => c.entityId),
        resolved: prevCities.filter(p => (p.crisisLevel || 0) > 0 && (nowCities.find(c => c.entityId === p.entityId)?.crisisLevel ?? 0) === 0).map(p => p.entityId),
        worsened: nowCities.filter(c => { const p = prevCities.find(x => x.entityId === c.entityId); return p && c.crisisLevel > p.crisisLevel; }).map(c => c.entityId),
        eased: nowCities.filter(c => { const p = prevCities.find(x => x.entityId === c.entityId); return p && c.crisisLevel > 0 && c.crisisLevel < p.crisisLevel; }).map(c => c.entityId),
        abandoned: nowCities.filter(c => c.status === "abandoned" && (prevCities.find(p => p.entityId === c.entityId)?.status ?? "") !== "abandoned").map(c => c.entityId),
        current: nowCities.filter(c => c.crisisLevel > 0).map(c => c.entityId)
      };
      S.knowledgeCache = {};
    }
  }
  TW.load = load;

  // 保留滚动位置与输入焦点，避免自动推进时打断操作。
  TW.preserve = function preserve(fn) {
    const scrolls = Array.from(document.querySelectorAll("main > *"), el => el.scrollTop);
    const field = document.activeElement;
    const info = field && field.name && field.type !== "checkbox"
      ? { name: field.name, start: field.selectionStart, end: field.selectionEnd } : null;
    fn();
    TW.$$("main > *").forEach((el, i) => { el.scrollTop = scrolls[i] || 0; });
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
    TW.controls();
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
      S.selected = 0;
      S.located = 0;
      return S.playing ? "" :
        `第 ${S.lastRun.fromTick} → ${S.lastRun.toTick} 日 · 执行 ${S.lastRun.executed} · 拒绝 ${S.lastRun.rejected}${S.lastRun.degraded ? " · 决策降级" : ""}`;
    });
  };

  TW.go = function go(page) {
    if (location.hash === "#" + page) TW.preserve(TW.render);
    else location.hash = page;
  };

  // 把 data-position / data-face 转成样式，避免后端 CSP 拦截 HTML style 属性。
  TW.decorate = function decorate() {
    TW.$$("main [data-position]").forEach(el => {
      const [x, y] = el.dataset.position.split(",");
      el.style.left = x + "%";
      el.style.top = y + "%";
    });
    TW.$$("main [data-face]").forEach(el => { el.style.backgroundPosition = el.dataset.face; });
    TW.$$("main .mote").forEach((el, i) => {
      el.style.setProperty("--x", ((i * 37 + 13) % 97) + "%");
      el.style.setProperty("--y", ((i * 53 + 21) % 89) + "%");
      el.style.setProperty("--delay", (i * 1.7).toFixed(1) + "s");
    });
    if (S.recentMajor.length && S.tickChanged) {
      S.recentMajor.forEach(id => {
        const marker = $(`.marker[data-city="${CSS.escape(id)}"]`);
        if (marker) marker.classList.add("flash");
      });
      setTimeout(() => TW.$$(".marker.flash").forEach(el => el.classList.remove("flash")), 7000);
      S.recentMajor = [];
    }
  };
})();
