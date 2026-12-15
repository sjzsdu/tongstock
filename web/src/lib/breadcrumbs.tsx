import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';

export type BreadcrumbItem = { title: ReactNode };

/**
 * 面包屑文案与左侧菜单、文档 h1 共用同一套叫法，避免同一目的地出现两个名字。
 */
export function buildBreadcrumbs(pathname: string): BreadcrumbItem[] {
  const parts = pathname.split('/').filter(Boolean);
  const items: BreadcrumbItem[] = [{ title: <Link to="/">TongStock</Link> }];

  if (parts.length === 0) {
    // 与左侧菜单「今日决策」及文档 h1 保持一致，避免面包屑叫「首页」
    items.push({ title: '今日决策' });
    return items;
  }

  if (parts[0] === 'methods' && parts[1] === 'selection') {
    items.push({ title: <Link to="/methods">我的选股方法</Link> });
    items.push({ title: '今日候选股票' });
    return items;
  }

  // /stock/choose 就是菜单项「个股分析」本身，不能再追加「选择股票」，
  // 否则同一目的地面包屑前后两个名字，且与菜单/h1 都不一致。
  if (parts[0] === 'stock' && parts[1] === 'choose') {
    items.push({ title: '个股分析' });
    return items;
  }

  const labels: Record<string, string> = {
    stock: '个股分析',
    watchlist: '自选股',
    screen: '信号筛选',
    portfolio: '持仓卖出',
    observations: '走势验证',
    blocks: '股票池',
    settings: '配置',
    paradigms: '范式库',
    monitoring: '范式监控',
    methods: '我的选股方法',
    advanced: '高级研究与管理',
    selection: '选股结果',
    agent: 'AI 助手',
    index: '指数详情',
    news: '财经资讯',
    event: '热点事件',
  };

  let current = '';
  parts.forEach((part, index) => {
    current += `/${part}`;
    const isLast = index === parts.length - 1;
    // 末段若是事件 ID 这类不透明标识，面包屑不要直接显示 event_xxx
    const isOpaqueId = isLast && /^event_[\da-z]+$/i.test(part);
    const label = isOpaqueId ? '事件详情' : labels[part] ?? part;
    items.push({
      title: isLast ? label : <Link to={current}>{label}</Link>,
    });
  });

  return items;
}
