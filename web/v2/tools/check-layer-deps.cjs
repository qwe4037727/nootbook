#!/usr/bin/env node
// V2.4-P1 依赖隔离 AST 校验（零外部依赖）。
// 使用 Node 内置 acorn（--expose-internals）解析 import / 动态 import / require / THREE.* / 别名。
// 白名单：renderers/webgl/**。用法：node --expose-internals tools/check-layer-deps.cjs [root]
"use strict";

const fs = require("fs");
const path = require("path");

let acorn;
try {
  acorn = require("internal/deps/acorn/acorn/dist/acorn");
} catch (e) {
  console.error("无法加载 Node 内置 acorn；请用 node --expose-internals 运行本脚本。");
  process.exit(2);
}

const ROOT = process.argv[2] ? path.resolve(process.argv[2]) : path.resolve(__dirname, "..");
const WHITELIST_PREFIX = path.join("renderers", "webgl") + path.sep;
const FORBIDDEN = /^(three|three\/|@three\/)/;
const violations = [];
let scanned = 0;

function walk(dir) {
  let entries = [];
  try { entries = fs.readdirSync(dir, { withFileTypes: true }); } catch (_) { return; }
  for (const ent of entries) {
    const full = path.join(dir, ent.name);
    const rel = path.relative(ROOT, full);
    if (ent.isDirectory()) {
      if (ent.name === "node_modules" || ent.name === "tests") continue;
      walk(full);
    } else if (ent.isFile() && ent.name.endsWith(".js")) {
      checkFile(full, rel);
    }
  }
}

function isWhitelisted(rel) {
  return rel.split(path.sep).join("/").startsWith("renderers/webgl/") ||
    rel === path.join("renderers", "webgl", "index.js");
}

function checkFile(full, rel) {
  scanned++;
  let src;
  try { src = fs.readFileSync(full, "utf8"); } catch (_) { return; }
  let ast;
  try {
    ast = acorn.parse(src, { ecmaVersion: 2022, sourceType: "script", allowReturnOutsideFunction: true });
  } catch (e) {
    // 语法错误单独报告，不吞掉
    violations.push({ file: rel, kind: "parse-error", detail: e.message });
    return;
  }
  if (isWhitelisted(rel)) return;

  const add = (kind, name, node) => violations.push({
    file: rel, kind, detail: name, line: node && node.loc ? node.loc.start.line : null
  });

  (function visit(node) {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) { node.forEach(visit); return; }
    if (node.type === "ImportDeclaration" && node.source && FORBIDDEN.test(node.source.value)) {
      add("static-import", node.source.value, node);
    }
    if (node.type === "ImportExpression" && node.source && node.source.type === "Literal" && FORBIDDEN.test(String(node.source.value))) {
      add("dynamic-import", node.source.value, node);
    }
    if (node.type === "CallExpression") {
      const c = node.callee;
      // require('three') / require('three/x')
      if (c && c.type === "Identifier" && c.name === "require" && node.arguments[0] && node.arguments[0].type === "Literal" && FORBIDDEN.test(String(node.arguments[0].value))) {
        add("require", node.arguments[0].value, node);
      }
      // import('three')（acorn 中体现为 ImportExpression，此处兼容 CallExpression 表达）
      if (c && c.type === "Import" && node.arguments[0] && node.arguments[0].type === "Literal" && FORBIDDEN.test(String(node.arguments[0].value))) {
        add("import-call", node.arguments[0].value, node);
      }
    }
    // THREE.* 全局引用（业务层禁止）
    if (node.type === "MemberExpression" && node.object && node.object.type === "Identifier" && node.object.name === "THREE") {
      add("THREE.*", "THREE", node);
    }
    // import * as X from 'three' 之后的 X.* 别名 —— 通过记录别名变量实现
    for (const key of Object.keys(node)) {
      if (key === "loc" || key === "start" || key === "end") continue;
      visit(node[key]);
    }
  })(ast);

  // 别名检测：收集 from 'three' 的局部绑定名，再扫描这些标识符的成员访问
  const aliasNames = new Set();
  (function collect(node) {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) { node.forEach(collect); return; }
    if (node.type === "ImportDeclaration" && node.source && FORBIDDEN.test(node.source.value)) {
      (node.specifiers || []).forEach(s => { if (s.local) aliasNames.add(s.local.name); });
    }
    for (const key of Object.keys(node)) {
      if (["loc", "start", "end"].indexOf(key) >= 0) continue;
      collect(node[key]);
    }
  })(ast);

  if (aliasNames.size) {
    (function visit2(node) {
      if (!node || typeof node !== "object") return;
      if (Array.isArray(node)) { node.forEach(visit2); return; }
      if (node.type === "MemberExpression" && node.object && node.object.type === "Identifier" && aliasNames.has(node.object.name)) {
        add("alias-import-use", node.object.name, node);
      }
      for (const key of Object.keys(node)) {
        if (["loc", "start", "end"].indexOf(key) >= 0) continue;
        visit2(node[key]);
      }
    })(ast);
  }
}

walk(ROOT);

const real = violations.filter(v => v.kind !== "parse-error");
const parseErrs = violations.filter(v => v.kind === "parse-error");
console.log("[check-layer-deps] scanned " + scanned + " JS files under " + ROOT);
if (parseErrs.length) {
  console.error("[check-layer-deps] 语法错误 " + parseErrs.length + " 项：");
  parseErrs.forEach(v => console.error("  " + v.file + " :: " + v.detail));
}
if (real.length) {
  console.error("[check-layer-deps] FAIL — 依赖隔离违规 " + real.length + " 项：");
  real.forEach(v => console.error("  " + v.file + (v.line ? ":" + v.line : "") + " [" + v.kind + "] " + v.detail));
  process.exit(1);
}
if (parseErrs.length) process.exit(1);
console.log("[check-layer-deps] PASS — 业务/Core/SVG 层无 Three.js 直接依赖。");
process.exit(0);
