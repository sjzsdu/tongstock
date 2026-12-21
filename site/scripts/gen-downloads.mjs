#!/usr/bin/env node
/**
 * 构建期从 GitHub Releases 生成官网下载页数据：
 *   site/src/data/downloads.json
 *
 * 资产识别、版本排序与清单字段（snapshotDate / cli / desktop）全部来自
 * src/lib/downloads.mjs —— 下载页在浏览器里做「实时同步」时用的是同一份规则，
 * 两边不会走偏。这里只负责取数、写盘与幂等校验。
 *
 * 拉取失败（断网/限流）时不会把官网打回空态：优先沿用上次有产物的
 * src/data/downloads.json；连可用快照都没有才写 error:true 空清单。两种情况
 * 都以 0 退出——站点构建绝不因 GitHub 暂时不可用而失败。
 *
 * 单 tag（ADR-0002）：只读最新「已发布」的 v* release，忽略 draft 与历史
 * desktop-v*；cli 与 desktop 共用同一 tag 与 Release 链接。
 *
 * 注意：构建期快照只代表「构建那一刻」的版本。发布新 release 后 Pages 与
 * 自托管镜像会因 release published 事件重建；即使重建还没发生，下载页也会在
 * 浏览器里比对 GitHub API 并就地更新链接，不会把用户钉在旧版本上。
 *
 * 用法：node scripts/gen-downloads.mjs [--check]
 *   --check  重新生成并与磁盘文件逐字节比对，用于幂等校验。
 *   DOWNLOADS_API_URL  覆盖 GitHub Releases API（便于模拟断网/限流）。
 */

import { mkdirSync, readFileSync, writeFileSync, existsSync } from 'node:fs';
import { dirname, resolve, relative } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { buildManifest, emptyManifest, selectLatestRelease, REPO } from '../src/lib/downloads.mjs';

const HERE = dirname(fileURLToPath(import.meta.url));
const SITE = resolve(HERE, '..');
const ROOT = resolve(SITE, '..');
const OUT = resolve(SITE, 'src/data/downloads.json');
const CHECK = process.argv.includes('--check');

const DEFAULT_API = `https://api.github.com/repos/${REPO}/releases?per_page=100`;
const API = process.env.DOWNLOADS_API_URL || DEFAULT_API;

const rel = (p) => relative(ROOT, p);

const todayUTC = () => new Date().toISOString().slice(0, 10);

// 对外保持旧入口（scripts/gen-downloads.test.mjs 直接从这里 import 纯函数），
// 实现已迁到 src/lib/downloads.mjs，这里只做转发。
export { buildManifest, emptyManifest, selectLatestRelease, formatSize, compareTags } from '../src/lib/downloads.mjs';

async function fetchReleases() {
  const headers = {
    Accept: 'application/vnd.github+json',
    'X-GitHub-Api-Version': '2022-11-28',
    'User-Agent': 'tongstock-site-gen-downloads',
  };
  const token = process.env.GH_TOKEN || process.env.GITHUB_TOKEN;
  if (token) headers.Authorization = `Bearer ${token}`;

  const res = await fetch(API, {
    headers,
    signal: AbortSignal.timeout(15000),
  });
  if (!res.ok) throw new Error(`GitHub API ${res.status} ${res.statusText}`);
  const data = await res.json();
  if (!Array.isArray(data)) throw new Error('GitHub API 返回的不是 release 数组');
  return data;
}

/**
 * 上次生成且「有产物」的清单。拉取失败时沿用它，比写空清单好：
 * 旧版本链接仍然可点，下载页还会在浏览器里核对最新发布并就地更新。
 */
function readUsableSnapshot() {
  try {
    const parsed = JSON.parse(readFileSync(OUT, 'utf8'));
    if (parsed?.error) return null;
    if (!Array.isArray(parsed?.cli?.assets) || parsed.cli.assets.length === 0) return null;
    return parsed;
  } catch {
    return null;
  }
}

function writeManifest(manifest) {
  const text = `${JSON.stringify(manifest, null, 2)}\n`;
  if (CHECK) {
    if (!existsSync(OUT)) {
      console.error(`[gen-downloads] 缺少 ${rel(OUT)}（跑 node scripts/gen-downloads.mjs 生成）`);
      process.exit(1);
    }
    if (readFileSync(OUT, 'utf8') !== text) {
      console.error(`[gen-downloads] ${rel(OUT)} 与当前 Releases 数据不一致（跑 node scripts/gen-downloads.mjs 重新生成）`);
      process.exit(1);
    }
    console.log(`[gen-downloads] 一致：${rel(OUT)}`);
    return;
  }
  mkdirSync(dirname(OUT), { recursive: true });
  writeFileSync(OUT, text);
  console.log(`[gen-downloads] 写入 ${rel(OUT)}（tag ${manifest.cli.tag || '无'}，CLI ${manifest.cli.assets.length} 项，桌面端 ${manifest.desktop.assets.length} 项）`);
}

async function main() {
  let manifest;
  try {
    const releases = await fetchReleases();
    const latest = selectLatestRelease(releases);
    if (!latest) {
      console.warn('[gen-downloads] 未发现 v* release，写入空清单（非 error）');
      manifest = emptyManifest(todayUTC(), false);
    } else {
      manifest = buildManifest(latest, todayUTC());
    }
  } catch (err) {
    // 断网 / 限流 / 解析失败：优先沿用上次有产物的快照，别把官网下载页打回空态。
    const previous = readUsableSnapshot();
    if (previous) {
      console.warn(
        `[gen-downloads] 拉取 Releases 失败，沿用已有快照（tag ${previous.cli.tag}，CLI ${previous.cli.assets.length} 项）：${err.message}`,
      );
      if (CHECK) console.log(`[gen-downloads] --check 跳过：无法拉取 Releases，保留 ${rel(OUT)}`);
      return;
    }
    console.warn(`[gen-downloads] 拉取 Releases 失败且没有可用快照，写入 error:true 空清单：${err.message}`);
    manifest = emptyManifest(todayUTC(), true);
  }
  writeManifest(manifest);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main();
}
