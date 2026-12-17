(function () {
  "use strict";
  const TW = window.TW, S = TW.S, $ = TW.$, esc = TW.esc, list = TW.list, api = TW.api;

  // 人物关系网络的示意布局（百分比坐标，画布 1000 × 660）。
  const NET_LAYOUT = {
    char_su_he: [28, 17], char_zhu_shuang: [60, 14], char_han_jin: [45, 33],
    char_luo_sha: [14, 50], char_tuoba: [77, 20],
    fac_caravan_league: [11, 68], city_gray_port: [25, 84], city_ash_capital: [47, 62],
    fac_royal_court: [64, 46], fac_ash_church: [73, 76], fac_northern_warlords: [92, 36],
    city_wasteland_fort: [79, 56]
  };

  TW.traitLabels = {
    riskBp: "冒险", selfInterestBp: "自利", ambitionBp: "抱负", cooperationBp: "协作",
    principleBp: "原则", governanceBp: "治理", commerceBp: "商略", socialBp: "社交", executionBp: "执行力"
  };
  TW.needLabels = {
    survival: "生存", security: "安全", wealth: "财富", social: "社交", reputation: "声望",
    influence: "权势", duty: "职责", purpose: "意义", stress: "压力"
  };
  const ACTION_EVENT_KINDS = ["ActionStarted", "ActionCompleted", "ActionCancelled", "ActionRejected", "AidRequested", "TradeExecuted", "GranaryOpened", "FactionAid", "GoalUpdated"];

  function nodePos(id) {
    if (NET_LAYOUT[id]) return NET_LAYOUT[id];
    let h = 0;
    for (const ch of String(id)) h = (h * 31 + ch.charCodeAt(0)) % 9973;
    const angle = (h % 360) * Math.PI / 180;
    return [50 + Math.cos(angle) * 39, 50 + Math.sin(angle) * 38];
  }

  function edgePath(a, b, bend) {
    const x1 = a[0] * 10, y1 = a[1] * 6.6, x2 = b[0] * 10, y2 = b[1] * 6.6;
    const mx = (x1 + x2) / 2, my = (y1 + y2) / 2;
    const dx = x2 - x1, dy = y2 - y1;
    const len = Math.hypot(dx, dy) || 1;
    const cx = mx - dy / len * bend, cy = my + dx / len * bend;
    return {
      d: `M${x1.toFixed(1)},${y1.toFixed(1)} Q${cx.toFixed(1)},${cy.toFixed(1)} ${x2.toFixed(1)},${y2.toFixed(1)}`,
      m: [(0.25 * x1 + 0.5 * cx + 0.25 * x2) / 10, (0.25 * y1 + 0.5 * cy + 0.25 * y2) / 6.6]
    };
  }

  function network() {
    const pid = S.person;
    const relSelected = S.relSelected;
    const edges = S.relations.filter(r => TW.entityOf(r.srcId) && TW.entityOf(r.dstId));
    const connected = new Set([pid]);
    TW.relatedOf(pid).forEach(r => { connected.add(r.srcId); connected.add(r.dstId); });
    const selRel = S.relations.find(r => r.id === relSelected);

    const lines = edges.map((r, i) => {
      const a = nodePos(r.srcId), b = nodePos(r.dstId);
      const bend = (r.kind === "隶属" ? 8 : 16 + Math.abs(r.strength) * 0.12) * (i % 2 ? -1 : 1);
      const { d } = edgePath(a, b, bend);
      const neg = r.strength < 0;
      const isSel = r.id === relSelected;
      const dim = relSelected ? !isSel : !(r.srcId === pid || r.dstId === pid);
      return `<path class="edge-line ${neg ? "neg" : "pos"} ${dim ? "dim" : ""} ${isSel ? "picked" : ""}"
        d="${d}" stroke-width="${(1.1 + Math.abs(r.strength) / 30).toFixed(2)}"
        marker-end="url(#arr-${neg ? "neg" : "pos"})" data-rel-select="${esc(r.id)}">
        <title>${esc(TW.rawName(r.srcId))} → ${esc(TW.rawName(r.dstId))} · ${esc(r.kind)} ${r.strength}${r.note ? " · " + esc(r.note) : ""}</title></path>`;
    }).join("");

    const labels = edges.filter(r => !relSelected ? (r.srcId === pid || r.dstId === pid) : r.id === relSelected).map(r => {
      const a = nodePos(r.srcId), b = nodePos(r.dstId);
      const bend = (r.kind === "隶属" ? 8 : 16 + Math.abs(r.strength) * 0.12) * (edges.indexOf(r) % 2 ? -1 : 1);
      const { m } = edgePath(a, b, bend);
      const neg = r.strength < 0;
      return `<button class="edge-label ${neg ? "neg" : "pos"} ${r.id === relSelected ? "picked" : ""}" data-rel-select="${esc(r.id)}" data-x="${m[0].toFixed(1)}" data-y="${(m[1] - 1.5).toFixed(1)}">
        ${esc(r.kind)} <b>${r.strength > 0 ? "+" : ""}${r.strength}</b>
      </button>`;
    }).join("");

    const nodes = actionNodes(pid, relSelected);

    return `<div class="net-board">
      <svg class="net-svg" viewBox="0 0 1000 660" preserveAspectRatio="xMidYMid meet" aria-hidden="true">
        <defs>
          <marker id="arr-pos" markerWidth="7" markerHeight="7" refX="6" refY="3.5" orient="auto"><path d="M0 0L7 3.5L0 7z" fill="#93a4ff"/></marker>
          <marker id="arr-neg" markerWidth="7" markerHeight="7" refX="6" refY="3.5" orient="auto"><path d="M0 0L7 3.5L0 7z" fill="#ff8d7e"/></marker>
        </defs>
        <g class="net-rings"><ellipse cx="500" cy="330" rx="430" ry="285"/><ellipse cx="500" cy="330" rx="300" ry="200"/></g>
        ${lines}
      </svg>
      ${nodes}
      ${labels}
    </div>`;
  }

  function actionNodes(pid, relSelected) {
    const selRel = S.relations.find(r => r.id === relSelected);
    const connected = new Set([pid]);
    TW.relatedOf(pid).forEach(r => { connected.add(r.srcId); connected.add(r.dstId); });
    if (selRel) { connected.clear(); connected.add(selRel.srcId); connected.add(selRel.dstId); }
    const ids = [...new Set([...Object.keys(NET_LAYOUT), ...S.relations.flatMap(r => [r.srcId, r.dstId])])].filter(id => TW.entityOf(id));
    return ids.map(id => {
      const ent = TW.entityOf(id);
      const pos = nodePos(id);
      const dim = relSelected ? !connected.has(id) : (ent.kind === "character" ? id !== pid && !connected.has(id) : !connected.has(id));
      if (ent.kind === "character") {
        const p = TW.personOf(id);
        const role = p?.profile?.role || ent.attrs?.title || "人物";
        const on = id === pid ? "picked" : "";
        return `<button class="net-node node-char ${on} ${dim ? "dim" : ""}" data-person="${esc(id)}" data-x="${pos[0]}" data-y="${pos[1]}" title="${esc(ent.name)} · ${esc(role)}">
          <span class="nn-portrait">${TW.portrait(id)}</span>
          <span class="nn-label"><b>${esc(ent.name)}</b><small>${esc(role)}</small></span>
        </button>`;
      }
      if (ent.kind === "city") {
        const tone = TW.cityTone(id);
        return `<button class="net-node node-city tone-${tone} ${dim ? "dim" : ""}" data-city-open="${esc(id)}" data-x="${pos[0]}" data-y="${pos[1]}" title="${esc(ent.name)} · 点击进入城市观察">
          <span class="nn-seal">${TW.cityRoleGlyph[ent.attrs?.role] || "◆"}</span>
          <span class="nn-label"><b>${esc(ent.name)}</b><small>${esc(ent.attrs?.role || "城市")}</small></span>
        </button>`;
      }
      if (ent.kind === "faction") {
        const color = TW.factionColor(id);
        return `<button class="net-node node-faction ${dim ? "dim" : ""}" data-faction-node="${esc(id)}" data-x="${pos[0]}" data-y="${pos[1]}" data-color="${color}" title="${esc(ent.name)} · 点击在地图查看">
          <span class="nn-seal">${TW.factionGlyph[id] || "✦"}</span>
          <span class="nn-label"><b>${esc(ent.name)}</b><small>${esc(ent.attrs?.stance || "势力")}</small></span>
        </button>`;
      }
      return "";
    }).join("");
  }

  function relationCard() {
    const r = S.relations.find(x => x.id === S.relSelected);
    if (!r) return "";
    const pair = new Set([r.srcId, r.dstId]);
    const changes = S.events.filter(e => e.kind === "RelationChanged" &&
      (e.payload?.relationId === r.id || (pair.has(e.payload?.srcId) && pair.has(e.payload?.dstId)))).slice(0, 4);
    const shared = S.events.filter(e => TW.major(e) && e.kind !== "RelationChanged" &&
      ((e.participants || []).some(p => pair.has(p)) ||
        (pair.has(e.actorId) && (e.payload?.targetId || e.payload?.dstId || e.payload?.to) && pair.has(e.payload?.targetId || e.payload?.dstId || e.payload?.to)))).slice(0, 4);
    const neg = r.strength < 0;
    return `<div class="rel-detail glass">
      <button class="quick-close" data-action="clear-rel" aria-label="关闭">×</button>
      <small>关系详情 · 箭头由左至右</small>
      <h3><span>${esc(TW.rawName(r.srcId))}</span> <i class="${neg ? "neg" : "pos"}">── ${esc(r.kind)} ${r.strength} →</i> <span>${esc(TW.rawName(r.dstId))}</span></h3>
      <p class="rel-reason">关系原因　${r.note || r.reason ? esc(r.note || r.reason) : `<span class="muted">未记录原因（初始关系）</span>`}</p>
      <div class="rel-cols">
        <div>
          <h4>关系变化</h4>
          ${list(changes, e => `<button class="rel-change" data-event="${e.seq}">
            <small>第 ${e.tickNo} 日</small>
            <b class="${(e.payload?.delta ?? 0) < 0 ? "neg" : "pos"}">${esc(e.payload?.before)} → ${esc(e.payload?.after)}</b>
            <span>${esc(e.payload?.reason || "原因未记录")}</span>
          </button>`) || `<p class="muted">尚无变化记录。</p>`}
        </div>
        <div>
          <h4>共同参与的事件</h4>
          ${list(shared, e => `<button class="rel-change" data-event="${e.seq}">
            <small>第 ${e.tickNo} 日 · ${esc(TW.kinds[e.kind] || e.kind)}</small>
            <span>${esc(e.summary || "")}</span>
          </button>`) || `<p class="muted">未发现共同参与的事件。</p>`}
        </div>
      </div>
    </div>`;
  }

  // ---------- 人物面板 ----------
  function statusText(p) {
    const st = p.state?.status;
    if (!st || st === "active") return "活跃";
    return TW.statusName[st] || st;
  }

  function hero(view) {
    const { entity: p, profile } = view;
    const faction = S.relations.find(r => r.srcId === p.id && r.kind === "隶属");
    const loc = view.state?.locationId || p.locationId;
    const status = statusText(view);
    return `<div class="pd-hero">
      <div class="pd-portrait-wrap">
        <div class="pd-portrait-back ${TW.sceneClass(loc)}"></div>
        ${TW.portrait(p.id, "pd-portrait")}
      </div>
      <div class="pd-id">
        <small>${esc(TW.rawName(loc))}${faction ? ` · ${esc(TW.rawName(faction.dstId))}` : ""}</small>
        <h2>${esc(p.name)}</h2>
        <div class="pd-role">${esc(profile.role || p.attrs?.title || "人物")}${p.attrs?.title && p.attrs.title !== profile.role ? ` · ${esc(p.attrs.title)}` : ""}</div>
        <p class="pd-persona">「${esc(profile.persona || "未记录性格")}」</p>
        <div class="tag-row">${status !== "活跃" ? `<span class="tag tone-danger">${esc(status)}</span>` : ""}${view.state?.lastFailureReason ? `<span class="tag tone-tense">上次受阻</span>` : ""}${TW.activeActionsOf(p.id).length ? `<span class="tag tone-calm">行动中</span>` : ""}</div>
      </div>
    </div>
    <div class="pd-meta">
      <div><small>所属势力</small>${faction ? `<button class="link" data-faction-node="${esc(faction.dstId)}">${TW.nameOf(faction.dstId)} ↗</button>` : "无"}</div>
      <div><small>当前所在地</small><button class="link" data-city-open="${esc(loc)}">${TW.nameOf(loc)} ↗</button></div>
      <div><small>当前策略</small>${esc(view.state?.strategy || "观望")}</div>
      <div><small>连续受阻</small>${view.state?.consecutiveFailures ?? 0} 次</div>
    </div>`;
  }

  function barRow(label, value, cls) {
    const v = TW.clamp(Number(value) || 0, 0, 10000);
    return `<div class="stat-row ${cls || ""}"><small>${esc(label)}</small><span class="stat-bar"><i data-v="${(v / 100).toFixed(0)}"></i></span><b>${TW.pct(v, 0)}</b></div>`;
  }

  function goalsBlock(view, all) {
    const goals = view.goals || [];
    const active = goals.filter(g => g.status === "active");
    const past = goals.filter(g => g.status !== "active");
    if (all) {
      if (!goals.length) return `<p class="muted">暂无目标记录。</p>`;
      return `<div class="goal-list">${goals.map(goalRow).join("")}</div>`;
    }
    return `${active.length ? `<div class="goal-list">${active.map(goalRow).join("")}</div>` : `<p class="muted">暂无进行中的目标。</p>`}
      ${past.length ? `<details class="past-goals"><summary>已结束的目标（${past.length}）</summary><div class="goal-list">${past.map(goalRow).join("")}</div></details>` : ""}`;
  }

  function goalRow(g) {
    const tone = g.status === "completed" ? "calm" : g.status === "failed" ? "danger" : g.status === "active" ? "live" : "tense";
    return `<div class="goal-row st-${esc(g.status)}">
      <div class="goal-top"><b>${esc(g.description || "未记录目标")}</b><span class="tag tone-${tone}">${esc(TW.statusName[g.status] || g.status)}</span></div>
      <span class="goal-bar"><i data-v="${Math.round((g.progressBp || 0) / 100)}"></i></span>
      <small>进度 ${TW.pct(g.progressBp, 0)}${g.priority ? ` · 优先级 ${g.priority}` : ""}${g.deadlineTick ? ` · 期限第 ${g.deadlineTick} 日` : ""}${g.targetId ? ` · 指向 ${esc(TW.rawName(g.targetId))}` : ""}</small>
      ${g.reason || g.createdTick ? `<small class="muted">${g.createdTick ? `第 ${g.createdTick} 日产生` : "初始目标"}${g.reason ? ` · ${esc(g.reason)}` : ""}</small>` : ""}
    </div>`;
  }

  function traitPanel(state) {
    const traits = state?.traits;
    if (!traits) return `<p class="muted">暂无属性记录。</p>`;
    return `<div class="stat-grid">${Object.entries(TW.traitLabels).map(([k, label]) => barRow(label, traits[k] ?? 0)).join("")}</div>`;
  }

  function needPanel(state) {
    const n = state?.needs;
    if (!n) return `<p class="muted">暂无需求记录。</p>`;
    return `<div class="stat-grid">${Object.entries(TW.needLabels).map(([k, label]) => {
      const v = n[k + "Bp"] ?? n[k] ?? 0;
      return barRow(label, v, k === "stress" && v >= 5000 ? "warn" : "");
    }).join("")}</div>`;
  }

  function activeActionsHtml(id) {
    const active = TW.activeActionsOf(id);
    if (!active.length) return "";
    return `<div class="active-list">${active.map(a => `<div class="active-row">
      <div class="ar-top"><b>${esc(TW.actions[a.kind] || a.kind)}</b><small>第 ${a.startedTick} → ${a.dueTick} 日</small></div>
      <span class="mini-progress"><i data-v="${a.progressBp}"></i></span>
      <small>目标 ${a.targetId ? TW.jump(a.targetId) : "未记录"} · ${a.progressBp}%</small>
    </div>`).join("")}</div>`;
  }

  function actionEvents(id, limit) {
    const rows = S.events.filter(e => e.actorId === id && ACTION_EVENT_KINDS.includes(e.kind)).slice(0, limit || 8);
    if (!rows.length) return `<p class="muted">暂无行动记录。</p>`;
    return `<div class="mini-list">${rows.map(e => {
      const p = e.payload || {};
      const res = p.result ? Object.entries(p.result).map(([k, v]) => `${k}: ${typeof v === "object" ? JSON.stringify(v) : v}`).join("，") : "";
      return `<button class="act-row" data-event="${e.seq}">
        <span class="ar-day">第 ${e.tickNo} 日</span>
        <span class="ar-body"><b>${esc(TW.kinds[e.kind] || e.kind)}${p.kind ? ` · ${esc(TW.actions[p.kind] || p.kind)}` : ""}</b>
          <span>${esc(e.summary || "")}</span>
          ${e.kind === "ActionRejected" && p.reason ? `<small class="neg">受阻原因：${esc(TW.reasons[p.reason] || p.reason)}</small>` : ""}
          ${res ? `<small class="muted">结果 ${esc(res)}</small>` : ""}
        </span>
      </button>`;
    }).join("")}</div>`;
  }

  function decisionsHtml(id, data) {
    const rows = (data?.decisions || []).slice(0, 6);
    if (!rows.length) return `<p class="muted">暂无决策记录（该人物尚未进入决策流程）。</p>`;
    return rows.map(rec => {
      const cands = (rec.candidates || []).slice().sort((a, b) => (b.score || 0) - (a.score || 0)).slice(0, 5);
      const max = Math.max(1, ...cands.map(c => Math.abs(c.score || 0)));
      const chosen = rec.waited ? "按兵不动" : (TW.actions[rec.chosen] || rec.chosen);
      return `<div class="decision">
        <div class="dec-head"><small>第 ${rec.tickNo} 日</small><b>${esc(chosen)}</b><span class="dec-res ${rec.result?.accepted ? "pos" : rec.result?.accepted === false ? "neg" : ""}">${rec.result?.accepted ? "已执行" : rec.result?.accepted === false ? "被拒绝" : "待定"}</span></div>
        <p>${esc(rec.reason || "未记录原因")}</p>
        ${cands.map(c => `<div class="cand-row ${c.kind === rec.chosen ? "chosen" : ""}">
          <small>${esc(TW.actions[c.kind] || c.kind)}</small>
          <span class="stat-bar"><i data-v="${Math.round(Math.abs(c.score || 0) / max * 100)}"></i></span>
          <b>${c.score ?? "—"}</b>
        </div>`).join("")}
      </div>`;
    }).join("");
  }

  function socialHtml(id, data) {
    const rows = (data?.social || []).filter(x => x.srcId === id || x.dstId === id).slice(0, 8);
    if (!rows.length) return `<p class="muted">暂无人物互动记录。</p>`;
    return `<div class="mini-list">${rows.map(si => {
      const bad = ["拒绝", "冷淡回应", "拒绝援助"].includes(si.outcome);
      return `<button class="act-row" data-event="${si.sourceSeq}">
        <span class="ar-day">第 ${si.tickNo} 日</span>
        <span class="ar-body">
          <b>${si.srcId === id ? "发起" : "收到"} · ${esc(TW.actions[si.kind] || si.kind)}</b>
          <span>${esc(TW.rawName(si.srcId))} → ${esc(TW.rawName(si.dstId))}　<b class="${bad ? "neg" : "pos"}">${esc(si.outcome || "—")}</b></span>
          <small class="muted">动机：${esc(si.motive || "未记录")}${si.result?.trustDelta ? ` · 信任 ${si.result.trustDelta > 0 ? "+" : ""}${si.result.trustDelta}` : ""}</small>
        </span>
      </button>`;
    }).join("")}</div>`;
  }

  function relationsTab(id, view) {
    const rels = TW.relatedOf(id);
    const changes = S.events.filter(e => e.kind === "RelationChanged" && (e.payload?.srcId === id || e.payload?.dstId === id)).slice(0, 8);
    return `<h5>当前关系</h5>
      <div class="rel-list">${rels.map(r => {
        const out = r.srcId === id;
        const other = out ? r.dstId : r.srcId;
        const neg = r.strength < 0;
        return `<button class="rel-row ${neg ? "neg" : "pos"} ${r.id === S.relSelected ? "picked" : ""}" data-rel-select="${esc(r.id)}">
          <span class="rel-kind">${esc(r.kind)}</span>
          <span class="rel-other">${out ? "→" : "←"} ${esc(TW.rawName(other))}</span>
          <span class="rel-bar"><i data-v="${TW.clamp(Math.abs(r.strength), 0, 100)}"></i></span>
          <b>${TW.signed(r.strength)}</b>
        </button>`;
      }).join("") || `<p class="muted">暂无关系记录。</p>`}</div>
      ${view.goals?.length ? `<h5>目标指向</h5><p class="muted">该人物共有 ${view.goals.length} 项目标，进度与状态见"行动"页。</p>` : ""}
      <h5>关系变化记录</h5>
      <div class="mini-list">${changes.map(e => {
        const p = e.payload || {};
        return `<button class="act-row" data-event="${e.seq}">
          <span class="ar-day">第 ${e.tickNo} 日</span>
          <span class="ar-body"><b>${esc(TW.rawName(p.srcId))} → ${esc(TW.rawName(p.dstId))} · ${esc(p.kind || "")} <i class="${(p.delta ?? 0) < 0 ? "neg" : "pos"}">${esc(p.before)} → ${esc(p.after)}</i></b>
            <span>原因：${esc(p.reason || "未记录")}</span></span>
        </button>`;
      }).join("") || `<p class="muted">尚无关系变化记录。</p>`}</div>`;
  }

  function mindTab(id, data) {
    if (!data) return `<p class="muted">正在读取人物视角数据…</p>`;
    if (data.error) return `<p class="neg">读取失败：${esc(data.error)}</p>`;
    const tickNow = S.data?.world?.tickNo || 0;
    const mem = [...(data.memory || [])].sort((a, b) => b.salienceBp - a.salienceBp).slice(0, 8);
    const know = data.knowledge || [];
    const view = data.view || {};
    return `<h5>重要记忆</h5>
      ${mem.length ? `<div class="memory-list">${mem.map(m => `<button class="memory" data-event="${m.sourceSeq || ""}" ${m.sourceSeq ? "" : "disabled"}>
        <small>第 ${m.atTick} 日 · 显著度 ${TW.pct(m.salienceBp, 0)}</small>
        <span>${esc(m.summary)}</span>
      </button>`).join("")}</div>` : `<p class="muted">暂无记忆记录。</p>`}
      <h5>已知事实与推测</h5>
      ${know.length ? `<div class="fact-list">${know.map(k => {
        const expired = k.expiresTick > 0 && k.expiresTick <= tickNow;
        const cls = k.class === "Hypothesis" ? "hypo" : "obs";
        return `<div class="fact ${cls} ${k.revokedTick || expired ? "revoked" : ""}">
          <small><span class="tag tone-${k.class === "Hypothesis" ? "tense" : "calm"}">${esc(TW.knowledgeClass[k.class] || k.class)}</span> 置信 ${TW.pct(k.confidenceBp, 0)} · 第 ${k.knownTick} 日获知${k.revokedTick ? ` · 第 ${k.revokedTick} 日撤销` : expired ? ` · 第 ${k.expiresTick} 日过期` : ""}</small>
          <p>${esc(k.claim)}</p>
        </div>`;
      }).join("")}</div>` : `<p class="muted">暂无知识记录。</p>`}
      ${view.city ? `<h5>所在城市（人物可见切片）</h5><p class="muted">${esc(view.city.name)} · ${esc(view.city.crisisName || "正常")} · 人口 ${TW.num(view.city.population)} · 粮 ${TW.num(view.city.forecast?.grain?.current ?? "—")}（${esc(view.city.forecast?.grain?.risk || "—")}）</p>` : ""}
      <h5>可见行动</h5><div class="chip-row">${(view.allowedActions || []).map(k => `<span class="chip">${esc(TW.actions[k] || k)}</span>`).join("") || `<span class="muted">暂无</span>`}</div>`;
  }

  TW.personTabHtml = function personTabHtml() {
    const pid = S.person;
    const view = TW.personOf(pid);
    if (!view) return `<p class="muted">未找到人物。</p>`;
    const data = S.personData[pid];
    const tab = S.personTab;
    if (tab === "overview") {
      const active = TW.activeActionsOf(pid)[0];
      const lastEvent = S.events.find(e => e.actorId === pid && TW.major(e));
      const memories = data?.ready ? [...(data.memory || [])].sort((a, b) => b.salienceBp - a.salienceBp).slice(0, 2) : null;
      return `<div class="tab-sec">
          <h5>当前目标</h5>${goalsBlock(view)}
          <h5>当前行动</h5>
          ${active ? activeActionsHtml(pid) : `<div class="calm-note"><i>·</i><span>${lastEvent ? esc(lastEvent.summary) : "目前没有进行中的行动"}</span></div>`}
          <h5>最近行动</h5>${actionEvents(pid, 3)}
          <h5>重要记忆</h5>
          ${memories === null ? `<p class="muted">正在读取记忆…</p>` : memories.length ? `<div class="memory-list">${memories.map(m => `<div class="memory"><small>第 ${m.atTick} 日</small><span>${esc(m.summary)}</span></div>`).join("")}</div>` : `<p class="muted">暂无记忆记录。</p>`}
        </div>
        <div class="tab-sec">
          <h5>性格与禀赋（影响决策评分）</h5>${traitPanel(view.state)}
          <h5>当前需求（由真实处境每日计算）</h5>${needPanel(view.state)}
        </div>`;
    }
    if (tab === "actions") {
      return `<div class="tab-sec">
          <h5>进行中的长行动</h5>${activeActionsHtml(pid) || `<p class="muted">当前没有进行中的长行动。</p>`}
          ${view.state?.lastFailureReason ? `<div class="crisis-banner tone-tense"><span class="cr-icon">⚠</span><div><b>上次行动受阻</b><small>${esc(TW.reasons[view.state.lastFailureReason] || view.state.lastFailureReason)}${view.state.lastActionKind ? ` · ${esc(TW.actions[view.state.lastActionKind] || view.state.lastActionKind)}` : ""}</small></div></div>` : ""}
          <h5>行动记录</h5>${actionEvents(pid, 8)}
          <h5>决策依据（最近 ${Math.min(6, (data?.decisions || []).length)} 次）</h5>${data?.ready ? decisionsHtml(pid, data) : `<p class="muted">正在读取决策记录…</p>`}
          <h5>人物互动</h5>${data?.ready ? socialHtml(pid, data) : `<p class="muted">正在读取互动记录…</p>`}
        </div>`;
    }
    if (tab === "relations") {
      return `<div class="tab-sec">${relationsTab(pid, view)}</div>`;
    }
    return `<div class="tab-sec">${mindTab(pid, data && data.ready ? data : (data?.error ? data : null))}</div>`;
  };

  TW.society = function society() {
    const view = TW.personOf(S.person) || S.people[0];
    if (!view) return `<section class="page society-page"><article class="empty"><h1>人物与社会</h1><p>暂无人物数据。</p></article></section>`;
    if (!TW.personOf(S.person)) S.person = view.entity.id;
    const tabs = [["overview", "概览"], ["actions", "行动与决策"], ["relations", "关系"], ["mind", "记忆与认知"]];
    return `<section class="page society-page">
      <div class="net-zone">
        <header class="net-head glass">
          <div class="nh-title"><span class="eyebrow">CHARACTERS & SOCIETY</span><h2>人物与社会</h2></div>
          <div class="nh-legend">
            <span><i class="dot char"></i>人物</span>
            <span><i class="dot city"></i>城市</span>
            <span><i class="dot faction"></i>势力</span>
            <span><i class="line pos"></i>正向关系</span>
            <span><i class="line neg"></i>负向关系</span>
          </div>
        </header>
        ${network()}
        ${relationCard()}
        <footer class="net-foot glass">线条粗细表示关系强度，箭头由起点指向终点；布局为示意。点击人物查看详情，点击关系线查看变化原因与共同事件。</footer>
      </div>
      <aside class="person-dock glass" data-scroll="person">
        ${hero(view)}
        <div class="pd-tabs" role="tablist">
          ${tabs.map(([k, label]) => `<button class="${S.personTab === k ? "on" : ""}" data-person-tab="${k}" role="tab" aria-selected="${S.personTab === k}">${label}</button>`).join("")}
        </div>
        <div class="pd-tab" id="personTab">${TW.personTabHtml()}</div>
      </aside>
    </section>`;
  };

  TW.loadPerson = async function loadPerson(id) {
    const cached = S.personData[id];
    if (cached?.ready || cached?.loading) {
      if (cached?.ready) {
        const el = $("#personTab");
        if (el && S.route === "characters" && S.person === id) { el.innerHTML = TW.personTabHtml(); TW.decorate(); }
      }
      return;
    }
    S.personData[id] = { loading: true };
    try {
      const [knowledge, memory, view, decisions, social] = await Promise.all([
        S.knowledgeCache[id] ? Promise.resolve(S.knowledgeCache[id]) : api(`characters/${encodeURIComponent(id)}/knowledge`),
        api(`characters/${encodeURIComponent(id)}/memory`),
        api(`characters/${encodeURIComponent(id)}/view`),
        api(`characters/${encodeURIComponent(id)}/decisions`),
        S.socialCache ? Promise.resolve(S.socialCache) : api("social?limit=100")
      ]);
      if (S.route !== "characters" || S.person !== id) { S.personData[id] = null; return; }
      S.knowledgeCache[id] = knowledge;
      S.socialCache = social;
      S.personData[id] = { ready: true, knowledge, memory, view, decisions, social };
    } catch (err) {
      S.personData[id] = { error: err.message };
    }
    // 若用户已切换到其他人物，则把结果写回原 id 的缓存
    const el = $("#personTab");
    if (el && S.route === "characters" && S.person === id) {
      el.innerHTML = TW.personTabHtml();
      TW.decorate();
    }
  };
})();
