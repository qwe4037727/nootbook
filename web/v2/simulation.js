(function () {
  "use strict";
  const TW = window.TW, S = TW.S, $ = TW.$, esc = TW.esc, list = TW.list, api = TW.api;

  const SELF_TARGET_KINDS = ["Rationing", "OrganizeProduction", "Appease", "Investigate"];

  function actorCity(id) {
    const p = S.people.find(x => x.entity.id === id);
    return p?.state?.locationId || p?.entity.locationId || TW.capital;
  }

  function targetOptions(kind) {
    const source = kind === "Trade" ? TW.ofKind("faction") : TW.ofKind("city");
    let current = S.draft.targetId;
    if (SELF_TARGET_KINDS.includes(kind)) current = actorCity(S.draft.actorId);
    if (kind === "Trade" && !TW.entityOf(current)) current = "fac_northern_warlords";
    if (!SELF_TARGET_KINDS.includes(kind) && kind !== "Trade" && !TW.cityOf(current) && TW.entityOf(current)?.kind !== "city") current = TW.capital;
    return list(source, e => `<option value="${esc(e.id)}" ${current === e.id ? "selected" : ""}>${TW.nameOf(e.id)}</option>`);
  }

  function preview() {
    const d = S.draft;
    const amount = Number(d.amount) || 0;
    const target = SELF_TARGET_KINDS.includes(d.kind) ? actorCity(d.actorId) : d.targetId;
    if (d.kind === "OpenGranary") {
      const portGrain = TW.grainOf(TW.port)?.amount ?? "—";
      const capitalGrain = TW.grainOf(TW.capital)?.amount ?? "—";
      return `<p class="preview">相关资源　灰港粮食 ${portGrain} 石 → ${typeof portGrain === "number" ? portGrain - amount : "—"}；
        烬城粮食 ${capitalGrain} 石 → ${typeof capitalGrain === "number" ? capitalGrain + amount : "—"}。<small>后端要求调出城市库存充足且为作者身份；会产生关系与稳定度代价，实际以次日结算为准。</small></p>`;
    }
    if (d.kind === "RequestAid") {
      const targetGrain = TW.grainOf(d.targetId)?.amount ?? "—";
      const ownGrain = TW.grainOf(actorCity(d.actorId))?.amount ?? "—";
      return `<p class="preview">相关资源　${TW.nameOf(d.targetId)}粮食 ${targetGrain} → ${typeof targetGrain === "number" ? targetGrain - amount : "—"}；
        ${TW.nameOf(actorCity(d.actorId))}粮食 ${ownGrain} → ${typeof ownGrain === "number" ? ownGrain + amount : "—"}。<small>后端要求目标库存充足、无敌对关系，且人物确实声明并知道所需事实。</small></p>`;
    }
    if (d.kind === "Trade") {
      const give = TW.stockOf("fac_caravan_league", d.giveResource)?.amount ?? "—";
      const take = TW.stockOf(d.targetId, d.takeResource)?.amount ?? "—";
      return `<p class="preview">相关资源　商队联盟 ${esc(TW.resourceName(d.giveResource))} ${give}；${TW.nameOf(d.targetId)} ${esc(TW.resourceName(d.takeResource))} ${take}。<small>后端按库存、隶属关系、关系强度与知识校验，实际以结算为准。</small></p>`;
    }
    if (d.kind === "Investigate") {
      return `<p class="preview">调查目标　${TW.jump(target)}　·　主题 ${esc(d.subject || "未填写")}<small>长行动：开始后按日推进进度，到期完成并产生真实信息结果（可能发现账外余粮）。</small></p>`;
    }
    const labels = {
      Rationing: "推行节粮：降低所在城市粮食与水需求，代价是稳定度。",
      OrganizeProduction: "组织生产：临时提升所在城市生产率，消耗木炭并持续数日。",
      Appease: "安抚民心：由祭司等角色主持，完成后提升城市稳定度。"
    };
    return `<p class="preview">目标城市　${TW.jump(target)}　·　${esc(labels[d.kind] || "")}<small>后端按角色权限、危机等级、冷却与资源校验，实际以结算为准。</small></p>`;
  }

  function formFields() {
    const d = S.draft;
    const resources = TW.ofKind("resource");
    const amountField = (name, label, value) =>
      `<label>${label}<input name="${name}" type="number" min="1" step="1" value="${esc(value)}"></label>`;
    if (d.kind === "OpenGranary" || d.kind === "RequestAid") {
      return amountField("amount", "粮食数量（石）", d.amount);
    }
    if (d.kind === "Investigate") {
      return `<label class="wide">调查主题<input name="subject" type="text" value="${esc(d.subject)}" placeholder="例如 granary"></label>`;
    }
    if (SELF_TARGET_KINDS.includes(d.kind)) {
      return `<p class="preview wide">此行动无需数量参数，由规则配置决定效果与持续天数。</p>`;
    }
    return `<label>付出资源<select name="giveResource">${list(resources, r => `<option value="${esc(r.id.replace(/^res_/, ""))}" ${d.giveResource === r.id.replace(/^res_/, "") ? "selected" : ""}>${TW.nameOf(r.id)}</option>`)}</select></label>
      ${amountField("giveAmount", "付出数量", d.giveAmount)}
      <label>换取资源<select name="takeResource">${list(resources, r => `<option value="${esc(r.id.replace(/^res_/, ""))}" ${d.takeResource === r.id.replace(/^res_/, "") ? "selected" : ""}>${TW.nameOf(r.id)}</option>`)}</select></label>
      ${amountField("takeAmount", "换取数量", d.takeAmount)}`;
  }

  function buildArgs() {
    const d = S.draft;
    if (d.kind === "OpenGranary" || d.kind === "RequestAid") return { amount: Number(d.amount) };
    if (d.kind === "Investigate") return { subject: d.subject };
    if (SELF_TARGET_KINDS.includes(d.kind)) return {};
    return {
      giveResource: d.giveResource, giveAmount: Number(d.giveAmount),
      takeResource: d.takeResource, takeAmount: Number(d.takeAmount)
    };
  }

  function validate(args) {
    if (SELF_TARGET_KINDS.includes(S.draft.kind)) {
      S.draft.targetId = actorCity(S.draft.actorId);
      return;
    }
    if (!S.draft.targetId) throw Error("请选择行动目标");
    if (S.draft.kind === "Investigate") {
      if (!args.subject) throw Error("请填写调查主题");
    } else if (S.draft.kind === "Trade") {
      if (!args.giveResource || !args.takeResource) throw Error("请选择付出与换取资源");
      if (!(args.giveAmount > 0) || !(args.takeAmount > 0)) throw Error("交易数量必须为正整数");
    } else if (!(args.amount > 0)) {
      throw Error("粮食数量必须为正整数");
    }
  }

  function paramValue(key, value) {
    if (typeof value === "boolean") return value ? "是" : "否";
    if (value === null || value === undefined) return "—";
    if (typeof value === "object") {
      const text = JSON.stringify(value);
      return text.length > 70 ? text.slice(0, 68) + "…" : text;
    }
    if (key === "entityId") return TW.rawName(value);
    return String(value);
  }

  function ruleCards() {
    return list(S.rules, r => {
      const meta = TW.policies[r.opcode] || { name: r.opcode, desc: "暂无说明", affects: "未记录", params: {} };
      const params = list(Object.entries(r.config || {}), ([key, value]) => {
        const label = meta.params[key] || key;
        return `<span class="param"><small>${esc(label)}</small><b title="${esc(paramValue(key, value))}">${esc(paramValue(key, value))}</b></span>`;
      });
      return `<div class="rule-card ${r.enabled ? "on" : "off"}">
        <div class="rule-head">
          <div><b>${esc(meta.name)}</b><small>${esc(r.opcode)} · 优先级 ${r.priority}</small></div>
          <button class="switch ${r.enabled ? "on" : ""}" data-rule="${esc(r.id)}" aria-pressed="${r.enabled}" title="${r.enabled ? "点击停用" : "点击启用"}"><i></i><span>${r.enabled ? "已启用" : "已停用"}</span></button>
        </div>
        <p>${esc(meta.desc)}</p>
        <p class="rule-meta"><span>可能影响</span>${esc(meta.affects)}</p>
        <details class="rule-params"><summary>生效参数（只读，${Object.keys(r.config || {}).length} 项）</summary><div class="param-grid">${params || "无参数"}</div></details>
      </div>`;
    });
  }

  function metricCards() {
    const m = S.data.metrics || {};
    const successRate = m.actionsTotal ? Math.round((m.actionsSucceeded / m.actionsTotal) * 100) : 0;
    return `<div class="metric-grid">
      <div class="metric"><small>世界日</small><b>${S.data.world.tickNo}</b></div>
      <div class="metric"><small>累计成功贸易</small><b>${TW.num(m.trades || 0)}</b></div>
      <div class="metric"><small>累计迁徙人数</small><b>${TW.num(m.migrations || 0)}</b></div>
      <div class="metric"><small>行动成功 / 失败</small><b>${TW.num(m.actionsSucceeded || 0)} / ${TW.num(m.actionsFailed || 0)} <em>${successRate}%</em></b></div>
      <div class="metric"><small>关系变化次数</small><b>${TW.num(m.relationChanges || 0)}</b></div>
      <div class="metric"><small>危机发生 / 解除</small><b>${TW.num(m.crisesStarted || 0)} / ${TW.num(m.crisesResolved || 0)}</b></div>
      <div class="metric"><small>有效事件（不含账本）</small><b>${TW.num(m.effectiveEvents || 0)}</b></div>
      <div class="metric"><small>累计未满足需求</small><b>${TW.num(Object.values(m.unmet || {}).reduce((a, b) => a + b, 0))}</b></div>
    </div>
    <h5>资源收支与未满足需求（累计）</h5>
    ${["grain", "water", "charcoal", "horse"].map(res => {
      const prod = m.produced?.[res] ?? 0, cons = m.consumed?.[res] ?? 0, spoil = m.spoiled?.[res] ?? 0, unmet = m.unmet?.[res] ?? 0;
      const price = m.prices?.[res];
      return `<div class="kv-row res-kv"><span>${esc(TW.resourceName(res))}</span><span>累计产 ${TW.num(prod)}</span><span>耗 ${TW.num(cons)}</span><span>损 ${TW.num(spoil)}</span><span>未满足 <b class="${unmet > 0 ? "neg" : ""}">${TW.num(unmet)}</b></span>${price ? `<span>价格指数 ${TW.pct(price, 0)}</span>` : ""}</div>`;
    }).join("")}
    <h5>异常诊断</h5>${diagnostics()}`;
  }

  function diagnostics() {
    const issues = [];
    const cities = S.data.cities || [];
    for (const s of S.data.stocks || []) {
      if (s.amount < 0) issues.push(`负库存：${TW.rawName(s.entityId)} ${TW.resourceName(s.resourceKey)} = ${s.amount}`);
    }
    for (const c of cities) {
      if (c.status === "abandoned" && (c.forecast?.grain?.dailyProduction || 0) > 0) issues.push(`${c.name} 已废弃但仍在生产`);
      if (c.unmetGrain > 0 || c.unmetWater > 0) issues.push(`${c.name} 存在未满足需求：粮 ${c.unmetGrain} · 水 ${c.unmetWater}`);
      if (c.status !== "active" && c.crisisLevel === 0) issues.push(`${c.name} 状态异常：${c.status} 但危机等级为 0`);
    }
    if (S.data.world.status === "ended") issues.push("世界已进入终局：所有城市均已废弃，模拟停止结算。");
    const recent = S.events.filter(e => e.tickNo > S.data.world.tickNo - 30 && e.class !== "Ledger");
    if (S.data.world.tickNo >= 30 && !recent.length) issues.push("最近 30 日没有非账本事件，请检查是否有可行动主体或世界是否已终局。");
    return issues.length ? `<ul class="diag-list">${list(issues, i => `<li>${esc(i)}</li>`)}</ul>` : `<p class="live">未发现模拟异常：无负库存、无废弃城市继续生产、无未记录的需求缺口。</p>`;
  }

  function cityTable() {
    const cities = S.data.cities || [];
    if (!cities.length) return `<p class="muted">暂无城市数据。</p>`;
    return `<div class="table-wrap"><table class="data-table"><thead><tr>
      <th>城市</th><th>状态</th><th>人口</th><th>稳定度</th><th>粮 / 水</th><th>日产量 / 消耗</th><th>预测</th></tr></thead><tbody>
      ${list(cities, c => {
        const g = c.forecast?.grain || {}, w = c.forecast?.water || {};
        return `<tr>
          <td><button class="link" data-city-open="${esc(c.entityId)}">${esc(c.name)} ↗</button></td>
          <td>${TW.cityTag(c.entityId)}</td>
          <td>${TW.num(c.population)} <small>初 ${TW.num(c.initialPopulation)}</small></td>
          <td>${TW.pct(c.stabilityBp, 0)}</td>
          <td>${TW.num(g.current)} / ${TW.num(w.current)}</td>
          <td>粮 ${TW.num(g.dailyProduction)} / ${TW.num(g.dailyConsumption)}　水 ${TW.num(w.dailyProduction)} / ${TW.num(w.dailyConsumption)}</td>
          <td>粮 ${esc(g.risk || "—")}${g.daysLeft !== null && g.daysLeft !== undefined ? `（${g.daysLeft} 日）` : ""}　水 ${esc(w.risk || "—")}${w.daysLeft !== null && w.daysLeft !== undefined ? `（${w.daysLeft} 日）` : ""}</td>
        </tr>`;
      })}</tbody></table></div>`;
  }

  function activeActions() {
    const rows = S.data.activeActions || [];
    if (!rows.length) return `<p class="muted">当前没有进行中的长行动。</p>`;
    return list(rows, a => `<div class="active-row">
      <div class="ar-top"><button class="link" data-person="${esc(a.actorId)}">${TW.nameOf(a.actorId)}</button><b>${esc(TW.actions[a.kind] || a.kind)}</b><small>${a.targetId ? TW.jump(a.targetId) : "未记录"} · 第 ${a.startedTick} → ${a.dueTick} 日</small></div>
      <span class="mini-progress"><i data-v="${a.progressBp}"></i></span>
      <small>${a.progressBp}%</small></div>`);
  }

  function runFeedback() {
    const r = S.lastRun;
    if (!r) return `<p class="muted">使用底部时间栏或上方按钮推进时间；推进后会在这里显示结果摘要。</p>`;
    const counts = {};
    for (const e of S.runEvents) {
      if (e.class === "Ledger" && e.kind !== "DailySettled") continue;
      if (e.kind === "DailySettled") continue;
      counts[e.kind] = (counts[e.kind] || 0) + 1;
    }
    const kindSummary = list(Object.entries(counts), ([kind, n]) => `<span class="pill">${esc(TW.kinds[kind] || kind)} ×${n}</span>`);
    return `<div class="run-summary">
      <div class="rs-nums">
        <div><small>推进区间</small><b>第 ${r.fromTick} → ${r.toTick} 日</b></div>
        <div><small>执行行动</small><b class="pos">${r.executed}</b></div>
        <div><small>拒绝行动</small><b class="${r.rejected ? "neg" : ""}">${r.rejected}</b></div>
        <div><small>决策降级</small><b>${r.degraded ? "发生" : "未发生"}</b></div>
      </div>
      <div class="pills">${kindSummary || `<span class="muted">本次未新增非账本事件</span>`}</div>
    </div>`;
  }

  function recentProposals() {
    const rows = S.proposals.slice(0, 30);
    if (!rows.length) return `<p class="muted">暂无提案记录。</p>`;
    return `<div class="prop-list">${rows.map(p => `<div class="prop-row">
      <span class="pr-who">${TW.jump(p.actorId)} <b>${esc(TW.actions[p.kind] || p.kind)}</b> → ${esc(TW.nameOf(p.targetId))}</span>
      <small class="${p.status === "executed" ? "pos" : p.status === "rejected" ? "neg" : ""}">${p.issuer === "author" ? "作者 · " : p.issuer === "agent" ? "模型 · " : p.issuer === "character" ? "人物 · " : ""}${esc(TW.statusName[p.status] || p.status)} ${esc(TW.reasons[p.reason] || p.reason || "")}</small>
    </div>`).join("")}</div>`;
  }

  function deltaPanel() {
    const d = S.delta;
    if (!d || !d.items.length) return `<p class="muted">尚未检测到跨日变化。推进 1 日后，这里会列出城市资源、危机、人口、关系与行动的前后对比。</p>`;
    return `<div class="delta-summary">第 ${d.fromTick} → ${d.toTick} 日共 <b>${d.items.length}</b> 项变化</div>
      <div class="delta-list">${d.items.map(TW.deltaItemHtml).join("")}</div>`;
  }

  TW.consoleView = function consoleView() {
    const d = S.draft;
    const t = TW.timeInfo();
    return `<section class="page console-page" data-scroll="console">
      <header class="console-hero glass">
        <div class="ch-left">
          <span class="eyebrow">SIMULATION CONTROL</span>
          <h1>世界控制台</h1>
          <p>观察模拟、推进时间、调整规则，或以作者身份干预人物与世界。所有数字均来自真实模拟结果。</p>
        </div>
        <div class="console-status">
          <div><small>当前 Tick</small><b>第 ${t.tick} 日</b></div>
          <div><small>世界时间</small><b>第 ${t.year} 年 · ${t.season}季 · 第 ${t.seasonDay} 日</b></div>
          <div><small>运行状态</small><b class="${S.playing ? "live" : ""}">${S.busy ? "同步中" : S.playing ? "自动推进中" : "已暂停"}</b></div>
          <div class="cs-actions">
            <button class="btn-primary" data-action="step" ${S.busy || S.playing ? "disabled" : ""}>推进 1 日</button>
            <button class="btn-ghost" data-action="batch" ${S.busy || S.playing ? "disabled" : ""}>快进 30 日</button>
          </div>
        </div>
      </header>
      <div class="console-grid">
        <div class="col col-main">
          <section class="panel glass">
            <div class="panel-title"><h3>最近一次推进</h3><small>${S.lastRun ? esc(S.lastRun.runId) : ""}</small></div>
            ${runFeedback()}
          </section>
          <section class="panel glass">
            <div class="panel-title"><h3>最近变化</h3><small>前后快照对比 + 新增事件</small></div>
            ${deltaPanel()}
          </section>
          <section class="panel glass">
            <div class="panel-title"><h3>世界运行总览</h3></div>
            ${metricCards()}
          </section>
          <section class="panel glass">
            <div class="panel-title"><h3>城市运行状态</h3></div>
            ${cityTable()}
          </section>
          <section class="panel glass">
            <div class="panel-title"><h3>进行中的长行动</h3></div>
            ${activeActions()}
          </section>
          <section class="panel glass">
            <div class="panel-title"><h3>提案记录</h3><small>最近 30 条</small></div>
            ${recentProposals()}
          </section>
        </div>
        <div class="col col-side">
          <section class="panel glass" id="intervenePanel">
            <div class="panel-title"><h3>作者干预</h3><small>提交后于下一日结算时校验执行</small></div>
            <form class="intervene-form" autocomplete="off">
              <label>行动类型<select name="kind">${list(Object.entries(TW.actions), ([k, label]) => `<option value="${esc(k)}" ${d.kind === k ? "selected" : ""}>${esc(label)}</option>`)}</select></label>
              <label>执行人物<select name="actorId">${list(S.people, p => `<option value="${esc(p.entity.id)}" ${d.actorId === p.entity.id ? "selected" : ""}>${TW.rawName(p.entity.id)}（${esc(p.profile.role)}）</option>`)}</select></label>
              <label class="wide">行动目标<select name="targetId">${targetOptions(d.kind)}</select></label>
              ${formFields()}
              ${preview()}
              <div class="facts-box wide" id="factsBox"><small>读取人物知识…</small></div>
              <details class="advanced wide" ${d.advanced ? "open" : ""}>
                <summary>高级 JSON 编辑（默认折叠）</summary>
                <label>参数 args JSON<textarea name="args" rows="2">${esc(d.argsJSON || "")}</textarea></label>
                <label>事实 facts JSON<textarea name="factsJson" rows="2">${esc(d.factsJSON || "")}</textarea></label>
                <small>直接编辑时会覆盖上方表单生成的结构化参数；后端参数结构保持不变。</small>
              </details>
              <button class="btn-primary wide" type="submit">提交提案 · 下一日结算</button>
            </form>
          </section>
          <section class="panel glass">
            <div class="panel-title"><h3>规则参数与开关</h3><small>后端仅支持启停，参数只读</small></div>
            <div class="rule-list">${ruleCards()}</div>
          </section>
        </div>
      </div>
    </section>`;
  };

  TW.bindForm = function bindForm() {
    const form = $(".intervene-form");
    if (!form) return;
    const sync = () => {
      const d = S.draft;
      for (const key of ["kind", "actorId", "targetId", "amount", "subject", "giveResource", "giveAmount", "takeResource", "takeAmount", "args", "factsJson"]) {
        const el = form.elements[key];
        if (el) d[key === "args" ? "argsJSON" : key === "factsJson" ? "factsJSON" : key] = el.value;
      }
      d.facts = Array.from(form.querySelectorAll('input[name="facts"]:checked'), el => el.value);
      d.advanced = !!form.querySelector(".advanced")?.open;
    };
    const renderFacts = knowledge => {
      const box = $("#factsBox");
      if (!box) return;
      const known = (knowledge || []).filter(k => !k.revokedTick && k.knownTick <= (S.data?.world.tickNo ?? 0));
      const required = { RequestAid: "gray_port_surplus", Investigate: "granary_gap", Trade: "north_needs_horses" }[S.draft.kind];
      box.innerHTML = `<small class="facts-title">事实引用（后端会校验人物是否确实知道${required ? `；本行动通常需要 ${esc(required)}` : ""}）</small>
        ${list(known, k => `<label class="fact-check"><input type="checkbox" name="facts" value="${esc(k.factKey)}" ${S.draft.facts.includes(k.factKey) ? "checked" : ""}><span>${esc(k.claim)} <small>${esc(TW.knowledgeClass[k.class] || k.class)}</small></span></label>`) || `<small class="muted">该人物暂无可用知识记录。</small>`}`;
    };
    const loadFacts = async () => {
      const id = S.draft.actorId;
      if (!S.knowledgeCache[id]) {
        try { S.knowledgeCache[id] = await api(`characters/${encodeURIComponent(id)}/knowledge`); }
        catch (err) { TW.notify(err.message, true); return; }
      }
      if (S.draft.actorId === id) renderFacts(S.knowledgeCache[id]);
    };

    form.addEventListener("input", e => {
      if (e.target.name === "facts" && e.target.type === "checkbox") { sync(); return; }
      sync();
    });
    form.addEventListener("change", e => {
      sync();
      if (e.target.name === "kind") {
        const own = actorCity(S.draft.actorId);
        const defaults = {
          OpenGranary: [TW.capital, "50"], RequestAid: [TW.port, "120"],
          Investigate: [own, "30"], Trade: ["fac_northern_warlords", "10"],
          Rationing: [own, "0"], OrganizeProduction: [own, "0"], Appease: [own, "0"]
        }[S.draft.kind];
        S.draft.targetId = defaults[0];
        if (S.draft.kind === "Trade") { S.draft.giveAmount = defaults[1]; S.draft.takeAmount = "30"; S.draft.amount = defaults[1]; }
        else S.draft.amount = defaults[1];
        S.draft.facts = [];
        S.draft.argsJSON = JSON.stringify(buildArgs());
        S.draft.factsJSON = "[]";
        TW.preserve(TW.render);
      } else if (e.target.name === "actorId") {
        S.draft.facts = [];
        if (SELF_TARGET_KINDS.includes(S.draft.kind)) {
          S.draft.targetId = actorCity(S.draft.actorId);
          S.draft.argsJSON = JSON.stringify(buildArgs());
          TW.preserve(TW.render);
        }
        loadFacts();
      } else if (e.target.name === "targetId" || e.target.name === "giveResource" || e.target.name === "takeResource") {
        S.draft.argsJSON = JSON.stringify(buildArgs());
        TW.preserve(TW.render);
      }
    });
    form.querySelector(".advanced")?.addEventListener("toggle", () => {
      if (form.querySelector(".advanced").open && !S.draft.argsJSON) {
        S.draft.argsJSON = JSON.stringify(buildArgs());
        S.draft.factsJSON = JSON.stringify(S.draft.facts);
        form.elements.args.value = S.draft.argsJSON;
        form.elements.factsJson.value = S.draft.factsJSON;
      }
      S.draft.advanced = form.querySelector(".advanced").open;
    });
    form.addEventListener("submit", e => {
      e.preventDefault();
      sync();
      TW.update(async () => {
        let args, facts;
        if (S.draft.advanced) {
          try {
            args = JSON.parse(S.draft.argsJSON || "{}");
            facts = JSON.parse(S.draft.factsJSON || "[]");
          } catch { throw Error("高级 JSON 格式不正确"); }
          if (!args || typeof args !== "object" || Array.isArray(args) || !Array.isArray(facts)) {
            throw Error("参数应为对象，事实引用应为数组");
          }
        } else {
          args = buildArgs();
          facts = S.draft.facts.slice();
        }
        validate(args);
        const targetId = S.draft.targetId;
        await api("proposals", { actorId: S.draft.actorId, kind: S.draft.kind, targetId, args, facts });
        return "提案已排队，下一日检查执行结果";
      });
    });
    loadFacts();
  };
})();
