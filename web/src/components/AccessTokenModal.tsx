import { useEffect, useRef, useState } from 'react';
import { Input, Modal, Typography } from 'antd';
import { setTokenRequester } from '../api/client';

/**
 * 401 的页面内令牌输入框。应用外壳挂载一次，API 层只负责发起请求：
 * 注册 requester 后由本组件弹出 Modal，提交令牌后由 API 层重试原请求。
 * 取消时返回 null，401 原样冒泡给页面显示「未授权」。
 */
export default function AccessTokenModal() {
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState('');
  const resolver = useRef<((token: string | null) => void) | null>(null);

  useEffect(() => {
    setTokenRequester((currentToken) => {
      setValue(currentToken);
      setOpen(true);
      return new Promise<string | null>((resolve) => {
        resolver.current = resolve;
      });
    });
    return () => setTokenRequester(null);
  }, []);

  const finish = (token: string | null) => {
    setOpen(false);
    const resolve = resolver.current;
    resolver.current = null;
    resolve?.(token);
  };

  return (
    <Modal
      title="远程访问需要 Access Token"
      open={open}
      okText="提交并重试"
      cancelText="取消"
      maskClosable={false}
      destroyOnHidden
      onOk={() => finish(value.trim() || null)}
      onCancel={() => finish(null)}
    >
      <Typography.Paragraph type="secondary">
        服务返回未授权（401）。请输入远程访问令牌后重试；令牌只保存在本机浏览器。取消则保持未授权状态。
      </Typography.Paragraph>
      <Input.Password
        autoFocus
        value={value}
        placeholder="Access Token"
        onChange={(event) => setValue(event.target.value)}
        onPressEnter={() => finish(value.trim() || null)}
      />
    </Modal>
  );
}
