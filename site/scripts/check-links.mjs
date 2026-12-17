#!/usr/bin/env node
/**
 * 站点自检：构建产物里的内部链接逐个落到真实文件，防止文档慢慢烂掉。
 * WAN-418 后没有 HTTP API 端点表，API 路径校验随之移除。
 *
 * 前置条件：先 `pnpm build`（脚本读 dist/）。
 * 用法：node scripts/check-links.mjs
 */

import { readFileSync, readdirSync, statSync, existsSync } from 'node:fs';
import { dirname, join, resolve, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
const SITE = resolve(HERE, '..');
const DIST = resolve(SITE, 'dist');

const problems = [];

function walk(dir, filter, out = []) {
  if (!existsSync(dir)) return out;
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) walk(full, filter, out);
    else if (filter(name)) out.push(full);
  }
  return out;
}

function checkDistExists() {
  if (!existsSync(DIST)) {
    console.error('[check-links] 缺少 dist/，先运行 pnpm build');
    process.exit(1);
  }
}

function isInternal(href) {
  if (!href) return false;
  if (/^(https?:|mailto:|tel:|javascript:|data:)/i.test(href)) return false;
  if (href.startsWith('#')) return false;
  return true;
}

function resolveTarget(fromFile, href) {
  const clean = href.split('#')[0].split('?')[0];
  if (!clean) return null;
  if (clean.startsWith('/')) return join(DIST, clean);
  return resolve(dirname(fromFile), clean);
}

function targetExists(target) {
  if (!target) return true;
  if (existsSync(target) && statSync(target).isFile()) return true;
  const joined = join(target, 'index.html');
  if (existsSync(joined)) return true;
  if (!target.endsWith('.html') && existsSync(`${target}.html`)) return true;
  return false;
}

function checkDeadLinks() {
  const htmlFiles = walk(DIST, (name) => name.endsWith('.html'));
  if (!htmlFiles.length) {
    problems.push('dist/ 里没有任何 HTML，构建可能失败了');
    return;
  }
  const attr = /(?:href|src)="([^"]+)"/g;
  for (const file of htmlFiles) {
    const html = readFileSync(file, 'utf8');
    for (const match of html.matchAll(attr)) {
      const href = match[1];
      if (!isInternal(href)) continue;
      const target = resolveTarget(file, href);
      if (!targetExists(target)) {
        problems.push(`死链：${relative(DIST, file)} → ${href}`);
      }
    }
  }
}

checkDistExists();
checkDeadLinks();

if (problems.length) {
  for (const problem of problems) console.error(`[check-links] ${problem}`);
  console.error(`[check-links] ${problems.length} 个问题`);
  process.exit(1);
}

console.log('[check-links] 通过：无死链');
