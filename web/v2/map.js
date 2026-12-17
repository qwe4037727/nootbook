(function () {
  "use strict";
  const TW = window.TW, S = TW.S, esc = TW.esc;

  const LAYERS = [
    { key: "terrain", label: "地形", hint: "山川、森林、河流与地名标注" },
    { key: "cities", label: "城市", hint: "三座城市与状态" },
    { key: "factions", label: "势力", hint: "势力范围示意与外交关系" },
    { key: "trade", label: "贸易", hint: "商路与近期物资流动" },
    { key: "events", label: "事件", hint: "近期重大事件位置" },
    { key: "people", label: "人物", hint: "人物当前所在地" }
  ];

  function dockHtml() {
    if (S.atlasEvent) return TW.eventDock(S.atlasEvent);
    const id = S.atlasSel || TW.capital;
    const ent = TW.entityOf(id);
    if (ent?.kind === "faction") return TW.factionDock(id);
    return TW.cityDock(id, {});
  }

  TW.mapView = function mapView() {
    const selId = S.atlasSel || TW.capital;
    const selName = TW.rawName(selId);
    return `<section class="page atlas-page">
      <div class="stage atlas-stage">
        ${TW.mapHtml("atlas")}
        <header class="atlas-top glass">
          <div class="atlas-title"><span class="eyebrow">WORLD ATLAS</span><b>世界地图 · 灰烬王国</b></div>
          <div class="layer-bar" role="group" aria-label="地图图层">
            ${LAYERS.map(l => `<button class="layer-chip ${S.layers[l.key] ? "on" : ""}" data-layer="${l.key}" aria-pressed="${!!S.layers[l.key]}" title="${esc(l.hint)}"><i></i>${esc(l.label)}</button>`).join("")}
          </div>
        </header>
        <div class="atlas-zoom glass">
          <button data-zoom="in" title="放大">＋</button>
          <button data-zoom="out" title="缩小">－</button>
          <button data-zoom="reset" title="复位视图">⟲</button>
          <small class="zoom-level">1.00×</small>
        </div>
        <div class="atlas-legend glass">
          <span><i class="lg route"></i>商路 / 流动</span>
          <span><i class="lg hostile"></i>敌对</span>
          <span><i class="lg aid"></i>援助</span>
          <span><i class="lg territory"></i>势力范围（示意）</span>
          <span><i class="lg crisis"></i>危机城市</span>
          <small>滚轮缩放 · 拖拽平移 · 双击复位　|　城市与人物为固定示意锚点，状态与路线来自真实模拟记录</small>
        </div>
        <aside class="atlas-dock glass" data-scroll="dock" aria-label="${esc(selName)} 详情">
          ${dockHtml()}
        </aside>
      </div>
    </section>`;
  };
})();
