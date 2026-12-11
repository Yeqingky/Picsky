/**
 * 统一通知入口: 包装 Kumo Toasty 管理器, 为每种类型固定停留时长.
 * 成功 3s, 信息 4s, 警告与错误 5s; 调用方只传消息即可.
 */
import { createKumoToastManager } from '@cloudflare/kumo/components/toast';
import type { ReactNode } from 'react';

type Message = ReactNode;
type Options = { description?: ReactNode };

const SUCCESS = 3000;
const INFO = 4000;
const PROBLEM = 5000;

export const toastManager = createKumoToastManager();

export const toast = {
  success: (message: Message, options?: Options) =>
    toastManager.add({
      title: message,
      variant: 'success',
      timeout: SUCCESS,
      ...options,
    }),
  info: (message: Message, options?: Options) =>
    toastManager.add({ title: message, variant: 'info', timeout: INFO, ...options }),
  warning: (message: Message, options?: Options) =>
    toastManager.add({ title: message, variant: 'warning', timeout: PROBLEM, ...options }),
  error: (message: Message, options?: Options) =>
    toastManager.add({ title: message, variant: 'error', timeout: PROBLEM, ...options }),
  dismiss: () => toastManager.close(),
};
