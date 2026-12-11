import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Alert, Card, Space, Statistic, Typography } from 'antd';
import { api, type ObservationMethodSummary } from '../api/client';

const { Text } = Typography;

interface Props {
  methodID: string;
  methodName: string;
  limit?: number;
}

/**
 * 决策闭环的复盘提醒：复用走势验证已经算好的命中率，不重新评估合约。
 * 没有历史验证数据时明确说明，不用 0% 冒充“方法命中率是 0”。
 */
export default function ReviewSummary({ methodID, methodName, limit = 30 }: Props) {
  const [summary, setSummary] = useState<ObservationMethodSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    let alive = true;
    setLoading(true);
    setError('');
    api.observationMethodSummary(methodID, limit)
      .then((res) => { if (alive) setSummary(res); })
      .catch((e) => { if (alive) setError(e instanceof Error ? e.message : '读取复盘数据失败'); })
      .finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
  }, [methodID, limit]);

  const viewLink = (
    <Link to="/observations" aria-label={`查看${methodName}的走势验证记录`}>
      查看验证
    </Link>
  );

  let body: React.ReactNode;
  if (loading) {
    body = <Text type="secondary">正在读取复盘数据…</Text>;
  } else if (error) {
    body = (
      <Space orientation="vertical" size={4}>
        <Alert type="error" showIcon title={error} />
        {viewLink}
      </Space>
    );
  } else if (!summary || summary.total === 0) {
    body = (
      <Space orientation="vertical" size={4}>
        <Text type="secondary">
          还没有「{methodName}」的走势验证记录。在候选行点「跟踪这只」后，这里会显示最近 {limit} 次候选的命中率。
        </Text>
        {viewLink}
      </Space>
    );
  } else if (summary.concluded_complete === 0) {
    body = (
      <Space orientation="vertical" size={4}>
        <Text type="secondary">
          最近 {summary.total} 次跟踪还没有走完完整验证窗口，暂时没有命中率；窗口结束后这里会显示。
        </Text>
        {viewLink}
      </Space>
    );
  } else {
    const rate = (summary.hit_complete / summary.concluded_complete * 100).toFixed(1);
    body = (
      <Space size={32} wrap align="center">
        <Statistic title={`最近 ${limit} 次候选命中率`} value={rate} suffix="%" />
        <Text type="secondary">
          已完成完整窗口 {summary.concluded_complete} / 最近 {summary.total} 次
        </Text>
        {viewLink}
      </Space>
    );
  }

  return (
    <Card size="small" title={`复盘 · ${methodName}`}>
      {body}
    </Card>
  );
}
