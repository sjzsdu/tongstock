#!/usr/bin/env node
/**
 * 首页改版回归测试（WAN-430）：四处 CTA 必须导向 /download/，
 * 全站控制台残留清零，install.md 顶部保留下载页入口。
 * 源级断言，build 前即可跑。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
const SITE = resolve(HERE, '..');
const SRC = resolve(SITE, 'src');
const read = (rel) => readFileSync(resolve(SITE, rel), 'utf8');

const home = read('src/pages/index.astro');
const install = read('src/content/docs/docs/getting-started/install.md');
/** 顶栏与文档站（Starlight Header 覆盖）共用同一个组件，导航断言读组件本身。 */
const nav = read('src/components/SiteNav.astro');

/** 只扫文本文件，跳过 png 等二进制资源。 */
const TEXT_EXT = new Set(['.astro', '.md', '.ts', '.mjs', '.css', '.json', '.txt']);
function sourceFiles(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) sourceFiles(full, out);
    else if (TEXT_EXT.has(name.slice(name.lastIndexOf('.')))) out.push(full);
  }
  return out;
}

test('下载页 URL 在首页统一定义', () => {
  assert.match(home, /const downloadUrl = withBase\('download\/'\);/);
});

test('导航：链接含「下载」且 nav CTA 指向下载页', () => {
  // 首页/下载页/文档站必须共用同一个顶栏组件，否则切页时头部会换一套外观。
  assert.match(home, /<SiteNav current="home" \/>/);
  const links = nav.match(/<nav class="nav-links"[\s\S]*?<\/nav>/)?.[0] ?? '';
  assert.match(links, /href=\{downloadUrl\}/);
  assert.match(links, />\s*下载<\/a/);
  assert.match(nav, /class="btn btn-primary btn-sm nav-cta" href=\{downloadUrl\}>下载<\/a>/);
});

test('Hero：主按钮改为下载 TongStock，cta-note 列出三平台', () => {
  assert.match(home, /class="btn btn-primary" href=\{downloadUrl\}>下载 TongStock<\/a>/);
  assert.match(home, /CLI \+ MyGo 原生桌面端，Windows \/ macOS \/ Linux/);
});

test('收尾 CTA：主按钮改为下载 TongStock，保留源码次路径引导', () => {
  const final = home.match(/<section class="final">([\s\S]*?)<\/section>/)?.[1] ?? '';
  assert.match(final, /class="btn btn-primary" href=\{downloadUrl\}>下载 TongStock<\/a>/);
  assert.match(final, /偏好源码编译？/);
});

test('页脚首个链接是下载', () => {
  const footer = home.match(/<div class="footer-links">([\s\S]*?)<\/div>/)?.[1] ?? '';
  assert.match(footer, /<a href=\{downloadUrl\}>下载<\/a>\s*<a href=\{docsUrl\}>文档<\/a>/);
});

test('全站无「控制台 / Web 版 / 在线版」残留', () => {
  for (const file of sourceFiles(SRC)) {
    assert.doesNotMatch(readFileSync(file, 'utf8'), /控制台|Web 版|在线版/, relative(SITE, file));
  }
});

test('install.md 顶部有官网下载页入口', () => {
  const top = install.split('\n').slice(0, 8).join('\n');
  assert.match(top, /预编译安装包见\[官网下载页\]\(\/download\/\)/);
});

test('install.md 与单 tag 发布口径一致，不再出现 desktop-v* 触发描述', () => {
  // 允许在「已废弃」说明里提到历史 desktop-v*；禁止把它作为发布方式描述。
  for (const line of install.split('\n')) {
    if (line.includes('desktop-v')) assert.match(line, /已废弃/);
  }
  assert.doesNotMatch(install, /以 `desktop-v\*` 标签发布/);
  assert.doesNotMatch(install, /分两条独立产物/);
  assert.match(install, /同一个 `vX\.Y\.Z` release/);
});
