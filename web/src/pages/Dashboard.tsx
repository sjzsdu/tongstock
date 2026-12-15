import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  Alert,
  Button,
  Card,
  Col,
  Collapse,
  Input,
  List,
  Popconfirm,
  Row,
  Space,
  Tag,
  Typography,
  message,
} from 'antd';
import {
  CloudSyncOutlined,
  DashboardOutlined,
  ExperimentOutlined,
  FileSearchOutlined,
  PlayCircleOutlined,
  RadarChartOutlined,
  RobotOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
  SettingOutlined,
  StockOutlined,
  SyncOutlined,
} from '@ant-design/icons';
import {
  api,
  type ActionKind,
  type DashboardAction,
  type DashboardToday,
  type MethodSeedResult,
  type PositionDecisionRun,
} from '../api/client';
import SystemHealthPanel from '../components/dashboard/SystemHealthPanel';
import WorkLogPanel from '../components/dashboard/WorkLogPanel';
import { ExclusionBreakdown } from '../components/dashboard/EmptyStatePanel';
import DecisionEmpty from '../components/DecisionEmpty';
import OnboardingWizard from '../components/dashboard/OnboardingWizard';
import MethodMechanismDiagram from '../components/dashboard/MethodMechanismDiagram';
import PageLoading from '../components/PageLoading';
import CandidateExplanation from '../components/dashboard/CandidateExplanation';
import DecisionSummary from '../components/dashboard/DecisionSummary';
import { describeReadFailure, type ReadFailure } from '../lib/apiFailure';
import { resolveSearchAction, SEARCH_HINT } from '../lib/dashboardSearch';
import { actionLabel, actionStatusClass, isUrgentAction } from '../lib/glossary';
import { STATUS_COLOR } from '../lib/palette';
import Term from '../components/Term';
import GlossaryPanel, { GlossaryQuickRef } from '../components/GlossaryPanel';
import { OVERALL_LABEL } from '../lib/systemStatus';

const { Text, Title } = Typography;

/** 后端动作类型的图标，空态按钮复用。 */
const ACTION_ICON: Record<ActionKind, React.ReactNode> = {
  sync: <CloudSyncOutlined />,
  seed_methods: <SafetyCertificateOutlined />,
  run_selection: <PlayCircleOutlined />,
  view_exclusions: <FileSearchOutlined />,
  research: <ExperimentOutlined />,
};

const ONBOARDING_KEY = 'tongstock.onboarding.done';
const MARKET_SYNC_DATE_KEY = 'tongstock.market.sync.date';
const MARKET_REBUILD_DATE_KEY = 'tongstock.market.rebuild.date';

let marketSyncPromise: Promise<Awaited<ReturnType<typeof api.syncDaily>> | null> | null = null;
let marketRebuildPromise: Promise<Awaited<ReturnType<typeof api.onboardingRun>>> | null = null;

function localSyncDate() {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
}

/** 同一浏览器会话每天只启动一次全市场同步，并共享并发中的请求。 */
async function syncAllMarketOnce(force = false) {
  if (!force && typeof window !== 'undefined' && window.sessionStorage.getItem(MARKET_SYNC_DATE_KEY) === localSyncDate()) {
    return null;
  }
  if (marketSyncPromise) return marketSyncPromise;

  marketSyncPromise = (async () => {
    const idx = await api.codesMarket();
    const codes = (idx.codes || []).map((item) => item.code).filter(Boolean);
    if (!codes.length) throw new Error('未获取到股票列表，请确认已同步股票基础信息');
    if (idx.total !== codes.length) {
      throw new Error(`股票列表不完整（接口报告 ${idx.total} 只，实际收到 ${codes.length} 只），已停止全市场同步`);
    }
    const result = await api.syncDaily(codes, 'auto', 8);
    if (result.failed === 0 && typeof window !== 'undefined') {
      window.sessionStorage.setItem(MARKET_SYNC_DATE_KEY, localSyncDate());
    }
    return result;
  })().finally(() => {
    marketSyncPromise = null;
  });

  return marketSyncPromise;
}

