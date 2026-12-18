import { CornerDownRight } from 'lucide-react';
import type { Message } from '../../conversation';
import { INTENT_META, handoffReasonLabel } from '../../conversation';
import { formatDateTime, pct } from '../../../shared/lib/format';
import { RichText } from '../../../shared/ui/RichText';

function MessageRow({ message }: { message: Message }) {
  if (message.role === 'system') {
    return (
      <div className="flex items-center gap-3 py-0.5">
        <span className="h-px flex-1 bg-sand-200" />
        <span className="max-w-[82%] text-center font-mono text-[10.5px] leading-relaxed text-ink-400">{message.content}</span>
        <span className="h-px flex-1 bg-sand-200" />
      </div>
    );
  }

  const isUser = message.role === 'user';
  const isAgent = message.role === 'agent';
  const isHandoff = message.role === 'assistant' && message.handoff;

  const chip = isUser ? 'role-chip-user' : isAgent ? 'role-chip-agent' : isHandoff ? 'role-chip-agent' : 'role-chip-assistant';
  const label = isUser ? '访客' : isAgent ? '人工' : isHandoff ? '转接' : 'Aster';

  const intentMeta = isUser && message.intent ? INTENT_META[message.intent] : null;
  const refs = message.retrieval || [];

  return (
    <div className="border-b border-sand-200/80 pb-3.5 last:border-b-0 last:pb-0">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className={`role-chip ${chip}`}>{label}</span>
        <span className="font-mono text-[10px] text-ink-400">{formatDateTime(message.created_at)}</span>
        {intentMeta && message.intent && (
          <span className="inline-flex items-center gap-1 rounded-md border border-sand-200 px-1.5 py-[3px] text-[10px] font-medium leading-none text-ink-500">
            <span className={`h-1.5 w-1.5 rounded-full ${intentMeta.dot}`} />
            {intentMeta.label}
            {typeof message.intent_confidence === 'number' && (
              <span className="font-mono text-ink-400">{pct(message.intent_confidence, 0)}</span>
            )}
          </span>
        )}
        {refs.length > 0 && (
          <span className="ml-auto shrink-0 font-mono text-[10px] text-ink-400">{refs.length} 条引用</span>
        )}
      </div>

      <div className="mt-2 pl-[52px] text-[13px] leading-[1.85]">
        {isUser || isAgent ? (
          <div
            className={`whitespace-pre-wrap break-words ${
              isAgent ? 'rounded-xl border border-coral-200 bg-coral-50 px-3.5 py-2.5 text-ink-800' : 'text-ink-800'
            }`}
          >
            {message.content}
          </div>
        ) : (
          <div className={isHandoff ? 'rounded-xl border border-coral-200 bg-coral-50 px-3.5 py-2.5' : ''}>
            <RichText content={message.content} className="text-[13px] leading-[1.85]" />
          </div>
        )}

        {refs.length > 0 && (
          <div className="mt-2.5 space-y-1">
            {refs.map((r, i) => (
              <div key={`${r.faq_id}-${i}`} className="rounded-lg border border-sand-200/70 px-2 py-1.5 text-[10.5px] text-ink-400">
                <div className="flex items-center gap-2 font-mono">
                  <CornerDownRight className="h-3 w-3 shrink-0 text-ink-300" strokeWidth={1.9} />
                  <span className="truncate text-ink-500">{r.question}</span>
                  {r.version ? <span className="shrink-0 text-ink-300">v{r.version}</span> : null}
                  <span className="ml-auto shrink-0 font-medium text-brand-600">{r.score.toFixed(2)}</span>
                </div>
                {r.source_title && (
                  <p className="mt-1 pl-5 text-[10px] font-medium text-ink-400">
                    来源：{r.source_title}
                    {r.chunk_id ? ` · 分块 ${r.chunk_id.slice(0, 8)}` : ''}
                  </p>
                )}
                {r.answer_excerpt && <p className="mt-1 pl-5 leading-relaxed text-ink-400">{r.answer_excerpt}</p>}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

export function MessageThread({ messages }: { messages: Message[] }) {
  if (!messages || messages.length === 0) {
    return <div className="py-10 text-center text-[12.5px] text-ink-400">该会话暂无消息记录</div>;
  }
  return (
    <div className="space-y-3.5">
      {messages.map((m) => (
        <MessageRow key={m.id} message={m} />
      ))}
    </div>
  );
}

export function HandoffReasonNote({ reason }: { reason?: string | null }) {
  if (!reason) return null;
  return (
    <span className="inline-flex items-center rounded-md border border-coral-200 bg-coral-50 px-1.5 py-1 font-mono text-[10px] text-coral-600">
      转接原因：{handoffReasonLabel(reason)}
    </span>
  );
}
