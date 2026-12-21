/**
 * 下载清单的唯一实现：构建期生成（scripts/gen-downloads.mjs）与下载页的
 * 浏览器「实时同步」共用这一份规则，避免两处对资产命名、版本排序、下载链接
 * 的判定慢慢走偏。
 *
 * 约束：纯函数、只用标准 ES 能力，不碰 Node API —— 浏览器里要能直接跑。
 * 字段契约（snapshotDate / cli / desktop）见 buildManifest 与 emptyManifest，
 * 下载页 src/pages/download.astro 按此渲染。
 */

export const REPO = 'sjzsdu/tongstock';

/** `https://github.com/<repo>/releases`（不带 tag）。 */
export function releasesBase(repo = REPO) {
  return `https://github.com/${repo}/releases`;
}

/** 下载页 CLI 区展示的四个目标；顺序即页面行顺序。 */
export const CLI_TARGETS = [
  { goosarch: 'linux-amd64', os: 'Linux (x86_64)' },
  { goosarch: 'linux-arm64', os: 'Linux (ARM64)' },
  { goosarch: 'darwin-arm64', os: 'macOS (Apple Silicon)' },
  { goosarch: 'windows-amd64', os: 'Windows (x86_64)' },
];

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
  if (!Array.isArray(releases)) return null;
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
const toAsset = (a, extra, tag, repo) => ({
  ...extra,
  file: a.name,
  size: formatSize(a.size),
  url: `${releasesBase(repo)}/download/${encodeURIComponent(tag)}/${encodeURIComponent(a.name)}`,
});

/** 把单个 release 转成下载页清单；单 tag 下 cli/desktop 同 tag、同 Release 链接。 */
export function buildManifest(release, snapshotDate, repo = REPO) {
  const tag = release.tag_name;
  const releaseUrl = `${releasesBase(repo)}/tag/${encodeURIComponent(tag)}`;
  const assets = Array.isArray(release.assets) ? release.assets : [];

  const cliAssets = [];
  for (const target of CLI_TARGETS) {
    const found = assets.find((a) => cliGoosarch(a.name) === target.goosarch);
    if (found) {
      cliAssets.push(toAsset(found, { os: target.os, goosarch: target.goosarch }, tag, repo));
    }
  }

  const desktopAssets = [];
  for (const asset of assets) {
    const os = desktopOs(asset.name);
    if (os) desktopAssets.push(toAsset(asset, { os }, tag, repo));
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
export function emptyManifest(snapshotDate, error = false, repo = REPO) {
  const base = {
    snapshotDate,
    cli: { tag: '', releaseUrl: releasesBase(repo), assets: [] },
    desktop: {
      tag: '',
      releaseUrl: releasesBase(repo),
      available: false,
      assets: [],
    },
  };
  return error ? { error: true, ...base } : base;
}

/** 版本号统一剥离 v / desktop-v 前缀（单 tag 下两列展示同一版本号）。 */
export function stripTagPrefix(tag) {
  return String(tag || '').replace(/^(?:desktop-)?v/, '');
}

/**
 * CLI 安装命令，按资产形态分支，绝不把非归档资产套进 tar -xzf：
 *  - .tar.gz → 解包后安装（release.yml 的打包目录内是 tongstock 二进制）
 *  - 无扩展名的裸二进制 → chmod + install 到 ~/.local/bin/tongstock
 * 返回 null 表示没有可用的资产形态，由调用方退回源码编译。
 */
export function installCommand(assets) {
  const list = Array.isArray(assets) ? assets : [];
  const tarball = list.find((a) => /\.tar\.gz$/i.test(a.file));
  if (tarball) {
    return `tar -xzf ${tarball.file} && install -m 755 ${tarball.file.replace(/\.tar\.gz$/i, '')}/tongstock ~/.local/bin/`;
  }
  const bare = list.find((a) => !/\.[A-Za-z0-9]+$/.test(a.file));
  if (bare) return `chmod +x ${bare.file} && install -m 755 ${bare.file} ~/.local/bin/tongstock`;
  return null;
}
