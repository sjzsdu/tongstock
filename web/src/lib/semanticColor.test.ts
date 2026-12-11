/// <reference types="node" />
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { ACTION_COLOR, PRICE_PALETTE, STATUS_COLOR } from './palette';

// ADR-0001 / R-06 / R-10：组件内禁止再出现这些 antd 预设色字面量。
const FORBIDDEN_LEGACY_COLORS = ['#52c41a', '#ff4d4f', '#faad14', '#cf1322', '#d46b08', '#ad6800'];

const componentSources = import.meta.glob(
  [
    '../components/dashboard/*.tsx',
    '../components/VirtualResultTable.tsx',
    '../pages/SelectionResult.tsx',
    '../pages/Dashboard.tsx',
    '../pages/settings/SettingsPage.tsx',
    '../pages/Monitoring.tsx',
  ],
  { query: '?raw', import: 'default', eager: true },
) as Record<string, string>;

const readSource = (relativePath: string) =>
  readFileSync(new URL(relativePath, import.meta.url), 'utf8');
const indexCss = readSource('../index.css');
const mainTsx = readSource('../main.tsx');

function relativeLuminance(hex: string): number {
  const v = hex.replace('#', '');
  const channels = [0, 2, 4].map((i) => parseInt(v.slice(i, i + 2), 16) / 255);
  const linear = channels.map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
}

function contrastRatio(a: string, b: string): number {
  const la = relativeLuminance(a);
  const lb = relativeLuminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

describe('语义色分层（ADR-0001）', () => {
  it('ACTION_COLOR / STATUS_COLOR 与 ADR 一一对应', () => {
    expect(ACTION_COLOR).toMatchObject({
      buy: '#1677ff',
      watch: '#f59e0b',
      avoid: '#94a3b8',
      insufficient: '#64748b',
      downgrade: '#f59e0b',
    });
    expect(STATUS_COLOR).toMatchObject({
      ok: '#22c55e',
      attention: '#f59e0b',
      blocked: '#ef4444',
      neutral: '#94a3b8',
    });
  });

  it('行情色未变化：涨红跌绿', () => {
    expect(PRICE_PALETTE.up).toBe('#ef4444');
    expect(PRICE_PALETTE.down).toBe('#22c55e');
  });

  it('组件内不再出现旧的成功/错误色字面量', () => {
    for (const [file, source] of Object.entries(componentSources)) {
      for (const legacy of FORBIDDEN_LEGACY_COLORS) {
        expect(source.toLowerCase(), `${file} 仍包含 ${legacy}`).not.toContain(legacy);
      }
    }
  });

  it('CSS 侧与 TS 引用同一组变量', () => {
    const css = indexCss;
    const main = mainTsx;
    const vars = [
      '--action-buy', '--action-watch', '--action-avoid', '--action-insufficient', '--action-downgrade',
      '--status-ok', '--status-attention', '--status-blocked', '--status-neutral',
    ];
    for (const name of vars) {
      expect(main, `main.tsx 未注入 ${name}`).toContain(`'${name}'`);
      expect(css, `index.css 未引用 ${name}`).toContain(`var(${name}`);
    }
  });

  it('非实心标签文字在卡片底色 #111827 上对比度 ≥ 4.5:1', () => {
    const textColors = [
      ACTION_COLOR.watch,
      ACTION_COLOR.avoid,
      STATUS_COLOR.ok,
      STATUS_COLOR.attention,
      STATUS_COLOR.blocked,
      STATUS_COLOR.neutral,
    ];
    for (const color of textColors) {
      expect(contrastRatio(color, '#111827'), `${color} on #111827`).toBeGreaterThanOrEqual(4.5);
    }
  });
});
