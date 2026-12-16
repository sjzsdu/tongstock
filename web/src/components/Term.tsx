import type { ReactNode } from 'react';
import { GLOSSARY, type GlossaryKey } from '../lib/glossary';

/**
 * 术语首次出现：虚线下划线 + 一句话解释。
 * 解释用原生 title（悬停）与 aria-label（读屏/测试）承载，不依赖浮层状态；
 * 完整术语表在帮助区「术语表」折叠面板里。
 */
export default function Term({ name, children }: { name: GlossaryKey; children?: ReactNode }) {
  const entry = GLOSSARY[name];
  return (
    <span
      className="glossary-term"
      title={entry.definition}
      aria-label={`${entry.term}：${entry.definition}`}
      tabIndex={0}
    >
      {children ?? entry.term}
    </span>
  );
}
