import { CATEGORY_META, INTENT_META, STATUS_META } from '../meta';
import type { Category, ConversationStatus, Intent } from '../types';

export function IntentBadge({ intent, size = 'md', subtle = false }: { intent: Intent; size?: 'sm' | 'md'; subtle?: boolean }) {
  const meta = INTENT_META[intent] || INTENT_META.other;
  const Icon = meta.icon;
  return (
    <span
      className={`chip ${meta.soft} ${meta.text} ${subtle ? 'opacity-90' : ''} ${size === 'sm' ? 'px-2 py-0.5 text-[10px]' : ''}`}
    >
      <Icon className={size === 'sm' ? 'h-3 w-3' : 'h-3.5 w-3.5'} strokeWidth={2.2} />
      {meta.label}
    </span>
  );
}

export function StatusBadge({ status, size = 'md' }: { status: ConversationStatus; size?: 'sm' | 'md' }) {
  const meta = STATUS_META[status] || STATUS_META.active;
  return (
    <span className={`chip ${meta.soft} ${meta.text} ${size === 'sm' ? 'px-2 py-0.5 text-[10px]' : ''}`}>
      <span className={`h-1.5 w-1.5 rounded-full ${meta.dot}`} />
      {meta.label}
    </span>
  );
}

export function CategoryBadge({ category, size = 'md' }: { category: Category; size?: 'sm' | 'md' }) {
  const meta = CATEGORY_META[category] || CATEGORY_META.general;
  const Icon = meta.icon;
  return (
    <span className={`chip ${meta.soft} ${meta.text} ${size === 'sm' ? 'px-2 py-0.5 text-[10px]' : ''}`}>
      <Icon className={size === 'sm' ? 'h-3 w-3' : 'h-3.5 w-3.5'} strokeWidth={2.2} />
      {meta.label}
    </span>
  );
}
