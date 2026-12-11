// @vitest-environment jsdom
import { ConfigProvider, theme } from 'antd';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import DecisionEmpty from './DecisionEmpty';
import { APP_THEME } from '../theme/appTheme';

// useToken() 返回的是经过 darkAlgorithm 计算的 token，不是 APP_THEME 里的种子色
const computedToken = theme.getDesignToken(APP_THEME);
const success = computedToken.colorSuccess;
const warning = computedToken.colorWarning;

function rgbOf(hex: string): string {
  const h = hex.replace('#', '');
  return `rgb(${parseInt(h.slice(0, 2), 16)}, ${parseInt(h.slice(2, 4), 16)}, ${parseInt(h.slice(4, 6), 16)})`;
}

function hasColor(styleValue: string, hex: string): boolean {
  return styleValue.includes(hex) || styleValue.includes(rgbOf(hex));
}

function renderEmpty(ui: React.ReactNode) {
  return render(<ConfigProvider theme={APP_THEME}>{ui}</ConfigProvider>);
}

afterEach(() => cleanup());

describe('DecisionEmpty', () => {
  it('三插槽齐全：h2 标题、证据说明与明细入口、可点击的下一步按钮', () => {
    const onClick = vi.fn();
    const { container } = renderEmpty(
      <DecisionEmpty
        reason="no_candidates"
        title="当前没有候选股票"
        description="这是合法结果，不是加载失败"
        detail={<a href="#exclusions">查看排除原因</a>}
        actions={[
          { label: '查看选股方法', primary: true, onClick },
          { label: '返回首页', onClick },
        ]}
      />,
    );

    const heading = screen.getByRole('heading', { level: 2, name: '当前没有候选股票' });
    expect(heading.tagName).toBe('H2');
    expect(screen.getByText('这是合法结果，不是加载失败')).toBeTruthy();
    expect(screen.getByRole('link', { name: '查看排除原因' })).toBeTruthy();

    const buttons = screen.getAllByRole('button');
    expect(buttons.map((b) => b.textContent)).toEqual(['查看选股方法', '返回首页']);
    // 原生 button 天然可聚焦，键盘用户 Tab 可达
    buttons[0].focus();
    expect(document.activeElement).toBe(buttons[0]);
    fireEvent.click(buttons[0]);
    expect(onClick).toHaveBeenCalledTimes(1);
    expect(container.querySelector('.ant-alert')).toBeNull();
  });

  it('no_candidates 用绿色正常色，不表现为错误或警告', () => {
    const { container } = renderEmpty(
      <DecisionEmpty reason="no_candidates" title="没有候选" description="合法结果" />,
    );
    const card = container.querySelector('.ant-card') as HTMLElement;
    expect(hasColor(card.style.borderLeft, success)).toBe(true);
    expect(hasColor(card.style.borderLeft, warning)).toBe(false);
  });

  it('data_not_synced / no_verified_methods / selection_not_run 用 attention 色', () => {
    for (const reason of ['data_not_synced', 'no_verified_methods', 'selection_not_run'] as const) {
      const { container } = renderEmpty(<DecisionEmpty reason={reason} title="前置条件未完成" />);
      const card = container.querySelector('.ant-card') as HTMLElement;
      expect(hasColor(card.style.borderLeft, warning)).toBe(true);
      cleanup();
    }
  });

  it('has_candidates 不渲染空态', () => {
    const { container } = renderEmpty(<DecisionEmpty reason="has_candidates" title="不该出现" />);
    expect(container.firstChild).toBeNull();
  });

  it('无后端原因的页面可用 tone 显式指定色调', () => {
    const { container } = renderEmpty(<DecisionEmpty tone="attention" title="未找到该股票" />);
    const card = container.querySelector('.ant-card') as HTMLElement;
    expect(hasColor(card.style.borderLeft, warning)).toBe(true);
  });
});
