(() => {
  "use strict";

  const WORLD = "ash-kingdom";
  const routes = ["world", "characters", "timeline", "simulation", "intervene"];
  const state = { world: null, lastRun: null, model: "未配置" };

  const el = (tag, text = "", cls = "") => {
    const node = document.createElement(tag);
    if (text) node.textContent = text;
    if (cls) node.className = cls;
    return node;
  };

  const api = async (path, options = {}) => {
    const response = await fetch(path, {
      ...options,
      headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(body.error || body.code || `HTTP ${response.status}`);
    return body;
  };

  const idem = (prefix) => `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  const status = (message, error = false) => {
    const node = document.getElementById("status");
    node.textContent = message;
    node.classList.toggle("error", error);
  };

  function table(headers, rows) {
    const root = el("table");
    const thead = el("thead");
    const headRow = el("tr");
    headers.forEach((h) => headRow.append(el("th", h)));
    thead.append(headRow);
    const tbody = el("tbody");
    rows.forEach((cells) => {
      const tr = el("tr");
      cells.forEach((cell) => {
        const td = el("td");
        if (cell && typeof cell === "object" && cell.nodeType) td.append(cell);
        else td.textContent = cell == null ? "–" : String(cell);
        tr.append(td);
      });
      tbody.append(tr);
    });
    root.append(thead, tbody);
    return root;
  }

  async function loadWorld() {
    try {
      state.world = await api(`/api/v2/worlds/${WORLD}/state`);
      document.getElementById("worldTitle").textContent = state.world.world.name;
      document.getElementById("tickLabel").textContent = `第 ${state.world.world.tickNo} 日`;
      document.getElementById("seqLabel").textContent = `seq ${state.world.world.headSeq}`;
      status(`世界已载入，事件 ${state.world.eventCount} 条。`);
      try {
        const rules = await api(`/api/v2/worlds/${WORLD}/rules`);
        state.model = rules.some((r) => r.opcode === "ALLOW_REQUEST_AID" && r.enabled) ? "规则可用" : "规则受限";
      } catch (_) { /* 规则读取失败不影响首屏 */ }
      document.getElementById("modelLabel").textContent = `模型：${state.model}`;
    } catch (err) {
      status(`尚未创建世界：${err.message}`, true);
    }
  }

  async function createWorld() {
    status("正在创建灰烬王国…");
    try {
      await api("/api/v2/worlds", {
        method: "POST",
        headers: { "Idempotency-Key": idem("create") },
        body: JSON.stringify({ key: "ash-kingdom" }),
      });
      await loadWorld();
      await renderAll();
    } catch (err) {
      status(`创建失败：${err.message}`, true);
    }
  }

  async function run(count, label) {
    if (!state.world) {
      status("请先创建世界。", true);
      return;
    }
    status(`${label} 进行中…`);
    try {
      state.lastRun = await api(`/api/v2/worlds/${WORLD}/runs`, {
        method: "POST",
        headers: { "Idempotency-Key": idem("run") },
        body: JSON.stringify({ mode: count === 1 ? "step" : "batch", count }),
      });
      await loadWorld();
      await renderAll();
      status(`${label} 完成：第 ${state.lastRun.fromTick} → ${state.lastRun.toTick} 日，执行 ${state.lastRun.executed}，拒绝 ${state.lastRun.rejected}${state.lastRun.degraded ? "，发生降级" : ""}。`);
    } catch (err) {
      status(`${label} 失败：${err.message}`, true);
    }
  }

  async function renderWorld() {
    const root = document.getElementById("worldCards");
    root.replaceChildren();
    if (!state.world) return;
    const cards = [
      ["世界日", state.world.world.tickNo], ["事件序号", state.world.world.headSeq],
      ["实体", state.world.entityCount], ["人物", state.world.characterCount],
      ["关系", state.world.relationCount], ["规则", state.world.ruleCount],
    ];
    cards.forEach(([label, value]) => {
      const card = el("div", "", "card");
      card.append(el("span", label), el("strong", String(value)));
      root.append(card);
    });

    document.getElementById("stocks").replaceChildren(table(
      ["实体", "资源", "数量", "单位"],
      state.world.stocks.map((s) => [s.entityId, s.resourceKey, s.amount, s.unit]),
    ));

    const relations = await api(`/api/v2/worlds/${WORLD}/relations`).catch(() => []);
    document.getElementById("relations").replaceChildren(table(
      ["起点", "关系", "终点", "强度"],
      relations.map((r) => [r.srcId, r.kind, r.dstId, r.strength]),
    ));
  }

  async function renderCharacters() {
    const root = document.getElementById("characters");
    root.replaceChildren(el("p", "读取人物…"));
    const characters = await api(`/api/v2/worlds/${WORLD}/characters`).catch(() => []);
    root.replaceChildren();
    for (const item of characters) {
      const card = el("div", "", "card char");
      card.append(el("h3", `${item.entity.name} · ${item.profile.role}`));
      card.append(el("p", item.profile.persona));
      item.goals.forEach((goal) => card.append(el("span", `目标：${goal.description}（优先级 ${goal.priority}）`, "tag")));
      const [memories, knowledge, view] = await Promise.all([
        api(`/api/v2/worlds/${WORLD}/characters/${item.entity.id}/memory`).catch(() => []),
        api(`/api/v2/worlds/${WORLD}/characters/${item.entity.id}/knowledge`).catch(() => []),
        api(`/api/v2/worlds/${WORLD}/characters/${item.entity.id}/view`).catch(() => null),
      ]);
      knowledge.forEach((k) => card.append(el("span", `${k.class}: ${k.claim}`, `tag ${k.class.toLowerCase()}`)));
      memories.slice(0, 3).forEach((m) => card.append(el("span", `记忆：${m.summary}`, "tag")));
      if (view) card.append(el("p", `可见动作：${view.allowedActions.join(" / ")}`));
      root.append(card);
    }
  }

  async function renderTimeline() {
    const root = document.getElementById("timeline");
    root.replaceChildren(el("p", "读取事件…"));
    const events = await api(`/api/v2/worlds/${WORLD}/events?limit=200`).catch(() => []);
    const rows = events.map((event) => [
      event.seq, event.tickNo, event.actorId || "—", event.kind, event.summary, event.causeSeq || "—",
    ]);
    root.replaceChildren(table(["seq", "日", "主体", "类型", "摘要", "原因 seq"], rows));
  }

  async function renderSimulation() {
    const result = document.getElementById("runResult");
    const proposals = document.getElementById("runProposals");
    result.replaceChildren();
    if (!state.lastRun) result.textContent = "尚未运行。";
    else {
      result.append(el("p", `运行 ${state.lastRun.runId}：${state.lastRun.fromTick} → ${state.lastRun.toTick} 日`));
      result.append(el("p", `事件区间 ${state.lastRun.fromSeq} → ${state.lastRun.toSeq}；执行 ${state.lastRun.executed}，拒绝 ${state.lastRun.rejected}，降级 ${state.lastRun.degraded ? "是" : "否"}`));
    }
    const items = await api(`/api/v2/worlds/${WORLD}/proposals`).catch(() => []);
    proposals.replaceChildren(table(
      ["提案", "主体", "类型", "状态", "原因"],
      items.slice(0, 30).map((p) => [p.id.slice(-12), p.actorId || "—", p.kind, p.status, p.reason || "—"]),
    ));
  }

  async function renderIntervene() {
    const characters = await api(`/api/v2/worlds/${WORLD}/characters`).catch(() => []);
    const actorSelect = document.getElementById("proposalActor");
    actorSelect.replaceChildren(...characters.map((c) => new Option(c.entity.name, c.entity.id)));

    const rules = await api(`/api/v2/worlds/${WORLD}/rules`).catch(() => []);
    const root = document.getElementById("rules");
    root.replaceChildren();
    rules.forEach((rule) => {
      const row = el("div", "", "rule-row");
      row.append(el("span", `${rule.opcode} · 优先级 ${rule.priority}`));
      const button = el("button", rule.enabled ? "停用" : "启用");
      button.type = "button";
      button.addEventListener("click", async () => {
        button.disabled = true;
        try {
          await api(`/api/v2/worlds/${WORLD}/rules/${rule.id}`, {
            method: "PUT",
            body: JSON.stringify({ enabled: !rule.enabled }),
          });
          await renderIntervene();
          await loadWorld();
        } catch (err) {
          status(`规则切换失败：${err.message}`, true);
        }
      });
      row.append(button);
      root.append(row);
    });
  }

  async function renderAll() {
    const route = (location.hash || "#world").slice(1);
    routes.forEach((name) => {
      document.getElementById(`view-${name}`).classList.toggle("active", name === route);
      document.querySelectorAll("[data-route]").forEach((link) => {
        link.classList.toggle("active", link.dataset.route === route);
      });
    });
    if (!state.world) return;
    if (route === "world") await renderWorld();
    if (route === "characters") await renderCharacters();
    if (route === "timeline") await renderTimeline();
    if (route === "simulation") await renderSimulation();
    if (route === "intervene") await renderIntervene();
  }

  document.getElementById("createBtn").addEventListener("click", createWorld);
  document.getElementById("stepBtn").addEventListener("click", () => run(1, "单步"));
  document.getElementById("batchBtn").addEventListener("click", () => run(30, "30 日批量"));
  document.getElementById("refreshBtn").addEventListener("click", async () => {
    await loadWorld();
    await renderAll();
  });
  window.addEventListener("hashchange", renderAll);

  document.getElementById("proposalForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const parseJSON = (value, fallback) => {
      try { return JSON.parse(value || "null") ?? fallback; } catch (_) { return fallback; }
    };
    const payload = {
      actorId: document.getElementById("proposalActor").value,
      kind: document.getElementById("proposalKind").value,
      targetId: document.getElementById("proposalTarget").value,
      args: parseJSON(document.getElementById("proposalArgs").value, {}),
      facts: parseJSON(document.getElementById("proposalFacts").value, []),
    };
    try {
      await api(`/api/v2/worlds/${WORLD}/proposals`, {
        method: "POST",
        headers: { "Idempotency-Key": idem("proposal") },
        body: JSON.stringify(payload),
      });
      status("提案已排队，执行单步后生效。");
    } catch (err) {
      status(`提交失败：${err.message}`, true);
    }
  });

  loadWorld().then(renderAll);
})();
