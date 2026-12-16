(function () {
  "use strict";
  const TW = window.TW, S = TW.S, $ = TW.$, esc = TW.esc, list = TW.list, api = TW.api;

  const pages = { world: "世界全景", map: "世界地图", characters: "人物与社会", timeline: "世界演变", simulation: "世界控制台" };
  const icons = [
    "M12 2a10 10 0 1 0 .01 0 M2 12h20 M12 2q-10 10 0 20q10-10 0-20",
    "M2 5l7-3 6 3 7-3v17l-7 3-6-3-7 3z M9 2v17M15 5v17",
    "M10 4a4 4 0 1 0 .1 0 M2 21q0-12 16 0z M17 5q6 3 0 7 M18 15q4 1 4 6",
    "M3 11a9 9 0 1 1 2 7 M3 5v6h6 M12 7v6l4 2",
    "M2 6h6m4 0h10 M2 17h11m4 0h5 M10 4a2 2 0 1 0 .1 0M15 15a2 2 0 1 0 .1 0"
  ];

  TW.controls = function controls() {
    const footer = $("footer");
    if (!footer || !S.data) return;
    const day = S.data.world.tickNo;
    const disabled = S.busy || S.playing ? "disabled" : "";
    footer.innerHTML = `<div class="date"><small class="${S.playing ? "live" : ""}">●　${S.busy ? "同步中" : S.playing ? "自动推进中（逐日调用单步 API）" : "已暂停"}</small>第 ${day} 日</div>
      <button class="play" data-action="play" title="${S.playing ? "暂停自动推进" : "开始或恢复自动推进"}" ${S.busy && !S.playing ? "disabled" : ""}>${S.playing ? "Ⅱ" : "▶"}</button>
      <select id="speed" aria-label="自动推进速度" title="1× 每次结算后等待 4 秒">${list([1, 2, 4], n => `<option value="${n}" ${n === S.speed ? "selected" : ""}>${n}×</option>`)}</select>
      <div class="track">${list(Array.from({ length: Math.min(day + 1, 7) }, (_, i) => day - Math.min(day, 6) + i), n => `<button data-day="${n}" title="查看第 ${n} 日事件">${n} 日</button>`)}</div>
      <button data-action="step" ${disabled}>▸│　推进 1 日</button><button data-action="batch" ${disabled}>快进 30 日　»</button>`;
  };

  TW.render = function render() {
    S.route = location.hash.slice(1);
    if (S.route === "intervene") S.route = "simulation";
    if (!Object.hasOwn(pages, S.route)) S.route = "world";
    $("nav").innerHTML = list(Object.keys(pages), (key, i) =>
      `<a class="${key === S.route ? "active" : ""}" href="#${key}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><path d="${icons[i]}"/></svg>${pages[key]}</a>`);
    const main = $("main");
    if (!S.data) {
      main.className = "empty-page";
      main.innerHTML = `<section class="empty"><h1>灰烬王国</h1><button class="box" data-action="${S.missing ? "create" : "refresh"}">${S.missing ? "创建灰烬王国" : "重新连接"}</button></section>`;
      return;
    }
    main.className = S.route;
    main.innerHTML = ({
      world: TW.home, map: TW.mapView, characters: TW.society,
      timeline: TW.timeline, simulation: TW.consoleView
    })[S.route]();
    TW.controls();
    TW.decorate();
    if (S.route === "map") TW.bindMap();
    if (S.route === "characters") TW.perspective();
    if (S.route === "simulation") TW.bindForm();
    if (S.route === "world" && S.tickChanged) TW.flashTime();
    if (S.route === "timeline" && $(".selected")) {
      $("article").scrollTop = Math.max(0, $(".selected").offsetTop - innerHeight * 0.42);
    }
  };

  document.addEventListener("click", e => {
    // 关系线与关系标签是 SVG/SMALL 元素，不是按钮。
    const relation = e.target.closest("[data-rel]");
    const button = e.target.closest("button");
    if (!button && relation) {
      S.relSelected = relation.dataset.rel;
      TW.preserve(TW.render);
      return;
    }
    if (!button) return;
    const d = button.dataset;
    if (d.focus) {
      S.focus = d.focus;
      S.located = Number(d.locate) || 0;
      Object.assign(S.camera, { x: 0, y: 0, z: 1 });
      TW.go("map");
      return;
    }
    if (d.person) { S.person = d.person; S.relSelected = ""; TW.go("characters"); return; }
    if (d.event) { S.selected = Number(d.event); TW.go("timeline"); return; }
    if (d.timelineCity) { S.tf.city = d.timelineCity; S.tf.page = 0; TW.go("timeline"); return; }
    if (d.timelinePerson) { S.tf.char = d.timelinePerson; S.tf.page = 0; TW.go("timeline"); return; }
    if (d.day) {
      const event = S.events.find(x => x.tickNo === Number(d.day) && x.kind === "DailySettled") ||
        S.events.find(x => x.tickNo === Number(d.day));
      if (!event) return TW.notify("该日没有事件记录");
      S.selected = event.seq; TW.go("timeline"); return;
    }
    if (d.layer) { S.layers[d.layer] = !S.layers[d.layer]; TW.preserve(TW.render); return; }
    if (d.zoom) {
      if (Number(d.zoom) === 0) { Object.assign(S.camera, { x: 0, y: 0, z: 1 }); TW.transform(); }
      else TW.zoom(Number(d.zoom));
      return;
    }
    if (d.rule) {
      const r = S.rules.find(x => x.id === d.rule);
      TW.update(async () => {
        await api(`rules/${encodeURIComponent(r.id)}`, { enabled: !r.enabled }, "PUT");
        return `${TW.policies[r.opcode]?.name || r.opcode}${r.enabled ? "已停用" : "已启用"}`;
      });
      return;
    }
    if (d.feed) { S.feedOpen[d.feed] = !S.feedOpen[d.feed]; TW.preserve(TW.render); return; }
    if (d.page) { S.tf.page = Number(d.page); TW.preserve(TW.render); return; }
    if (d.mode) { S.tf.mode = d.mode; S.tf.page = 0; TW.preserve(TW.render); return; }
    if (d.rel) { S.relSelected = d.rel; TW.preserve(TW.render); return; }
    switch (d.action) {
      case "refresh": TW.update(); break;
      case "create": TW.update(async () => { await api("/api/v2/worlds", { key: "ash-kingdom" }); }); break;
      case "step": TW.run(1); break;
      case "batch": TW.run(30); break;
      case "play":
        S.playing = !S.playing;
        clearTimeout(S.timer);
        TW.controls();
        if (S.playing) TW.run(1);
        else TW.notify("已暂停自动推进（已经发出的请求仍会完成）");
        break;
      case "feed-more": S.feedExpanded = !S.feedExpanded; TW.preserve(TW.render); break;
      case "filter-reset":
        Object.assign(S.tf, { mode: "all", char: "", city: "", kind: "", q: "", page: 0 });
        TW.preserve(TW.render);
        break;
      case "clear-rel": S.relSelected = ""; TW.preserve(TW.render); break;
    }
  });

  document.addEventListener("change", e => {
    if (e.target.id === "speed") {
      S.speed = Number(e.target.value);
      if (S.playing && !S.busy) TW.schedule();
      return;
    }
    if (["eventChar", "eventCity", "eventKind"].includes(e.target.name)) {
      S.tf[e.target.name === "eventChar" ? "char" : e.target.name === "eventCity" ? "city" : "kind"] = e.target.value;
      S.tf.page = 0;
      TW.preserve(TW.render);
    }
  });

  let searchTimer;
  document.addEventListener("input", e => {
    if (e.target.name !== "eventQuery") return;
    const value = e.target.value;
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      S.tf.q = value;
      S.tf.page = 0;
      TW.preserve(TW.render);
    }, 180);
  });

  window.addEventListener("hashchange", TW.render);
  window.addEventListener("resize", () => { if ($(".atlas")) TW.transform(); });
  window.addEventListener("pagehide", () => TW.stopAuto());

  TW.update();
})();
