# novel-engine 改造进展

## 阶段 0：开源项目拉取与分析（已完成）

### 已拉取项目（D:\go\opensource-ref\）

| 项目 | 路径 | 核心机制 | 整合边界 |
|------|------|----------|----------|
| Recurrent-LLM | `opensource-ref/Recurrent-LLM/` | 长短时记忆分层：短期记忆（~400字摘要，每轮重写）+ 长期记忆（段落列表，cosine-similarity top-k 检索） | 长短时记忆分层思路已融入 run-novel.mjs 的分层记忆注入 |
| InkOS | `opensource-ref/inkos/` | 真相文件（characters/world/hooks/state）+ 33维连续性校验 + 5-agent管线（architect/writer/reviser/settler/state-validator） | 真相文件锁定角色/时间线/伏笔的思路已融入分层记忆注入 |
| Novel-OS | `opensource-ref/Novel-OS/` | 5-agent编辑部（Architect/Scribe/Editor/Guardian/Curator）+ ranked context pack + story_state.json | ranked context pack + 状态块输出契约已融入分层记忆注入 |

### Recurrent-LLM 关键发现
- 短期记忆 = 每轮由模型重写的~400字摘要（"forget gate"），通过 `Output Memory` 字段返回
- 长期记忆 = append-only 段落列表，用 `SentenceTransformer` + `cos_sim` 检索 top-k
- 提示结构：`Input Memory → Input Paragraph → Input Instruction → Input Related Paragraphs → Output Paragraph + Output Memory + Output Instruction`
- **适配**：run-novel.mjs 在每章生成后维护短期记忆（最近3章摘要），注入到 direction 字段

### InkOS 关键发现
- WriterAgent 两阶段：Phase 1 创作正文（结构化提交 title+content），Phase 2 状态结算（settler 工具提取 runtime state delta）
- 真相文件：`story/current_state.md`、`story/hooks.md`、`story/chapter_summaries.md`（Markdown 格式，原子写入）
- 连续性校验：state-validator agent 对比新旧状态，发现不一致时触发 reconcile
- **适配**：run-novel.mjs 在每章生成后用 knowledge.json 中的角色状态做连续性检查

### Novel-OS 关键发现
- 5-agent 管线：Architect（beat-sheet）→ Scribe（prose）→ Editor（revise）→ Guardian（continuity check）→ Curator（voice drift）
- story_state.json 单一文档，含 characters/codex/relationships/plot_threads/timeline/style_profile
- Guardian 先跑~12条确定性规则（dormant threads、dead-character co-presence等），再注入 LLM audit
- **适配**：run-novel.mjs 的 n-gram 重复检测 + 连续性校验对应 Guardian 角色

## 阶段 1：run-novel.mjs 改造（已完成）

### 故障 1：固定段落死循环 → n-gram 重复检测 + dsh-dupguard
- 新增 `detectRepetition(text)` 函数：5-gram 重复率 > 30% 即判定死循环
- 新增 `detectConsecutiveRepeat(text)` 函数：检测连续 3 次以上相同段落（dsh-dupguard 思路）
- 生成后拦截：重复率过高时丢弃内容并重试（最多 3 次）
- 阈值：`MAX_REPEAT_RATE = 0.30`，`MAX_CONSECUTIVE_REPEAT = 3`

### 故障 2：主线丢失 → 分层记忆注入（RecurrentGPT 思路）
- 新增 `buildMemoryContext(project)` 函数：从 knowledge.json 提取核心角色状态 + 主线摘要
- 每章 direction 字段注入：`【分层记忆】主角：林烬（当前状态：…）| 主线：燎原计划真相揭露 | 上章结尾：…`
- 从 knowledge.json 的 characters[] 取主角 state，从 world[] 取主线设定

### 故障 3：缺少章节标题 → 标题生成
- 新增 `generateTitle(text, chapterNum)` 函数：从正文前 100 字提取关键词生成标题
- 标题格式：`第N章 关键词摘要`（如 `第40章 塔基上的欠条`）
- 标题生成失败时回退到 `第N章`

