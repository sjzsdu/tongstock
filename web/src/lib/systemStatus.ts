import type { DashboardHealth } from '../api/client';

/** 系统状态总览文案：折叠头与展开面板共用，避免两处漂移。 */
export const OVERALL_LABEL: Record<DashboardHealth['overall'], string> = {
  ok: '系统正常',
  attention: '需要关注',
  blocked: '存在阻断',
};
