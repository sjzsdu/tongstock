import { describe, expect, it } from 'vitest';
import {
  eventHeatPercent,
  eventSourceSummary,
  formatEventAge,
  formatEventTitle,
  relatedStockCount,
} from './newsEvent';

describe('formatEventTitle', () => {
  it('把关键词拼接的英文标题排版成缩写大写、词首大写、用中点分隔', () => {
    expect(formatEventTitle('ai gpu')).toBe('AI · GPU');
    expect(formatEventTitle('fof etf')).toBe('FOF · ETF');
    expect(formatEventTitle('ai runway')).toBe('AI · Runway');
    expect(formatEventTitle('opec oecd')).toBe('OPEC · OECD');
  });

  it('中文标题原样返回，不做大小写与分隔符改写', () => {
    expect(formatEventTitle('央行降准 释放流动性')).toBe('央行降准 释放流动性');
  });

  it('空标题与单关键词不会产生悬空分隔符', () => {
    expect(formatEventTitle('')).toBe('未命名事件');
    expect(formatEventTitle(undefined)).toBe('未命名事件');
    expect(formatEventTitle('ai')).toBe('AI');
  });
});

describe('eventSourceSummary', () => {
  it('按提及次数降序只取前 N 家', () => {
    expect(eventSourceSummary({ 财联社: 36, 东方财富: 19, 新浪财经: 8 }, 2)).toBe('财联社 36 · 东方财富 19');
  });

  it('缺失或全零时返回空串，调用方据此隐藏该段元信息', () => {
    expect(eventSourceSummary(undefined)).toBe('');
    expect(eventSourceSummary({})).toBe('');
    expect(eventSourceSummary({ 财联社: 0 })).toBe('');
  });
});

describe('relatedStockCount', () => {
  it('去重计数', () => {
    expect(relatedStockCount(['600519', '600519', '000001'])).toBe(2);
    expect(relatedStockCount([])).toBe(0);
    expect(relatedStockCount(null)).toBe(0);
  });
});

describe('formatEventAge', () => {
  const now = new Date('2026-11-12T12:00:00+08:00').getTime();

  it('按分钟/小时/天降级，超过一周回落到 MM-DD', () => {
    expect(formatEventAge('2026-11-12T11:59:40+08:00', now)).toBe('刚刚');
    expect(formatEventAge('2026-11-12T11:40:00+08:00', now)).toBe('20 分钟前');
    expect(formatEventAge('2026-11-12T08:00:00+08:00', now)).toBe('4 小时前');
    expect(formatEventAge('2026-11-09T12:00:00+08:00', now)).toBe('3 天前');
    expect(formatEventAge('2026-10-01T12:00:00+08:00', now)).toBe('10-01');
  });

  it('非法时间返回空串', () => {
    expect(formatEventAge('')).toBe('');
    expect(formatEventAge('not-a-date')).toBe('');
  });
});

describe('eventHeatPercent', () => {
  it('按条数归一化：最大的那条满格，其余按比例且不低于 6', () => {
    expect(eventHeatPercent(68, 68)).toBe(100);
    expect(eventHeatPercent(34, 68)).toBe(50);
    expect(eventHeatPercent(1, 68)).toBe(6);
  });

  it('分母为 0 时返回 0，避免整条画满', () => {
    expect(eventHeatPercent(10, 0)).toBe(0);
    expect(eventHeatPercent(Number.NaN, 10)).toBe(0);
  });
});
