#!/usr/bin/env node
/**
 * gen-downloads.mjs 的单元测试：资产识别、清单字段契约、版本选择、失败态。
 * 用法：node --test scripts/gen-downloads.test.mjs（或 pnpm test:downloads）
 */
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  selectLatestRelease,
  buildManifest,
  emptyManifest,
  formatSize,
} from './gen-downloads.mjs';

const asset = (name, size = 10 * 1024 * 1024) => ({
  name,
  size,
  browser_download_url: `https://github.com/sjzsdu/tongstock/releases/download/t/${name}`,
});

const release = (tag_name, assets, extra = {}) => ({ tag_name, assets, ...extra });

test('selectLatestRelease 取最高 v* tag，忽略 desktop-v* 与非 v 前缀', () => {
  const latest = selectLatestRelease([
    release('v0.2.9', []),
    release('desktop-v0.9.9', []),
    release('v0.3.1', []),
    release('v0.3.0', []),
    release('nonsense', []),
  ]);
  assert.equal(latest.tag_name, 'v0.3.1');
});

test('selectLatestRelease 过滤 draft，只认已发布的 v* release', () => {
  const latest = selectLatestRelease([
    release('v0.4.0', [], { draft: true }), // 更高版本但是 draft，必须忽略
    release('v0.3.1', []),
    release('v0.3.0', [], { draft: true }),
  ]);
  assert.equal(latest.tag_name, 'v0.3.1');
});

test('selectLatestRelease 在没有已发布 v* release 时返回 null', () => {
  assert.equal(selectLatestRelease([release('v0.4.0', [], { draft: true })]), null);
  assert.equal(selectLatestRelease([release('desktop-v0.4.0', [])]), null);
  assert.equal(selectLatestRelease([]), null);
});

test('buildManifest 按新命名识别 4 个 CLI 平台，desktop 无资产则 available:false', () => {
  const m = buildManifest(
    release('v0.3.1', [
      asset('tongstock-v0.3.1-linux-amd64.tar.gz'),
      asset('tongstock-v0.3.1-linux-arm64.tar.gz'),
      asset('tongstock-v0.3.1-darwin-arm64.tar.gz'),
      asset('tongstock-v0.3.1-windows-amd64.zip'),
    ]),
    '2026-12-17',
  );
  assert.equal(m.snapshotDate, '2026-12-17');
  assert.equal(m.cli.tag, 'v0.3.1');
  assert.equal(m.cli.releaseUrl, 'https://github.com/sjzsdu/tongstock/releases/tag/v0.3.1');
  assert.deepEqual(
    m.cli.assets.map((a) => a.goosarch),
    ['linux-amd64', 'linux-arm64', 'darwin-arm64', 'windows-amd64'],
  );
  assert.equal(m.cli.assets[0].file, 'tongstock-v0.3.1-linux-amd64.tar.gz');
  assert.equal(m.cli.assets[0].size, '10.0 MB');
  assert.ok(m.cli.assets[0].url.startsWith('https://'));
  assert.equal(m.desktop.tag, 'v0.3.1'); // 单 tag：与 cli 同版本
  assert.equal(m.desktop.available, false);
  assert.deepEqual(m.desktop.assets, []);
});

test('buildManifest 兼容历史 tongstock-cli-* 命名并忽略 server 资产', () => {
  const m = buildManifest(
    release('v0.1.8', [
      asset('tongstock-cli-v0.1.8-linux-amd64'),
      asset('tongstock-cli-v0.1.8-linux-arm64'),
      asset('tongstock-cli-v0.1.8-darwin-arm64'),
      asset('tongstock-cli-v0.1.8-windows-amd64.exe'),
      asset('tongstock-server-v0.1.8-linux-amd64'),
    ]),
    '2026-12-17',
  );
  assert.equal(m.cli.assets.length, 4);
  assert.ok(m.cli.assets.some((a) => a.file === 'tongstock-cli-v0.1.8-windows-amd64.exe'));
  assert.ok(!m.cli.assets.some((a) => a.file.includes('server')));
});

test('buildManifest 按文件特征识别桌面端 3 平台并置 available:true', () => {
  const m = buildManifest(
    release('v0.4.0', [
      asset('TongStock_0.4.0_aarch64.dmg'),
      asset('TongStock_0.4.0_x64-setup.exe'),
      asset('TongStock_0.4.0_amd64.AppImage'),
    ]),
    '2026-12-17',
  );
  assert.equal(m.desktop.available, true);
  assert.deepEqual(
    m.desktop.assets.map((a) => a.os),
    ['macOS', 'Windows', 'Linux'],
  );
  assert.equal(m.desktop.assets[0].goosarch, undefined); // 桌面端契约无 goosarch 字段
  assert.equal(m.cli.assets.length, 0);
});

test('emptyManifest 产出 error 标记的空清单，契约字段齐全', () => {
  for (const error of [true, false]) {
    const m = emptyManifest('2026-12-17', error);
    if (error) assert.equal(m.error, true);
    else assert.equal(m.error, undefined);
    assert.equal(m.snapshotDate, '2026-12-17');
    assert.deepEqual(m.cli.assets, []);
    assert.equal(m.desktop.available, false);
    assert.deepEqual(m.desktop.assets, []);
  }
});

test('formatSize 稳定保留一位小数', () => {
  assert.equal(formatSize(10 * 1024 * 1024), '10.0 MB');
  assert.equal(formatSize(1024 * 1024), '1.0 MB');
  assert.equal(formatSize(512 * 1024), '512.0 KB');
});
