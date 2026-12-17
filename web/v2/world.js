(function () {
  "use strict";
  const TW = window.TW, S = TW.S, esc = TW.esc, list = TW.list;

  function compassHtml() {
    return `<div class="compass" aria-hidden="true">
      <svg viewBox="0 0 100 100">
        <circle cx="50" cy="50" r="36" fill="none" stroke="currentColor" stroke-width=".8" opacity=".5"/>
        <circle cx="50" cy="50" r="28" fill="none" stroke="currentColor" stroke-width=".5" opacity=".35"/>
        <path d="M50 10 L56 46 L50 50 L44 46 Z" fill="currentColor" opacity=".85"/>
        <path d="M50 90 L56 54 L50 50 L44 54 Z" fill="currentColor" opacity=".35"/>
        <path d="M90 50 L54 56 L50 50 L54 44 Z" fill="currentColor" opacity=".45"/>
        <path d="M10 50 L46 56 L50 50 L46 44 Z" fill="currentColor" opacity=".45"/>
        <text x="50" y="24" text-anchor="middle">N</text>
      </svg>
    </div>`;
  }

  function crisisPanel() {
    const cities = (S.data.cities || []).filter(c => c.crisisLevel > 0 || c.status !== "active");
    if (!cities.length) {
      return `<div class="calm-note"><i>✦</i><span>三座城市目前运转平稳，暂无危机记录。</span></div>`;
    }
    return `<div class="crisis-list">${cities.map(c => {
      const tone = TW.cityTone(c.entityId);
      const g = c.forecast?.grain || {};
      const label = c.status === "abandoned" ? "城市废弃" : c.status === "declining" ? "衰败中" : (c.crisisName || "危机");
      return `<button class="crisis-item tone-${tone}" data-city-open="${esc(c.entityId)}">
        <span class="ci-icon">⚠</span>
        <span class="ci-body"><b>${esc(c.name)} · ${esc(label)}</b><small>人口 ${TW.num(c.population)} · 粮 ${TW.num(g.current ?? "—")} 石</small></span>
        <span class="ci-arrow">→</span>
      </button>`;
    }).join("")}</div>`;
  }

  function majorEvents() {
    const rows = S.events.filter(TW.major).slice(0, 3);
    if (!rows.length) return `<p class="muted">尚无重大事件。推进时间后，王国的大事会记录在这里。</p>`;
    return `<div class="obs-events">${rows.map(e => {
      const cat = TW.eventCategory(e.kind);
      return `<button class="obs-event" data-event="${e.seq}">
        <span class="oe-thumb ${TW.eventArt(e.kind)}"><i>${TW.catGlyph[cat]}</i></span>
        <span class="oe-body">
          <small>第 ${e.tickNo} 日 · ${esc(TW.kinds[e.kind] || e.kind)}</small>
          <b>${esc(e.summary || "")}</b>
        </span>
      </button>`;
    }).join("")}</div>`;
  }

  function peoplePanel() {
    return `<div class="obs-people">${S.people.map(p => {
      const pid = p.entity.id;
      const active = TW.activeActionsOf(pid)[0];
      const lastEvent = S.events.find(e => e.actorId === pid && TW.major(e));
      const loc = p.state?.locationId || p.entity.locationId;
      const line = active
        ? `<span class="live-line">进行中 · ${esc(TW.actions[active.kind] || active.kind)} ${active.progressBp}%</span>`
        : lastEvent
          ? `<span>${esc(lastEvent.summary || "")}</span>`
          : `<span class="muted">暂无新行动</span>`;
      return `<button class="obs-person" data-person="${esc(pid)}">
        ${TW.portrait(pid)}
        <span class="op-body">
          <span class="op-top"><b>${esc(p.entity.name)}</b><small>${esc(p.profile.role)} · ${esc(TW.rawName(loc))}</small></span>
          <span class="op-line">${line}</span>
        </span>
      </button>`;
    }).join("")}</div>`;
  }

  TW.home = function home() {
    const w = S.data.world;
    const nation = TW.ofKind("nation")[0];
    const t = TW.timeInfo();
    const tactics = TW.ofKind("faction");
    return `<section class="page world-page">
      <div class="stage">
        ${TW.mapHtml("overview")}
        <aside class="hud-left glass">
          <div class="eyebrow"><span class="ey-dot"></span>THE WORLD · 世界概览</div>
          <h1 class="world-name">${esc(w.name)}</h1>
          <p class="world-era">灰烬纪元 · 连续旱灾的第三年</p>
          <p class="world-desc">${esc(nation?.attrs?.description || "")}。在旱情与资源的夹缝里，三座城市与四方势力仍在挣扎求存。</p>
          <div class="env-grid">
            <div class="env-cell"><small>纪年</small><b>第 ${t.year} 年 · ${t.season}季</b></div>
            <div class="env-cell"><small>世界日</small><b>第 ${t.tick} 日</b></div>
            <div class="env-cell"><small>天候</small><b>${esc(t.weather)}</b></div>
          </div>
          <div class="env-meters">
            <div class="env-meter"><span><small>旱情</small><b>${TW.pct(t.droughtBp, 0)}</b></span><i class="meter gold"><u data-v="${TW.clamp(t.droughtBp / 100, 0, 100).toFixed(0)}"></u></i></div>
            <div class="env-meter"><span><small>降雨</small><b>${TW.pct(t.rainfallBp, 0)}</b></span><i class="meter cyan"><u data-v="${TW.clamp(t.rainfallBp / 100, 0, 100).toFixed(0)}"></u></i></div>
          </div>
          <div class="faction-chips">
            <small>王国势力 · 地图色块为示意范围</small>
            <div>${tactics.map(f => `<button class="f-chip" data-faction-select="${esc(f.id)}" data-color="${TW.factionColor(f.id)}"><i>${TW.factionGlyph[f.id] || "✦"}</i>${esc(f.name)}</button>`).join("")}</div>
          </div>
          <div class="hud-links">
            <button class="btn-primary" data-goto="map">探索世界地图 →</button>
            <button class="btn-ghost" data-city-open="${esc(TW.capital)}">进入城市观察</button>
          </div>
        </aside>

        <aside class="hud-right glass">
          <header class="panel-head"><span>世界观察</span><i class="live-dot" title="随每次结算实时刷新"></i></header>
          <section class="obs-sec">
            <h4>当前危机</h4>
            ${crisisPanel()}
          </section>
          <section class="obs-sec">
            <h4>重大事件 <button class="link more" data-goto="chronicle">编年史 →</button></h4>
            ${majorEvents()}
          </section>
          <section class="obs-sec">
            <h4>人物动态 <button class="link more" data-goto="characters">关系网 →</button></h4>
            ${peoplePanel()}
          </section>
          <section class="obs-sec digest">
            <h4>世界摘要</h4>
            <p>${esc(TW.overviewDigest())}</p>
          </section>
        </aside>

        ${S.overviewCity ? TW.cityQuick(S.overviewCity) : ""}
        ${compassHtml()}
        <div class="map-hint"><span>◈ 示意世界地图</span>点击城市查看近况，点击人物查看其动向</div>
      </div>
    </section>`;
  };
})();
