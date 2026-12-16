import { useCallback, useEffect, useMemo, useState } from 'react';
import { STATUS_COLOR } from '../lib/palette';
import { useNavigate } from 'react-router-dom';
import {
  ArrowRightOutlined,
  DeleteOutlined,
  EditOutlined,
  HeartOutlined,
  StockOutlined,
} from '@ant-design/icons';
import {
  Button,
  Card,
  Col,
  Empty,
  Input,
  List,
  Popconfirm,
  Popover,
  Row,
  Segmented,
  Select,
  Skeleton,
  Space,
  Statistic,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd';
import { api } from '../api/client';
import type { Quote, SyncFreshnessResult, WatchlistStock } from '../types/api';
import StockSearchInput from '../components/StockSearchInput';
import { FreshnessBadgeFromResult, ProductStatusBanner } from '../components/ProductStatus';
import type { ProductStatusState } from '../hooks/useProductStatus';

const { Text } = Typography;

const GROUP_COLORS: Record<string, string> = {
  default: 'default',
  industry: 'blue',
  concept: 'green',
  custom: 'purple',
  paradigm: 'magenta',
};

function getGroupColor(group: string): string {
  return GROUP_COLORS[group] ?? 'cyan';
}

function getGroupLabel(group: string): string {
  const labels: Record<string, string> = {
    default: '默认',
    industry: '行业',
    concept: '概念',
    custom: '自定义',
    paradigm: '范式观察',
  };
  return labels[group] ?? group;
}

// 动态分组名（如「[内置] 乖离超跌反转-小盘低集中-2026-10-12」）很长，
// 行内/页签只显示前 max 个字（去掉 [xx] 前缀后截断加省略号），全名靠 Tooltip 展示。
function shortGroupLabel(group: string, max = 4): string {
  const full = getGroupLabel(group);
  if (full.length <= max) return full;
  const stripped = full.replace(/^\[[^\]]*\]\s*/, '');
  const base = stripped.length > 0 ? stripped : full;
  return base.length > max ? `${base.slice(0, max)}…` : base;
}

function getValueColor(value: number) {
  if (value > 0) return '#ef4444';
  if (value < 0) return '#22c55e';
  return '#cbd5e1';
}

function formatSignedPercent(value: number) {
  return `${value > 0 ? '+' : ''}${value.toFixed(2)}%`;
}

function FreshnessBadge({ result }: { result: SyncFreshnessResult }) {
  return <FreshnessBadgeFromResult result={result} />;
}

/**
 * 聚合整页自选股的状态：根据所有股票的 freshness 汇总为统一的产品级状态。
 * 不会把单一股票的陈旧数据误报为整页 fresh。
 */
function WatchlistStatusBar({
  freshnessMap,
  onRefresh,
}: {
  freshnessMap: Record<string, SyncFreshnessResult>;
  onRefresh?: () => void;
}) {
  const entries = Object.values(freshnessMap);
  if (entries.length === 0) return null;

  const counts = entries.reduce<Record<string, number>>((acc, r) => {
    acc[r.freshness] = (acc[r.freshness] || 0) + 1;
    return acc;
  }, {});

  const freshCount = counts['fresh'] || 0;
  const staleCount = (counts['stale'] || 0) + (counts['outdated'] || 0);
  const failedCount = counts['failed'] || 0;
  const total = entries.length;

  let state: ProductStatusState;
  if (failedCount > 0 && freshCount === 0) {
    state = {
      kind: 'failed',
      meta: {
        label: '行情同步异常',
        actionHint: '点击刷新以重新同步行情数据',
        level: 'error',
        reason: `${failedCount} / ${total} 只股票同步失败`,
      },
      canOperate: true,
    };
  } else if (freshCount === 0 && staleCount > 0) {
    state = {
      kind: 'degraded',
      meta: {
        label: '行情数据延迟',
        actionHint: '点击刷新以获取最新行情',
        level: 'warning',
        reason: `${staleCount} / ${total} 只股票数据延迟`,
      },
      canOperate: true,
    };
  } else if (freshCount < total) {
    state = {
      kind: 'degraded',
      meta: {
        label: '部分行情延迟',
        actionHint: '点击刷新以同步全部行情',
        level: 'warning',
        reason: `${freshCount} / ${total} 只股票数据新鲜`,
      },
      canOperate: true,
    };
  } else {
    state = {
      kind: 'ready',
      meta: {
        label: '行情数据新鲜',
        actionHint: '',
        level: 'success',
      },
      canOperate: true,
    };
  }

  return (
    <ProductStatusBanner
      state={state}
      onRetry={onRefresh}
      contextLabel={`共 ${total} 只股票`}
    />
  );
}

