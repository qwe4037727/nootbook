#!/usr/bin/env node
// 批跑脚本：循环「续写 → 追加章节」，把小说跑到目标章数。
// 改造版：n-gram 重复检测 + dsh-dupguard + 分层记忆注入 + 章节标题生成 + 低温度 + 指数退避重试
// 用法：node run-novel.mjs [目标章数=100]
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';

const BASE = process.env.BASE || 'http://127.0.0.1:8090';
const PROJECT = process.env.PROJECT || '';
const TARGET = Number(process.argv[2] || 100);
const TARGET_CHARS = Number(process.env.TARGET_CHARS || 1800);
const TEMPERATURE = Number(process.env.TEMPERATURE || 0.7);
const STATE = fileURLToPath(new URL('./novel-state.json', import.meta.url));
const KNOWLEDGE_PATH = process.env.KNOWLEDGE_PATH || '';

const DIRECTIONS = [
  '延续上一章情节，写下一场关键冲突，节奏要快，热血燃点拉满',
  '推进主线：主角在学院/舰队中遭遇新的强敌或考验，展现成长',
  '写一场机甲/舰队级的大规模战斗场面，场面要宏大，牺牲与热血并存',
  '穿插角色互动与情感线：同伴、对手、师长之间的羁绊加深',
  '揭开一条关于"燎原计划"七年前真相的线索，悬念升级',
  '主角突破自身极限（源核共鸣/新战法），在绝境中翻盘',
  '写势力博弈：四大星区/财阀/暗网的阴谋与反杀',
  '低谷章节：主角遭遇重大失败或失去，蓄力，为下一次爆发铺垫',
  '写一次背叛或反转，敌人露出獠牙，主角做出艰难抉择',
  '大高潮前的集结：盟友汇聚，决战部署，热血宣言',
  '写决战：与宿敌的终极对决，源核全功率解放，燃到顶点',
  '战后余波与新的谜团开启，向下一个篇章过渡',
];

// ── 故障1：n-gram 重复检测 + dsh-dupguard ──

const MAX_REPEAT_RATE = 0.30;
const MAX_CONSECUTIVE_REPEAT = 3;
const NGRAM_SIZE = 5;

function detectRepetition(text) {
  if (!text || text.length < NGRAM_SIZE * 2) return { rate: 0, isLoop: false };
  const ngrams = new Map();
  let total = 0;
  for (let i = 0; i <= text.length - NGRAM_SIZE; i++) {
    const gram = text.slice(i, i + NGRAM_SIZE);
    total++;
    ngrams.set(gram, (ngrams.get(gram) || 0) + 1);
  }
  if (total === 0) return { rate: 0, isLoop: false };
  let dupCount = 0;
  for (const count of ngrams.values()) {
    if (count > 1) dupCount += count - 1;
  }
  const rate = dupCount / total;
  return { rate, isLoop: rate > MAX_REPEAT_RATE };
}

function detectConsecutiveRepeat(text) {
  if (!text) return { count: 0, isLoop: false };
  const paragraphs = text.split(/\n\s*\n/).map(p => p.trim()).filter(p => p.length > 20);
  if (paragraphs.length < MAX_CONSECUTIVE_REPEAT) return { count: 0, isLoop: false };
  let maxRepeat = 1;
  for (let i = 0; i < paragraphs.length - 1; i++) {
    let run = 1;
    for (let j = i + 1; j < paragraphs.length; j++) {
      if (paragraphs[j] === paragraphs[i]) {
        run++;
      } else {
        break;
      }
    }
    if (run > maxRepeat) maxRepeat = run;
  }
  return { count: maxRepeat, isLoop: maxRepeat >= MAX_CONSECUTIVE_REPEAT };
}

function isDegraded(text) {
  const { rate, isLoop: ngLoop } = detectRepetition(text);
  const { count, isLoop: dupLoop } = detectConsecutiveRepeat(text);
  return { ngRate: rate, dupCount: count, degraded: ngLoop || dupLoop };
}

// ── 故障2：分层记忆注入（RecurrentGPT 思路）──