/** 同步成功后每天只重建一次快照/特征/选股，并共享并发中的编排请求。 */
async function rebuildMarketOnce(force = false) {
  if (!force && typeof window !== 'undefined' && window.sessionStorage.getItem(MARKET_REBUILD_DATE_KEY) === localSyncDate()) {
    return null;
  }
  if (marketRebuildPromise) return marketRebuildPromise;

  marketRebuildPromise = (async () => {
    const result = await api.onboardingRun({ sync: false, force: true });
    if (result.status !== 'completed') {
      throw new Error(result.blocked_reason || `快照编排${result.status === 'failed' ? '失败' : '被阻断'}`);
    }
    if (typeof window !== 'undefined') {
      window.sessionStorage.setItem(MARKET_REBUILD_DATE_KEY, localSyncDate());
    }
    return result;
  })().finally(() => {
    marketRebuildPromise = null;
  });

  return marketRebuildPromise;
}

function QuickStartCard({
  icon,
  title,
  desc,
  links,
}: {
  icon: React.ReactNode;
  title: string;
  desc: string;
  links: { to: string; label: string }[];
}) {
  return (
    <Col xs={12} md={6}>
      <Space orientation="vertical" size={6} style={{ display: 'flex' }}>
        <Space size={8}>
          <span style={{ color: STATUS_COLOR.info, fontSize: 16 }}>{icon}</span>
          <Text strong>{title}</Text>
        </Space>
        <Text type="secondary" style={{ fontSize: 12 }}>
          {desc}
        </Text>
        <Space size={12} wrap>
          {links.map((l) => (
            <Link key={l.to} to={l.to}>
              {l.label}
            </Link>
          ))}
        </Space>
      </Space>
    </Col>
  );
}

/** 把内置示例方法的真实验证结论如实展示，不美化、不隐藏未通过的方法。 */
function SeedResultAlert({ result, onDismiss }: { result: MethodSeedResult; onDismiss: () => void }) {
  const allRejected = result.verified === 0;
  return (
    <Alert
      type={allRejected ? 'warning' : 'success'}
      showIcon
      closable
      onClose={onDismiss}
      title={
        allRejected
          ? <span>内置示例方法已用真实数据回测：{result.registered} 个已登记，0 个通过<Term name="validation" /></span>
          : <span>内置示例方法已用真实数据回测：{result.verified} 个通过<Term name="validation" /></span>
      }
      description={
        <Space orientation="vertical" size={4} style={{ display: 'flex' }}>
          <Text type="secondary" style={{ fontSize: 12 }}>
            验证区间 {result.date_start} ~ {result.date_end}，股票池 {result.universe_size} 只（冻结快照 {result.snapshot_id}）
          </Text>
          {result.outcomes.map((o) => (
            <Space key={o.key} size={8} wrap>
              <Text strong>{o.name}</Text>
              <Tag color={o.passable ? 'green' : 'red'}>{o.passable ? '通过门槛' : '未通过门槛'}</Tag>
              {o.confidence && <Tag>{`置信度 ${o.confidence}`}</Tag>}
              <Text type="secondary" style={{ fontSize: 12 }}>
                <Term name="holdout" /> {o.oos_trades} 笔，收益 {(o.oos_return * 100).toFixed(2)}%，最大回撤{' '}
                {(o.oos_max_drawdown * 100).toFixed(2)}%
              </Text>
              {o.error && <Text type="danger" style={{ fontSize: 12 }}>{o.error}</Text>}
            </Space>
          ))}
          <Text type="secondary" style={{ fontSize: 12 }}>
            这是真实回测结论，不是演示数据。未通过门槛的方法不会进入选股。
          </Text>
        </Space>
      }
    />
  );
}

