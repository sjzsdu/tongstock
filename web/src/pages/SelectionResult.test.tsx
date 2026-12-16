// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SelectionCandidate, SelectionRun } from '../api/client';
import SelectionResult from './SelectionResult';

const mocks = vi.hoisted(() => ({
  selectionRunDetail: vi.fn(),
  watchlistAdd: vi.fn(),
}));

vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>();
  return {
    ...actual,
    api: {
      ...actual.api,
      selectionRunDetail: mocks.selectionRunDetail,
      watchlistAdd: mocks.watchlistAdd,
    },
  };
});

function candidate(overrides: Partial<SelectionCandidate> = {}): SelectionCandidate {
  return {
    rank: 1,
    code: '600000',
    action: 'buy',
    score: 90,
    data_date: '2026-12-10',
    buy_window: '3 日',
    position_cap_pct: 0.1,
    exit: { max_holding_days: 5, complete: true },
    explanation: '这是一段完整的解释文本',
    triggers: [{ method_id: 'm1', method_name: '均线突破', score: 90, facts: [] }],
    ...overrides,
  };
}

function run(overrides: Partial<SelectionRun> = {}): SelectionRun {
  return {
    id: 'run-1',
    snapshot_id: 'snap-abc123',
    feature_snapshot_id: 'feat-abc123',
    snapshot_date: '2026-12-10',
    candidate_count: 3,
    buy_count: 1,
    buy_cap_per_method: 5,
    scanned_stocks: 5200,
    eligible_methods: 4,
    action_counts: { buy: 1, watch: 1 },
    candidates: [],
    exclusions: [],
    created_at: '2026-12-10T10:00:00Z',
    ...overrides,
  };
}

function renderPage(data: SelectionRun) {
  return render(
    <MemoryRouter initialEntries={[{ pathname: '/selection/run-1', state: { run: data } }]}>
      <Routes>
        <Route path="/selection/:runId" element={<SelectionResult />} />
      </Routes>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    vi.fn().mockImplementation(() => ({
      observe: vi.fn(),
      unobserve: vi.fn(),
      disconnect: vi.fn(),
    })),
  );
  vi.stubGlobal(
    'matchMedia',
    vi.fn().mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  );
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.unstubAllGlobals();
});

const fullExplanation =
  '这是非常长的一段解释文本，包含多个事实与规则：均线突破且量能放大，样本外胜率达标，退出计划完整；' +
  '但同时提示了行业集中与流动性风险，需要结合大盘环境谨慎判断，全文不应被首屏截断影响阅读。';

function populatedRun() {
  return run({
    candidates: [
      candidate({
        rank: 1,
        code: '600000',
        action: 'buy',
        kept_by_method_ids: ['m1'],
        explanation: fullExplanation,
      }),
      candidate({ rank: 2, code: '600001', action: 'watch', explanation: '观察：量能不足' }),
      candidate({
        rank: 3,
        code: '600002',
        action: 'watch',
        truncated_from_buy: true,
        truncated_by_method_ids: ['m1'],
        explanation: '买入名额已满降级',
      }),
    ],
  });
}

