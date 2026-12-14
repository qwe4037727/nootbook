# The World

**AI World Creation & Simulation Platform**

一个本地运行的 AI 世界创造与模拟平台，让世界不再只是静态设定，而是能够拥有规则、人物、历史、状态与持续演化能力的动态世界。

> **开发状态** · V2 已完成[架构基线](docs/architecture-v2/PROJECT_V2_OVERVIEW.md)与迁移规划。当前代码对应本地作品工作台，可管理世界资料、查看关系图、编辑时间线和运行写作任务。世界模拟与独立分支尚未实现。

## 产品介绍

The World 面向桌面用户。V2 的核心目标是构建一个**可持续运行、可观察、可干预、可追溯**的世界。小说、故事和历史记录都可以是世界演化的输出。现有的文稿导入、章节续写、记忆审阅和导出流程仍然保留，续写已退出 V2 核心。

以一座遭遇旱灾的城市为例，V2 计划支持以下过程。

1. 创建独立世界，定义地理环境、资源和运行规则，建立文明、国家、城市、势力及人物之间的关系。
2. 推进世界时间，由规则计算粮食消耗。城主根据自己收到的消息、过往记忆和目标，决定是否向邻国求援。
3. 查看库存变化、求援事件及其后果。在灾前创建独立模拟分支，尝试提前开仓，比较两条历史中的城市状态。

## 核心理念

| 理念 | 对世界运行的约束 |
| --- | --- |
| World as a System | 地理、资源、关系与规则共同决定世界状态。 |
| Characters as Agents | 人物依据自身认知、记忆和目标选择行动。 |
| Rules before Decisions | 每次行动都要通过权限、前置条件和资源检查。 |
| Simulation with AI | 规则负责确定性计算，AI 处理复杂决策。 |
| Every Change is Traceable | 重要变化留下事件记录，可回查原因与结果。 |
| Branchable Worlds | 推演在独立分支内进行，正式世界保持隔离。 |

## 核心功能

下表分别列出 V2 模块与当前可用能力。**Implemented** 表示已有实现，**In Development** 表示已有在建代码，**Planned** 表示仍处于规划或设计阶段。当前尚无可确认进入编码阶段的 V2 模块。

| 模块 | V2 状态与目标 | 当前工作台已实现（Implemented） |
| --- | --- | --- |
| Universe Hub | Planned · 管理宇宙与独立世界 | 作品项目管理 |
| World Workspace | Planned · 查看当前世界、分支和运行状态 | 作品工作台 |
| World Editor | Planned · 编辑实体、地理和可执行规则 | 词条、关系与字段锁 |
| Character Lab | Planned · 检查人物认知、目标与行动依据 | 人物资料与文稿记忆 |
| World Graph | Planned · 按分支查看实体关系变化 | 可交互的 3D 词条关系图 |
| World Map | Planned · 展示地形、城市和势力范围 | 暂无地理地图 |
| World Timeline | Planned · 追踪模拟事件与因果链 | 人工事件时间线、按章节查询快照 |
| Simulation Control | Planned · 控制时间与模拟批次 | 写作任务可暂停、恢复 |
| Agent Command Center | Planned · 审查模拟提案、调度与预算 | Agent 中心、运行日志和审计报告 |

## 核心架构

当前与 V2 均采用 **Go + Web + SQLite** 的本地模块化单体。保留 Cosmic Odyssey 界面与现有 Web 技术，近期不迁移到 Tauri、React 或微服务。

```mermaid
flowchart TB
    subgraph current["当前工作台 · Implemented"]
        UI["内嵌 Web"] --> API["Go HTTP 路由"]
        API --> Project["作品项目 · 词条 · 写作任务"]
        Project --> DB["SQLite / File Storage"]
        Project --> LLM["模型客户端"]
    end
    subgraph target["V2 目标架构 · Planned"]
        Core["World Core"] --> Sim["Simulation Engine"]
        State["World State"] -->|只读视图| Char["Character Engine"]
        Char --> Agent["Agent Orchestrator"]
        Agent <--> Provider["Model Provider"]
        Agent -->|Action Proposal| Rules["规则验证"]
        Rules --> Sim
        Sim -->|裁决并提交事件| Events["World Event Engine"]
        Events -->|应用事件| State
        Events --> Storage["独立 SQLite / File Storage"]
    end
```

- **Universe / World / Simulation Branch** 分别表示世界的组织范围、独立世界和从指定历史位置派生的推演分支。World Core 定义实体标识、作用域与版本化规则。
- **World State** 表示指定分支在某一时刻的事实。Simulation Engine 协调时间、规则与冲突裁决，World Event Engine 负责应用事件、快照和回放。
- **Character Engine** 限定人物可见的信息。Agent Orchestrator 按预算调度决策，Model Provider 封装模型调用、超时和用量统计。
- **SQLite / File Storage** 继续承担本地持久化。V2 计划从旧数据副本导入，保留原项目，避免原位升级。

详见[现有代码映射](docs/architecture-v2/CURRENT_CODE_MAPPING.md)、[目标架构](docs/architecture-v2/TARGET_ARCHITECTURE.md)与[数据库迁移设计](docs/architecture-v2/DATABASE_MIGRATION.md)。

## 混合时间系统

**Planned** · 以离散 Tick 为主，首版设计每个 Tick 推进一个世界日。Tick 内用整数分钟表达连续时间，按定时事件和持续效果的起止点分段结算。支持暂停、恢复、单步和批量推进的设计见[混合时间与恢复协议](docs/architecture-v2/HYBRID_TIME_ENGINE.md)。

例如，灌溉从 23:30 开始，每小时增加 4 单位水量，持续 90 分钟。当天结算 2 单位，次日 01:00 再结算 4 单位。暂停期间世界时间冻结，恢复时从已记录的进度继续。

