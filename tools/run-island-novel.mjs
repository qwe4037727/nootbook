#!/usr/bin/env node
// 荒岛求生·系统流 100 章批量生成
// 用法：PROJECT=<projectId> BASE=http://127.0.0.1:18081 node run-island-novel.mjs [目标章数=100]
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';

const BASE = process.env.BASE || 'http://127.0.0.1:18081';
const PROJECT = process.env.PROJECT || '';
const TARGET = Number(process.argv[2] || 100);
const TARGET_CHARS = Number(process.env.TARGET_CHARS || 1800);
const TEMPERATURE = Number(process.env.TEMPERATURE || 0.7);
const STATE = fileURLToPath(new URL('./island-state.json', import.meta.url));

const DIRECTIONS = [
  '延续上一章情节，写荒岛求生的关键转折：主角发现新资源或遭遇新危机，系统发布紧急任务',
  '推进主线：主角利用系统技能搭建庇护所或制作工具，展现生存智慧，系统奖励新技能',
  '写一场与自然力量的对抗：暴风雨、野兽袭击、潮汐陷阱，主角在绝境中系统觉醒新能力',
  '穿插角色互动与情感线：同伴之间的信任建立或冲突，系统发布团队协作任务',
  '揭开岛屿秘密的一条线索：古代遗迹、神秘信号、异常生物，系统发布调查任务',
  '主角突破自身极限（体能/精神/技能），在系统指引下完成不可能的求生挑战',
  '写势力博弈：幸存者之间的合作与背叛，资源争夺，系统发布阵营选择任务',
  '低谷章节：主角遭遇重大失败或失去，系统任务失败惩罚，蓄力，为下一次爆发铺垫',
  '写一次背叛或反转：同伴露出獠牙或系统出现异常，主角做出艰难抉择',
  '大高潮前的集结：幸存者汇聚，决战部署，系统发布终极任务预警',
  '写决战：与宿敌（自然/人类/系统异常）的终极对决，系统全功率激活，燃到顶点',
  '战后余波与新的谜团开启，向下一个篇章过渡',
];

// ── 重复检测 ──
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
      if (paragraphs[j] === paragraphs[i]) { run++; } else { break; }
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

// ── 章节标题生成 ──
function generateTitle(text, chapterNum) {
  if (!text || text.length < 10) return `第${chapterNum}章`;
  const firstSegment = text.slice(0, 300);
  const puncts = ['。', '！', '？', '…'];
  let cut = firstSegment.length;
  for (const p of puncts) {
    const idx = firstSegment.indexOf(p);
    if (idx > 5 && idx < cut) cut = idx + 1;
  }
  let snippet = firstSegment.slice(0, cut).trim();
  snippet = snippet.replace(/[""''「」【】《》()（）]/g, '');
  snippet = snippet.replace(/[\s\n\r，。！？…—、：:;；,.]/g, '');
  if (snippet.length >= 4) {
    return `第${chapterNum}章 ${snippet.slice(0, 10)}`;
  }
  return `第${chapterNum}章`;
}

// ── 指数退避重试 ──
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

async function continueChapter(n) {
  const direction = DIRECTIONS[(n - 1) % DIRECTIONS.length];
  const body = JSON.stringify({ direction, targetChars: TARGET_CHARS, temperature: TEMPERATURE });
  const res = await fetchWithRetry(BASE + '/api/continue', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...(PROJECT ? { 'X-Project-ID': PROJECT } : {}) },
    body,
  });
  if (!res.ok) throw new Error(`continue -> ${res.status}: ${(await res.text()).slice(0, 300)}`);
  const text = await readSSE(res);
  if (!text || text.trim().length < 200) throw new Error(`chapter ${n}: model returned only ${text ? text.length : 0} chars`);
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

  let n = Math.max(existing, st.chapters.length ? Math.max(...st.chapters.map(c => c.index)) + 1 : existing + 1);
  while (project.chapters.length < TARGET) {
    const t0 = Date.now();
    process.stdout.write(`[${new Date().toISOString().slice(11, 19)}] writing ch${project.chapters.length + 1}... `);
    let text;
    let success = false;
    for (let retry = 0; retry < 3 && !success; retry++) {
      try {
        text = await continueChapter(project.chapters.length + 1);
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
