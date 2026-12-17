(function () {
  "use strict";
  const TW = window.TW, S = TW.S, esc = TW.esc, list = TW.list;

  function vitalCard(label, value, unit, extra, bar) {
    return `<div class="vc">
      <small>${esc(label)}</small>
      <b>${value}${unit ? `<em>${esc(unit)}</em>` : ""}</b>
      ${bar !== undefined ? `<span class="vc-bar"><i data-v="${TW.clamp(bar, 0, 100).toFixed(0)}"></i></span>` : ""}
      ${extra ? `<small class="vc-extra">${extra}</small>` : ""}
    </div>`;
  }

  function vitals(id) {
    const c = TW.cityOf(id);
    if (!c) return "";
    const g = c.forecast?.grain || {}, w = c.forecast?.water || {}, ch = c.forecast?.charcoal || {};
    const popDelta = c.population - c.initialPopulation;
    const grain = c.stocks.find(s => s.resourceKey === "grain");
    const water = c.stocks.find(s => s.resourceKey === "water");
    const charcoal = c.stocks.find(s => s.resourceKey === "charcoal");
    const days = f => f.daysLeft === null || f.daysLeft === undefined ? (f.net >= 0 ? "可长期覆盖" : "") : `净 ${f.net > 0 ? "+" : ""}${f.net}/日 · 约剩 ${f.daysLeft} 日`;
    return [
      vitalCard("人口", TW.num(c.population), "人", `<em class="${popDelta < 0 ? "neg" : popDelta > 0 ? "pos" : ""}">${popDelta > 0 ? "+" : ""}${TW.num(popDelta)}</em> 较立国`, undefined),
      vitalCard("稳定度", TW.pct(c.stabilityBp, 0), "", `秩序 ${TW.pct(c.orderBp, 0)} · 生产率 ${TW.pct(c.productivityBp, 0)}`, c.stabilityBp / 100),
      vitalCard("粮食储备", TW.num(g.current ?? grain?.amount ?? 0), grain?.unit || "石", esc(days(g)), (g.current || 0) / TW.capacity("grain") * 100),
      vitalCard("水源", TW.num(w.current ?? water?.amount ?? 0), water?.unit || "桶", esc(days(w)), (w.current || 0) / TW.capacity("water") * 100),
      vitalCard("木炭", TW.num(ch.current ?? charcoal?.amount ?? 0), charcoal?.unit || "车", `产 ${TW.num(ch.dailyProduction)} / 耗 ${TW.num(ch.dailyConsumption)}`, (ch.current || 0) / TW.capacity("charcoal") * 100)
    ].join("");
  }

  function citySwitch() {
    return `<div class="city-switch">${TW.ofKind("city").map(c => {
      const tone = TW.cityTone(c.id);
      const active = c.id === S.settlement;
      const label = (TW.cityOf(c.id)?.status === "abandoned") ? "废弃" : (TW.cityOf(c.id)?.crisisLevel > 0 ? (TW.cityOf(c.id).crisisName || "危机") : "安宁");
      return `<button class="${active ? "on" : ""} tone-${tone}" data-city-open="${esc(c.id)}">
        <i></i><span><b>${esc(c.name)}</b><small>${esc(label)}</small></span>
      </button>`;
    }).join("")}</div>`;
  }

  TW.settlementView = function settlementView() {
    const id = S.settlement || TW.capital;
    const c = TW.cityOf(id);
    const ent = TW.entityOf(id);
    if (!c) return `<section class="page settlement-page"><article class="empty"><h1>城市观察</h1><p>暂无城市数据。</p></article></section>`;
    const nation = ent?.locationId ? TW.rawName(ent.locationId) : TW.rawName(S.data.world.name);
    const ruler = S.relations.find(r => r.kind === "统治" && r.dstId === id);
    const t = TW.timeInfo();

    const allEvents = S.events.filter(e => TW.major(e) && (
      TW.eventTarget(e) === id || e.payload?.entityId === id || e.payload?.from === id || e.payload?.to === id || e.locationId === id
    )).slice(0, 10);

    const active = (S.data.activeActions || []).filter(a => a.targetId === id || TW.residentsOf(id).some(p => p.entity.id === a.actorId));

    return `<section class="page settlement-page">
      <div class="set-hero ${TW.sceneClass(id)}">
        <div class="hero-shade"></div>
        <div class="set-top">
          <div class="crumb"><span>灰烬王国</span><i>/</i><span>城市观察</span><i>/</i><b>${esc(c.name)}</b></div>
          ${citySwitch()}
        </div>
        <div class="set-title">
          <small>${esc(nation)} · ${esc(ent?.attrs?.role || c.role || "城市")}${ruler ? ` · ${esc(TW.rawName(ruler.srcId))}治下` : ""} · ${t.season}季第 ${t.tick} 日</small>
          <h1>${esc(c.name)} ${TW.cityTag(id)}</h1>
          <p>${esc(TW.cityIntro[id] || "")}</p>
        </div>
        <div class="vital-strip glass">${vitals(id)}</div>
      </div>
      <aside class="set-dock glass" data-scroll="settlement">
        <div class="dock-crisis">${TW.cityCrisisHtml(id)}</div>
        <h4>资源储备与供需预测</h4>
        ${TW.reserveRows(id)}
        ${active.length ? `<h4>正在进行的行动</h4><div class="active-list">${active.map(a => `<div class="active-row">
          <button class="link" data-person="${esc(a.actorId)}">${TW.nameOf(a.actorId)}</button>
          <span>${esc(TW.actions[a.kind] || a.kind)}</span>
          <span class="mini-progress"><i data-v="${a.progressBp}"></i></span>
          <small>${a.progressBp}% · 截止第 ${a.dueTick} 日</small>
        </div>`).join("")}</div>` : ""}
        <h4>市场与贸易</h4>
        ${TW.marketBlockHtml(id)}
        <h4>城中人物</h4>
        ${TW.cityPeopleHtml(id, 12)}
        <h4>最近事件</h4>
        <div class="mini-list">${allEvents.map(e => TW.miniEvent(e)).join("") || `<p class="muted">尚无与 ${esc(c.name)} 相关的重大事件。</p>`}</div>
      </aside>
    </section>`;
  };
})();