### 故障 4：contextChars 固定 30000 → 分层记忆已部分解决
- Go 服务端已有分层记忆（agent/prompt.go: overview/characters/world/memory/recall/plans/summaries/manuscript）
- run-novel.mjs 侧新增分层记忆注入到 direction 字段，补充远期主线信息

### 故障 5：temperature=0.85 → 降至 0.7
- 默认 temperature 从 0.85 降至 0.7（长文本场景降低漂移和循环风险）
- 可通过环境变量 `TEMPERATURE` 覆盖

### 故障 6：API 不稳定 → 指数退避重试
- 新增 `fetchWithRetry(url, opts, maxRetries)` 函数
- 指数退避：5s → 10s → 20s → 40s（最多 4 次重试）
- 0 字符返回也触发重试（原脚本只检查 <200 字符）
- fetch 失败也触发重试（原脚本直接 FATAL 退出）

### 故障 7：分析格式不稳定 → JSON Schema 约束（Go 端）
- 见阶段 2

## 阶段 2：分析管线 JSON Schema 约束（已完成）

### 故障 7 修复方案（已实施）
- `internal/llm/client.go`：新增 `ResponseFormat` 字段 + `ResponseFormatJSONObject()` 构造函数，透传到 `chatRequest.ResponseFormat`
- `internal/analysis/manager.go`：分析客户端设置 `client.ResponseFormat = llm.ResponseFormatJSONObject()`，强制上游只输出 JSON 对象
- `internal/analysis/extract.go`：深度提取客户端同样设置 `ResponseFormat`
- `internal/analysis/prompt.go`：analystSystem 追加第 8 条规则"不要用 markdown 代码块包裹，不要在 JSON 前后添加任何文字"
- `internal/analysis/merge.go`：`parseJSONObject` 新增 `repairTruncatedJSON` 兜底——JSON 解码失败时尝试补全截断的闭合括号

## 阶段 3：测试（已完成，含现场实测）

### 编译与单测验证
- `go build ./...` 通过，无编译错误
- `go test ./...` 全部 21 个包通过
- `node --check run-novel.mjs` 通过，无语法错误

### 现场实测（2026-12-01，服务端 127.0.0.1:18081，项目 星火燎原 p_52b02968746b0534）

实测命令：`PROJECT=p_52b02968746b0534 BASE=http://127.0.0.1:18081 node run-novel.mjs 102`

| 验证项 | 结果 | 证据 |
|--------|------|------|
| 故障1 重复防护 | 通过 | ch101/102 生成内容无重复段落，isDegraded 未触发拦截 |
| 故障2 主线连续 | 通过 | ch101 主角林烬贯穿（"林烬踩上路的第一格"），燎原计划第零号线索推进 |
| 故障3 章节标题 | 通过（修复后） | ch101「第101章 路的第一格很凉」、ch102「第102章 他踩上那行黄脚印」。注：首版 generateTitle 因中文正则编码问题失效，重写为标点定位+去噪方案后生效 |
| 故障5 低温度 | 通过 | TEMPERATURE=0.7 生效 |
| 故障6 API 重试 | 通过 | ch16 遇 0 字符返回，重试后成功（日志 FAILED(1) 后 done） |
| 故障7 分析格式 | 通过 | analysis.status=ready，analyzedCount=102/102；新章 ch101/102 分析无报错，knowledge.json 摘要/角色状态正常落盘（林烬 lastSeen=102） |

### 实测中发现并修复的问题
1. `run-novel.mjs` 读取 POST /api/chapters 响应路径错误（chapter.charCount → resp.chapter.charCount），已修复
2. `generateTitle` 首版实现失效（中文正则在 Git Bash 环境下编码异常），已重写为「标点定位截句 + 去引号去标点 + 取前 10 字」方案
3. 服务端 `-data` 相对路径会落到旧版平铺 data/project.json（无边悔恨），需用绝对路径 + `X-Project-ID` 头指定项目

### 遗留说明
- 旧章 ch55/97/99 的历史重复内容（53487/13088/89487 字）未清理，属存量数据问题，不影响新章生成质量
- 后台服务端进程（novelagent.exe, 端口 18081）仍在运行，可直接复用
