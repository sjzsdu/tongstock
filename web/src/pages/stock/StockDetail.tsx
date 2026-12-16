import { useEffect, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { AreaChartOutlined, BankOutlined, BarChartOutlined, ClockCircleOutlined, DollarOutlined, EllipsisOutlined, FileExcelOutlined, GiftOutlined, InfoCircleOutlined, ThunderboltOutlined, WarningOutlined } from '@ant-design/icons';
import { Button, Card, Collapse, Empty, Flex, Space, Spin, Tabs, Tag, Tooltip, Typography } from 'antd';
import { api } from '../../api/client';
import type { XdXrItem } from '../../types/api';
import CandlestickChart from '../../components/charts/CandlestickChart';
import ChartToolbar from '../../components/charts/ChartToolbar';
import StockCompareView from '../../components/StockCompareView';
import AgentChatPanel from '../../components/AgentChatPanel';
import ParadigmResultDrawer from '../../components/ParadigmResultDrawer';
import DecisionEmpty from '../../components/DecisionEmpty';
import { StockInfoHeader } from '../../components/stock/StockInfoHeader';
import { StockStatistics } from '../../components/stock/StockStatistics';
import { SignalTabContent } from '../../components/stock/SignalTabContent';
import { StateSnapshotCard } from '../../components/stock/StateSnapshotCard';
import { FinanceTabContent } from '../../components/stock/FinanceTabContent';
import { CompanyTabContent } from '../../components/stock/CompanyTabContent';
import { DividendTabContent } from '../../components/stock/DividendTabContent';
import { IntradayTabContent } from '../../components/stock/IntradayTabContent';
import { NewsTabContent } from '../../components/stock/NewsTabContent';
import { useStockDetail } from '../../hooks/useStockDetail';
import { useStockChart } from '../../hooks/useStockChart';
import { useStockFinance } from '../../hooks/useStockFinance';
import { useStockCompany } from '../../hooks/useStockCompany';
import { useStockMinute } from '../../hooks/useStockMinute';
import { useStockCompare } from '../../hooks/useStockCompare';
import { useParadigmAnalysis } from '../../hooks/useParadigmAnalysis';
import { useStockNews } from '../../hooks/useStockNews';
import { useDocumentTitle } from '../../hooks/useDocumentTitle';
import { stockTitle } from '../../lib/pageTitle';
import { getSyncAgeDays, getSyncStatusPresentation, getValueColor } from '../../lib/stock-detail';

type Tab = 'chart' | 'signal' | 'compare' | 'finance' | 'company' | 'dividend' | 'intraday' | 'news';

const TAB_ITEMS: { key: Tab; label: string; icon: React.ReactNode }[] = [
  { key: 'chart', label: 'K线+指标', icon: <AreaChartOutlined /> },
  { key: 'signal', label: '信号', icon: <ThunderboltOutlined /> },
  { key: 'compare', label: '对比', icon: <DollarOutlined /> },
  { key: 'finance', label: '财务', icon: <BarChartOutlined /> },
  { key: 'company', label: '公司', icon: <BankOutlined /> },
  { key: 'dividend', label: '分红', icon: <GiftOutlined /> },
  { key: 'intraday', label: '分时', icon: <ClockCircleOutlined /> },
  { key: 'news', label: '资讯', icon: <FileExcelOutlined /> },
];

export default function StockDetail() {
  const { tab: paramTab } = useParams();
  const [searchParams] = useSearchParams();
  const focusDate = searchParams.get('date') || undefined;
  const navigate = useNavigate();
  const [tab, setTab] = useState<Tab>((paramTab as Tab) || 'chart');
  const [dividends, setDividends] = useState<XdXrItem[]>([]);
  const [fullscreen, setFullscreen] = useState(false);
  const [agentPanelOpen, setAgentPanelOpen] = useState(false);

  const { code, quote, loading, revalidating, detailStatus, detailError, syncState, refreshSyncState, ktype, setKtype } = useStockDetail();
  // 状态带只在「K线+指标」与「信号」两个 tab 需要，其它 tab 不拉取（可能拉全历史，较重）。
  const stateSeriesEnabled = tab === 'chart' || tab === 'signal';
  const { klines, indicator, chartLoading, analysis, sortedSignals, sortedSignalOutcomes, latestClose, mainOverlay, setMainOverlay, subPanel, setSubPanel, stateSeries, stateHint, reloadStateSeries } = useStockChart(code, ktype, detailStatus, refreshSyncState, stateSeriesEnabled);
  // compare/finance/minute 较重，改为对应 tab 激活时才拉取（资讯已是 enabled 模式）。
  // 财务接口同时供「分时」tab 的换手计算使用，故 finance|intraday 任一激活即拉取。
  const { finance, financeTrends, financeMetrics, financeTrendMode, setFinanceTrendMode, financeCompareMode, setFinanceCompareMode, financeViewMode, setFinanceViewMode, selectedFinanceMetrics, setSelectedFinanceMetrics, financeTrendLoading, availableFinanceMetrics, financeChartGroups, financeDisplayRecords, activeFinanceMetrics, latestFinanceRecord, formatFinanceMetricValue, financeItems } = useStockFinance(code, detailStatus, tab === 'finance' || tab === 'intraday');
  const { companyCats, companyContent, selectedCat, companyLoading, loadCompanyContent } = useStockCompany(code, detailStatus);
  const { minuteData, minuteDate, minuteLoading, minuteError, highlightedIdx, setHighlightedIdx } = useStockMinute(code, detailStatus, tab === 'intraday');
  const { compareData, compareLoading } = useStockCompare(code, detailStatus, tab === 'compare');
  const { paradigmResult, paradigmLoading, paradigmAgentText, paradigmEvalConfirm, paradigmEvalInvalid, paradigmDrawerOpen, setParadigmDrawerOpen, analyzeParadigm } = useParadigmAnalysis();
  const { news: newsResult, loading: newsLoading } = useStockNews(code, tab === 'news' && detailStatus === 'ready');

  // 标签页标题：行情返回后用「名称(代码)」覆盖路由级占位标题
  useDocumentTitle(quote?.Name ? stockTitle(quote.Name, code) : undefined);

  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setFullscreen(false);
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, []);

  useEffect(() => {
    if (!code || detailStatus !== 'ready') return;
    if (tab === 'dividend') api.xdxr(code).then((d) => setDividends([...d].reverse())).catch(() => {});
  }, [code, tab, detailStatus]);

  // 重新挖掘入口已移入范式抽屉，不再需要预查询缓存状态

  const switchTab = (nextTab: Tab) => {
    setTab(nextTab);
    // 保留 ?date=：信号卡/状态带要靠它定位到筛选结果对应的交易日，切 tab 不能丢掉。
    navigate(`/stock/${code}/${nextTab}${focusDate ? `?date=${encodeURIComponent(focusDate)}` : ''}`, { replace: true });
  };

  useEffect(() => {
    if (!code || detailStatus !== 'ready') return;
    if (tab === 'dividend') api.xdxr(code).then((d) => setDividends([...d].reverse())).catch(() => {});
  }, [code, tab, detailStatus]);

  // URL 中的 tab 参数变化时同步界面 tab（反向：switchTab 写 URL）。
  // 此前只在 mount 读一次，从对比页跳到 /stock/000963 这类无 tab 的 URL 后，
  // 界面仍停在旧 tab，URL 与实际显示不一致，刷新/分享会落在错误 tab。
  // 用 React 文档的「渲染期调整状态」模式记录上一次 paramTab，避免在
  // effect 内直接 setState（react-hooks/set-state-in-effect 基线上限）。
  const [prevParamTab, setPrevParamTab] = useState(paramTab);
  if (prevParamTab !== paramTab) {
    setPrevParamTab(paramTab);
    setTab((paramTab as Tab) || 'chart');
  }

  const pct = quote ? ((quote.Price - quote.LastClose) / quote.LastClose) * 100 : 0;
  const up = pct >= 0;
  // stale-while-revalidate：新行情未到齐但上一只股票内容仍在时，继续展示旧内容，
  // 顶部细进度条提示刷新中；只有首次进入（无任何可展示数据）才整页 Spin。
  const showTabs = detailStatus === 'ready' || (detailStatus === 'loading' && quote !== null);
  const showInitialLoading = !showTabs && (loading || chartLoading || detailStatus === 'loading');
  const valueColor = getValueColor(pct);
  const syncStatus = getSyncStatusPresentation(syncState?.status || 'unknown');

  return (
    <div style={fullscreen ? { position: 'fixed', inset: 0, zIndex: 1000, background: '#0b1220', padding: 24, overflow: 'auto' } : undefined}>
      {/* stale-while-revalidate 顶部细进度条：换股时旧内容保留，此条提示新数据加载中 */}
      {revalidating && <div className="revalidate-progress" aria-hidden="true" />}
      <Space orientation="vertical" size={16} style={{ display: 'flex' }}>
        {/* 唯一 h1 常驻：加载、无行情、正常态都有且仅有一个 */}
        <Typography.Title level={1} className="visually-hidden">{quote?.Name || '个股详情'}</Typography.Title>

        {showTabs && quote && (
          <StockInfoHeader
            code={code}
            quote={quote}
            ktype={ktype}
            pct={pct}
            valueColor={valueColor}
            up={up}
            syncState={syncState}
            fullscreen={fullscreen}
            onFullscreenChange={setFullscreen}
            onAgentClick={() => setAgentPanelOpen(true)}
            onParadigmClick={() => {
              setParadigmDrawerOpen(true);
              void analyzeParadigm(code, quote.Name);
            }}
          />
        )}

        {showTabs && quote && (
          <StockStatistics quote={quote} latestClose={latestClose} valueColor={valueColor} />
        )}

        {/* Data quality diagnostics panel — 默认折叠，避免与头部 Tag 重复占屏 */}
        {showTabs && syncState && (
          <Card size="small" styles={{ body: { padding: 0 } }}>
            <Collapse
              ghost
              items={[{
                key: 'diagnostics',
                label: <Space><InfoCircleOutlined />数据质量诊断</Space>,
                children: (
                  <Space orientation="vertical" size={12} style={{ width: '100%' }}>
                    <Flex justify="space-between" align="center" wrap="wrap" gap={12}>
                      <Space size={16}>
                        <Tag color={syncStatus.color}>
                          同步状态: {syncStatus.label}
                        </Tag>
                        {syncState.error && (
                          <Tooltip title={syncState.error}>
                            <Tag color="red" icon={<WarningOutlined />}>同步错误</Tag>
                          </Tooltip>
                        )}
                      </Space>
                      {/* 即使同步正常也保留入口，提示“建议同步更新”时要有处可点 */}
                      <Button size="small" icon={<ClockCircleOutlined />} onClick={() => void api.syncDaily([code], 'full')}>
                        重新同步数据
                      </Button>
                    </Flex>
                    <Flex justify="space-between" align="center" wrap="wrap" gap={12}>
                      <Space size={16}>
                        <Typography.Text type="secondary">
                          数据范围: {syncState.first_date || '-'} ~ {syncState.last_date || '-'}
                        </Typography.Text>
                        <Typography.Text type="secondary">
                          数据条数: {syncState.row_count || 0} 条
                        </Typography.Text>
                        {syncState.last_sync_at && (
                          <Typography.Text type="secondary">
                            最后同步: {new Date(syncState.last_sync_at).toLocaleString()}
                          </Typography.Text>
                        )}
                      </Space>
                    </Flex>
                    {/* Freshness status */}
                    {syncState.last_date && (
                      <Flex align="center" gap={8}>
                        {(() => {
                          // 本地日期（toISOString 受 UTC 影响，跨时区会差一天）
                          const now = new Date();
                          const todayStr = `${now.getFullYear()}${String(now.getMonth() + 1).padStart(2, '0')}${String(now.getDate()).padStart(2, '0')}`;
                          const lastDate = (syncState.last_date || '').replace(/-/g, '');
                          // 以数据实际覆盖日期为准：截止今天即视为新鲜，
                          // 不因 /api/sync/state 的 overlap 过期标记而误报“数据滞后”
                          if (syncState.freshness === 'fresh' || lastDate >= todayStr) {
                            return (
                              <Tag color="green" icon={<InfoCircleOutlined />}>数据新鲜 - 已更新至最新交易日</Tag>
                            );
                          }
                          if (syncState.freshness === 'empty') {
                            return (
                              <Tag icon={<InfoCircleOutlined />}>暂无本地K线数据</Tag>
                            );
                          }
                          const daysAgo = getSyncAgeDays(syncState.last_sync_at);
                          if (daysAgo !== null && daysAgo > 1) {
                            return (
                              <Tag color="red" icon={<WarningOutlined />}>
                                数据过期 - 已超过{daysAgo}天未同步，数据截止至{syncState.last_date}
                              </Tag>
                            );
                          }
                          return (
                            <Tag color="orange" icon={<ClockCircleOutlined />}>
                              数据滞后 - 数据截止至{syncState.last_date}，{daysAgo === null ? '同步时间未知' : '建议同步更新'}
                            </Tag>
                          );
                        })()}
                      </Flex>
                    )}
                  </Space>
                ),
              }]}
            />
          </Card>
        )}

        {showInitialLoading && (
          <Card><Flex justify="center" align="center" style={{ minHeight: 240 }}><Spin size="large" /></Flex></Card>
        )}

        {!showInitialLoading && !showTabs && (
          <DecisionEmpty
            // 「未找到 / 暂无数据」不是合法的无候选结果，用 attention 而不是绿色；
            // 原始错误文案仍作为证据展示，不会被空态吞掉。
            tone="attention"
            title={detailStatus === 'not_found' ? '未找到该股票' : '该股票暂无可展示的数据'}
            description={detailError || '请重新搜索并选择一个有效的股票。'}
            actions={[
              { label: '重新搜索', primary: true, onClick: () => navigate('/stock/choose') },
              { label: '返回首页', onClick: () => navigate('/') },
            ]}
          />
        )}

        {showTabs && (
          <Tabs
            activeKey={tab}
            onChange={(key) => switchTab(key as Tab)}
            // 8 个标签在窄屏放不下时，rc-tabs 会把溢出项收进这个「更多」下拉；
            // 显式给图标加可读名称，让溢出指示对读屏用户也可发现。
            moreIcon={<EllipsisOutlined aria-label="更多标签页" />}
            items={TAB_ITEMS.map((item) => ({ key: item.key, label: <Space>{item.icon}{item.label}</Space> }))}
          />
        )}

        {showTabs && tab === 'chart' && (klines.length > 0 || chartLoading) && (
          <Space orientation="vertical" size={16} style={{ display: 'flex' }}>
            <Card><ChartToolbar ktype={ktype} onKtypeChange={setKtype} mainOverlay={mainOverlay} onMainOverlayChange={setMainOverlay} subPanel={subPanel} onSubPanelChange={setSubPanel} /></Card>
            {chartLoading && klines.length === 0 ? (
              <Card><Flex justify="center" align="center" style={{ minHeight: 470 }}><Spin size="large" /></Flex></Card>
            ) : (
              <>
                {chartLoading && (
                  <div style={{ marginBottom: 8 }}><Typography.Text type="secondary">行情刷新中，展示的是上一份数据…</Typography.Text></div>
                )}
                <Card styles={{ body: { padding: 0 } }}>
                  <CandlestickChart focusDate={focusDate} code={code} ktype={ktype} klines={klines} indicator={indicator} mainOverlay={mainOverlay} subPanel={subPanel} stateSeries={stateSeries} stateHint={stateHint} />
                </Card>
              </>
            )}
          </Space>
        )}

        {showTabs && tab === 'signal' && (
          <Space orientation="vertical" size={16} style={{ display: 'flex' }}>
            <StateSnapshotCard series={stateSeries} date={focusDate} hint={stateHint} onReload={reloadStateSeries} />
            <SignalTabContent
              chartLoading={chartLoading}
              analysis={analysis}
              sortedSignals={sortedSignals}
              sortedSignalOutcomes={sortedSignalOutcomes}
              pct={pct}
              up={up}
            />
          </Space>
        )}

        {showTabs && tab === 'compare' && (
          compareLoading ? (
            <Card><Flex justify="center" align="center" style={{ minHeight: 240 }}><Spin size="large" /></Flex></Card>
          ) : compareData ? (
            <StockCompareView
              code={compareData.code}
              stockName={compareData.stock_name}
              stockChange={compareData.stock_change}
              comparisons={compareData.comparisons}
              loading={compareLoading}
            />
          ) : (
            <Card><Empty description="暂无对比数据" /></Card>
          )
        )}

        {showTabs && tab === 'finance' && financeTrends && (
          <FinanceTabContent
            financeTrends={financeTrends}
            financeMetrics={financeMetrics}
            financeTrendMode={financeTrendMode}
            setFinanceTrendMode={setFinanceTrendMode}
            financeCompareMode={financeCompareMode}
            setFinanceCompareMode={setFinanceCompareMode}
            financeViewMode={financeViewMode}
            setFinanceViewMode={setFinanceViewMode}
            selectedFinanceMetrics={selectedFinanceMetrics}
            setSelectedFinanceMetrics={setSelectedFinanceMetrics}
            financeTrendLoading={financeTrendLoading}
            availableFinanceMetrics={availableFinanceMetrics}
            financeChartGroups={financeChartGroups}
            financeDisplayRecords={financeDisplayRecords}
            activeFinanceMetrics={activeFinanceMetrics}
            latestFinanceRecord={latestFinanceRecord}
            formatFinanceMetricValue={formatFinanceMetricValue}
            financeItems={financeItems}
            code={code}
          />
        )}

        {showTabs && tab === 'company' && (
          <CompanyTabContent
            companyCats={companyCats}
            companyContent={companyContent}
            selectedCat={selectedCat}
            companyLoading={companyLoading}
            loadCompanyContent={loadCompanyContent}
          />
        )}

        {showTabs && tab === 'dividend' && (
          <DividendTabContent dividends={dividends} />
        )}

        {showTabs && tab === 'intraday' && (
          <IntradayTabContent
            minuteData={minuteData}
            minuteDate={minuteDate}
            minuteLoading={minuteLoading}
            minuteError={minuteError}
            quote={quote}
            finance={finance}
            highlightedIdx={highlightedIdx}
            setHighlightedIdx={setHighlightedIdx}
          />
        )}

        {showTabs && tab === 'news' && (
          <NewsTabContent result={newsResult} loading={newsLoading} />
        )}
        <AgentChatPanel
          stockCode={code}
          stockName={quote?.Name}
          open={agentPanelOpen}
          onClose={() => setAgentPanelOpen(false)}
        />

        <ParadigmResultDrawer
          stockCode={code}
          stockName={quote?.Name}
          open={paradigmDrawerOpen}
          onClose={() => setParadigmDrawerOpen(false)}
          loading={paradigmLoading}
          paradigm={paradigmResult}
          evaluatedConfirm={paradigmEvalConfirm}
          evaluatedInvalid={paradigmEvalInvalid}
          agentText={paradigmAgentText}
          onRefresh={() => void analyzeParadigm(code, quote?.Name, true)}
        />
      </Space>
    </div>
  );
}
