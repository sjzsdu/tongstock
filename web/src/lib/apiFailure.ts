import { isUnauthorizedError } from '../api/client';

export type ReadFailure = {
  /** 错误态标题：未授权 / xxx读取失败。 */
  title: string;
  detail: string;
  unauthorized: boolean;
};

/** 把读取失败翻译成用户可识别的文案：401 是权限问题，其余是读取失败，都不是空数据。 */
export function describeReadFailure(error: unknown, subject: string): ReadFailure {
  if (isUnauthorizedError(error)) {
    return {
      title: '未授权',
      detail: '远程访问令牌无效，或已取消令牌输入。请在页面内输入有效令牌后重试；这不是空数据。',
      unauthorized: true,
    };
  }
  const reason = error instanceof Error && error.message ? `（${error.message}）` : '';
  return {
    title: `${subject}读取失败`,
    detail: `请求未完成${reason}。请重试；这不是空数据。`,
    unauthorized: false,
  };
}
