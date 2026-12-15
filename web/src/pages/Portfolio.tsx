import { useEffect, useState, useCallback, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { ShoppingCartOutlined, ArrowUpOutlined, ArrowDownOutlined, CalendarOutlined, TagOutlined, MessageOutlined, MinusCircleOutlined, ReloadOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Flex, Modal, Space, Statistic, Tag, Typography, message } from 'antd';
import { api, type PositionDecision, type TradeInfo } from '../api/client';
import DecisionEmpty from '../components/DecisionEmpty';
import PageLoading from '../components/PageLoading';
import { describeReadFailure, type ReadFailure } from '../lib/apiFailure';
import { actionLabel, actionStatusClass, isUrgentAction } from '../lib/glossary';
import { STATUS_COLOR } from '../lib/palette';
import Term from '../components/Term';
import { GlossaryQuickRef } from '../components/GlossaryPanel';
import type { QuoteItem } from '../types/api';
import { positionMetrics, portfolioSummary } from '../lib/portfolioPnL';
import { POSITION_ACTION_LABEL } from '../lib/positionAction';

const { Paragraph, Text, Title } = Typography;

const formatAmount = (value: number) =>
  value.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

/** 卖出确认框正文：把名称、代码、股数、现价、预计金额和不可撤销提示摆在一起，供提交前复核。 */
export function SellConfirmContent({ position, quote, quantity }: {
  position: TradeInfo;
  quote: QuoteItem;
  quantity?: number;
}) {
  const hasQuantity = typeof quantity === 'number' && Number.isFinite(quantity) && quantity > 0;
  const estimated = hasQuantity ? quote.Price * quantity : null;

  return (
    <Space orientation="vertical" size={12} style={{ width: '100%' }}>
      <Flex justify="space-between">
        <Text type="secondary">股票</Text>
        <Text strong>{position.name}（{position.code}）</Text>
      </Flex>
      <Flex justify="space-between">
        <Text type="secondary">卖出股数</Text>
        <Text>{hasQuantity ? `${quantity} 股` : '数量未知'}</Text>
      </Flex>
      <Flex justify="space-between">
        <Text type="secondary">当前价格</Text>
        <Text>¥{quote.Price.toFixed(2)}</Text>
      </Flex>
      <Flex justify="space-between">
        <Text type="secondary">预计金额</Text>
        <Text>{estimated !== null ? `¥${formatAmount(estimated)}` : '—（数量未知，无法预估）'}</Text>
      </Flex>
      <Alert
        type="warning"
        showIcon
        title="卖出后将立即提交模拟成交，交易记录不可撤销。请确认股数与金额无误。"
      />
    </Space>
  );
}

export default function Portfolio() {
  const navigate = useNavigate();
  const [messageApi, contextHolder] = message.useMessage();
  const [positions, setPositions] = useState<TradeInfo[]>([]);
  const [quotes, setQuotes] = useState<Record<string, QuoteItem>>({});
  const [loading, setLoading] = useState(true);
  const [sellingCode, setSellingCode] = useState<string | null>(null);
  const sellingRef = useRef(false);
  const [pendingSell, setPendingSell] = useState<TradeInfo | null>(null);
  const [decisions, setDecisions] = useState<PositionDecision[]>([]);
  const [failure, setFailure] = useState<ReadFailure | null>(null);
  const [decisionFailed, setDecisionFailed] = useState(false);
  const [quoteFailed, setQuoteFailed] = useState(false);

  const loadPositions = useCallback(async () => {
    setLoading(true);
    setFailure(null);
    setDecisionFailed(false);
    setQuoteFailed(false);
    void api.positionDecisionToday()
      .then((run) => setDecisions(run.decisions || []))
      .catch(() => {
        setDecisions([]);
        setDecisionFailed(true);
      });
    try {
      const response = await api.tradePositions();
      const pos = response.positions || [];
      setPositions(pos);
      if (pos.length > 0) {
        try {
          const codes = pos.map((p) => p.code).join(',');
          const quoteResponse = await api.quotes(codes);
          const quoteMap: Record<string, QuoteItem> = {};
          for (const q of quoteResponse) {
            quoteMap[q.Code] = q;
          }
          setQuotes(quoteMap);
        } catch {
          // 行情失败只是降级：价格回落到买入成本，持仓列表照常显示。
          setQuoteFailed(true);
        }
      } else {
        setQuotes({});
      }
    } catch (error) {
      // 读取失败保留已有持仓与行情，绝不能把错误渲染成「暂无持仓」。
      setFailure(describeReadFailure(error, '持仓'));
    } finally {
      setLoading(false);
    }
  }, []);

  // 点击「卖出」只打开确认框，不提交任何交易请求。
  const handleSell = (position: TradeInfo) => {
    if (sellingRef.current) return;

    const metrics = positionMetrics(position, quotes[position.code]);
    if (!metrics.hasQuote) {
      messageApi.error('无法获取当前价格');
      return;
    }
    if (!metrics.quantityKnown) {
      messageApi.error('持仓数量未知，无法卖出');
      return;
    }

    setPendingSell(position);
  };

  // 只有用户在确认框点「确认卖出」后才真正提交；提交中重复点击不重复提交。
  const confirmSell = async () => {
    if (!pendingSell || sellingRef.current) return;
    const position = pendingSell;
    const metrics = positionMetrics(position, quotes[position.code]);
    if (!metrics.hasQuote) {
      messageApi.error('无法获取当前价格');
      setPendingSell(null);
      return;
    }
    if (!metrics.quantityKnown) {
      messageApi.error('持仓数量未知，无法卖出');
      setPendingSell(null);
      return;
    }

    // 同步加锁，避免同一 tick 内二次点击重复提交。
    sellingRef.current = true;
    setSellingCode(position.code);
    try {
      await api.tradeCreate({
        code: position.code,
        name: position.name,
        action: 'sell',
        price: metrics.quotePrice!,
        quantity: metrics.quantity,
        signal: position.signal,
        ktype: position.ktype,
      });

      const profitPct = metrics.profitPct;
      const profitText = profitPct === null ? '盈亏未知' : `${profitPct >= 0 ? '+' : ''}${profitPct.toFixed(2)}%`;
      messageApi.success(`卖出成功 @ ${metrics.quotePrice!.toFixed(2)} (${profitText})`);
      await loadPositions();
      setPendingSell(null);
    } catch {
      messageApi.error('卖出失败');
    } finally {
      sellingRef.current = false;
      setSellingCode(null);
    }
  };

  useEffect(() => {
    void loadPositions();
  }, [loadPositions]);

  const { totalCost, currentValue, totalProfit, totalProfitPct, noQuoteCount, unknownQuantityCount } = portfolioSummary(positions, quotes);

  const profitableCount = positions.filter((p) => {
    const metrics = positionMetrics(p, quotes[p.code]);
    return metrics.hasQuote && metrics.costPrice > 0 && metrics.quotePrice! > metrics.costPrice;
  }).length;

  // 卖出判断按代码并入持仓卡片：一条判断只对应一只持仓，不再单独成队。
  const decisionByCode = new Map(decisions.map((d) => [d.code, d]));
  // 摘要 N 只数能落进持仓卡片的判断，避免与网格顺序/卡片数不一致。
  const positionCodes = new Set(positions.map((p) => p.code));
  const urgentCount = decisions.filter((d) => positionCodes.has(d.code) && isUrgentAction(d.action)).length;
  // 需处理（退出/减仓）排在网格前列，其余维持原顺序（Array.prototype.sort 稳定）。
  const sortedPositions = [...positions].sort((a, b) => {
    const urgency = (p: TradeInfo) => (isUrgentAction(decisionByCode.get(p.code)?.action) ? 0 : 1);
    return urgency(a) - urgency(b);
  });

  return (
    <>
      {contextHolder}
      <Space orientation="vertical" size={16} style={{ width: '100%' }}>
        <Flex justify="space-between" align="center" wrap="wrap" gap={12}>
          <div>
            <Title level={1} style={{ margin: 0 }}>持仓卖出判断</Title>
            <Paragraph type="secondary" style={{ marginBottom: 0 }}>
              基于<Term name="frozen" />真实行情和原始方法规则，回答继续持有、减仓还是退出。最终交易由你确认。
            </Paragraph>
          </div>
          <Button icon={<ShoppingCartOutlined />} onClick={() => navigate('/')}>
            查看今日选股
          </Button>
        </Flex>

        {decisionFailed && (
          <Alert
            type="warning"
            showIcon
            title="持仓卖出判断读取失败"
            description="卖出判断暂不可用；持仓列表与行情不受影响，可重试重新读取。"

            action={<Button size="small" onClick={() => void loadPositions()}>重试</Button>}
          />
        )}

        {positions.length > 0 ? (
          <Card>
            <Flex wrap="wrap" gap={24}>
              <Statistic
                title="持仓数量"
                value={positions.length}
                suffix="只"
                valueStyle={{ color: STATUS_COLOR.info }}
              />
              <Statistic
                title="需处理"
                value={urgentCount}
                suffix="项"
                valueStyle={{ color: urgentCount > 0 ? STATUS_COLOR.attention : STATUS_COLOR.neutral }}
              />
              <Statistic
                title="持仓成本"
                value={Number(totalCost.toFixed(2))}
                precision={2}
                prefix="¥"
              />
              <Statistic
                title="当前市值"
                value={Number(currentValue.toFixed(2))}
                precision={2}
                prefix="¥"
              />
              <Statistic
                title="总盈亏"
                value={Number(totalProfit.toFixed(2))}
                precision={2}
                prefix="¥"
                valueStyle={{ color: totalProfit >= 0 ? '#ef4444' : '#22c55e' }}
              />
              <Statistic
                title="盈亏比例"
                value={Number(totalProfitPct.toFixed(2))}
                precision={2}
                suffix="%"
                valueStyle={{ color: totalProfitPct >= 0 ? '#ef4444' : '#22c55e' }}
              />
              <Statistic
                title="盈利占比"
                value={(profitableCount / positions.length * 100).toFixed(1)}
                suffix="%"
                valueStyle={{ color: STATUS_COLOR.info }}
              />
            </Flex>
            {noQuoteCount > 0 && (
              <Text type="secondary" style={{ display: 'block', marginTop: 4 }}>
                {noQuoteCount} 只无实时行情，市值按成本计
              </Text>
            )}
            {unknownQuantityCount > 0 && (
              <Text type="secondary" style={{ display: 'block', marginTop: 4 }}>
                {unknownQuantityCount} 只数量未知，未计入成本与盈亏
              </Text>
            )}
          </Card>
        ) : null}

        {quoteFailed && (
          <Alert
            type="warning"
            showIcon
            title="行情读取失败"
            description="当前价格显示为买入成本，持仓列表仍可查看。"
          />
        )}

        {loading ? (
          <Card><PageLoading tip="正在读取持仓…" /></Card>
        ) : failure ? (
          <Card>
            <Alert
              type="error"
              showIcon
              title={failure.title}
              description={
                <Space orientation="vertical" size={8}>
                  <Text>{failure.detail}</Text>
                  <Button icon={<ReloadOutlined />} onClick={() => void loadPositions()}>
                    重试
                  </Button>
                </Space>
              }
            />
          </Card>
        ) : positions.length === 0 ? (
          <DecisionEmpty
            tone="ok"
            title="暂无持仓"
            description="当前没有真实持仓记录，卖出判断不会触发。可以回到今日选股查看买入候选。"
            actions={[
              {
                label: '查看今日选股',
                icon: <ShoppingCartOutlined />,
                primary: true,
                onClick: () => navigate('/'),
              },
            ]}
          />
        ) : (
          <div className="position-grid">
            {sortedPositions.map((position) => {

              const metrics = positionMetrics(position, quotes[position.code]);
              const { quantity, quantityKnown, costPrice, hasQuote, quotePrice, profit, profitPct } = metrics;
              const isProfit = (profit ?? 0) >= 0;
              const decision = decisionByCode.get(position.code);

              return (
                <Card
                  key={position.code}
                  className="position-card"
                  hoverable
                  tabIndex={0}
                  aria-label={`查看 ${position.name}（${position.code}）个股详情`}
                  onClick={() => navigate(`/stock/${position.code}/chart`)}
                  onKeyDown={(e) => {
                    // 仅卡片自身聚焦时响应 Enter；内部「卖出」按钮的 Enter 由按钮处理，
                    // 否则冒泡到这里会把用户从确认框带走。
                    if (e.key === 'Enter' && e.target === e.currentTarget) {
                      navigate(`/stock/${position.code}/chart`);
                    }
                  }}
                  actions={[
                    <Button
                      key="sell"
                      danger
                      size="small"
                      icon={<MinusCircleOutlined />}
                      onClick={(e) => {
                        e.stopPropagation();
                        handleSell(position);
                      }}
                      loading={sellingCode === position.code}
                      disabled={!hasQuote || !quantityKnown}
                    >
                      卖出
                    </Button>,
                  ]}
                >
                  <Flex justify="space-between" align="center" style={{ marginBottom: 12 }}>
                    <Space style={{ flex: 1, overflow: 'hidden' }}>
                      <Text code style={{ fontSize: 14, flexShrink: 0 }}>{position.code}</Text>
                      <Text strong style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: 160 }}>{position.name}</Text>
                    </Space>
                    {!hasQuote ? (
                      <Tag style={{ flexShrink: 0 }}>无实时行情</Tag>
                    ) : profitPct === null ? (
                      <Tag style={{ flexShrink: 0 }}>—</Tag>
                    ) : (
                      <Tag color={isProfit ? 'red' : 'green'} style={{ flexShrink: 0 }}>
                        {isProfit ? <ArrowUpOutlined /> : <ArrowDownOutlined />}
                        {profitPct >= 0 ? `+${profitPct.toFixed(2)}%` : `${profitPct.toFixed(2)}%`}
                      </Tag>
                    )}
                  </Flex>

                  <Flex justify="space-between" style={{ marginBottom: 8 }}>
                    <Text type="secondary" style={{ width: 80 }}>买入均价</Text>
                    <Text style={{ fontVariantNumeric: 'tabular-nums', textAlign: 'right', flex: 1 }}>
                      {costPrice > 0 ? `¥${costPrice.toFixed(2)}` : '—'}
                    </Text>
                  </Flex>
                  <Flex justify="space-between" style={{ marginBottom: 8 }}>
                    <Text type="secondary" style={{ width: 80 }}>持仓股数</Text>
                    <Text style={{ fontVariantNumeric: 'tabular-nums', textAlign: 'right', flex: 1 }}>
                      {quantityKnown ? `${quantity} 股` : '数量未知'}
                    </Text>
                  </Flex>
                  <Flex justify="space-between" style={{ marginBottom: 8 }}>
                    <Text type="secondary" style={{ width: 80 }}>当前价格</Text>
                    {hasQuote ? (
                      <Text strong style={{ fontVariantNumeric: 'tabular-nums', textAlign: 'right', flex: 1, color: isProfit ? '#ef4444' : '#22c55e' }}>
                        ¥{(quotePrice ?? 0).toFixed(2)}
                      </Text>
                    ) : (
                      <Text type="secondary" style={{ textAlign: 'right', flex: 1 }}>无法获取当前价格</Text>
                    )}
                  </Flex>
                  <Flex justify="space-between" style={{ marginBottom: 12 }}>
                    <Text type="secondary" style={{ width: 80 }}>盈亏金额</Text>
                    <Text style={{ fontVariantNumeric: 'tabular-nums', textAlign: 'right', flex: 1, color: hasQuote ? (isProfit ? '#ef4444' : '#22c55e') : undefined }}>
                      {profit !== null ? `${isProfit ? '+' : ''}¥${profit.toFixed(2)}` : '—'}
                    </Text>
                  </Flex>

                  <div style={{ borderTop: '1px solid var(--ant-color-border-secondary)', paddingTop: 12 }}>
                    {position.signal && (
                      <Flex align="center" gap={4} style={{ marginBottom: 6 }}>
                        <TagOutlined style={{ fontSize: 12, color: '#8c8c8c', flexShrink: 0 }} />
                        <Text type="secondary" style={{ fontSize: 12, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', flex: 1 }}>{position.signal}</Text>
                      </Flex>
                    )}
                    {position.reason && (
                      <Flex align="center" gap={4}>
                        <MessageOutlined style={{ fontSize: 12, color: '#8c8c8c', flexShrink: 0 }} />
                        <Text type="secondary" style={{ fontSize: 12, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', flex: 1 }}>{position.reason}</Text>
                      </Flex>
                    )}
                    <Flex align="center" gap={4} style={{ marginTop: 6 }}>
                      <CalendarOutlined style={{ fontSize: 12, color: '#8c8c8c', flexShrink: 0 }} />
                      <Text type="secondary" style={{ fontSize: 12 }}>
                        {new Date(position.created_at).toLocaleDateString('zh-CN')}
                      </Text>
                    </Flex>
                  </div>

                  {/* 卖出判断并入持仓卡片：动作标签、理由与最迟日期就在同一张卡上 */}
                  {decision && (
                    <div className="position-decision" style={{ borderTop: '1px solid var(--ant-color-border-secondary)', paddingTop: 12, marginTop: 12 }}>
                      <Space size={8} wrap style={{ marginBottom: 6 }}>
                        <Tag className={actionStatusClass(decision.action)}>{actionLabel(decision.action)}</Tag>
                        {decision.inferred && <Tag><Term name="inferred" /></Tag>}
                      </Space>
                      <Flex align="flex-start" gap={4} style={{ marginBottom: 4 }}>
                        <MessageOutlined style={{ fontSize: 12, color: '#8c8c8c', flexShrink: 0, marginTop: 2 }} />
                        <Text type="secondary" style={{ fontSize: 12, flex: 1 }}>{decision.explanation}</Text>
                      </Flex>
                      <Flex align="center" gap={4}>
                        <CalendarOutlined style={{ fontSize: 12, color: '#8c8c8c', flexShrink: 0 }} />
                        <Text type="secondary" style={{ fontSize: 12 }}>最迟 {decision.deadline}</Text>
                      </Flex>
                      {decision.constraint && (
                        <Text type="secondary" style={{ display: 'block', fontSize: 12, marginTop: 4 }}>
                          约束：{decision.constraint}
                        </Text>
                      )}
                    </div>
                  )}
                </Card>
              );
            })}
          </div>
        )}

        <GlossaryQuickRef />

        {positions.length > 0 && (
          <Card size="small" title="交易提示">
            <Alert
              type="info"
              showIcon
              title="交易风险提示"
              description={
                <Text type="secondary" style={{ fontSize: 12 }}>
                  本页面为模拟交易，不涉及真实资金。所有交易记录仅供学习和回测分析使用。
                </Text>
              }
            />
          </Card>
        )}
      </Space>

      <Modal
        title="确认卖出"
        open={pendingSell !== null}
        onOk={confirmSell}
        onCancel={() => setPendingSell(null)}
        okText="确认卖出"
        cancelText="取消"
        okButtonProps={{ danger: true }}
        confirmLoading={sellingCode !== null}
        maskClosable={!sellingCode}
        closable={!sellingCode}
      >
        {pendingSell && quotes[pendingSell.code] && (
          <SellConfirmContent
            position={pendingSell}
            quote={quotes[pendingSell.code]}
            quantity={pendingSell.quantity}
          />
        )}
      </Modal>
    </>
  );
}