function loadKnowledge() {
  if (!KNOWLEDGE_PATH) return null;
  try { return JSON.parse(fs.readFileSync(KNOWLEDGE_PATH, 'utf8')); } catch { return null; }
}

function buildMemoryContext(knowledge, recentChapterTitles) {
  if (!knowledge) return '';
  const parts = [];
  // 主角状态
  const protagonist = (knowledge.characters || []).find(c =>
    c.role && c.role.includes('燎原') || c.aliases?.includes('学号000') || c.name === '林烬'
  );
  if (protagonist) {
    parts.push(`主角：${protagonist.name}（状态：${protagonist.state || '未知'}）`);
  }
  // 主线设定
  const mainPlot = (knowledge.world || []).find(w => w.title?.includes('燎原') || w.title?.includes('清除'));
  if (mainPlot) {
    parts.push(`主线：${mainPlot.content?.slice(0, 80) || mainPlot.title}`);
  }
  // 文风指纹
  if (knowledge.style?.tone) {
    parts.push(`文风：${knowledge.style.tone?.slice(0, 40)}`);
  }
  // 最近章节标题
  if (recentChapterTitles && recentChapterTitles.length > 0) {
    parts.push(`近期：${recentChapterTitles.slice(-3).join(' → ')}`);
  }
  if (parts.length === 0) return '';
  return `【分层记忆｜${parts.join('｜')}】`;
}

// ── 故障3：章节标题生成 ──

function generateTitle(text, chapterNum) {
  if (!text || text.length < 10) return `第${chapterNum}章`;
  const firstSegment = text.slice(0, 300);
  // 找第一个中文句末标点
  const puncts = ['。', '！', '？', '…'];
  let cut = firstSegment.length;
  for (const p of puncts) {
    const idx = firstSegment.indexOf(p);
    if (idx > 5 && idx < cut) cut = idx + 1;
  }
  let snippet = firstSegment.slice(0, cut).trim();
  // 去掉引号、括号、标点
  snippet = snippet.replace(/[""''「」【】《》()（）]/g, '');
  snippet = snippet.replace(/[\s\n\r，。！？…—、：:;；,.]/g, '');
  // 取前 10 字作为标题关键词
  if (snippet.length >= 4) {
    return `第${chapterNum}章 ${snippet.slice(0, 10)}`;
  }
  return `第${chapterNum}章`;
}

// ── 故障6：指数退避重试 ──

async function fetchWithRetry(url, opts = {}, maxRetries = 4) {
  let lastErr;
  for (let attempt = 0; attempt <= maxRetries; attempt++) {
    try {
      const res = await fetch(url, opts);
      if (!res.ok) {
        const body = await res.text();
        throw new Error(`HTTP ${res.status}: ${body.slice(0, 300)}`);
      }
      return res;
    } catch (err) {
      lastErr = err;
      if (attempt < maxRetries) {
        const delay = Math.min(5000 * Math.pow(2, attempt), 40000);
        await new Promise(r => setTimeout(r, delay));
      }
    }
  }
  throw lastErr;
}

async function api(path, opts = {}) {
  const headers = { 'Content-Type': 'application/json', ...(PROJECT ? { 'X-Project-ID': PROJECT } : {}), ...opts.headers };
  const res = await fetchWithRetry(BASE + path, { ...opts, headers });
  const body = await res.text();
  if (!res.ok) throw new Error(`${opts.method || 'GET'} ${path} -> ${res.status}: ${body.slice(0, 300)}`);
  return body ? JSON.parse(body) : null;
}

function loadState() {
  try { return JSON.parse(fs.readFileSync(STATE, 'utf8')); } catch { return { chapters: [] }; }
}
function saveState(st) { fs.writeFileSync(STATE, JSON.stringify(st, null, 2)); }

async function readSSE(res) {
  const reader = res.body.getReader();
  const dec = new TextDecoder();
  let buf = '', text = '';
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buf += dec.decode(value, { stream: true });
    let idx;
    while ((idx = buf.indexOf('\n')) >= 0) {
      const line = buf.slice(0, idx).replace(/\r$/, '');
      buf = buf.slice(idx + 1);
      if (!line.startsWith('data:')) continue;
      const data = line.slice(5).trim();
      if (data === '[DONE]') return text;
      try {
        const evt = JSON.parse(data);
        if (evt.text) text += evt.text;
      } catch {}
    }
  }
  return text;
}