## 混合模拟系统

**Planned** · [分级模拟](docs/architecture-v2/HYBRID_SIMULATION_ENGINE.md)按决策复杂度分配计算预算。大多数日常行为可由规则处理，无需为每个人物调用大模型。

| 层级 | 执行方式 | 示例 |
| --- | --- | --- |
| L0 | 确定性数值计算 | 扣减每日粮食消耗 |
| L1 | 简单行为规则 | 库存低于阈值时发出预警 |
| L2 | 目标规划与轻量 Agent | 为商队选择补给路线 |
| L3 | 复杂人物与重大事件决策 | 城主权衡求援的政治代价 |

## Agent 系统

**Planned** · 以下是 V2 规划角色，现有写作 Agent 仍服务于作品项目。

| Agent | 职责 |
| --- | --- |
| World Architect | 起草世界规则、实体与初始关系 |
| Character Agent | 依据人物可见信息提出行动 |
| Historian | 从已提交事件整理历史记录 |
| Simulation Planner | 规划推演目标和步骤 |
| Consistency Agent | 检查规则冲突与事实矛盾 |

**Agent 不得直接修改正式 World State。** Agent 通过 Action Proposal 提出行动，规则引擎验证权限与条件，模拟引擎裁决冲突并执行获准行动。只有提交的事件才能更新正式状态。详见[Agent 编排设计](docs/architecture-v2/AGENT_ORCHESTRATION.md)。

## 技术栈

| 层次 | 当前实现 |
| --- | --- |
| 后端 | [Go 1.25.4](go.mod)，模块名 `novelagent`，标准库 `net/http` 与 `embed` |
| 前端 | HTML、CSS、原生 JavaScript、Canvas，静态资源随 Go 程序嵌入 |
| 数据 | SQLite 驱动 `modernc.org/sqlite v1.34.5`，配合 JSON 和本地文件 |
| 文本模型 | OpenAI 兼容的 `/chat/completions` 接口 |

## 项目结构

```text
main.go                     启动服务、嵌入前端、处理退出
internal/
  app/  server/             项目路由与 HTTP 接口
  project/                  项目索引和运行实例
  world/                    词条、关系、时间线和章节快照
  agentruntime/  agents/    现有 Agent 运行时与实现
  llm/                      文本模型客户端
  novel/  continuation/     文稿数据与续写流程
  task/                     后台任务管理
  store/                    本地文件与 SQLite 存储
    migrations/             现有 0001–0006 SQL 迁移
web/                        Cosmic Odyssey 工作台与世界图谱
docs/architecture-v2/       V2 设计、迁移计划和验收标准
```

## 快速开始

> **启动验证受阻** · 在 Windows 上使用 Go 1.25.4 编译时，`internal/task/service.go:446` 的局部变量 `committed` 声明后未使用。下方命令与入口参数一致，修复编译错误后仍需验证实际启动。

安装 Go 1.25.4，确保终端能找到 `go`，并准备一个现代浏览器。进入包含 [main.go](main.go) 和 [go.mod](go.mod) 的仓库根目录。首次运行需要下载尚未缓存的 Go 依赖，无需单独构建前端或部署数据库服务。

```sh
go run . -addr 127.0.0.1:8080 -data data
```

1. 打开默认地址 <http://127.0.0.1:8080>，创建或选择作品项目。服务面向本机单用户，请保留回环地址。
2. 使用 AI 功能前，进入「模型设置」，填写兼容服务的 Base URL、模型名和 API Key。客户端会追加 `/chat/completions`。使用远程服务时，请求中的内容会发送给该供应商。
3. 在终端按 `Ctrl+C` 停止服务。再次启动时使用相同的 `-data` 路径即可访问原项目。

默认数据目录为当前工作目录下的 `data/`。`projects.db` 保存项目索引，新项目位于 `projects/<id>/`。项目内的 `config.json` 保存模型设置，`agent.db` 按需创建，保存 Agent 记录、词条、关系和任务等数据。章节与记忆另存为文件。备份时请停服并复制整个数据目录，避免提交包含密钥和私有内容的文件。

## 开发路线图

以下按产品阶段归纳，工程任务及依赖以[实施任务单](docs/architecture-v2/IMPLEMENTATION_ROADMAP.md)为准。

| 阶段 | 状态 | 交付目标 |
| --- | --- | --- |
| Phase 0 · 架构冻结与迁移准备 | 进行中 | 已完成架构基线、代码映射与迁移设计，隔离开关和迁移验证待实施 |
| Phase 1 · World Core | 计划中 | 建立世界作用域、实体、规则与初始状态 |
| Phase 2 · World Event Engine | 计划中 | 持久化事件，验证快照、回放和分支隔离 |
| Phase 3 · Simulation Engine | 计划中 | 实现 Tick、定时事件、持续效果和暂停恢复 |
| Phase 4 · Character & Agent Intelligence | 计划中 | 接入人物认知、目标规划、提案验证与调用预算 |
| Phase 5 · World Experience | 计划中 | 串联编辑器、图谱、地图、时间线与模拟控制 |
| Phase 6 · Advanced Simulation | 计划中 | 扩展多主体推演与分支对比，具体验收范围待确认 |

## 设计原则

- **本地优先**。世界数据归用户所有，用户选择存储位置与模型供应商。
- **模块化单体**。保持单进程部署，隔离领域逻辑、存储和可替换的模型接口。
- **可追溯与隔离**。用事件解释状态变化，分支结果须经审核才能进入正式世界。
- **最小权限**。Agent 只读取授权信息并提交建议，规则引擎负责验证，模拟引擎负责执行。

## 项目愿景

让用户创造世界，赋予人物行动的理由，再从一条条可追溯的历史中，观察世界如何自行演化。
