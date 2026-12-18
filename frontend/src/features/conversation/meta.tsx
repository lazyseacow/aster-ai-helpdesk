import type { ComponentType } from 'react';
import { CircleHelp, LifeBuoy, MessageSquare, PackageSearch, Tag, Wallet, type LucideProps } from 'lucide-react';
import type { Category, ConversationStatus, Intent, ProfileCategory, ProfileIntent, ServiceProfile } from './types';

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

export interface CategoryMeta {
  label: string;
  description: string;
  color: string;
  soft: string;
  text: string;
  border: string;
  icon: ComponentType<LucideProps>;
}

const TONES = [
  { color: '#E5653B', soft: 'bg-coral-50', text: 'text-coral-600', border: 'border-coral-200', dot: 'bg-coral' },
  { color: '#4C7DF0', soft: 'bg-info-50', text: 'text-info-600', border: 'border-info-200', dot: 'bg-info-500' },
  { color: '#D99A2B', soft: 'bg-warn-50', text: 'text-warn-600', border: 'border-warn-200', dot: 'bg-warn-500' },
  { color: '#7C6AE6', soft: 'bg-violets-50', text: 'text-violets-600', border: 'border-violets-200', dot: 'bg-violets-500' },
  { color: '#6F837E', soft: 'bg-sand-100', text: 'text-ink-500', border: 'border-sand-300', dot: 'bg-ink-300' },
];

const INTENT_ICONS: Record<string, ComponentType<LucideProps>> = {
  question: CircleHelp,
  issue: LifeBuoy,
  request: Tag,
  feedback: MessageSquare,
  other: CircleHelp,
};
const CATEGORY_ICONS: Record<string, ComponentType<LucideProps>> = {
  general: CircleHelp,
  guide: Tag,
  policy: Wallet,
  troubleshooting: LifeBuoy,
};
const CATEGORY_FALLBACK_ICONS = [CircleHelp, Tag, Wallet, LifeBuoy, PackageSearch, MessageSquare];

export const DEFAULT_PROFILE: ServiceProfile = {
  brand_name: 'Aster',
  assistant_name: 'Aster 智能助手',
  service_scope: '面向多行业、多业务团队的通用智能客服',
  welcome_message: '您好，我是 Aster 智能助手。请直接描述您的问题，我会依据已发布的知识为您解答；无法确认时，会为您转接人工客服。',
  placeholder: '请描述您的问题…',
  quick_questions: ['如何转接人工客服？', '知识库没有答案时会怎么处理？', '如何查看我的历史对话？', '如何提交投诉或建议？'],
  intents: [
    { key: 'question', label: '信息咨询', description: '政策、规则、流程、条件等通用信息查询' },
    { key: 'issue', label: '问题报障', description: '功能异常、失败、故障或无法正常使用' },
    { key: 'request', label: '业务办理', description: '申请、变更、取消、开通等需要执行操作的诉求' },
    { key: 'feedback', label: '投诉建议', description: '投诉、建议、评价、催办或服务体验反馈' },
    { key: 'other', label: '其他', description: '无法归入以上类别、闲聊或信息不足的咨询' },
  ],
  categories: [
    { key: 'general', label: '综合知识', description: '通用规则、介绍与暂未归类的知识' },
    { key: 'guide', label: '操作指南', description: '步骤、路径与使用方法' },
    { key: 'policy', label: '政策规则', description: '服务政策、条件、时效与边界' },
    { key: 'troubleshooting', label: '故障排查', description: '异常现象、排查步骤与恢复方式' },
  ],
};

export const SERVICE_PROFILE: ServiceProfile = structuredClone(DEFAULT_PROFILE);

export const INTENT_META: Record<string, IntentMeta> = {};
export const INTENT_LIST: Intent[] = [];
export const CATEGORY_META: Record<string, CategoryMeta> = {};
export const CATEGORY_LIST: Category[] = [];

function applyProfile(profile: ServiceProfile) {
  const intents = profile.intents?.length ? profile.intents : DEFAULT_PROFILE.intents;
  const categories = profile.categories?.length ? profile.categories : DEFAULT_PROFILE.categories;
  Object.assign(SERVICE_PROFILE, profile, {
    intents: intents.map((i) => ({ ...i })),
    categories: categories.map((c) => ({ ...c })),
    quick_questions: [...(profile.quick_questions || DEFAULT_PROFILE.quick_questions)],
  });
  for (const key of Object.keys(INTENT_META)) delete INTENT_META[key];
  INTENT_LIST.splice(0, INTENT_LIST.length);
  intents.forEach((d: ProfileIntent, index: number) => {
    const tone = TONES[index % TONES.length];
    INTENT_LIST.push(d.key);
    INTENT_META[d.key] = {
      label: d.label,
      short: d.label,
      description: d.description || '',
      ...tone,
      icon: INTENT_ICONS[d.key] || CircleHelp,
    };
  });
  for (const key of Object.keys(CATEGORY_META)) delete CATEGORY_META[key];
  CATEGORY_LIST.splice(0, CATEGORY_LIST.length);
  categories.forEach((d: ProfileCategory, index: number) => {
    const tone = TONES[index % TONES.length];
    CATEGORY_LIST.push(d.key);
    CATEGORY_META[d.key] = {
      label: d.label,
      description: d.description || '',
      color: tone.color,
      soft: tone.soft,
      text: tone.text,
      border: tone.border,
      icon: CATEGORY_ICONS[d.key] || CATEGORY_FALLBACK_ICONS[index % CATEGORY_FALLBACK_ICONS.length],
    };
  });
}

applyProfile(DEFAULT_PROFILE);

/** Called once after GET /api/meta before the route tree mounts. */
export function configureProfile(profile?: ServiceProfile | null) {
  if (!profile || !Array.isArray(profile.intents) || !Array.isArray(profile.categories)) return;
  applyProfile(profile);
}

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
  return INTENT_META[intent]?.label || intent;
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
  if (!category) return '综合知识';
  return CATEGORY_META[category]?.label || category;
}
