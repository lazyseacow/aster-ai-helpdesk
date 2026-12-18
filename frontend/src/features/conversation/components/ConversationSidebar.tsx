import { MessagesSquare, Plus } from 'lucide-react';
import { relativeTime } from '../../../shared/lib/format';
import { STATUS_META } from '../meta';
import type { ConversationSummary } from '../types';

interface Props {
  conversations: ConversationSummary[];
  activeId: string | null;
  loading: boolean;
  disabled?: boolean;
  onSelect: (id: string) => void;
  onNew: () => void;
}

export function ConversationSidebar({ conversations, activeId, loading, disabled, onSelect, onNew }: Props) {
  return (
    <div className="flex h-full min-h-0 flex-col">
      <button
        type="button"
        onClick={onNew}
        disabled={disabled}
        className="flex w-full items-center gap-2 rounded-xl border border-sand-200 bg-paper px-3 py-2.5 text-[13px] font-semibold text-ink shadow-card transition hover:border-sand-300 disabled:cursor-not-allowed disabled:opacity-50"
      >
        <Plus className="h-4 w-4" strokeWidth={2} />
        新对话
      </button>

      <p className="mt-5 px-2.5 text-[11.5px] font-medium text-ink-400">最近对话</p>

      <div className="mt-1.5 min-h-0 flex-1 space-y-0.5 overflow-y-auto scrollbar-thin pr-0.5">
        {loading && conversations.length === 0 ? (
          <div className="space-y-1 pt-1">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="rounded-xl px-2.5 py-2.5">
                <div className="skeleton h-3 w-3/4 rounded" />
                <div className="skeleton mt-2 h-2.5 w-1/2 rounded" />
              </div>
            ))}
          </div>
        ) : conversations.length === 0 ? (
          <div className="flex flex-col items-center gap-2 px-2 py-10 text-center">
            <MessagesSquare className="h-5 w-5 text-ink-300" strokeWidth={1.8} />
            <p className="text-[12.5px] font-medium text-ink-400">还没有对话</p>
          </div>
        ) : (
          conversations.map((c) => {
            const active = c.id === activeId;
            const status = STATUS_META[c.status] || STATUS_META.active;
            return (
              <button
                key={c.id}
                type="button"
                disabled={disabled}
                onClick={() => onSelect(c.id)}
                aria-current={active ? 'page' : undefined}
                className={`group block w-full rounded-xl px-2.5 py-2.5 text-left transition-colors disabled:cursor-not-allowed ${
                  active
                    ? 'border border-sand-200 bg-paper shadow-card'
                    : 'border border-transparent hover:bg-ink/[0.04]'
                }`}
              >
                <p className="truncate text-[13px] font-medium leading-snug text-ink">{c.title}</p>
                <p className="mt-0.5 truncate text-[11.5px] leading-snug text-ink-400">{c.last_message || '暂无消息'}</p>
                <div className="mt-1.5 flex items-center gap-1.5 text-[10.5px]">
                  <span
                    className={`inline-flex min-w-0 items-center gap-1 font-medium ${
                      c.status === 'resolved' ? 'text-ink-400' : status.text
                    }`}
                  >
                    <span className={`h-1.5 w-1.5 shrink-0 rounded-full ${status.dot}`} />
                    <span className="truncate">{status.label}</span>
                  </span>
                  <span className="ml-auto shrink-0 text-ink-300">{relativeTime(c.updated_at)}</span>
                </div>
              </button>
            );
          })
        )}
      </div>
    </div>
  );
}
