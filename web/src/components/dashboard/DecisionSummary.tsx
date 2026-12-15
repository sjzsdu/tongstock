import { Card, Col, Row, Space, Tag, Typography } from 'antd';
import type { DashboardToday } from '../../api/client';
import Term from '../Term';

const { Text } = Typography;

const NUMBER_STYLE = { fontSize: 28, lineHeight: 1.2 } as const;
const LABEL_STYLE = { fontSize: 12 } as const;

/**
 * 首屏决策摘要：把用户真正关心的四个数字放在候选之前。
 *
 * 所有数值都来自 today 读模型，不在本地推算或编造；没有选股运行时候选数按 0 显示。
 */
export default function DecisionSummary({
  today,
  candidateCount,
  urgentCount,
}: {
  today: DashboardToday;
  candidateCount: number;
  urgentCount: number;
}) {
  const { data, methods, selection } = today;
  // 有选股运行时显示本轮「通过资格方法」；没有运行只能如实显示「已验证方法」，不混用语义。
  const methodCount = selection ? selection.eligible_methods : methods.verified;
  const methodLabel = selection ? '通过资格方法' : '已验证方法';
  const dataDate = data.latest_kline_date || today.as_of || '暂无';

  return (
    <Card
      size="small"
      title={<Text strong>决策摘要</Text>}
      styles={{ body: { padding: '18px 20px' } }}
    >
      <Row gutter={[24, 16]} align="middle">
        <Col>
          <Space orientation="vertical" size={0}>
            <Text type="secondary" style={LABEL_STYLE}>今日候选</Text>
            <Space align="baseline" size={6}>
              <Text strong style={NUMBER_STYLE} data-testid="summary-candidates">{candidateCount}</Text>
              <Text type="secondary">只</Text>
            </Space>
          </Space>
        </Col>
        <Col>
          <Space orientation="vertical" size={0}>
            <Text type="secondary" style={LABEL_STYLE}>{methodLabel}</Text>
            <Space align="baseline" size={6}>
              <Text strong style={NUMBER_STYLE} data-testid="summary-methods">{methodCount}</Text>
              <Text type="secondary">个</Text>
            </Space>
          </Space>
        </Col>
        <Col>
          <Space orientation="vertical" size={0}>
            <Text type="secondary" style={LABEL_STYLE}>需处理持仓</Text>
            <Space align="baseline" size={6}>
              <Text strong style={NUMBER_STYLE} data-testid="summary-urgent">
                {urgentCount}
              </Text>
              <Text type="secondary">项</Text>
            </Space>
          </Space>
        </Col>
        <Col flex="auto">
          <Space orientation="vertical" size={4}>
            <Text type="secondary" style={LABEL_STYLE}>本地日线</Text>
            <Space size={8} wrap>
              <Text strong>{dataDate}</Text>
              <Tag color={data.snapshot_frozen ? 'blue' : 'default'}>
                <span>{data.snapshot_frozen ? <><Term name="snapshot" />已冻结</> : <><Term name="snapshot" />未冻结</>}</span>
              </Tag>
            </Space>
          </Space>
        </Col>
      </Row>
    </Card>
  );
}