export default function Dashboard() {
  const navigate = useNavigate();
  const [today, setToday] = useState<DashboardToday>();
  const [positions, setPositions] = useState<PositionDecisionRun>();
  const [todayFailure, setTodayFailure] = useState<ReadFailure | null>(null);
  const [degraded, setDegraded] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState('');
  const [question, setQuestion] = useState('');
  const [researching, setResearching] = useState(false);
  const [answer, setAnswer] = useState('');
  const [answerExpanded, setAnswerExpanded] = useState(false);
  const [showExclusions, setShowExclusions] = useState(false);
  const [seedResult, setSeedResult] = useState<MethodSeedResult>();
  const [syncing, setSyncing] = useState(false);
  const [stockNames, setStockNames] = useState<Record<string, string>>({});
  const [showGuide, setShowGuide] = useState(() => {
    if (typeof window === 'undefined') return false;
    return window.localStorage.getItem(ONBOARDING_KEY) !== '1';
  });

  const searchAction = resolveSearchAction(question);
  const flatAnswer = answer.replace(/\s+/g, ' ').trim();
  const answerTruncated = flatAnswer.length > 72;
  const answerSummary = answerTruncated ? `${flatAnswer.slice(0, 72)}…` : flatAnswer;

  const refreshDashboardData = useCallback(async () => {
    const [todayResult, positionsResult, namesResult] = await Promise.allSettled([
      api.dashboardToday(),
      api.positionDecisionToday(),
      api.stockSearchIndex(),
    ]);
    const failed: string[] = [];
    if (todayResult.status === 'fulfilled') {
      setToday(todayResult.value);
      setTodayFailure(null);
    } else {
      // 401 要显示未授权，500 / 网络错误要显示读取失败，不能都当成空状态。
      setTodayFailure(describeReadFailure(todayResult.reason, '今日状态'));
      failed.push('今日状态');
    }
    if (positionsResult.status === 'fulfilled') {
      setPositions(positionsResult.value);
    } else {
      setPositions(undefined);
      failed.push('持仓判断');
    }
    if (namesResult.status === 'fulfilled') {
      setStockNames(Object.fromEntries(namesResult.value.items.map((item) => [item.code, item.name])));
    } else {
      failed.push('股票名称');
    }
    setDegraded(failed);
  }, []);

  const runBackgroundRefresh = useCallback(async (forceSync = false, forceRebuild = false) => {
    if (marketSyncPromise || marketRebuildPromise) return;
    setSyncing(true);
    try {
      const result = await syncAllMarketOnce(forceSync);
      if (result && result.failed > 0) {
        void message.warning(`后台同步完成：成功 ${result.success}，失败 ${result.failed}`);
        return;
      }
      await rebuildMarketOnce(forceRebuild);
      await refreshDashboardData();
    } catch (e) {
      void message.warning(e instanceof Error ? `后台行情更新未完成：${e.message}` : '后台行情更新未完成');
    } finally {
      setSyncing(false);
    }
  }, [refreshDashboardData]);

  const load = useCallback(async () => {
    setLoading(true);
    await refreshDashboardData();
    setLoading(false);
    void runBackgroundRefresh();
  }, [refreshDashboardData, runBackgroundRefresh]);

  useEffect(() => {
    queueMicrotask(() => void load());
  }, [load]);

  useEffect(() => {
    const timer = window.setInterval(() => {
      const now = new Date();
      const minutes = now.getHours() * 60 + now.getMinutes();
      const weekday = now.getDay();
      if (weekday >= 1 && weekday <= 5 && minutes >= 9 * 60 + 30 && minutes <= 15 * 60) {
        void runBackgroundRefresh(true);
      }
    }, 5 * 60 * 1000);
    return () => window.clearInterval(timer);
  }, [runBackgroundRefresh]);

  const dismissGuide = useCallback(() => {
    setShowGuide(false);
    if (typeof window !== 'undefined') window.localStorage.setItem(ONBOARDING_KEY, '1');
  }, []);

  /** 全市场日线同步：读取全量股票代码，POST /api/sync/daily（auto 模式，幂等）。 */
  const syncAllMarket = async () => {
    await runBackgroundRefresh(true, true);
  };

  const research = async () => {
    const action = resolveSearchAction(question);
    if (action.kind === 'empty') return;
    if (action.kind === 'stock') {
      navigate(`/stock/${action.code}`);
      return;
    }
    setResearching(true);
    setAnswer('');
    setAnswerExpanded(false);
    try {
      const r = await api.agentChat(
        `请以投资方法研究流程分析：${action.text}。必须引用真实数据和证据；没有验证结果就明确拒绝结论。`,
      );
      setAnswer(r.response || r.error || 'AI 未返回结果');
    } catch (e) {
      void message.error(e instanceof Error ? e.message : '研究启动失败');
    } finally {
      setResearching(false);
    }
  };

  const handleAction = async (action: DashboardAction) => {
    switch (action.kind) {
      case 'view_exclusions':
        setShowExclusions((v) => !v);
        return;
      case 'research':
        navigate(action.to || '/methods');
        return;
      case 'seed_methods': {
        setBusy('seed');
        try {
          const res = await api.seedMethods({});
          setSeedResult(res);
          if (res.verified > 0) void message.success(`已登记 ${res.verified} 个通过验证的内置方法`);
          else void message.warning(<span>内置示例方法已用真实数据回测，但没有方法通过<Term name="validation" /></span>);
          await load();
        } catch (e) {
          void message.error(e instanceof Error ? e.message : '载入内置示例方法失败');
        } finally {
          setBusy('');
        }
        return;
      }
      case 'sync':
      case 'run_selection': {
        setBusy(action.kind);
        try {
          const res = await api.onboardingRun({ sync: action.kind === 'sync' });
          if (res.status === 'completed') {
            dismissGuide();
            void message.success(`已完成：扫描 ${res.scanned_stocks} 只，得到 ${res.candidate_count} 个候选`);
          } else {
            void message.warning(res.blocked_reason || '执行被真实条件阻断');
          }
          await load();
        } catch (e) {
          void message.error(e instanceof Error ? e.message : '执行失败');
        } finally {
          setBusy('');
        }
        return;
      }
      default:
        if (action.to) navigate(action.to);
    }
  };

  const selection = today?.selection;
  const candidates = selection?.candidates ?? [];
  const hasCandidates = candidates.length > 0;
  const urgent = (positions?.decisions || []).filter((x) => isUrgentAction(x.action));

  return (
    <Space orientation="vertical" size={20} style={{ display: 'flex' }}>
      {/* 1・Hero：搜索即入口，提示与回车行为共用同一判定 */}
      <Card variant="borderless" style={{ background: 'linear-gradient(135deg,#102b50,#111827)' }}>
        <Space orientation="vertical" size={14} style={{ display: 'flex' }}>
          <Tag color="blue" style={{ width: 'fit-content' }}>
            AI 原生投资决策
          </Tag>
          <Title level={1} style={{ margin: 0 }}>
            今天买什么，持仓什么时候卖
          </Title>
          <Text type="secondary">
            AI 负责研究与解释；所有分数、行情和证据来自确定性引擎。数据不足时系统会明确拒绝推荐。
          </Text>
          <Input.Search
            size="large"
            value={question}
            onChange={(e) => setQuestion(e.target.value)}
            onSearch={() => void research()}
            enterButton={
              <>
                <SearchOutlined /> {searchAction.kind === 'stock' ? '打开个股' : '开始研究'}
              </>
            }
            loading={researching}
            placeholder={SEARCH_HINT.empty}
          />
          {searchAction.kind !== 'empty' && (
            <Text type="secondary" role="status" data-testid="search-hint" style={{ fontSize: 12 }}>
              {SEARCH_HINT[searchAction.kind]}
            </Text>
          )}
          {answer && (
            <Card size="small" variant="outlined" styles={{ body: { padding: 12 } }}>
              <Space orientation="vertical" size={8} style={{ display: 'flex' }}>
                <Space size={8}>
                  <RobotOutlined />
                  <Text strong>AI 研究结果</Text>
                </Space>
                <Text type={answerExpanded ? undefined : 'secondary'}>{answerExpanded ? answer : answerSummary}</Text>
                {answerTruncated && (
                  <Button
                    type="link"
                    size="small"
                    style={{ alignSelf: 'flex-start', paddingLeft: 0 }}
                    onClick={() => setAnswerExpanded((v) => !v)}
                  >
                    {answerExpanded ? '收起全文' : '展开全文'}
                  </Button>
                )}
              </Space>
            </Card>
          )}
        </Space>
      </Card>

      {loading ? (
        <PageLoading tip={syncing ? '正在同步全市场日线…' : '正在加载今日决策…'} />
      ) : !today ? (
        <Alert
          type="error"
          showIcon
          title={todayFailure?.title ?? '今日状态读取失败'}
          description={todayFailure?.detail ?? '后端未返回今日状态读模型。请重试。'}
          action={
            <Button size="small" onClick={() => void load()}>
              重试
            </Button>
          }
        />
      ) : (
        <>
          {/* 2・决策摘要：首屏先看今天有几个答案 */}
          <DecisionSummary today={today} candidateCount={candidates.length} urgentCount={urgent.length} />

          {degraded.length > 0 && (
            <Alert
              type="warning"
              showIcon
              title="部分数据读取失败"
              description={`以下数据未能更新：${degraded.join('、')}。其余信息仍可正常使用，可重试重新读取。`}
              action={<Button size="small" onClick={() => void load()}>重试</Button>}
            />
          )}

          {seedResult && <SeedResultAlert result={seedResult} onDismiss={() => setSeedResult(undefined)} />}

          {/* 3・今日候选；无候选时由统一空态 DecisionEmpty 占据该位置，不与候选卡并排 */}
          {!hasCandidates ? (
            <DecisionEmpty
              reason={today.empty_state.reason}
              title={today.empty_state.title}
              description={today.empty_state.message}
              detail={
                showExclusions && selection ? (
                  <ExclusionBreakdown counts={selection.exclusion_counts} samples={selection.sample_exclusions} />
                ) : undefined
              }
              actions={today.empty_state.actions.map((action, idx) => ({
                key: `${action.kind}-${idx}`,
                label: action.label,
                icon: ACTION_ICON[action.kind],
                primary: action.primary,
                loading: busy === action.kind,
                disabled: Boolean(busy) && busy !== action.kind,
                onClick: () => void handleAction(action),
              }))}
            />
          ) : selection ? (
            <Card
              title={`今日候选 · ${selection?.snapshot_date}`}
              extra={
                <Space size={12}>
                  <Popconfirm
                    title="全市场日线同步"
                    description="同步全部个股最新日线，全量约 5000+ 只、耗时数分钟。已是最新数据的不会重复拉取。"
                    okText="开始同步"
                    cancelText="取消"
                    onConfirm={() => void syncAllMarket()}
                  >
                    <Button size="small" icon={<SyncOutlined />} loading={syncing}>
                      全市场同步
                    </Button>
                  </Popconfirm>
                  <Text type="secondary" style={{ fontSize: 12 }}>
                    扫描 {selection?.scanned_stocks} 只 · 通过资格方法 {selection?.eligible_methods} 个
                  </Text>
                  <Text type="secondary" style={{ fontSize: 12 }}>
                    <Term name="snapshot" /> {selection?.snapshot_id}
                  </Text>
                </Space>
              }
            >
              <CandidateExplanation
                selectionRunID={selection.run_id}
                candidates={candidates}
                stockNames={stockNames}
                onStock={(code) => navigate(`/stock/${code}`)}
              />
            </Card>
          ) : null}

          {/* 4・持仓卖出判断 */}
          {degraded.includes('持仓判断') ? (
            <Alert
              type="error"
              showIcon
              title="持仓判断读取失败"
              description="卖出判断暂不可用；这不是空仓，重试可重新读取。"

              action={<Button size="small" onClick={() => void load()}>重试</Button>}
            />
          ) : !positions ? (
            <Alert type="info" showIcon title="尚无持仓判断" description="没有真实持仓或尚未运行持仓决策。" />
          ) : (
            <Card
              title="持仓卖出判断"
              extra={
                <Space>
                  {urgent.length > 0 && <Tag className="status-tag-attention">{urgent.length} 个需处理</Tag>}
                  <Button onClick={() => navigate('/portfolio')}>查看持仓</Button>
                </Space>
              }
            >
              <List
                dataSource={positions.decisions}
                locale={{ emptyText: <Text type="secondary">当前没有真实持仓</Text> }}
                renderItem={(d) => (
                  <List.Item>
                    <List.Item.Meta
                      title={
                        <Space>
                          <b>
                            {d.code} {d.name}
                          </b>
                          {/* ADR-0001 状态色：清仓最紧急用红描边，减仓需处理用橙描边，其余灰描边 */}
                          <Tag className={actionStatusClass(d.action)}>
                            {actionLabel(d.action)}

                          </Tag>
                          {d.inferred && <Tag><Term name="inferred" /></Tag>}
                        </Space>
                      }
                      description={`${d.explanation}；最迟：${d.deadline}${d.constraint ? `；约束：${d.constraint}` : ''}`}
                    />
                  </List.Item>
                )}
              />
            </Card>
          )}

          {/* 5・运行日志：真实扫描与排除明细，放在首屏之外 */}
          <WorkLogPanel workLog={today.work_log} />

          {/* 6・系统状态：默认折叠成一行摘要 */}
          <Collapse
            ghost
            items={[
              {
                key: 'system-status',
                label: (
                  <Space size={8}>
                    <span
                      style={{
                        display: 'inline-block',
                        width: 8,
                        height: 8,
                        borderRadius: '50%',
                        background: STATUS_COLOR[today.health.overall],
                      }}
                    />
                    <Text strong>系统状态</Text>
                    <Text type="secondary" style={{ fontSize: 12 }}>
                      {OVERALL_LABEL[today.health.overall]} · 展开查看数据新鲜度、方法与持仓信号
                    </Text>
                  </Space>
                ),
                children: <SystemHealthPanel health={today.health} data={today.data} asOf={today.as_of} embedded />,
              },
            ]}
          />

          {/* 7・首次引导：可跳过，决定写入 localStorage */}
          {showGuide ? (
            <OnboardingWizard
              onSkip={dismissGuide}
              onCompleted={() => {
                dismissGuide();
                void load();
              }}
            />
          ) : (
            <Space size={12} wrap>
              <Button size="small" type="link" onClick={() => setShowGuide(true)}>
                重新显示首次引导
              </Button>
            </Space>
          )}

          {/* 8・页尾：术语速览常驻，帮助区提供完整术语表 */}
          <GlossaryQuickRef />
          <Collapse
            ghost
            items={[
              { key: 'mechanism', label: '帮助：这套工具怎么思考？', children: <MethodMechanismDiagram /> },
              { key: 'glossary', label: '帮助：术语表', children: <GlossaryPanel /> },
            ]}
          />

          <Card title="快速开始" variant="borderless">
            <Row gutter={[16, 16]}>
              <QuickStartCard
                icon={<DashboardOutlined />}
                title="决策"
                desc="今天买什么，持仓什么时候卖"
                links={[
                  { to: '/', label: '今日决策' },
                  { to: '/portfolio', label: '持仓卖出' },
                ]}
              />
              <QuickStartCard
                icon={<RadarChartOutlined />}
                title="选股方法"
                desc="看历史验证、筛选今日股票，或挖掘新方法"
                links={[
                  { to: '/methods', label: '我的选股方法' },
                  { to: '/methods/advanced', label: '高级研究与管理' },
                  { to: '/agent', label: 'AI 助手' },
                ]}
              />
              <QuickStartCard
                icon={<StockOutlined />}
                title="行情工具"
                desc="自选股、个股与筛选工具"
                links={[
                  { to: '/watchlist', label: '自选股' },
                  { to: '/stock/choose', label: '个股分析' },
                  { to: '/blocks', label: '股票池' },
                  { to: '/screen', label: '信号筛选' },
                ]}
              />
              <QuickStartCard
                icon={<SettingOutlined />}
                title="系统"
                desc="参数与本地配置"
                links={[{ to: '/settings', label: '配置' }]}
              />
            </Row>
          </Card>

          <Card size="small">
            <Space>
              <SafetyCertificateOutlined />
              <Text type="secondary">
                本页面只消费真实 API。没有快照、证据或持仓时显示分诊后的空状态，不生成演示数据。
              </Text>
            </Space>
          </Card>
        </>
      )}
    </Space>
  );
}
