import { Space, Typography } from 'antd';
import { GLOSSARY_KEYS, GLOSSARY_LIST } from '../lib/glossary';
import Term from './Term';

const { Text, Paragraph } = Typography;

/** 帮助区「术语表」：一屏内给出六个术语及其一句话解释。 */
export default function GlossaryPanel() {
  return (
    <Space direction="vertical" size={10} style={{ width: '100%' }}>
      {GLOSSARY_LIST.map((entry) => (
        <Paragraph key={entry.term} style={{ margin: 0 }}>
          <Text strong>{entry.term}</Text>
          <Text type="secondary"> — {entry.definition}</Text>
        </Paragraph>
      ))}
    </Space>
  );
}

/**
 * 页面常驻的术语速览：六个术语首次出现就带虚线下划线与一句话解释。
 * 与帮助区「术语表」互补 —— 这里给即时解释，那里给完整列表。
 */
export function GlossaryQuickRef() {
  return (
    <Space size={[4, 8]} wrap>
      <Text type="secondary" style={{ fontSize: 12 }}>术语速览（悬停查看解释）：</Text>
      {GLOSSARY_KEYS.map((key) => (
        <Term key={key} name={key} />
      ))}
    </Space>
  );
}
