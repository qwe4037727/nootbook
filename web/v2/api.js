(function () {
  "use strict";
  // 共享命名空间：所有前端模块都挂到 window.TW，避免全局变量冲突。
  const TW = window.TW || (window.TW = {});

  TW.base = "/api/v2/worlds/ash-kingdom";
  TW.$ = selector => document.querySelector(selector);
  TW.$$ = selector => Array.from(document.querySelectorAll(selector));
  TW.esc = value => String(value ?? "").replace(/[&<>"']/g, ch => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
  }[ch]));
  TW.list = (array, fn) => (array || []).map(fn).join("");
  TW.num = value => (value === null || value === undefined || value === "" || Number.isNaN(Number(value))) ? "—" : Number(value).toLocaleString("zh-CN");
  TW.pct = (bp, digits = 1) => (bp === null || bp === undefined) ? "—" : (Number(bp) / 100).toFixed(digits) + "%";
  TW.signed = value => (Number(value) > 0 ? "+" : "") + Number(value);
  TW.clamp = (v, a, b) => Math.max(a, Math.min(b, v));

  // 统一 API 入口。所有请求都走同源，符合后端 CSP 的 connect-src 'self'。
  TW.api = async function api(path, body, method) {
    const url = path.startsWith("/") ? path : TW.base + "/" + path;
    const options = {};
    if (body !== undefined) {
      options.method = method || "POST";
      options.headers = { "Content-Type": "application/json" };
      // 写操作需要幂等键；读取请求不带 body。
      if (options.method !== "GET") options.headers["Idempotency-Key"] = crypto.randomUUID();
      options.body = JSON.stringify(body);
    }
    let response;
    try {
      response = await fetch(url, options);
    } catch (err) {
      throw new Error("无法连接世界服务：" + err.message);
    }
    let value;
    try {
      value = await response.json();
    } catch {
      throw new Error("世界服务返回了无法解析的内容");
    }
    if (!response.ok) {
      if (path === "state" && value.code === "world_not_found") TW.S.missing = true;
      throw new Error(value.error || value.code || ("请求失败 " + response.status));
    }
    return value;
  };

  // 事件类型中文名，仅做展示翻译，不改变后端语义。
  TW.kinds = {
    WorldCreated: "世界创立",
    DailySettled: "每日结算",
    SeasonChanged: "时令更替",
    DroughtBegan: "旱灾形成",
    DroughtEnded: "旱灾结束",
    DroughtChanged: "旱情变化",
    ResourceChanged: "物资变动",
    FoodShortageAlert: "城市危机",
    CrisisRelieved: "危机缓解",
    CityDeclining: "城市衰败",
    CivilizationEnded: "文明终结",
    PopulationChanged: "人口变化",
    PopulationDied: "人口死亡",
    MigrationOccurred: "人口迁徙",
    CharacterRelocated: "人物迁移",
    CharacterDisplaced: "人物流离",
    MarketPriceChanged: "价格变化",
    MarketScouted: "打探行情",
    AidRequested: "粮食求援",
    TradeExecuted: "贸易达成",
    GranaryOpened: "开仓调粮",
    FactionAid: "势力赈济",
    ActionStarted: "行动开始",
    ActionCompleted: "行动完成",
    ActionCancelled: "行动中止",
    ActionRejected: "行动受阻",
    GoalUpdated: "目标更新",
    GoalCreated: "新目标产生",
    RelationChanged: "关系变化",
    SocialInteractionOccurred: "人物互动",
    AgentDegraded: "决策降级",
    InvestigationStarted: "调查开始",
    InvestigationCompleted: "调查完成"
  };
  TW.actions = {
    OpenGranary: "开仓", RequestAid: "求援", Investigate: "调查", Trade: "交易",
    Rationing: "节粮", OrganizeProduction: "组织生产", Appease: "安抚民心", FactionAid: "赈济",
    GatherMarketInfo: "打探行情", ShareInformation: "分享消息", OfferHelp: "主动援助", FactionTrade: "势力贸易"
  };
  TW.reasons = {
    RULE_REJECTED: "规则或资源条件不满足",
    KNOWLEDGE_DENIED: "缺少所需知识",
    PERMISSION_DENIED: "权限不足",
    RELATION_REFUSED: "关系条件不满足",
    PRICE_REFUSED: "价格不在可接受范围",
    ACTION_LIMIT: "超过行动上限"
  };
  TW.knowledgeClass = {
    Observed: "已观察事实",
    Hypothesis: "推测性知识",
    Revoked: "已撤销"
  };
  TW.statusName = {
    active: "进行中", ready: "待执行", executed: "已执行", rejected: "已拒绝",
    pending: "待执行", completed: "已完成", failed: "已失败", invalid: "已失效",
    abandoned: "已废弃", declining: "衰败中", displaced: "流离失所", revoked: "已撤销",
    cancelled: "已中止", resolved: "已解除"
  };
  TW.seasons = { spring: "春", summer: "夏", autumn: "秋", winter: "冬" };
  TW.seasonOrder = ["spring", "summer", "autumn", "winter"];
  TW.crisisLevels = ["正常", "储备紧张", "资源短缺", "严重短缺", "饥荒/缺水危机", "社会失序", "城市衰败", "城市废弃"];
  TW.crisisClass = level => level >= 6 ? "abandon" : level >= 4 ? "danger" : level >= 2 ? "shortage" : level >= 1 ? "tense" : "calm";
  TW.resourceName = key => ({ grain: "粮食", water: "水", charcoal: "木炭", horse: "马匹" }[key] || key || "物资");
  TW.resourceUnit = key => ({ grain: "石", water: "桶", charcoal: "车", horse: "匹" }[key] || "");
  TW.forecastRiskClass = risk => ({ "耗尽": "danger", "短缺": "danger", "紧张": "tense", "恢复中": "live", "稳定": "calm" }[risk] || "calm");

  // ---------- 视觉资产映射（本地静态资源，同一实体恒定对应同一资产） ----------
  TW.sceneClass = id => ({
    city_ash_capital: "scene-capital", city_gray_port: "scene-port", city_wasteland_fort: "scene-fort"
  }[id] || "scene-capital");

  // portraits.png 为 3×2 精灵图：上排 城主/粮官/商队首领，下排 北境使者/祭司/无名旅人。
  TW.portraitPos = {
    char_han_jin: "0% 0%", char_su_he: "50% 0%", char_luo_sha: "100% 0%",
    char_tuoba: "0% 100%", char_zhu_shuang: "50% 100%"
  };
  TW.portrait = function portrait(id, cls) {
    const pos = TW.portraitPos[id] || "100% 100%";
    return `<i class="portrait ${cls || ""}" data-portrait="${pos}" aria-hidden="true"></i>`;
  };

  TW.eventArt = function eventArt(kind) {
    if (["DroughtBegan", "DroughtChanged", "DroughtEnded", "SeasonChanged"].includes(kind)) return "art-drought";
    if (["FoodShortageAlert", "CrisisRelieved", "CityDeclining", "CivilizationEnded", "PopulationDied", "PopulationChanged", "ResourceChanged"].includes(kind)) return "art-famine";
    if (["AidRequested", "GranaryOpened", "TradeExecuted", "FactionAid", "FactionTrade", "MarketScouted", "MarketPriceChanged"].includes(kind)) return "art-caravan";
    if (["MigrationOccurred", "CharacterRelocated", "CharacterDisplaced"].includes(kind)) return "art-exodus";
    if (["RelationChanged", "SocialInteractionOccurred", "ActionStarted", "ActionCompleted", "ActionCancelled", "ActionRejected", "GoalUpdated", "GoalCreated", "AgentDegraded"].includes(kind)) return "art-council";
    if (kind === "WorldCreated") return "art-map";
    return "art-none";
  };

  TW.eventCategory = function eventCategory(kind) {
    if (["FoodShortageAlert", "CrisisRelieved", "CityDeclining", "CivilizationEnded"].includes(kind)) return "crisis";
    if (["DroughtBegan", "DroughtChanged", "DroughtEnded", "SeasonChanged"].includes(kind)) return "nature";
    if (["TradeExecuted", "AidRequested", "GranaryOpened", "FactionAid", "FactionTrade", "MarketScouted", "MarketPriceChanged"].includes(kind)) return "trade";
    if (["RelationChanged", "SocialInteractionOccurred", "GoalUpdated", "GoalCreated"].includes(kind)) return "social";
    if (["PopulationDied", "PopulationChanged", "MigrationOccurred", "CharacterRelocated", "CharacterDisplaced"].includes(kind)) return "pop";
    if (["ActionStarted", "ActionCompleted", "ActionCancelled", "ActionRejected", "AgentDegraded"].includes(kind)) return "action";
    if (["ResourceChanged"].includes(kind)) return "supply";
    if (kind === "WorldCreated") return "world";
    return "other";
  };
  TW.catLabel = { crisis: "危机", nature: "天时", trade: "贸易", social: "社会", pop: "民生", action: "行动", supply: "物资", world: "起源", other: "纪事" };
  TW.catGlyph = { crisis: "⚠", nature: "☼", trade: "⚖", social: "✦", pop: "♟", action: "➤", supply: "◈", world: "◉", other: "·" };

  // 城市简介仅作世界观展示文案，不参与模拟，也不代表任何数值结果。
  TW.cityIntro = {
    city_ash_capital: "王都烬城，依山筑城、墙垣三重。王廷与灰烬教会皆驻于此，是全王国的粮仓与权柄所在。",
    city_gray_port: "西南海湾深处的商港灰港，石塔守望海口。商队联盟的船帆与驼铃在此交汇，也是危机中流民最后的去处。",
    city_wasteland_fort: "北境熔岩高地边缘的要塞荒原堡，扼守王国北门。土地贫瘠、水源稀缺，却挡在灰烬与王畿之间。"
  };
  TW.factionGlyph = { fac_royal_court: "♛", fac_ash_church: "✦", fac_caravan_league: "⚖", fac_northern_warlords: "⚔" };
  TW.factionIntro = {
    fac_royal_court: "王国正统的执掌者，以王都为根基号令诸城。",
    fac_ash_church: "在灰烬与旱灾中重生的教团，于王国东境布道施赈。",
    fac_caravan_league: "往来各城之间的商队同盟，以灰港为家，唯利是图亦重信义。",
    fac_northern_warlords: "盘踞北境高地的军阀，与王廷敌对，却也是荒原堡名义上的屏障。"
  };
  TW.cityRoleGlyph = { 首都: "♛", 商港: "⚓", 北境要塞: "⛨" };

  // ---------- 规则说明（只读展示） ----------
  TW.policies = window.TW.policies || {};
  const P = TW.policies;
  P.DAILY_CONSUMPTION = {
    name: "日常消耗", desc: "按人口计算每日粮食、水与冬季木炭消耗（千分比/人）。", affects: "全部未废弃城市",
    params: { grainPerPersonMilli: "人均粮食/千人·日", waterPerPersonMilli: "人均水/千人·日", winterCharcoalPerPersonMilli: "冬季人均木炭/千人·日" }
  };
  P.RESOURCE_PRODUCTION = {
    name: "资源生产", desc: "按实体配置的产能基础值 × 季节系数 × 旱情系数 × 人口劳力 × 城市生产率计算日产量；超过容量溢出，按损耗率腐烂。",
    affects: "配置中的城市与势力", params: { entities: "各实体产能配置", seasonFactors: "季节系数", capacity: "库存容量", spoilageBp: "每日损耗（万分比）" }
  };
  P.DROUGHT_EFFECT = {
    name: "旱灾与气候", desc: "旱情指数随机游走并向均值回归，形成/持续/加剧/缓解/结束；旱情降低降雨并影响粮食与水的产量。",
    affects: "产量、季节与全王国环境", params: {
      seasonLength: "每季天数", yearLength: "每年天数", startSeason: "起始季节", startDroughtBp: "初始旱情（万分比）",
      droughtDriftBp: "每日随机漂移", droughtRecoveryBp: "高旱情恢复项", droughtMeanBp: "旱情长期均值",
      droughtAlertStepBp: "旱情播报步长", droughtBeganBp: "旱灾形成阈值", droughtEndedBp: "旱灾结束阈值",
      baseRainfallBp: "基准降雨", rainDroughtSensitivityBp: "降雨对旱情敏感度", grainSensitivityBp: "粮食对旱情敏感度",
      waterSensitivityBp: "水对旱情敏感度", seasonRainBp: "季节降雨系数"
    }
  };
  P.POPULATION_DYNAMICS = {
    name: "人口动态", desc: "出生、自然死亡、饥荒/缺水死亡与危机驱动的迁移（人数守恒）。", affects: "全部未废弃城市",
    params: {
      birthBp: "出生率（万分比）", deathBp: "自然死亡率（万分比）", famineDeathBp: "饥荒死亡率（万分比）",
      thirstDeathBp: "缺水死亡率（万分比）", migrationBp: "危机迁移比例（万分比）", migrationCrisisLevel: "迁移触发危机等级",
      populationEventMinDelta: "人口事件最小变化人数"
    }
  };
  P.CRISIS_LIFECYCLE = {
    name: "危机生命周期", desc: "综合未满足需求、储备天数、替代资源、援助与人口规模计算压力，带滞回地晋升/缓解；严重危机演化为失序、衰败与废弃，可逆转恢复。",
    affects: "全部城市", params: {
      shortageDays: "晋升短缺所需持续日", severeDays: "晋升严重短缺持续日", famineDays: "晋升饥荒持续日",
      resolveDays: "缓解所需持续日", disorderStabilityBp: "失序稳定度阈值", declinePopBp: "衰败人口比例阈值",
      abandonPopPercent: "废弃人口比例", abandonDays: "连续衰败废弃天数", milestoneDays: "危机里程碑间隔",
      productivityLossPerLevelBp: "每级危机产能损失", stabilityLossPerLevelBp: "每级危机稳定度损失",
      winterCharcoalStabilityBp: "冬季缺炭稳定度损失", recoveryStabilityGainBp: "正常时稳定度恢复"
    }
  };
  P.LOW_STOCK_ALERT = {
    name: "低库存预警", desc: "城市粮食或水低于阈值且产不抵需时计入压力，并在进入/升级/里程碑时生成危机事件。",
    affects: "全部城市的粮食与水库存", params: { resourceKey: "监控资源", threshold: "粮食阈值", waterThreshold: "水阈值", milestoneDays: "里程碑间隔" }
  };
  P.ALLOW_REQUEST_AID = {
    name: "允许求援", desc: "允许人物向已知有余粮的城市或所属势力请求粮食援助。", affects: "求援行动",
    params: {
      surplusRatioBp: "富余比例基点", amount: "默认求援量", factionAmount: "向势力求援量", requiredFact: "所需知识",
      targets: "可求援城市", cooldownTicks: "冷却天数", blockedRelationKinds: "阻断关系", minCrisisLevel: "最低危机等级"
    }
  };
  P.ALLOW_OPEN_GRANARY = {
    name: "允许开仓", desc: "允许作者或城主开仓调粮，会产生关系与稳定度代价。", affects: "开仓行动",
    params: {
      amount: "默认调粮量", requiresAuthor: "要求作者身份", sourceId: "调出城市", destinationId: "调入城市",
      relationCost: "关系代价", stabilityCostBp: "稳定度代价"
    }
  };
  P.ALLOW_TRADE = {
    name: "允许交易", desc: "允许隶属商队的人物以马匹等资源换取粮食，受库存、关系与知识约束。", affects: "交易行动",
    params: {
      amount: "默认交易量", traderId: "交易主体", requiredFact: "所需知识", targetId: "交易对象", giveResource: "付出资源",
      giveAmount: "付出数量", takeResource: "换取资源", takeAmount: "换取数量", cooldownTicks: "冷却天数",
      minTraderStock: "保留库存", minRelation: "最低关系"
    }
  };
  P.ALLOW_INVESTIGATE = {
    name: "允许调查", desc: "允许人物在所在城市调查粮仓；完成时产生真实信息结果并可能发现账外余粮。", affects: "调查长行动",
    params: { requiredFact: "所需知识", durationTicks: "持续天数", hiddenGrain: "账外余粮", resultFact: "产出知识" }
  };
  P.ALLOW_RATIONING = {
    name: "允许节粮", desc: "危机或粮储紧张时推行节粮，降低粮食与水需求，代价是稳定度。", affects: "城市消费与稳定度",
    params: {
      roles: "可执行角色", durationTicks: "持续天数", reductionBp: "需求降低（万分比）", stabilityCostBp: "稳定度代价",
      minCrisisLevel: "最低危机等级", cooldownTicks: "冷却天数"
    }
  };
  P.ALLOW_ORGANIZE_PRODUCTION = {
    name: "允许组织生产", desc: "危机、旱灾或粮储紧张时组织生产，临时提升城市生产率，消耗木炭。", affects: "城市产能与木炭",
    params: {
      roles: "可执行角色", durationTicks: "持续天数", boostBp: "产能提升（万分比）", charcoalCost: "木炭消耗",
      minCrisisLevel: "最低危机等级", cooldownTicks: "冷却天数"
    }
  };
  P.ALLOW_APPEASE = {
    name: "允许安抚民心", desc: "危机期间由祭司等角色安抚民心，完成后提升城市稳定度。", affects: "城市稳定度",
    params: { roles: "可执行角色", durationTicks: "持续天数", stabilityGainBp: "稳定度提升", minCrisisLevel: "最低危机等级", cooldownTicks: "冷却天数" }
  };
  P.FACTION_POLICY = { name: "势力策略", desc: "势力按自身库存、储备底线、危机等级与关系决定是否赈济；商人势力等待商机。", affects: "势力行动", params: { factions: "各势力策略配置" } };
  P.RELATION_DYNAMICS = {
    name: "关系动态", desc: "援助、交易、赈济、开仓等真实事件改变实体关系强度并记录原因。", affects: "实体关系",
    params: {
      aidSuccess: "求援成功加成", aidRejected: "求援被拒变化", tradeSuccess: "交易成功加成", tradeRejected: "交易被拒变化",
      factionAid: "势力赈济加成", granaryResentment: "开仓引发不满", minStrength: "关系下限", maxStrength: "关系上限",
      newRelationDefault: "新建关系初始值"
    }
  };
  P.ACTION_LIMIT = {
    name: "行动限制", desc: "限制每日总行动数与每人行动数，并对失败行动施加冷却与效用惩罚。", affects: "全部人物行动",
    params: {
      maxActionsPerTick: "每日最多行动数", perActorPerTick: "每人每日最多行动数", failurePenaltyTicks: "失败冷却天数",
      failurePenaltyUtility: "失败效用惩罚", minUtility: "最低行动效用"
    }
  };
  P.MODEL_POLICY = {
    name: "模型协调策略", desc: "仅在重要触发条件下按冷却时间调用模型；超时或连续失败会熔断并降级到 L1 规则决策，模型输出必须经规则校验。",
    affects: "人物复杂决策（可选）", params: {
      maxCallsPerDay: "每日最多模型调用", cooldownTicks: "同角色调用冷却", timeoutMs: "调用超时（毫秒）",
      crisisTriggerLevel: "危机触发等级", droughtTriggerBp: "旱情触发阈值", criticalDays: "预测耗尽触发天数",
      nearDeadlineTicks: "目标临期触发天数", maxConsecutiveFailures: "连续失败熔断次数"
    }
  };
  P.GOAL_RULES = { name: "目标推进规则", desc: "特定行动完成后推进人物目标进度，达到 100% 完成；超期自动失败。", affects: "人物目标", params: { goals: "各目标推进配置" } };
})();