export default function Watchlist() {
  const navigate = useNavigate();
  const [watchlist, setWatchlist] = useState<WatchlistStock[]>([]);
  const [quotes, setQuotes] = useState<Record<string, Quote>>({});
  const [loading, setLoading] = useState(true);
  const [groups, setGroups] = useState<{ name: string; count: number }[]>([]);
  const [activeGroup, setActiveGroup] = useState<string>('__all__');
  const [noteEditing, setNoteEditing] = useState<string | null>(null);
  const [noteDraft, setNoteDraft] = useState('');
  const [groupEditing, setGroupEditing] = useState<string | null>(null);
  const [groupDraft, setGroupDraft] = useState('');
  const [freshness, setFreshness] = useState<Record<string, SyncFreshnessResult>>({});
  const [loadError, setLoadError] = useState<string | null>(null);

  const loadGroups = useCallback(async () => {
    try {
      const result = await api.watchlistGroups();
      setGroups(result.groups ?? []);
    } catch {
      // ignore group load failure
    }
  }, []);

  const loadWatchlist = useCallback(async () => {
    setLoading(true);
    try {
      const groupParam = activeGroup !== '__all__' ? activeGroup : undefined;
      const saved = await api.watchlist(groupParam);
      const list = saved ?? [];
      setLoadError(null);
      setWatchlist(list);
      await Promise.all(list.map(async (stock) => {
        try {
          const quote = await api.quote(stock.code);
          setQuotes((prev) => ({ ...prev, [stock.code]: quote }));
        } catch {
          // ignore single quote failure
        }
      }));
      await loadGroups();
      // Load freshness data; 进入页面/刷新时自动同步过期日线，避免「行情数据延迟」长期挂起
      if (list.length > 0) {
        try {
          const codes = list.map((stock) => stock.code);
          let result = await api.getSyncFreshness(codes);
          const staleCodes = result.results
            .filter((r) => r.freshness === 'stale' || r.freshness === 'outdated')
            .map((r) => r.code);
          if (staleCodes.length > 0) {
            try {
              await api.syncDaily(staleCodes);
              result = await api.getSyncFreshness(codes);
            } catch {
              // 同步失败时保留原 freshness 状态，由状态栏展示
            }
          }
          const map: Record<string, SyncFreshnessResult> = {};
          result.results.forEach((r) => {
            map[r.code] = r;
          });
          setFreshness(map);
        } catch {
          // ignore freshness load failure
        }
      }
    } catch (error) {
      // 加载失败不应静默：保留旧数据并明确提示，否则页面会呈现
      // 「分组全部(0) + 行情全--」这类自相矛盾的状态。
      setLoadError(error instanceof Error ? error.message : '自选股加载失败，请检查服务后重试');
    } finally {
      setLoading(false);
    }
  }, [activeGroup, loadGroups]);

  useEffect(() => {
    void loadWatchlist();
  }, [loadWatchlist]);

  const rows = useMemo(() => (watchlist ?? []).map((stock) => {
    const quote = quotes[stock.code];
    const change = quote ? ((quote.Price - quote.LastClose) / quote.LastClose) * 100 : 0;
    return {
      ...stock,
      quote,
      change,
    };
  }), [watchlist, quotes]);

  const addStock = async (code: string, name?: string) => {
    const group = activeGroup !== '__all__' ? activeGroup : undefined;
    // 重复添加提示：后端 Upsert 是幂等的，不提醒用户会以为添加出了重复记录。
    if (watchlist.some((item) => item.code === code)) {
      void message.info(`${name || code} 已在自选中${group ? `（${getGroupLabel(group)}）` : ''}`);
      return;
    }
    try {
      await api.watchlistAdd(code, name, group);
      void message.success(`已添加 ${name || code} 到自选`);
      // 增量更新：直接插入新行并单拉这一只的行情，不整页重载。
      // 整页 loadWatchlist 会触发骨架屏闪烁并重拉全部行情，观感很差。
      const newStock: WatchlistStock = {
        code,
        name,
        group: group ?? 'default',
        added_at: new Date().toISOString(),
      };
      setWatchlist((prev) => [newStock, ...prev]);
      try {
        const quote = await api.quote(code);
        setQuotes((prev) => ({ ...prev, [code]: quote }));
      } catch {
        // 单股行情失败不影响添加结果，列表项显示 --
      }
      void loadGroups();
    } catch (error) {
      void message.error(error instanceof Error ? error.message : '添加失败');
    }
  };

  const deleteStock = async (code: string) => {
    try {
      await api.watchlistDelete(code);
      setWatchlist((prev) => prev.filter((item) => item.code !== code));
      setQuotes((prev) => {
        const next = { ...prev };
        delete next[code];
        return next;
      });
      void message.success(`已从自选移除 ${code}`);
      void loadGroups();
    } catch (error) {
      void message.error(error instanceof Error ? error.message : '删除失败');
    }
  };

  const saveNote = async (code: string) => {
    try {
      await api.watchlistUpdateNote(code, noteDraft);
      setWatchlist((prev) => prev.map((item) =>
        item.code === code ? { ...item, note: noteDraft } : item,
      ));
      setNoteEditing(null);
      void message.success('备注已更新');
    } catch (error) {
      void message.error(error instanceof Error ? error.message : '更新失败');
    }
  };

  const saveGroup = async (code: string) => {
    const newGroup = groupDraft.trim() || 'default';
    try {
      await api.watchlistUpdateGroup(code, newGroup);
      setWatchlist((prev) => prev.map((item) =>
        item.code === code ? { ...item, group: newGroup } : item,
      ));
      setGroupEditing(null);
      void message.success('分组已更新');
      void loadGroups();
      if (activeGroup !== '__all__' && activeGroup !== newGroup) {
        void loadWatchlist();
      }
    } catch (error) {
      void message.error(error instanceof Error ? error.message : '更新失败');
    }
  };

  // 删除整个分组（自选股以代码为唯一键，分组随股票存在）。
  // default 是兜底分组，不允许整组删除。
  const [deletingGroup, setDeletingGroup] = useState(false);
  const deleteActiveGroup = async () => {
    if (activeGroup === '__all__' || activeGroup === 'default') return;
    const count = (groups ?? []).find((g) => g.name === activeGroup)?.count ?? rows.length;
    setDeletingGroup(true);
    try {
      const res = await api.watchlistDeleteGroup(activeGroup);
      void message.success(`已删除分组「${getGroupLabel(activeGroup)}」及其 ${res.deleted ?? count} 只自选股`);
      setActiveGroup('__all__'); // 触发 loadWatchlist 重新加载（activeGroup 是其依赖）
      await loadGroups();
    } catch (error) {
      void message.error(error instanceof Error ? error.message : '删除分组失败');
    } finally {
      setDeletingGroup(false);
    }
  };

  const stats = useMemo(() => {
    const up = rows.filter((r) => r.change > 0).length;
    const down = rows.filter((r) => r.change < 0).length;
    const flat = rows.filter((r) => r.change === 0).length;
    return { up, down, flat, total: rows.length };
  }, [rows]);

  const groupOptions = useMemo(() => {
    const existing = (groups ?? []).map((g) => g.name);
    const presets = ['default', 'industry', 'concept', 'custom', 'paradigm'];
    const all = Array.from(new Set([...presets, ...existing]));
    return all.map((name) => ({ label: getGroupLabel(name), value: name }));
  }, [groups]);

  return (
    <Space orientation="vertical" size={24} style={{ display: 'flex' }}>
      <Card variant="borderless" style={{ background: 'linear-gradient(135deg, rgba(22,119,255,0.22), rgba(14,165,233,0.12))' }}>
        <Space orientation="vertical" size={10} style={{ display: 'flex' }}>
          <Tag color="blue" style={{ width: 'fit-content', marginInlineEnd: 0 }}>自选股</Tag>
          <Typography.Title level={1} style={{ margin: 0 }}>
            自选股管理
          </Typography.Title>
          <Typography.Text type="secondary">
            管理您的自选股列表，实时查看行情变化，按分组组织关注标的。
          </Typography.Text>
          <WatchlistStatusBar freshnessMap={freshness} onRefresh={() => void loadWatchlist()} />
          {loadError && (
            <Space>
              <Button size="small" danger onClick={() => void loadWatchlist()}>
                重新加载
              </Button>
              <Text type="danger">{loadError}</Text>
            </Space>
          )}
        </Space>
      </Card>

      <Card>
        <Space orientation="vertical" size={16} style={{ display: 'flex' }}>
          <Space>
            <StockOutlined />
            <Typography.Text strong>添加自选{activeGroup !== '__all__' && (
              <Tooltip title={getGroupLabel(activeGroup)}>
                <Tag color={getGroupColor(activeGroup)} style={{ marginInlineStart: 8 }}>{shortGroupLabel(activeGroup)}</Tag>
              </Tooltip>
            )}</Typography.Text>
          </Space>
          <StockSearchInput
            limit={10}
            placeholder="输入股票代码、简称或拼音"
            clearOnSelect
            onSelect={(match) => void addStock(match.code, match.name)}
          />
        </Space>
      </Card>

      {loading ? (
        <Skeleton active paragraph={{ rows: 8 }} title={false} />
      ) : rows.length === 0 && groups.length === 0 ? (
        <Empty description="暂无自选股" image={Empty.PRESENTED_IMAGE_SIMPLE}>
          <Typography.Text type="secondary">
            使用上方搜索框添加股票到自选列表
          </Typography.Text>
        </Empty>
      ) : (
        <>
          <Row gutter={[16, 16]}>
            <Col xs={24} sm={8}>
              <Card size="small">
                <Statistic
                  title="上涨"
                  value={stats.up}
                  suffix={`/ ${stats.total}`}
                  valueStyle={{ color: '#ef4444' }}
                />
              </Card>
            </Col>
            <Col xs={24} sm={8}>
              <Card size="small">
                <Statistic
                  title="下跌"
                  value={stats.down}
                  suffix={`/ ${stats.total}`}
                  valueStyle={{ color: '#22c55e' }}
                />
              </Card>
            </Col>
            <Col xs={24} sm={8}>
              <Card size="small">
                <Statistic
                  title="平盘"
                  value={stats.flat}
                  suffix={`/ ${stats.total}`}
                  valueStyle={{ color: '#cbd5e1' }}
                />
              </Card>
            </Col>
          </Row>

          <Card
            title={
              <Space>
                <HeartOutlined />
                <span>自选列表</span>
              </Space>
            }
            extra={
              // 分组会随方法×日期持续增多：不换行、横向滚动适配，页签只显示短名。
              <div style={{ maxWidth: '100%', overflowX: 'auto', whiteSpace: 'nowrap' }}>
                <Space size={8} wrap={false} style={{ display: 'inline-flex' }}>
                  <Segmented
                    size="small"
                    value={activeGroup}
                    onChange={(value) => setActiveGroup(value as string)}
                    options={[
                      { label: `全部 (${(groups ?? []).reduce((sum, g) => sum + g.count, 0)})`, value: '__all__' },
                      ...(groups ?? []).map((g) => ({
                        label: (
                          <Tooltip title={`${getGroupLabel(g.name)} (${g.count})`}>
                            <span>{shortGroupLabel(g.name)} ({g.count})</span>
                          </Tooltip>
                        ),
                        value: g.name,
                      })),
                    ]}
                  />
                  {activeGroup !== '__all__' && activeGroup !== 'default' && (
                    <Popconfirm
                      title={`删除分组「${getGroupLabel(activeGroup)}」`}
                      description={`将移除该分组下全部 ${(groups ?? []).find((g) => g.name === activeGroup)?.count ?? rows.length} 只自选股，不可恢复。`}
                      okText="删除"
                      okButtonProps={{ danger: true }}
                      onConfirm={() => void deleteActiveGroup()}
                    >
                      <Button size="small" danger icon={<DeleteOutlined />} loading={deletingGroup}>
                        删除分组
                      </Button>
                    </Popconfirm>
                  )}
                </Space>
              </div>
            }
          >
            {rows.length === 0 ? (
              <Empty description={activeGroup === '__all__' ? '暂无自选股' : `「${getGroupLabel(activeGroup)}」分组为空`} image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              <List
                dataSource={rows}
                renderItem={(item) => {
                  const color = getValueColor(item.change);
                  const groupName = item.group || 'default';
                  return (
                    <List.Item
                      actions={[
                        <Button key="open" type="link" icon={<ArrowRightOutlined />} onClick={() => navigate(`/stock/${item.code}`)}>
                          查看
                        </Button>,
                        <Popover
                          key="group"
                          trigger="click"
                          open={groupEditing === item.code}
                          onOpenChange={(open) => {
                            if (open) {
                              setGroupEditing(item.code);
                              setGroupDraft(groupName);
                            } else {
                              setGroupEditing(null);
                            }
                          }}
                          content={
                            <Space orientation="vertical" size={8} style={{ width: 220 }}>
                              <Text strong>选择分组</Text>
                              <Select
                                style={{ width: '100%' }}
                                value={groupDraft}
                                onChange={setGroupDraft}
                                options={groupOptions}
                                showSearch
                              />
                              <Space>
                                <Button size="small" type="primary" onClick={() => void saveGroup(item.code)}>确定</Button>
                                <Button size="small" onClick={() => setGroupEditing(null)}>取消</Button>
                              </Space>
                            </Space>
                          }
                        >
                          <Tooltip title={`修改分组（${getGroupLabel(groupName)}）`}>
                            <Button type="text" size="small" icon={<Tag color={getGroupColor(groupName)} style={{ marginInlineEnd: 0 }}>{shortGroupLabel(groupName)}</Tag>} />
                          </Tooltip>
                        </Popover>,
                        <Popover
                          key="note"
                          trigger="click"
                          open={noteEditing === item.code}
                          onOpenChange={(open) => {
                            if (open) {
                              setNoteEditing(item.code);
                              setNoteDraft(item.note || '');
                            } else {
                              setNoteEditing(null);
                            }
                          }}
                          content={
                            <Space orientation="vertical" size={8} style={{ width: 280 }}>
                              <Text strong>编辑备注</Text>
                              <Input.TextArea
                                value={noteDraft}
                                onChange={(e) => setNoteDraft(e.target.value)}
                                placeholder="添加备注，如：长线观察、止损位 15.00"
                                autoSize={{ minRows: 2, maxRows: 4 }}
                                onPressEnter={(e) => {
                                  if (!e.shiftKey) {
                                    e.preventDefault();
                                    void saveNote(item.code);
                                  }
                                }}
                              />
                              <Space>
                                <Button size="small" type="primary" onClick={() => void saveNote(item.code)}>保存</Button>
                                <Button size="small" onClick={() => setNoteEditing(null)}>取消</Button>
                              </Space>
                            </Space>
                          }
                        >
                          <Tooltip title={item.note || '添加备注'}>
                            <Button type="text" size="small" icon={<EditOutlined />} />
                          </Tooltip>
                        </Popover>,
                        <Button key="delete" type="link" danger icon={<DeleteOutlined />} onClick={() => void deleteStock(item.code)}>
                          删除
                        </Button>,
                      ]}
                    >
                      <List.Item.Meta
                        avatar={<StockOutlined style={{ fontSize: 18, color: STATUS_COLOR.info }} />}
                        title={
                          <Space wrap>
                            <span>{item.quote?.Name || item.name || item.code}</span>
                            <Text type="secondary">{item.code}</Text>
                            <Tag color={getGroupColor(groupName)} style={{ marginInlineEnd: 0 }}>
                              <Tooltip title={getGroupLabel(groupName)}>{shortGroupLabel(groupName)}</Tooltip>
                            </Tag>
                            {freshness[item.code] && <FreshnessBadge result={freshness[item.code]} />}
                          </Space>
                        }
                        description={
                          item.note ? (
                            <Text type="secondary" style={{ fontSize: 13 }}>{item.note}</Text>
                          ) : null
                        }
                      />
                      <Space orientation="vertical" size={0} style={{ alignItems: 'flex-end' }}>
                        <Typography.Text>{item.quote?.Price?.toFixed(2) ?? '--'}</Typography.Text>
                        <Typography.Text style={{ color }}>
                          {item.quote ? formatSignedPercent(item.change) : '--'}
                        </Typography.Text>
                      </Space>
                    </List.Item>
                  );
                }}
              />
            )}
          </Card>
        </>
      )}
    </Space>
  );
}
