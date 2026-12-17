(function () {
  "use strict";
  const TW = window.TW, S = TW.S, $ = TW.$, esc = TW.esc, list = TW.list, api = TW.api;

  const pages = {
    world: "世界概览", map: "世界地图", settlement: "城市观察",
    characters: "人物社会", chronicle: "世界编年", simulation: "世界控制台"
  };
  const aliases = {
    timeline: "chronicle", society: "characters", home: "world", atlas: "map", console: "simulation", intervene: "simulation"
  };
  const icons = {
    world: "M12 2a10 10 0 1 0 .01 0 M2 12h20 M12 2q-10 10 0 20q10-10 0-20",
    map: "M2 5l7-3 6 3 7-3v17l-7 3-6-3-7 3z M9 2v17M15 5v17",
    settlement: "M3 21V10l3 2V7l3 2V4h6v5l3-2v5l3-2v11z M9 21v-5h6v5 M10 9h4",
    characters: "M10 4a4 4 0 1 0 .1 0 M2 21q0-12 16 0z M17 5q6 3 0 7 M18 15q4 1 4 6",
    chronicle: "M3 11a9 9 0 1 1 2 7 M3 5v6h6 M12 7v6l4 2",
    simulation: "M2 6h6m4 0h10 M2 17h11m4 0h5 M10 4a2 2 0 1 0 .1 0M15 15a2 2 0 1 0 .1 0"
  };

  function renderHeader() {
    const nav = $("#nav");
    if (nav) {
      nav.innerHTML = list(Object.keys(pages), key =>
        `<a class="${key === S.route ? "active" : ""}" href="#${key}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><path d="${icons[key]}"/></svg><span>${pages[key]}</span></a>`);
    }
    const chip = $("#headDay");
    if (chip) {
      if (S.data) {
        const t = TW.timeInfo();
        chip.innerHTML = `<small>${t.season}季 · 第 ${t.year} 年</small><b>第 ${S.data.world.tickNo} 日</b>`;
      } else chip.innerHTML = `<small>未连接</small><b>—</b>`;
    }
  }

  function renderTimebar() {
    const host = $("#timebar");
    if (!host) return;
    if (!S.data) { host.innerHTML = `<div class="tb-empty">等待世界数据…</div>`; return; }
    const t = TW.timeInfo();
    const day = S.data.world.tickNo;
    const disabled = S.busy || S.playing ? "disabled" : "";
    const from = Math.max(0, day - 11);
    const eventsByDay = {};
    for (const e of S.events) {
      if (e.tickNo < from) break;
      if (TW.major(e)) (eventsByDay[e.tickNo] = eventsByDay[e.tickNo] || []).push(e);
    }
    const days = [];
    for (let d = from; d <= day; d++) days.push(d);
    const segs = TW.seasonOrder.map(k => `<span class="season-seg ${k === t.seasonKey ? "on" : ""}">${TW.seasons[k]}</span>`).join("");
    const marker = (t.dayOfYear / t.yearLength * 100).toFixed(1);
    host.innerHTML = `<div class="tb-clock">
        <span class="pulse-dot ${S.playing ? "live" : S.busy ? "busy" : ""}"></span>
        <div class="tb-date"><b>第 ${day} 日</b><small>${t.season}季 · ${esc(t.weather)} · 第 ${t.year} 年</small></div>
      </div>
      <div class="tb-play">
        <button class="play-btn ${S.playing ? "on" : ""}" data-action="play" title="${S.playing ? "暂停自动推进" : "开始自动推进（逐日调用单步 API）"}" aria-label="播放或暂停">${S.playing ? "Ⅱ" : "▶"}</button>
        <select id="speed" aria-label="自动推进速度" title="自动推进速度：1× 每次结算后等待 4 秒">${[1, 2, 4].map(n => `<option value="${n}" ${n === S.speed ? "selected" : ""}>${n}×</option>`).join("")}</select>
      </div>
      <div class="tb-track">
        <div class="season-line" title="一年四季 · 当前处于 ${t.season}季第 ${t.seasonDay} 日（按 ${t.yearLength} 日/年）">
          <span class="season-segs">${segs}</span>
          <i class="season-marker" data-x="${marker}"></i>
        </div>
        <div class="day-line" title="最近 12 日 · 金点表示当日有重大事件">
          ${days.map(d => {
            const n = (eventsByDay[d] || []).length;
            return `<button class="day-dot ${d === day ? "cur" : ""} ${n ? "has" : ""}" data-day="${d}" title="第 ${d} 日${n ? ` · ${n} 条重大事件` : ""}"><i></i><span>${d}</span></button>`;
          }).join("")}
        </div>
      </div>
      <div class="tb-step">
        <button class="btn-ghost" data-action="step" ${disabled}>＋1 日</button>
        <button class="btn-ghost" data-action="batch" ${disabled}>快进 30 日</button>
      </div>
      ${S.busy ? `<div class="tb-busy" aria-hidden="true"></div>` : ""}`;
    TW.decorate();
  }
  TW.renderTimebar = renderTimebar;

  function renderRail() {
    const host = $("#railHost");
    if (!host) return;
    host.innerHTML = (S.data && S.route !== "simulation") ? TW.deltaRailHtml() : "";
    if (host.innerHTML) TW.decorate();
  }

  function flashTick() {
    const ids = new Set(S.recentMajor || []);
    TW.$$(".m-city").forEach(el => {
      if (ids.has(el.dataset.citySelect)) el.classList.add("flash");
    });
    setTimeout(() => TW.$$(".m-city.flash").forEach(el => el.classList.remove("flash")), 6500);
    S.recentMajor = [];
  }

  TW.render = function render() {
    renderPage();
    if (S.route === "map" && S._pendingFocus && TW._mapBase) {
      const id = S._pendingFocus;
      S._pendingFocus = null;
      TW.focusMapOn(id);
    }
  };

  function renderPage() {
    const raw = (location.hash || "#world").slice(1);
    const route = aliases[raw] || raw;
    S.route = Object.prototype.hasOwnProperty.call(pages, route) ? route : "world";
    renderHeader();
    const main = $("#main");
    if (!main) return;
    if (!S.data) {
      main.innerHTML = `<section class="empty-hero">
        <div class="eh-emblem"><svg viewBox="0 0 48 48" width="64" fill="none" stroke="currentColor"><circle cx="24" cy="24" r="16"/><ellipse cx="24" cy="24" rx="24" ry="7" transform="rotate(-36 24 24)"/><path fill="currentColor" d="M24 3l3 17 11 4-11 3-3 17-3-17-11-3 11-4z"/></svg></div>
        <span class="eyebrow">THE WORLD · V2.3</span>
        <h1>灰烬王国</h1>
        <p>${S.missing ? "这个世界尚未被创造。创建灰烬王国，开始一次可被观察的世界模拟。" : "正在载入世界数据…"}</p>
        ${S.missing ? `<button class="btn-primary" data-action="create">创建灰烬王国</button>` : `<div class="loading-bar"><i></i></div>`}
        ${S.missing ? "" : `<button class="btn-ghost" data-action="refresh">重新连接</button>`}
      </section>`;
      renderTimebar();
      renderRail();
      return;
    }
    const freshTick = S.tickChanged;
    const html = ({
      world: TW.home, map: TW.mapView, settlement: TW.settlementView,
      characters: TW.society, chronicle: TW.chronicle, simulation: TW.consoleView
    })[S.route]();
    main.innerHTML = html;
    TW.decorate();
    renderTimebar();
    renderRail();
    if (S.route === "world" || S.route === "map") TW.layoutMap();
    if (S.route === "map") {
      TW.bindAtlas();
      if (S.resetDock) {
        const dock = $(".atlas-dock");
        if (dock) dock.scrollTop = 0;
        S.resetDock = false;
      }
    }
    if (S.route === "characters") TW.loadPerson(S.person);
    if (S.route === "simulation") TW.bindForm();
    if (S.route === "chronicle" && S.scrollChron) {
      const sel = $(".chron-card.on");
      const listEl = $(".chron-list");
      if (sel && listEl) listEl.scrollTop = Math.max(0, sel.offsetTop - 96);
      S.scrollChron = false;
    }
    if (freshTick) {
      flashTick();
      S.tickChanged = false;
    }
  }
  async function doAction(action, el) {
    switch (action) {
      case "refresh": TW.update(); break;
      case "create":
        TW.update(async () => {
          try { await api("/api/v2/worlds", { key: "ash-kingdom" }); }
          catch (err) { if (!/已存在|world_exists/.test(err.message)) throw err; }
        });
        break;
      case "step": TW.run(1); break;
      case "batch": TW.run(30); break;
      case "play":
        S.playing = !S.playing;
        clearTimeout(S.timer);
        S.timer = null;
        renderTimebar();
        if (S.playing) TW.run(1);
        else TW.notify("已暂停自动推进（已经发出的请求仍会完成）");
        break;
      case "dismiss-delta":
        S.deltaDismissed = true;
        renderRail();
        break;
      case "close-quick":
        S.overviewCity = "";
        TW.preserve(TW.render);
        break;
      case "clear-rel":
        S.relSelected = "";
        TW.preserve(TW.render);
        break;
      case "atlas-back":
        S.atlasEvent = 0;
        S.resetDock = true;
        TW.preserve(TW.render);
        break;
      default: break;
    }
  }

  function goPage(page) {
    if (S.route === page) TW.preserve(TW.render);
    else if (location.hash === "#" + page) TW.preserve(TW.render);
    else location.hash = page;
  }
  TW.go = goPage;

  document.addEventListener("click", e => {
    const t = e.target;
    if (!(t instanceof Element)) return;

    const actionEl = t.closest("[data-action]");
    if (actionEl) { doAction(actionEl.dataset.action, actionEl); return; }

    const ruleEl = t.closest("[data-rule]");
    if (ruleEl) {
      const r = S.rules.find(x => x.id === ruleEl.dataset.rule);
      if (!r) return;
      TW.update(async () => {
        await api(`rules/${encodeURIComponent(r.id)}`, { enabled: !r.enabled }, "PUT");
        return `${TW.policies[r.opcode]?.name || r.opcode}${r.enabled ? "已停用" : "已启用"}`;
      });
      return;
    }

    const layerEl = t.closest("[data-layer]");
    if (layerEl) {
      const key = layerEl.dataset.layer;
      S.layers[key] = !S.layers[key];
      TW.preserve(TW.render);
      return;
    }

    const zoomEl = t.closest("[data-zoom]");
    if (zoomEl) {
      const v = zoomEl.dataset.zoom;
      if (v === "reset") TW.zoom(0);
      else TW.zoom(v === "in" ? 1.3 : 1 / 1.3);
      return;
    }

    const gotoEl = t.closest("[data-goto]");
    if (gotoEl) {
      const page = gotoEl.dataset.goto;
      if (page === "map" && gotoEl.dataset.mapFocus) {
        S.atlasSel = gotoEl.dataset.mapFocus;
        S.atlasEvent = 0;
        S.resetDock = true;
        S.camera.z = 2.0; S.camera.x = 0; S.camera.y = 0;
        S._pendingFocus = gotoEl.dataset.mapFocus;
      }
      if (page === "characters" && gotoEl.dataset.person) { S.person = gotoEl.dataset.person; S.relSelected = ""; }
      if (page === "chronicle" && gotoEl.dataset.city) { Object.assign(S.chron, { mode: "major", char: "", city: gotoEl.dataset.city, kind: "", q: "", page: 0, day: "" }); }
      goPage(page);
      return;
    }

    const cityOpen = t.closest("[data-city-open]");
    if (cityOpen) {
      S.settlement = cityOpen.dataset.cityOpen;
      S.overviewCity = "";
      goPage("settlement");
      return;
    }

    const citySel = t.closest("[data-city-select]");
    if (citySel) {
      const id = citySel.dataset.citySelect;
      if (S.route === "map") {
        S.atlasSel = id; S.atlasEvent = 0; S.resetDock = true;
        TW.preserve(TW.render);
      } else {
        S.overviewCity = S.overviewCity === id ? "" : id;
        TW.preserve(TW.render);
      }
      return;
    }

    const facSel = t.closest("[data-faction-select]");
    if (facSel) {
      S.atlasSel = facSel.dataset.factionSelect;
      S.atlasEvent = 0;
      S.resetDock = true;
      if (S.route === "map") TW.preserve(TW.render);
      else { S.camera.z = 1.6; S.camera.x = 0; S.camera.y = 0; S._pendingFocus = S.atlasSel; goPage("map"); }
      return;
    }

    const facNode = t.closest("[data-faction-node]");
    if (facNode) {
      S.atlasSel = facNode.dataset.factionNode;
      S.atlasEvent = 0;
      S.resetDock = true;
      S.camera.z = 1.6; S.camera.x = 0; S.camera.y = 0;
      S._pendingFocus = S.atlasSel;
      goPage("map");
      return;
    }

    const tabEl = t.closest("[data-person-tab]");
    if (tabEl) {
      S.personTab = tabEl.dataset.personTab;
      TW.preserve(TW.render);
      return;
    }

    const personEl = t.closest("[data-person]");
    if (personEl) {
      S.person = personEl.dataset.person;
      S.relSelected = "";
      S.personTab = S.personTab || "overview";
      goPage("characters");
      return;
    }

    const relEl = t.closest("[data-rel-select]");
    if (relEl) {
      const id = relEl.dataset.relSelect;
      S.relSelected = S.relSelected === id ? "" : id;
      TW.preserve(TW.render);
      return;
    }

    const mapEvent = t.closest("[data-map-event]");
    if (mapEvent) {
      const seq = Number(mapEvent.dataset.mapEvent);
      S.atlasEvent = seq;
      S.selected = seq;
      S.resetDock = true;
      S._pendingFocus = null;
      goPage("map");
      return;
    }

    const chronMode = t.closest("[data-chron-mode]");
    if (chronMode) {
      S.chron.mode = chronMode.dataset.chronMode; S.chron.page = 0; S.selected = 0;
      TW.preserve(TW.render);
      return;
    }
    const chronPage = t.closest("[data-chron-page]");
    if (chronPage) {
      S.chron.page = Number(chronPage.dataset.chronPage); S.selected = 0;
      const listEl = $(".chron-list"); if (listEl) listEl.scrollTop = 0;
      TW.preserve(TW.render);
      return;
    }
    if (t.closest("[data-chron-reset]")) {
      Object.assign(S.chron, { mode: "major", char: "", city: "", kind: "", q: "", page: 0, day: "" });
      TW.preserve(TW.render);
      return;
    }
    if (t.closest("[data-chron-day-clear]")) {
      S.chron.day = ""; S.chron.page = 0;
      TW.preserve(TW.render);
      return;
    }
    const dayEl = t.closest("[data-day]");
    if (dayEl) {
      const day = Number(dayEl.dataset.day);
      const ev = S.events.find(x => x.tickNo === day && TW.major(x)) || S.events.find(x => x.tickNo === day);
      if (!ev) { TW.notify(`第 ${day} 日没有事件记录`); return; }
      if (!TW.major(ev)) { S.chron.mode = "all"; }
      S.selected = ev.seq;
      S.chron.day = "";
      S.chron.page = 0;
      S.scrollChron = true;
      goPage("chronicle");
      return;
    }

    const deltaRel = t.closest("[data-delta-rel]");
    if (deltaRel) {
      const [srcId, dstId, kind] = deltaRel.dataset.deltaRel.split("|");
      const rel = S.relations.find(r => r.srcId === srcId && r.dstId === dstId && r.kind === kind) ||
        S.relations.find(r => ((r.srcId === srcId && r.dstId === dstId) || (r.srcId === dstId && r.dstId === srcId)) && r.kind === kind);
      S.person = srcId;
      S.relSelected = rel ? rel.id : "";
      S.personTab = "relations";
      goPage("characters");
      return;
    }

    const eventEl = t.closest("[data-event]");
    if (eventEl) {
      const seq = Number(eventEl.dataset.event);
      if (!seq) return;
      if (S.route === "map" && !eventEl.dataset.eventGo) {
        S.atlasEvent = seq;
        S.resetDock = true;
        TW.preserve(TW.render);
      } else {
        const fromCard = eventEl.classList.contains("chron-card");
        S.selected = seq;
        S.scrollChron = true;
        // 从因果链/详情/跨页直接跳到某个事件：清掉会把它藏起来的筛选，保证跳转必达
        if (!fromCard) {
          const ev = TW.bySeq(seq);
          S.chron.day = "";
          S.chron.page = 0;
          if (!TW.chronHas || !TW.chronHas(seq)) {
            const f = S.chron;
            f.char = ""; f.city = ""; f.kind = ""; f.q = "";
            if (ev) {
              const modeOk = f.mode === "ledger" ? ev.class === "Ledger" : f.mode === "major" ? TW.major(ev) : ev.class !== "Ledger";
              if (!modeOk) f.mode = ev.class === "Ledger" ? "ledger" : (TW.major(ev) ? "major" : "all");
            }
          }
        }
        goPage("chronicle");
      }
      return;
    }
  });

  document.addEventListener("change", e => {
    const el = e.target;
    if (el.id === "speed") {
      S.speed = Number(el.value);
      if (S.playing && !S.busy) TW.schedule();
      return;
    }
    if (["eventChar", "eventCity", "eventKind"].includes(el.name)) {
      S.chron[el.name === "eventChar" ? "char" : el.name === "eventCity" ? "city" : "kind"] = el.value;
      S.chron.page = 0; S.selected = 0;
      TW.preserve(TW.render);
    }
  });

  let searchTimer;
  document.addEventListener("input", e => {
    if (e.target.name !== "eventQuery") return;
    const value = e.target.value;
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      S.chron.q = value;
      S.chron.page = 0; S.selected = 0;
      TW.preserve(TW.render);
    }, 200);
  });

  window.addEventListener("keydown", e => {
    if (e.key === "Escape") {
      if ($(".quick-card")) { S.overviewCity = ""; TW.preserve(TW.render); }
      else if (S.relSelected) { S.relSelected = ""; TW.preserve(TW.render); }
    }
  });

  window.addEventListener("hashchange", TW.render);
  window.addEventListener("resize", () => {
    if (S.route === "world" || S.route === "map") TW.layoutMap();
  });
  window.addEventListener("pagehide", () => TW.stopAuto());

  renderHeader();
  TW.render();
  TW.update();
})();
