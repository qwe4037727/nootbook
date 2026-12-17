(function () {
  "use strict";
  const TW = window.TW, S = TW.S, $ = TW.$, esc = TW.esc, list = TW.list;

  function forecastLine(id, key) {
    const f = TW.forecastOf(id)[key];
    if (!f) return "";
    const days = f.daysLeft === null || f.daysLeft === undefined ? "可覆盖" : `${f.daysLeft} 日`;
    return `<span class="forecast ${TW.forecastRiskClass(f.risk)}" title="${esc(f.basis || "")}">${esc(f.risk)}${f.net < 0 ? ` · 剩 ${esc(days)}` : ""}</span>`;
  }
  TW.forecastLine = forecastLine;

  TW.markers = function markers(map) {
    return list(TW.ofKind("city"), ({ id, attrs }) => {
      const city = TW.cityOf(id);
      const g = TW.grainOf(id);
      const w = TW.waterOf(id);
      const initial = TW.initialOf(id, "grain");
      const delta = S.changes.find(s => s.entityId === id && s.resourceKey === "grain");
      const recent = S.events.find(e => TW.eventTarget(e) === id && TW.major(e));
      const states = TW.cityStates(id);
      const danger = TW.cityDanger(id);
      const chosen = map && (S.focus === id ||
        (S.layers.势力 && !TW.coords[S.focus] && (
          TW.relatedOf(S.focus).some(r => [r.srcId, r.dstId].includes(id)) ||
          TW.residentsOf(id).some(p => TW.relatedOf(p.entity.id).some(r => r.kind === "隶属" && r.dstId === S.focus))
        )));
      const crisisLayer = map && S.layers.资源危机 && danger;
      const pop = city ? city.population : attrs?.population;
      const initPop = city?.initialPopulation;
      const status = city ? (city.status === "abandoned" ? "已废弃" : city.status === "declining" ? "衰败中" : (city.crisisName || "正常")) : "未记录";
      return `<div data-city="${esc(id)}" class="marker states-${states.map(s => s.key).join("-") || "normal"}
          ${danger ? "danger" : ""} ${chosen ? "chosen" : ""} ${crisisLayer ? "crisis-marker" : ""}"
          data-position="${TW.coords[id]?.join(",") || "50,50"}">
        <button class="pin" data-focus="${esc(id)}">
          <strong>${id === TW.capital ? "♛ " : ""}${TW.nameOf(id)}</strong>　${esc(attrs?.role || "")}
          <small>${esc(status)}　·　人口 ${TW.num(pop)}${initPop && pop !== initPop ? `（初 ${TW.num(initPop)}）` : ""}</small>
          <small>粮 ${TW.num(g?.amount ?? 0)} ${esc(g?.unit || "")}　水 ${TW.num(w?.amount ?? 0)} ${esc(w?.unit || "")}
            ${delta ? `<b class="${delta.amount < delta.old ? "down" : "up"}">${delta.amount > delta.old ? "+" : ""}${delta.amount - delta.old}</b>` : ""}</small>
          <small class="risk-line">粮 ${forecastLine(id, "grain")}　水 ${forecastLine(id, "water")}</small>
          ${initial !== null && g ? `<progress max="${Math.max(initial, g.amount, 1)}" value="${Math.max(0, g.amount)}" title="${TW.noCapacityData}；初始库存 ${initial} ${esc(g.unit)}"></progress>
            <small class="stock-note">初始 ${initial} · 当前 ${g.amount} · 产 ${TW.num(city?.forecast?.grain?.dailyProduction)} / 耗 ${TW.num(city?.forecast?.grain?.dailyConsumption)}</small>` : ""}
        </button>
        ${map && S.layers.人物 ? `<div class="pin-people">${list(TW.residentsOf(id), p =>
          `<button class="face-button" title="${TW.nameOf(p.entity.id)}" data-person="${esc(p.entity.id)}">${TW.avatar(p.entity.id)}</button>`)}</div>` : ""}
        ${map && S.layers.事件 && recent ? `<button class="signal" title="${TW.summaryOf(recent)}" data-event="${recent.seq}">✦ ${esc(TW.kinds[recent.kind] || recent.kind)}</button>` : ""}
      </div>`;
    });
  };

  // 首页城市生活状态面板：全部来自后端 cities/metrics 真实字段。
  TW.cityBoard = function cityBoard() {
    const cities = S.data?.cities || [];
    if (!cities.length) return "";
    return `<div class="city-board">${list(cities, c => {
      const cls = TW.crisisClass(c.crisisLevel);
      const g = c.forecast?.grain || {};
      const w = c.forecast?.water || {};
      const popDelta = c.population - c.initialPopulation;
      const gDelta = g.net ?? 0;
      return `<button class="city-card ${cls}" data-focus="${esc(c.entityId)}">
        <span class="city-card-head"><b>${esc(c.name)}</b><i class="tag ${cls}">${esc(c.status === "abandoned" ? "城市废弃" : c.status === "declining" ? "城市衰败" : (c.crisisName || "正常"))}</i></span>
        <small>人口 ${TW.num(c.population)} <em class="${popDelta < 0 ? "down" : popDelta > 0 ? "up" : ""}">${popDelta > 0 ? "+" : ""}${TW.num(popDelta)}</em> · 稳定 ${TW.pct(c.stabilityBp, 0)}</small>
        <small>粮 ${TW.num(g.current)}（净 ${gDelta > 0 ? "+" : ""}${TW.num(gDelta)}/日 · ${esc(g.risk || "—")}）　水 ${TW.num(w.current)}（${esc(w.risk || "—")}）</small>
        <small>产/耗（粮） ${TW.num(g.dailyProduction)} / ${TW.num(g.dailyConsumption)}${c.unmetGrain ? ` · 缺粮 ${c.unmetGrain}` : ""}${c.unmetWater ? ` · 缺水 ${c.unmetWater}` : ""}</small>
      </button>`;
    })}</div>`;
  };

  function feed() {
    const groups = TW.groupEvents(S.events.filter(e => TW.major(e) || e.kind === "ResourceChanged"));
    const majorGroups = groups.filter(g => g.items.some(TW.major));
    const ordered = majorGroups.concat(groups.filter(g => !majorGroups.includes(g)));
    const shown = S.feedExpanded ? ordered.slice(0, 60) : ordered.slice(0, 8);
    const body = list(shown, g => {
      const key = g.items[0].seq;
      const open = !!S.feedOpen[key];
      const latest = g.items.at(-1);
      return `<div class="feed-group">
        <button class="entry" data-feed="${key}">
          <small>第 ${g.tick} 日　·　${esc(TW.kinds[g.kind] || g.kind)}${g.items.length > 1 ? ` ×${g.items.length}` : ""}</small>
          ${TW.summaryOf(latest)}
          ${g.items.length > 1 ? `<em class="feed-toggle">${open ? "收起原始记录" : `展开 ${g.items.length} 条原始记录`}</em>` : ""}
        </button>
        ${open ? `<div class="feed-raw">${list([...g.items].reverse(), TW.entry)}</div>` : ""}
      </div>`;
    });
    const more = ordered.length > shown.length
      ? `<button class="link" data-action="feed-more">${S.feedExpanded ? "收起较早动态" : `展开更多动态（共 ${ordered.length} 组）`}</button>` : "";
    return body + more || `<p>尚无历史事件。推进 1 日后，在这里查看王国的首次结算。</p>`;
  }

  TW.home = function home() {
    const env = S.data.environment || {};
    const cities = S.data.cities || [];
    const season = TW.seasons[env.season] || env.season || "—";
    const crisisCities = cities.filter(c => c.crisisLevel > 0 || c.status !== "active");
    const motes = list(Array.from({ length: 12 }, () => `<span class="mote"></span>`), x => x);
    return `<section class="scene world">
      <div class="plane">
        <div class="ambient stars" aria-hidden="true"></div>
        <div class="ambient motes" aria-hidden="true">${motes}</div>
        <div class="ambient river" aria-hidden="true"></div>
        ${TW.markers(false)}
      </div>
      ${S.tickChanged ? `<div class="time-sweep" aria-hidden="true"></div>` : ""}
      <div class="title">
        <label>✦　THE WORLD　 /　V2.2</label>
        <h1>${esc(S.data.world.name)}</h1>
        <p>${esc(TW.ofKind("nation")[0]?.attrs?.description || "")}</p>
        <div class="env-strip">
          <span class="amber">${esc(season)}季 · 第 ${env.dayIndex ?? S.data.world.tickNo} 日</span>
          <span class="amber">天气 ${esc(env.weather || "未记录")}　旱情 ${TW.pct(env.droughtBp || 0, 0)}　降雨 ${TW.pct(env.rainfallBp || 0, 0)}</span>
          ${S.data.world.status === "ended" ? `<span class="amber danger-tag">文明已终结</span>` : ""}
        </div>
        ${crisisCities.length ? `<p class="warn">危机中的城市　${list(crisisCities, c => `<button class="link warn-link" data-focus="${esc(c.entityId)}">${esc(c.name)}（${esc(c.crisisName || "异常")}）</button>`)}</p>` : `<p class="live">当前所有城市运转正常</p>`}
      </div>
      <div class="world-digest"><small>世界状态摘要　/　依据当前数据</small><p>${esc(TW.stateSummary())}</p></div>
      <div class="horizon"><small>王国势力　 /　场景与位置为示意</small>${TW.factions()}</div>
      <a class="explore" href="#map">探索地图　↗</a>
    </section>
    <aside><h2>城市生活状态<a href="#map">地图 ↗</a></h2>
      ${TW.cityBoard()}
      <h2>世界动态<a href="#timeline">全部 ↗</a></h2>
      <div class="stream">${feed()}</div>
      <h2>关键人物<a href="#characters">关系网 ↗</a></h2>
      ${list(S.people, p => {
        const active = TW.activeActionsOf(p.entity.id)[0];
        const action = S.events.find(e => e.actorId === p.entity.id && TW.major(e));
        const goal = (p.goals || []).find(g => g.status === "active");
        const loc = p.state?.locationId || p.entity.locationId;
        return `<button class="actor" data-person="${esc(p.entity.id)}">${TW.avatar(p.entity.id)}
          <span>${TW.nameOf(p.entity.id)}　<small>${esc(p.profile.role)} · ${TW.nameOf(loc)}${p.state?.status === "displaced" ? " · 流离失所" : ""}</small>
          <em>${active ? `进行中：${esc(TW.actions[active.kind] || active.kind)} ${active.progressBp}%` : (action ? TW.summaryOf(action) : "目标 · " + esc(goal?.description || "未记录"))}</em>
          <em>${p.state?.lastFailureReason ? `上次受阻：${esc(TW.reasons[p.state.lastFailureReason] || p.state.lastFailureReason)}` : `策略 · ${esc(p.state?.strategy || "观望")}`}</em></span></button>`;
      })}
    </aside>`;
  };

  TW.factions = function factions() {
    return `<div class="factions">${list(TW.ofKind("faction"), (f, i) =>
      `<button data-focus="${esc(f.id)}"><b>${["✧", "◇", "♜", "♛"][i % 4]}</b>${TW.nameOf(f.id)}</button>`)}</div>`;
  };

  // 时间过渡是一次性动画，由 update() 检测到 tick 变化后触发。
  TW.flashTime = function flashTime() {
    const el = $(".time-sweep");
    if (el) { el.classList.add("run"); setTimeout(() => el.classList.remove("run"), 1400); }
  };
})();