async function continueChapter(n, memoryContext) {
  const direction = DIRECTIONS[(n - 1) % DIRECTIONS.length];
  const fullDirection = memoryContext ? `${memoryContext}\n${direction}` : direction;
  const body = JSON.stringify({ direction: fullDirection, targetChars: TARGET_CHARS, temperature: TEMPERATURE });
  const res = await fetchWithRetry(BASE + '/api/continue', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...(PROJECT ? { 'X-Project-ID': PROJECT } : {}) },
    body,
  });
  if (!res.ok) throw new Error(`continue -> ${res.status}: ${(await res.text()).slice(0, 300)}`);
  const text = await readSSE(res);
  if (!text || text.trim().length < 200) throw new Error(`chapter ${n}: model returned only ${text ? text.length : 0} chars`);
  // 故障1：生成后重复检测
  const { ngRate, dupCount, degraded } = isDegraded(text);
  if (degraded) {
    throw new Error(`chapter ${n}: degraded output (ngram=${ngRate.toFixed(2)}, consecutiveRepeat=${dupCount})`);
  }
  return text.trim();
}

async function main() {
  const st = loadState();
  let project = await api('/api/project');
  const existing = project.chapters.length;
  console.log(`project=${project.title} existingChapters=${existing} target=${TARGET}`);
  if (existing === 0) throw new Error('no chapters; seed first');

  const knowledge = loadKnowledge();
  const recentTitles = project.chapters.slice(-5).map(c => c.title);

  let n = Math.max(existing, st.chapters.length ? Math.max(...st.chapters.map(c => c.index)) + 1 : existing + 1);
  while (project.chapters.length < TARGET) {
    const t0 = Date.now();
    process.stdout.write(`[${new Date().toISOString().slice(11, 19)}] writing ch${project.chapters.length + 1}... `);
    let text;
    let success = false;
    for (let retry = 0; retry < 3 && !success; retry++) {
      try {
        const memCtx = buildMemoryContext(knowledge, recentTitles);
        text = await continueChapter(project.chapters.length + 1, memCtx);
        success = true;
      } catch (err) {
        console.log(`FAILED(${retry + 1}): ${err.message}`);
        if (retry < 2) {
          const delay = Math.min(5000 * Math.pow(2, retry), 30000);
          await new Promise(r => setTimeout(r, delay));
        }
      }
    }
    if (!success) {
      console.log(`GIVING UP on ch${project.chapters.length + 1} after 3 retries`);
      break;
    }
    const minutes = ((Date.now() - t0) / 60000).toFixed(1);
    // 故障3：章节标题生成
    const title = generateTitle(text, project.chapters.length + 1);
    let chapter;
    try {
      const resp = await api('/api/chapters', {
        method: 'POST',
        body: JSON.stringify({ title, content: text }),
      });
      chapter = resp.chapter || resp;
    } catch (err) {
      console.log(`POST FAILED: ${err.message}; will retry chapter next run`);
      break;
    }
    st.chapters.push({ index: chapter.index, id: chapter.id, chars: chapter.charCount });
    saveState(st);
    console.log(`done ${chapter.charCount} chars in ${minutes}min (total ${project.chapters.length + 1}/${TARGET})`);
    // 更新最近章节标题
    recentTitles.push(title);
    if (recentTitles.length > 5) recentTitles.shift();
    project = await (async () => {
      for (let i = 0; i < 5; i++) {
        try { return await api('/api/project'); } catch (err) { await new Promise(r => setTimeout(r, 5000)); }
      }
      throw new Error('project refresh failed after retries');
    })();
    await new Promise(r => setTimeout(r, 800));
  }
  const final = await api('/api/project');
  const totalChars = final.chapters.reduce((s, c) => s + c.charCount, 0);
  console.log(`FINISHED: ${final.chapters.length} chapters, ~${totalChars} chars total`);
}

main().catch(err => { console.error('FATAL:', err.message); process.exit(1); });