describe('SelectionResult 首屏精简（WAN-398）', () => {
  it('首屏只有买入/观察/名额已满降级三个统计，诊断信息收进「运行详情」折叠区', () => {
    const { container } = renderPage(populatedRun());

    const statTitles = Array.from(container.querySelectorAll('.ant-statistic-title')).map(
      (el) => el.textContent,
    );
    expect(statTitles).toEqual(['买入', '观察', '买入名额已满降级']);

    // 诊断数字默认不可见，快照 ID 也不再占首屏
    expect(screen.queryByText('候选总数')).toBeNull();
    expect(screen.queryByText('扫描股票')).toBeNull();
    expect(screen.queryByText('可用方法')).toBeNull();
    expect(screen.queryByText('回避 / 数据不足')).toBeNull();
    expect(container.textContent).not.toContain('snap-abc123');

    const details = screen.getByText('运行详情');
    expect(details).toBeTruthy();
    fireEvent.click(details);

    expect(screen.getByText('候选总数')).toBeTruthy();
    expect(screen.getByText('扫描股票')).toBeTruthy();
    expect(screen.getByText('可用方法')).toBeTruthy();
    expect(screen.getByText('回避 / 数据不足')).toBeTruthy();
    expect(container.textContent).toContain('snap-abc123');
  });

  it('统计区可换行，窄屏不横向溢出', () => {
    const { container } = renderPage(populatedRun());
    const statTitle = container.querySelector('.ant-statistic-title') as HTMLElement;
    const statCard = statTitle.closest('.ant-card') as HTMLElement;
    expect(statCard.querySelector('.ant-space')?.getAttribute('style')).toContain('flex-wrap: wrap');
  });

  it('分组说明合并为一行，不再有第二段 Alert 说明', () => {
    const data = populatedRun();
    renderPage(data);
    const expected = '按方法分组：每个方法本次最多 5 只买入候选 · 共 1 只、来自 1 个方法';
    expect(screen.getByText(expected)).toBeTruthy();
    expect(screen.queryByText(/每组只列出该方法的买入名额归属/)).toBeNull();
  });

  it('解释列最多两行截断，全文可通过 title 读取', () => {
    const { container } = renderPage(populatedRun());
    const cells = Array.from(container.querySelectorAll('td'));
    const explanationCell = cells.find((td) => td.textContent?.includes('这是非常长的一段解释文本'));
    expect(explanationCell).toBeDefined();
    const text = explanationCell!.querySelector('[title]') as HTMLElement;
    expect(text).toBeTruthy();
    expect(text.getAttribute('title')).toBe(fullExplanation);
    expect(text.classList.contains('explanation-clamp')).toBe(true);
  });

  it('动作标签使用 ADR-0001 的语义色类', () => {
    const { container } = renderPage(populatedRun());
    fireEvent.click(screen.getByText('平铺列表'));
    expect(container.querySelector('.action-tag-buy')).not.toBeNull();
    expect(container.querySelector('.action-tag-watch')).not.toBeNull();
    expect(container.querySelector('.action-tag-downgrade')).not.toBeNull();
  });

  it('空榜时拦截原因与统一空态并存，且「这是合法结果」只出现一次', () => {
    const { container } = renderPage(
      run({
        candidates: [],
        action_counts: {},
        exclusions: [{ reason_code: 'no_verified_methods', detail: '没有已验证的方法' }],
      }),
    );

    expect(screen.getByText(/本次筛选没有产生候选/)).toBeTruthy();
    expect(screen.getByRole('heading', { name: /当前没有候选股票/ })).toBeTruthy();
    const count = (container.textContent?.match(/这是合法结果/g) ?? []).length;
    expect(count).toBe(1);
  });
});

describe('SelectionResult 首屏打磨（WAN-407）', () => {
  it('无降级候选时仍固定显示三个统计数字，降级项为 0', () => {
    const { container } = renderPage(
      run({
        candidates: [candidate({ rank: 1, code: '600000', action: 'buy', kept_by_method_ids: ['m1'] })],
        action_counts: { buy: 1 },
      }),
    );

    const statTitles = Array.from(container.querySelectorAll('.ant-statistic-title')).map(
      (el) => el.textContent,
    );
    expect(statTitles).toEqual(['买入', '观察', '买入名额已满降级']);

    const downgradeStat = Array.from(container.querySelectorAll('.ant-statistic')).find(
      (el) => el.querySelector('.ant-statistic-title')?.textContent === '买入名额已满降级',
    );
    expect(downgradeStat?.querySelector('.ant-statistic-content')?.textContent).toBe('0');
  });

  it('快照日期不重复：页头不显示，仅保留在运行详情折叠区', () => {
    const { container } = renderPage(populatedRun());

    // 折叠区默认不渲染内容，此时页头也不应再出现快照日期
    expect(container.textContent).not.toContain('快照日期');

    fireEvent.click(screen.getByText('运行详情'));
    expect(screen.getByText('快照日期')).toBeTruthy();
  });

  it('分组视图提供跨组重复行的说明入口', () => {
    const { container } = renderPage(populatedRun());

    // 说明做成 hover 提示的 info 图标，不占首屏一行
    expect(container.querySelector('[aria-label="分组重复行说明"]')).not.toBeNull();
  });
});
