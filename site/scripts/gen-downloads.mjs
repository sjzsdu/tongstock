#!/usr/bin/env node
/**
 * 构建期从 GitHub Releases 生成官网下载页数据：
 *   site/src/data/downloads.json
 *
 * 字段契约（snapshotDate / cli / desktop）由 buildManifest 与 emptyManifest
 * 定义，下载页 src/pages/download.astro 按此渲染：
 *   { snapshotDate, cli:{tag,releaseUrl,assets[]},
 *     desktop:{tag,releaseUrl,available,assets[]} }
 * 拉取整体失败时写入带 error:true 的空清单并以 0 退出——站点构建绝不因
 * GitHub 暂时不可用而失败（下载页据此渲染「全部失败」态）。
 *
 * 单 tag（ADR-0002）：只读最新「已发布」的 v* release，忽略 draft 与历史
 * desktop-v*；cli 与 desktop 共用同一 tag 与 Release 链接。
 *
 * 用法：node scripts/gen-downloads.mjs [--check]
 *   --check  重新生成并与磁盘文件逐字节比对，用于幂等校验。
 *   DOWNLOADS_API_URL  覆盖 GitHub Releases API（便于模拟断网/限流）。
 */

import { mkdirSync, readFileSync, writeFileSync, existsSync } from 'node:fs';
import { dirname, resolve, relative } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
const SITE = resolve(HERE, '..');
const ROOT = resolve(SITE, '..');
const OUT = resolve(SITE, 'src/data/downloads.json');
const CHECK = process.argv.includes('--check');

const REPO = 'sjzsdu/tongstock';
const RELEASES_BASE = `https://github.com/${REPO}/releases`;
const DEFAULT_API = `https://api.github.com/repos/${REPO}/releases?per_page=100`;
const API = process.env.DOWNLOADS_API_URL || DEFAULT_API;

/** 下载页 CLI 区展示的四个目标；顺序即页面行顺序。 */
const CLI_TARGETS = [
  { goosarch: 'linux-amd64', os: 'Linux (x86_64)' },
  { goosarch: 'linux-arm64', os: 'Linux (ARM64)' },
  { goosarch: 'darwin-arm64', os: 'macOS (Apple Silicon)' },
  { goosarch: 'windows-amd64', os: 'Windows (x86_64)' },
];

const rel = (p) => relative(ROOT, p);

const todayUTC = () => new Date().toISOString().slice(0, 10);

