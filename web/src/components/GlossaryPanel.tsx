import { Space, Typography } from 'antd';
import { GLOSSARY_LIST } from '../lib/glossary';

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
