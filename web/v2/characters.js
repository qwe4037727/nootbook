(function () {
  "use strict";
  const TW = window.TW, S = TW.S, $ = TW.$, esc = TW.esc, list = TW.list, api = TW.api;

  const actionKindOf = e => ({
    AidRequested: "RequestAid", GranaryOpened: "OpenGranary", InvestigationStarted: "Investigate",
    InvestigationCompleted: "Investigate", TradeExecuted: "Trade", FactionAid: "FactionAid"
  })[e.kind] || e.payload?.kind || e.kind;

  function nodeClass(id) {
    const kind = TW.entityOf(id)?.kind;
    return kind === "character" ? "char" : kind === "city" ? "city" : kind === "faction" ? "faction" : "other";
  }

  function network() {
    const edges = S.relations.filter(r => TW.layout[r.srcId] && TW.layout[r.dstId]);
    const related = new Set([S.person]);
    TW.relatedOf(S.person).forEach(r => { related.add(r.srcId); related.add(r.dstId); });
    const lines = list(edges, (r) => {
      const [x, y] = TW.layout[r.srcId], [u, v] = TW.layout[r.dstId];
      const negative = r.strength < 0;
      const dim = r.srcId !== S.person && r.dstId !== S.person && !S.relSelected ? "dim" : "";
      const picked = r.id === S.relSelected ? "picked" : "";
      return `<line class="edge-line ${negative ? "negative" : "positive"} ${dim} ${picked}"
        x1="${x}%" y1="${y}%" x2="${u}%" y2="${v}%" stroke-width="${(1 + Math.abs(r.strength) / 40).toFixed(2)}"
        marker-end="url(#edge-arrow-${negative ? "negative" : "positive"})" data-rel="${esc(r.id)}"/>`;
    });
    const nodes = list(Object.entries(TW.layout), ([id, pos]) => {
      const isChar = id.startsWith("char");
      const dim = !related.has(id) && !S.relSelected ? "dim" : "";
      const p = S.people.find(v => v.entity.id === id);
      const extra = isChar && p?.state?.strategy ? ` title="${TW.nameOf(id)} · ${esc(p.state.strategy)}"` : ` title="${TW.nameOf(id)}"`;
      return `<button class="node ${nodeClass(id)} ${id === S.person ? "picked" : ""} ${dim}"
        data-${isChar ? "person" : "focus"}="${esc(id)}" data-position="${pos.join(",")}"${extra}>
        ${isChar ? TW.avatar(id) : ""}<span>${TW.nameOf(id)}</span></button>`;
    });
    const labels = list(edges, (r, i) => {
      const [x, y] = TW.layout[r.srcId], [u, v] = TW.layout[r.dstId];
      const offset = i % 2 ? 2.5 : -2.5;
      const dim = r.srcId !== S.person && r.dstId !== S.person && !S.relSelected ? "dim" : "";
      return `<small class="edge ${r.strength < 0 ? "negative" : "positive"} ${dim} ${r.id === S.relSelected ? "picked" : ""}"
        data-rel="${esc(r.id)}" data-position="${((x + u) / 2).toFixed(1)},${((y + v) / 2 + offset).toFixed(1)}"
        title="${TW.nameOf(r.srcId)} → ${TW.nameOf(r.dstId)} · ${esc(r.note || "关系原因未记录")}">${esc(r.kind)} ${r.strength}</small>`;
    });
    return `<section class="sky">
      <div class="intro"><h2>人物与社会</h2>
        <small>蓝紫 · 正向　　珊瑚 · 负向　　线条粗细表示关系强度　　关系由真实事件改变并记录原因　　圆形人物 / 菱形城市 / 六边形势力 / 圆点资源</small></div>
      <svg class="lines network" aria-hidden="true">
        <defs>
          <marker id="edge-arrow-positive" markerWidth="7" markerHeight="7" refX="6" refY="3.5" orient="auto"><path d="M0 0L7 3.5L0 7z" fill="#938afa"/></marker>
          <marker id="edge-arrow-negative" markerWidth="7" markerHeight="7" refX="6" refY="3.5" orient="auto"><path d="M0 0L7 3.5L0 7z" fill="#ff9288"/></marker>
        </defs>${lines}</svg>
      ${nodes}${labels}
      <small class="sky-caption">关系图位置为示意布局；节点形态区分实体类型。</small>
    </section>`;
  }

  function relationCard() {
    const r = S.relations.find(x => x.id === S.relSelected);
    if (!r) return "";
    const pair = new Set([r.srcId, r.dstId]);
    const changes = S.events.filter(e => e.kind === "RelationChanged" &&
      (e.payload?.relationId === r.id || (pair.has(e.payload?.srcId) && pair.has(e.payload?.dstId))));
    const trace = S.events.filter(e =>
      (e.actorId === r.srcId || e.actorId === r.dstId ||
        pair.has(TW.eventTarget(e)) || pair.has(e.payload?.srcId) || pair.has(e.payload?.dstId)) &&
      e.kind !== "RelationChanged" && TW.major(e)).slice(0, 6);
    return `<div class="relation-card">
      <small>关系详情　/　方向由左至右</small>
      <h3>${TW.jump(r.srcId)} <span class="${r.strength < 0 ? "warn" : "live"}">→ ${esc(r.kind)} ${r.strength}</span> ${TW.jump(r.dstId)}</h3>
      <p>关系原因　${r.note ? esc(r.note) : "<b>未记录</b>"}</p>
      <small>关系变化来源（真实事件）</small>
      ${list(changes.slice(0, 5), e => `<div class="action-row">
        <small>第 ${e.tickNo} 日　·　事件 #${e.seq}</small>
        <div>${esc(e.summary || "")}</div>
        <div><b>原因</b> ${esc(e.payload?.reason || "未记录")}　<b>变化</b> ${esc(e.payload?.before ?? "?")} → ${esc(e.payload?.after ?? "?")}
          <button class="link" data-event="${e.seq}">追溯来源事件 ↗</button></div>
      </div>`) || `<p>尚无通过事件记录的变化来源。</p>`}
      <small>关联事件追溯</small>
      ${list(trace, TW.entry) || "<p>未发现直接关联事件。</p>"}
      <button class="link" data-action="clear-rel">返回人物详情</button>
    </div>`;
  }

  function targetOf(e) {
    return e.payload?.targetId || e.payload?.entityId || e.payload?.cityId || "";
  }

  function actionProcess(id) {
    const rows = S.events.filter(e => e.actorId === id && (
      ["ActionStarted", "ActionCompleted", "ActionCancelled", "ActionRejected", "AidRequested", "TradeExecuted", "GranaryOpened", "FactionAid", "GoalUpdated"].includes(e.kind)
    )).slice(0, 12);
    const active = TW.activeActionsOf(id);
    const state = TW.charStateOf(id);
    return `${list(active, a => `<div class="action-row active-action">
        <small>进行中　·　第 ${a.startedTick} → ${a.dueTick} 日　·　事件 #${a.id}</small>
        <div><b>行动</b> ${esc(TW.actions[a.kind] || a.kind)}　<b>目标</b> ${a.targetId ? TW.jump(a.targetId) : "未记录"}
          <b>进度</b> ${a.progressBp}%</div>
        <progress max="100" value="${a.progressBp}"></progress>
      </div>`) || ""}
      ${state?.lastFailureReason ? `<div class="action-row"><small>最近受阻</small><div><b>原因</b> ${esc(TW.reasons[state.lastFailureReason] || state.lastFailureReason)}
        ${state.lastActionKind ? `　<b>行动</b> ${esc(TW.actions[state.lastActionKind] || state.lastActionKind)}` : ""}
        　<b>连续失败</b> ${state.consecutiveFailures}　<b>冷却至</b> 第 ${state.cooldownUntil} 日</div>
        <div><b>策略调整</b> ${esc(state.strategy || "观望")}</div></div>` : ""}
      ${list(rows, e => {
        const kind = actionKindOf(e);
        const target = targetOf(e);
        const rejected = e.kind === "ActionRejected";
        const result = e.payload?.result;
        const resultText = result ? Object.entries(result).map(([k, v]) => `${esc(k)}: ${esc(typeof v === "object" ? JSON.stringify(v) : v)}`).join("，") : "";
        return `<div class="action-row">
          <small>第 ${e.tickNo} 日　·　${esc(TW.kinds[e.kind] || e.kind)}　·　事件 #${e.seq}</small>
          <div><b>主体</b> ${TW.nameOf(id)}　<b>行动</b> ${esc(TW.actions[kind] || TW.kinds[e.kind] || e.kind)}
            <b>目标</b> ${target ? TW.jump(target) : "未记录"}</div>
          <div><b>结果</b> ${rejected ? "被拒绝" : esc(TW.statusName[e.payload?.status] || TW.kinds[e.kind] || "已记录")}
            ${rejected ? `　<b>失败原因</b> ${esc(TW.reasons[e.payload?.reason] || e.payload?.reason || "未记录")}` : ""}
            ${resultText ? `　<small>${resultText}</small>` : ""}</div>
          <div><b>人物当前位置</b> ${TW.jump(state?.locationId || TW.entityOf(id)?.locationId)}</div>
          <button class="link" data-event="${e.seq}">关联事件 ↗</button>
        </div>`;
      }) || (active.length || state?.lastFailureReason ? "" : `<p>暂无行动记录。</p>`)}`;
  }

  function relationChanges(id) {
    const rows = S.events.filter(e => e.kind === "RelationChanged" && (e.payload?.srcId === id || e.payload?.dstId === id)).slice(0, 8);
    if (!rows.length) return `<p>尚无关系变化记录。</p>`;
    return list(rows, e => `<div class="action-row">
      <small>第 ${e.tickNo} 日　·　事件 #${e.seq}</small>
      <div>${TW.jump(e.payload?.srcId)} → ${TW.jump(e.payload?.dstId)}　${esc(e.payload?.kind || "")}
        <b class="${(e.payload?.delta ?? 0) < 0 ? "warn" : "live"}">${esc(e.payload?.before)} → ${esc(e.payload?.after)}</b></div>
      <div><b>原因</b> ${esc(e.payload?.reason || "未记录")}　<button class="link" data-event="${e.seq}">来源事件 ↗</button></div>
    </div>`);
  }

  TW.society = function society() {
    const view = S.people.find(v => v.entity.id === S.person);
    if (!view) return `<article class="empty"><h1>人物与社会</h1><p>暂无人物数据。</p></article>`;
    const { entity: p, profile, goals, state } = view;
    const faction = S.relations.find(r => r.srcId === S.person && r.kind === "隶属");
    const loc = state?.locationId || p.locationId;
    const active = TW.activeActionsOf(S.person);
    return `${network()}
      <aside>${relationCard()}<div class="identity">${TW.avatar(S.person)}
        <h2>${TW.nameOf(S.person)}　<small>${esc(profile.role)}</small></h2>
        <p>${esc(entityTitle(p))}　·　${esc(state?.status === "active" || !state ? "活跃" : TW.statusName[state.status] || state.status)}</p></div>
      <div class="identity-meta">
        <div><small>当前位置</small>${TW.jump(loc)}</div>
        <div><small>所属势力</small>${faction ? TW.jump(faction.dstId) : "未记录"}</div>
        <div><small>当前策略</small>${esc(state?.strategy || "观望")}</div>
        <div><small>最近 sabot 行动</small>${state?.lastActionKind ? `${esc(TW.actions[state.lastActionKind] || state.lastActionKind)}${state.lastActionTick ? ` · 第 ${state.lastActionTick} 日` : ""}` : "未记录"}</div>
        <div><small>冷却 / 连续失败</small>${state?.cooldownUntil > S.data.world.tickNo ? `冷却至第 ${state.cooldownUntil} 日` : "无冷却"} · ${state?.consecutiveFailures ?? 0} 次</div>
        <div><small>最近模型决策</small>${state?.modelLastTick ? `第 ${state.modelLastTick} 日` : "未调用"}</div>
      </div>
      <p class="persona">性格　${esc(profile.persona)}</p>
      ${active.length ? `<h3>进行中的长行动</h3>${list(active, a => `<div class="action-row">
        <small>第 ${a.startedTick} → ${a.dueTick} 日　·　${esc(TW.actions[a.kind] || a.kind)}</small>
        <div>目标 ${a.targetId ? TW.jump(a.targetId) : "未记录"}　进度 ${a.progressBp}%</div>
        <progress max="100" value="${a.progressBp}"></progress>
      </div>`)}` : ""}
      <h3>当前目标</h3>${list(goals || [], g => `<div class="goal-row">
        <p>${esc(g.description)}</p>
        <progress max="10000" value="${g.progressBp}"></progress>
        <small>${esc(TW.statusName[g.status] || g.status)} · 进度 ${TW.pct(g.progressBp, 0)}${g.priority ? ` · 优先级 ${g.priority}` : ""}${g.deadlineTick ? ` · 期限第 ${g.deadlineTick} 日` : ""}${g.targetId ? ` · 目标 ${TW.nameOf(g.targetId)}` : ""}</small>
      </div>`) || "暂无记录"}
      <h3>最近行动与结果</h3>${actionProcess(S.person)}
      <h3>关系变化来源</h3>${relationChanges(S.person)}
      <h3>社会关系</h3>${TW.ties(S.person)}
      <div id="private">读取人物视角…</div>
      <small class="source-note">肖像为示意。知识真实性（已观察事实 / 推测性知识 / 已撤销）与可见范围按后端人物视角数据展示。</small>
      </aside>`;
  };

  function entityTitle(p) { return p.attrs?.title || "未记录身份"; }

  TW.perspective = async function perspective() {
    const panel = $("#private");
    if (!panel) return;
    const id = S.person;
    try {
      let knowledge = S.knowledgeCache[id];
      if (!knowledge) {
        knowledge = await api(`characters/${encodeURIComponent(id)}/knowledge`);
        S.knowledgeCache[id] = knowledge;
      }
      if (S.person !== id) return;
      const [memory, view] = await Promise.all([
        api(`characters/${encodeURIComponent(id)}/memory`),
        api(`characters/${encodeURIComponent(id)}/view`)
      ]);
      if (S.person !== id || !$("#private")) return;
      panel.innerHTML = `<h3>人物视角（模型/决策可见信息）</h3>
        ${view.activeAction ? `<div class="action-row"><small>当前长行动</small><div>${esc(TW.actions[view.activeAction.kind] || view.activeAction.kind)} · ${view.activeAction.progressBp}% · 截止第 ${view.activeAction.dueTick} 日</div></div>` : ""}
        ${view.city ? `<div class="action-row"><small>所在城市可见切片</small><div>${esc(view.city.name)} · ${esc(view.city.crisisName || "正常")} · 人口 ${TW.num(view.city.population)} · 粮 ${TW.num(view.city.forecast?.grain?.current ?? "—")}（${esc(view.city.forecast?.grain?.risk || "—")}）</div></div>` : ""}
        <h3>重要记忆</h3>${list([...(memory || [])].sort((a, b) => b.salienceBp - a.salienceBp).slice(0, 8), m =>
        `<p>第 ${m.atTick} 日　${esc(m.summary)} ${m.sourceSeq ? `<button class="link" data-event="${m.sourceSeq}">追溯 ↗</button>` : ""}</p>`) || "暂无记录"}
        <h3>已知事实与推测</h3>${list(knowledge || [], k => `<div class="fact ${k.class === "Hypothesis" ? "hypothesis" : ""} ${k.revokedTick ? "revoked" : ""}">
          <small>${esc(TW.knowledgeClass[k.class] || k.class)}${k.revokedTick ? ` · 第 ${k.revokedTick} 日已撤销` : ""} · 置信度 ${k.confidenceBp} · 第 ${k.knownTick} 日获知</small>
          <p>${esc(k.claim)} <code>${esc(k.factKey)}</code></p></div>`) || "暂无记录"}
        <h3>可见行动</h3><p>${list(view.allowedActions || [], k => esc(TW.actions[k] || k) + "　") || "暂无记录"}</p>`;
    } catch (err) {
      if ($("#private")) panel.textContent = err.message;
    }
  };
})();