/** 字节数 → 带单位的展示值，统一保留一位小数（如 "9.8 MB"）。 */
export function formatSize(bytes) {
  const n = Number(bytes);
  if (!Number.isFinite(n) || n < 0) return '—';
  if (n >= 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024).toFixed(1)} KB`;
}

/** 把 v0.3.1-rc.1 拆成可比较的段；数字段保持数字，稳定版 > 预发布版。 */
function versionParts(tag) {
  return tag
    .replace(/^v/, '')
    .split(/[.-]/)
    .map((part) => (/^\d+$/.test(part) ? Number(part) : part));
}

export function compareTags(a, b) {
  const pa = versionParts(a);
  const pb = versionParts(b);
  for (let i = 0; i < Math.max(pa.length, pb.length); i += 1) {
    const x = pa[i] ?? 0;
    const y = pb[i] ?? 0;
    if (x === y) continue;
    if (typeof x === 'number' && typeof y === 'number') return x - y;
    if (typeof x === 'number') return 1; // 稳定版数字段大于预发布文字段
    if (typeof y === 'number') return -1;
    return String(x).localeCompare(String(y));
  }
  return 0;
}

/**
 * 从 release 列表里选最新「已发布」的 v* release。
 * draft 的资产对未认证用户不可下载，且 releases/latest 对全 draft 仓库返回
 * 404，所以必须过滤 draft 后按版本排序（ADR-0002）；desktop-v* 与无 v 前缀
 * 的 tag 一律忽略。无候选时返回 null，由调用方写空清单。
 */
export function selectLatestRelease(releases) {
  const candidates = releases.filter((r) => !r.draft && /^v\d/.test(r.tag_name || ''));
  if (!candidates.length) return null;
  candidates.sort((a, b) => compareTags(b.tag_name, a.tag_name));
  return candidates[0];
}

/**
 * 匹配 CLI 资产，返回 goosarch（不在四个目标里则返回 null）。
 * 主规则：tongstock-<tag>-<goos>-<goarch>.tar.gz（Windows .zip），来自 release.yml。
 * 兼容历史 v0.1.x release 的 tongstock-cli-<tag>-<goos>-<goarch>[.exe]；
 * tongstock-server-* 因捕获的 tag 不以 v 开头而被排除。
 */
function cliGoosarch(name) {
  const m = /^tongstock-(?:cli-)?(.+?)-(linux|darwin|windows)-(amd64|arm64)(?:\.tar\.gz|\.zip|\.exe)?$/i.exec(name);
  if (!m) return null;
  if (!/^v\d/.test(m[1])) return null;
  return `${m[2]}-${m[3]}`;
}

/** 桌面端按文件特征识别平台（文件名为待验证项，以实际产物为准）。 */
function desktopOs(name) {
  if (/\.(dmg|pkg)$/i.test(name)) return 'macOS';
  if (/\.msi$/i.test(name) || (/\.exe$/i.test(name) && !/^tongstock-(?:cli|server)-/i.test(name))) return 'Windows';
  if (/\.(AppImage|deb|rpm)$/i.test(name)) return 'Linux';
  return null;
}

/**
 * 下载链接用稳定的 <releases>/download/<tag>/<file> 形式，而不是 API 返回的
 * browser_download_url：后者在 draft release 上是 untagged-<id> 临时路径，
 * 发布后会变，不适合随站点长期部署。
 */
const toAsset = (a, extra, tag) => ({
  ...extra,
  file: a.name,
  size: formatSize(a.size),
  url: `${RELEASES_BASE}/download/${encodeURIComponent(tag)}/${encodeURIComponent(a.name)}`,
});

/** 把单个 release 转成下载页清单；单 tag 下 cli/desktop 同 tag、同 Release 链接。 */
export function buildManifest(release, snapshotDate) {
  const tag = release.tag_name;
  const releaseUrl = `${RELEASES_BASE}/tag/${encodeURIComponent(tag)}`;
  const assets = Array.isArray(release.assets) ? release.assets : [];

  const cliAssets = [];
  for (const target of CLI_TARGETS) {
    const found = assets.find((a) => cliGoosarch(a.name) === target.goosarch);
    if (found) {
      cliAssets.push(toAsset(found, { os: target.os, goosarch: target.goosarch }, tag));
    }
  }

  const desktopAssets = [];
  for (const asset of assets) {
    const os = desktopOs(asset.name);
    if (os) desktopAssets.push(toAsset(asset, { os }, tag));
  }

  return {
    snapshotDate,
    cli: { tag, releaseUrl, assets: cliAssets },
    desktop: {
      tag,
      releaseUrl,
      available: desktopAssets.length > 0,
      assets: desktopAssets,
    },
  };
}

/** 拉取失败（断网/限流/非 200）或无任何 release 时的清单；error 仅供整体失败使用。 */
export function emptyManifest(snapshotDate, error = false) {
  const base = {
    snapshotDate,
    cli: { tag: '', releaseUrl: RELEASES_BASE, assets: [] },
    desktop: {
      tag: '',
      releaseUrl: RELEASES_BASE,
      available: false,
      assets: [],
    },
  };
  return error ? { error: true, ...base } : base;
}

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
    // 断网 / 限流 / 解析失败：写 error:true 空清单，正常退出，不阻塞构建。
    console.warn(`[gen-downloads] 拉取 Releases 失败，写入 error:true 空清单：${err.message}`);
    manifest = emptyManifest(todayUTC(), true);
  }
  writeManifest(manifest);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main();
}
