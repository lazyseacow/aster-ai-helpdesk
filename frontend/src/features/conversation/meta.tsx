import type { ComponentType } from 'react';
import {
  CircleHelp,
  LifeBuoy,
  PackageSearch,
  Wallet,
  type LucideProps,
} from 'lucide-react';
import type { Category, ConversationStatus, Intent } from './types';

export interface IntentMeta {
  label: string;
  short: string;
  description: string;
  color: string;
  soft: string;
  text: string;
  border: string;
  dot: string;
  icon: ComponentType<LucideProps>;
}

export const INTENT_META: Record<Intent, IntentMeta> = {
  refund: {
    label: '退款申请',
    short: '退款',
    description: '退款、退货、售后与到账时效',
    color: '#E5653B',
    soft: 'bg-coral-50',
    text: 'text-coral-600',
    border: 'border-coral-200',
    dot: 'bg-coral',
    icon: Wallet,
  },
  order_query: {
    label: '订单查询',
    short: '订单',
    description: '订单状态、物流、改址与发票',
    color: '#4C7DF0',
    soft: 'bg-info-50',
    text: 'text-info-600',
    border: 'border-info-200',
    dot: 'bg-info-500',
    icon: PackageSearch,
  },
  tech_support: {
    label: '技术支持',
    short: '技术支持',
    description: '登录、闪退、支付与设备连接',
    color: '#D99A2B',
    soft: 'bg-warn-50',
    text: 'text-warn-600',
    border: 'border-warn-200',
    dot: 'bg-warn-500',
    icon: LifeBuoy,
  },
  other: {
    label: '其他咨询',
    short: '其他',
    description: '通用规则或暂未归类的咨询',
    color: '#7C6AE6',
    soft: 'bg-violets-50',
    text: 'text-violets-600',
    border: 'border-violets-200',
    dot: 'bg-violets-500',
    icon: CircleHelp,
  },
};

export const INTENT_LIST: Intent[] = ['refund', 'order_query', 'tech_support', 'other'];

export interface StatusMeta {
  label: string;
  short: string;
  soft: string;
  text: string;
  dot: string;
}

export const STATUS_META: Record<ConversationStatus, StatusMeta> = {
  active: { label: 'AI 服务中', short: '进行中', soft: 'bg-brand-50', text: 'text-brand-700', dot: 'bg-brand-500' },
  handoff_pending: { label: '等待人工接入', short: '待人工', soft: 'bg-coral-50', text: 'text-coral-600', dot: 'bg-coral' },
  human: { label: '人工服务中', short: '人工中', soft: 'bg-info-50', text: 'text-info-600', dot: 'bg-info-500' },
  resolved: { label: '已结束', short: '已结束', soft: 'bg-sand-100', text: 'text-ink-500', dot: 'bg-ink-300' },
};

export const STATUS_LIST: ConversationStatus[] = ['active', 'handoff_pending', 'human', 'resolved'];

export interface CategoryMeta {
  label: string;
  color: string;
  soft: string;
  text: string;
  border: string;
  icon: ComponentType<LucideProps>;
}

export const CATEGORY_META: Record<Category, CategoryMeta> = {
  refund: {
    label: '退款售后',
    color: '#E5653B',
    soft: 'bg-coral-50',
    text: 'text-coral-600',
    border: 'border-coral-200',
    icon: Wallet,
  },
  order_query: {
    label: '订单物流',
    color: '#4C7DF0',
    soft: 'bg-info-50',
    text: 'text-info-600',
    border: 'border-info-200',
    icon: PackageSearch,
  },
  tech_support: {
    label: '技术支持',
    color: '#D99A2B',
    soft: 'bg-warn-50',
    text: 'text-warn-600',
    border: 'border-warn-200',
    icon: LifeBuoy,
  },
  general: {
    label: '通用规则',
    color: '#6F837E',
    soft: 'bg-sand-100',
    text: 'text-ink-500',
    border: 'border-sand-300',
    icon: CircleHelp,
  },
};

export const CATEGORY_LIST: Category[] = ['refund', 'order_query', 'tech_support', 'general'];

export const HANDOFF_REASON_LABEL: Record<string, string> = {
  out_of_scope: '超出知识库范围',
  llm_insufficient: '知识库信息不足',
  low_confidence: '模型置信度偏低',
  user_requested: '用户主动要求转人工',
  llm_unavailable: '大模型服务异常',
  manual: '手动转接',
};

export function intentLabel(intent?: string | null): string {
  if (!intent) return '未识别';
  return INTENT_META[intent as Intent]?.label || intent;
}

export function statusLabel(status?: string | null): string {
  if (!status) return '—';
  return STATUS_META[status as ConversationStatus]?.label || status;
}

export function handoffReasonLabel(reason?: string | null): string {
  if (!reason) return '人工转接';
  return HANDOFF_REASON_LABEL[reason] || reason;
}

export function categoryLabel(category?: string | null): string {
  if (!category) return '通用规则';
  return CATEGORY_META[category as Category]?.label || category;
}
