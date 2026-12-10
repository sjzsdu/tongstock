import { useEffect, useState, useCallback, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { ShoppingCartOutlined, ArrowUpOutlined, ArrowDownOutlined, CalendarOutlined, TagOutlined, MessageOutlined, MinusCircleOutlined, ReloadOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Empty, Flex, Modal, Space, Statistic, Tag, Typography, message } from 'antd';
import { api, type PositionDecision, type TradeInfo } from '../api/client';
import PageLoading from '../components/PageLoading';
import { describeReadFailure, type ReadFailure } from '../lib/apiFailure';
import type { QuoteItem } from '../types/api';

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

    if (!quotes[position.code]) {
      messageApi.error('无法获取当前价格');
      return;
    }

    setPendingSell(position);
  };

  // 只有用户在确认框点「确认卖出」后才真正提交；提交中重复点击不重复提交。
  const confirmSell = async () => {
    if (!pendingSell || sellingRef.current) return;
    const position = pendingSell;
    const quote = quotes[position.code];
    if (!quote) {
      messageApi.error('无法获取当前价格');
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
        price: quote.Price,
        signal: position.signal,
        ktype: position.ktype,
      });

      const profit = ((quote.Price - position.price) / position.price * 100).toFixed(2);
      const profitText = parseFloat(profit) >= 0 ? `+${profit}%` : `${profit}%`;
      messageApi.success(`卖出成功 @ ${quote.Price.toFixed(2)} (${profitText})`);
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

  const totalCost = positions.reduce((sum, p) => sum + p.price, 0);
  const currentValue = positions.reduce((sum, p) => {
    const quote = quotes[p.code];
    return sum + (quote?.Price || p.price);
  }, 0);
  const totalProfit = currentValue - totalCost;
  const totalProfitPct = totalCost > 0 ? (totalProfit / totalCost * 100) : 0;

  const profitableCount = positions.filter((p) => {
    const quote = quotes[p.code];
    return quote && quote.Price > p.price;
  }).length;

  return (
    <>
      {contextHolder}
      <Space direction="vertical" size={16} style={{ width: '100%' }}>
        <Flex justify="space-between" align="center" wrap="wrap" gap={12}>
          <div>
            <Title level={3} style={{ margin: 0 }}>持仓卖出判断</Title>
            <Paragraph type="secondary" style={{ marginBottom: 0 }}>
              基于冻结真实行情和原始方法规则，回答继续持有、减仓还是退出。最终交易由你确认。
            </Paragraph>
          </div>
          <Button icon={<ShoppingCartOutlined />} onClick={() => navigate('/')}>
            查看今日选股
          </Button>
        </Flex>

        {decisions.length > 0 && <Card title="AI 风险处置队列"><Space direction="vertical" style={{display:'flex'}}>{decisions.map((d)=><Alert key={d.code} type={d.action==='exit'?'error':d.action==='reduce'?'warning':'info'} showIcon message={`${d.code} ${d.name} · ${d.action}`} description={`${d.explanation}；最迟 ${d.deadline}${d.inferred?'；该持仓没有原始方法血缘，依据为推断':''}${d.constraint?`；${d.constraint}`:''}`}/>)}</Space></Card>}

        {decisionFailed && (
          <Alert
            type="warning"
            showIcon
            message="风险处置队列读取失败"
            description="AI 风险队列暂不可用；持仓列表与行情不受影响，可重试重新读取。"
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
                valueStyle={{ color: '#1677ff' }}
              />
              <Statistic
                title="持仓成本"
                value={totalCost}
                precision={2}
                prefix="¥"
              />
              <Statistic
                title="当前市值"
                value={currentValue}
                precision={2}
                prefix="¥"
              />
              <Statistic
                title="总盈亏"
                value={totalProfit}
                precision={2}
                prefix="¥"
                valueStyle={{ color: totalProfit >= 0 ? '#ef4444' : '#22c55e' }}
              />
              <Statistic
                title="盈亏比例"
                value={totalProfitPct}
                precision={2}
                suffix="%"
                valueStyle={{ color: totalProfitPct >= 0 ? '#ef4444' : '#22c55e' }}
              />
              <Statistic
                title="盈利占比"
                value={(profitableCount / positions.length * 100).toFixed(1)}
                suffix="%"
                valueStyle={{ color: '#1677ff' }}
              />
            </Flex>
          </Card>
        ) : null}

        {quoteFailed && (
          <Alert
            type="warning"
            showIcon
            message="行情读取失败"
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
              message={failure.title}
              description={
                <Space direction="vertical" size={8}>
                  <Text>{failure.detail}</Text>
                  <Button icon={<ReloadOutlined />} onClick={() => void loadPositions()}>
                    重试
                  </Button>
                </Space>
              }
            />
          </Card>
        ) : positions.length === 0 ? (
          <Card>
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description={
                <Space direction="vertical">
                  <Text type="secondary">暂无持仓</Text>
                  <Button icon={<ShoppingCartOutlined />} onClick={() => navigate('/')}>
                    查看今日选股
                  </Button>
                </Space>
              }
            />
          </Card>
        ) : (
          <Flex wrap="wrap" gap={16}>
            {positions.map((position) => {
              const quote = quotes[position.code];
              const currentPrice = quote?.Price || position.price;
              const profit = currentPrice - position.price;
              const profitPct = (profit / position.price * 100);
              const isProfit = profit >= 0;

              return (
                <Card
                  key={position.code}
                  hoverable
                  style={{ width: 360, cursor: 'pointer' }}
                  onClick={() => navigate(`/stock/${position.code}/chart`)}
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
                      disabled={!quote}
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
                    <Tag color={isProfit ? 'red' : 'green'} style={{ flexShrink: 0 }}>
                      {isProfit ? <ArrowUpOutlined /> : <ArrowDownOutlined />}
                      {isProfit ? `+${profitPct.toFixed(2)}%` : `${profitPct.toFixed(2)}%`}
                    </Tag>
                  </Flex>

                  <Flex justify="space-between" style={{ marginBottom: 8 }}>
                    <Text type="secondary" style={{ width: 80 }}>买入成本</Text>
                    <Text style={{ fontVariantNumeric: 'tabular-nums', textAlign: 'right', flex: 1 }}>¥{position.price.toFixed(2)}</Text>
                  </Flex>
                  <Flex justify="space-between" style={{ marginBottom: 8 }}>
                    <Text type="secondary" style={{ width: 80 }}>当前价格</Text>
                    {quote ? (
                      <Text strong style={{ fontVariantNumeric: 'tabular-nums', textAlign: 'right', flex: 1, color: isProfit ? '#ef4444' : '#22c55e' }}>
                        ¥{currentPrice.toFixed(2)}
                      </Text>
                    ) : (
                      <Text type="secondary" style={{ textAlign: 'right', flex: 1 }}>无法获取当前价格</Text>
                    )}
                  </Flex>
                  <Flex justify="space-between" style={{ marginBottom: 12 }}>
                    <Text type="secondary" style={{ width: 80 }}>盈亏金额</Text>
                    <Text style={{ fontVariantNumeric: 'tabular-nums', textAlign: 'right', flex: 1, color: isProfit ? '#ef4444' : '#22c55e' }}>
                      {isProfit ? '+' : ''}¥{profit.toFixed(2)}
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
                </Card>
              );
            })}
          </Flex>
        )}

        {positions.length > 0 && (
          <Card size="small" title="交易提示">
            <Alert
              type="info"
              showIcon
              message="交易风险提示"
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
