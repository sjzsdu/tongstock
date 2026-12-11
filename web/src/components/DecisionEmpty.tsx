import {
  CheckCircleOutlined,
  CloudSyncOutlined,
  ExclamationCircleOutlined,
  FileSearchOutlined,
  PlayCircleOutlined,
  SafetyCertificateOutlined,
} from '@ant-design/icons';
import { Button, Card, Space, Typography, theme } from 'antd';
import type { ReactNode } from 'react';
import type { EmptyStateReason } from '../api/client';

const { Paragraph, Title } = Typography;

/** 空态语义色调。合法空结果用 ok（绿），需要补数据/跑流程用 attention（橙）。 */
export type EmptyTone = 'ok' | 'attention' | 'blocked';

/** 后端原因 → 色调：三个「前置条件未完成」用 attention，合法无候选用 ok。 */
const TONE_BY_REASON: Record<EmptyStateReason, EmptyTone> = {
  data_not_synced: 'attention',
  no_verified_methods: 'attention',
  selection_not_run: 'attention',
  no_candidates: 'ok',
  has_candidates: 'ok',
};

/** 色调兜底图标：颜色之外仍有图形线索，色弱用户可辨。 */
const TONE_ICON: Record<EmptyTone, ReactNode> = {
  ok: <CheckCircleOutlined />,
  attention: <ExclamationCircleOutlined />,
  blocked: <ExclamationCircleOutlined />,
};

/** 有明确原因时优先用原因图标，让「为什么空」一眼可辨。 */
const REASON_ICON: Record<EmptyStateReason, ReactNode> = {
  data_not_synced: <CloudSyncOutlined />,
  no_verified_methods: <SafetyCertificateOutlined />,
  selection_not_run: <PlayCircleOutlined />,
  no_candidates: <FileSearchOutlined />,
  has_candidates: <FileSearchOutlined />,
};

export interface DecisionEmptyAction {
  key?: string;
  label: string;
  onClick: () => void;
  primary?: boolean;
  icon?: ReactNode;
  loading?: boolean;
  disabled?: boolean;
}

export interface DecisionEmptyProps {
  /** 后端下发的原因：决定默认色调，has_candidates 时整块不渲染。 */
  reason?: EmptyStateReason;
  /** 没有后端原因的页面显式指定色调（优先级高于 reason 推导）。 */
  tone?: EmptyTone;
  /** ① 为什么空：h2 标题 */
  title: string;
  /** ② 证据：事实说明 */
  description?: ReactNode;
  /** ② 证据：可选明细入口 */
  detail?: ReactNode;
  /** ③ 下一步：1 主 + 0~2 次按钮 */
  actions?: DecisionEmptyAction[];
}

/**
 * 全站统一的「无结果」空态：三插槽（为什么空 / 证据 / 下一步）+ 语义色调。
 *
 * 文案与动作由调用方给出——后端有 empty_state 的页面直接透传，其余页面
 * 用自身真实状态拼装；组件本身不猜测原因、不生成演示数据。
 * 错误态与 401 不走这里，它们仍有各自的 Alert / AccessTokenModal。
 */
export default function DecisionEmpty({
  reason,
  tone,
  title,
  description,
  detail,
  actions = [],
}: DecisionEmptyProps) {
  const { token } = theme.useToken();

  if (reason === 'has_candidates') return null;

  const resolvedTone = tone ?? TONE_BY_REASON[reason ?? 'no_candidates'];
  const color =
    resolvedTone === 'ok'
      ? token.colorSuccess
      : resolvedTone === 'attention'
        ? token.colorWarning
        : token.colorError;
  const icon = (reason && REASON_ICON[reason]) || TONE_ICON[resolvedTone];

  return (
    <Card
      variant="borderless"
      style={{ borderLeft: `3px solid ${color}` }}
      styles={{ body: { padding: 16 } }}
    >
      <Space orientation="vertical" size={10} style={{ display: 'flex', width: '100%' }}>
        <Space size={10} align="center">
          <span aria-hidden="true" style={{ color, fontSize: 18, lineHeight: 1 }}>
            {icon}
          </span>
          <Title level={2} style={{ margin: 0, fontSize: 15 }}>
            {title}
          </Title>
        </Space>
        {description !== undefined && (
          <Paragraph type="secondary" style={{ margin: 0 }}>
            {description}
          </Paragraph>
        )}
        {detail !== undefined && detail !== null && detail !== false && <div>{detail}</div>}
        {actions.length > 0 && (
          <Space size={12} wrap>
            {actions.map((action, idx) => (
              <Button
                key={action.key ?? `${action.label}-${idx}`}
                type={action.primary ? 'primary' : 'default'}
                icon={action.icon}
                loading={action.loading}
                disabled={action.disabled}
                onClick={action.onClick}
              >
                {action.label}
              </Button>
            ))}
          </Space>
        )}
      </Space>
    </Card>
  );
}
