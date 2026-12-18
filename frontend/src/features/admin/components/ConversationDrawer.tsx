import { useCallback, useEffect, useRef, useState } from 'react';
import { Clock3, Hash, Headset, Star, X } from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { ConversationDetail } from '../../conversation';
import type { User } from '../types';
import { formatDateTime, fixed, pct, shortId } from '../../../shared/lib/format';
import { handoffReasonLabel, INTENT_META } from '../../conversation';
import { Avatar } from '../../../shared/ui/Avatar';
import { IntentBadge, StatusBadge } from '../../conversation';
import { StarRating } from '../../../shared/ui/StarRating';
import { ErrorState, LoadingBlock } from './AdminUI';
import { MessageThread } from './MessageThread';

function MetaItem({ icon: Icon, label, value }: { icon: typeof Clock3; label: string; value: string }) {
  return (
    <div className="rounded-lg border border-sand-200 bg-paper px-3 py-2">
      <p className="flex items-center gap-1.5 font-mono text-[9.5px] uppercase tracking-wide text-ink-400">
        <Icon className="h-3 w-3" strokeWidth={1.9} />
        {label}
      </p>
      <p className="mt-1 truncate text-[11.5px] font-medium text-ink">{value}</p>
    </div>
  );
}

export function ConversationDrawer({
  conversationId,
  onClose,
  refreshKey = 0,
}: {
  conversationId: string | null;
  onClose: () => void;
  refreshKey?: number;
}) {
  const [detail, setDetail] = useState<ConversationDetail | null>(null);
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  // Guards against out-of-order responses overwriting a newer selection.
  const requestSeqRef = useRef(0);

  const load = useCallback(async (id: string) => {
    const seq = ++requestSeqRef.current;
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.conversationDetail(id);
      if (seq !== requestSeqRef.current) return;
      setDetail(res.conversation);
      setUser(res.user || null);
    } catch (err) {
      if (seq !== requestSeqRef.current) return;
      setError(err instanceof ApiError ? err.message : '加载会话详情失败');
    } finally {
      if (seq === requestSeqRef.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!conversationId) {
      requestSeqRef.current += 1;
      setDetail(null);
      setUser(null);
      setError('');
      return;
    }
    setDetail(null);
    load(conversationId);
  }, [conversationId, refreshKey, load]);

  useEffect(() => {
    if (!conversationId) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    document.addEventListener('keydown', onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      document.removeEventListener('keydown', onKey);
      document.body.style.overflow = prev;
    };
  }, [conversationId, onClose]);

  if (!conversationId) return null;

  const intentMeta = detail ? INTENT_META[detail.intent] || INTENT_META.other : null;
  const userName = user?.name || '未知用户';

  return (
    <div className="fixed inset-0 z-[90]">
      <div className="absolute inset-0 animate-fade-in bg-black/60 backdrop-blur-[2px]" onClick={onClose} />
      <aside className="absolute inset-y-0 right-0 flex w-full max-w-[600px] animate-slide-in-right flex-col border-l border-sand-200 bg-canvas shadow-drawer">
        <header className="flex items-start justify-between gap-4 border-b border-sand-200 px-5 py-4">
          <div className="min-w-0">
            {detail && (
              <div className="flex flex-wrap items-center gap-2">
                <IntentBadge intent={detail.intent} size="sm" />
                <StatusBadge status={detail.status} size="sm" />
              </div>
            )}
            <h2 className="mt-2 truncate text-[16px] font-semibold tracking-[-0.01em] text-ink">
              {detail ? detail.title : '正在加载会话…'}
            </h2>
            {detail && (
              <p className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[10px] text-ink-400">
                <span className="inline-flex items-center gap-1">
                  <Hash className="h-3 w-3" />
                  {shortId(detail.id)}
                </span>
                <span className="inline-flex items-center gap-1">
                  <Clock3 className="h-3 w-3" />
                  创建于 {formatDateTime(detail.created_at, true)}
                </span>
              </p>
            )}
          </div>
          <button
            type="button"
            onClick={onClose}
            className="shrink-0 rounded-lg p-2 text-ink-400 transition hover:bg-sand-100 hover:text-ink"
            aria-label="关闭详情"
          >
            <X className="h-[17px] w-[17px]" />
          </button>
        </header>

        <div className="flex-1 overflow-y-auto scrollbar-thin px-5 py-4">
          {loading && !detail ? (
            <LoadingBlock label="正在加载对话内容…" />
          ) : error && !detail ? (
            <ErrorState message={error} onRetry={() => load(conversationId)} />
          ) : detail ? (
            <div className="space-y-3">
              {/* Customer card */}
              <div className="card flex flex-wrap items-center gap-3 p-4">
                <Avatar name={userName} size="md" />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <p className="truncate text-[13px] font-semibold text-ink">{userName}</p>
                    {user?.is_guest ? (
                      <span className="rounded-md border border-sand-200 px-1.5 py-[3px] font-mono text-[10px] leading-none text-ink-400">
                        游客会话
                      </span>
                    ) : (
                      <span className="rounded-md border border-brand-200 bg-brand-50 px-1.5 py-[3px] font-mono text-[10px] leading-none text-brand-600">
                        注册用户
                      </span>
                    )}
                  </div>
                  <p className="mt-1 truncate text-[11.5px] text-ink-400">
                    {user?.email || '未绑定邮箱'}
                    {user ? ` · 注册于 ${formatDateTime(user.created_at, true)}` : ''}
                  </p>
                </div>
              </div>

              {/* Meta grid */}
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                <MetaItem icon={Clock3} label="最近更新" value={formatDateTime(detail.updated_at)} />
                <MetaItem
                  icon={Clock3}
                  label="转人工时间"
                  value={detail.handoff_at ? formatDateTime(detail.handoff_at) : '未转人工'}
                />
                <MetaItem
                  icon={Clock3}
                  label="结束时间"
                  value={detail.resolved_at ? formatDateTime(detail.resolved_at) : '未结束'}
                />
                <MetaItem
                  icon={Headset}
                  label="转接原因"
                  value={detail.handoff_reason ? handoffReasonLabel(detail.handoff_reason) : '—'}
                />
                <MetaItem
                  icon={Star}
                  label="意图归类"
                  value={intentMeta ? `${intentMeta.label} · ${fixed(detail.intent_confidence * 100, 0)}%` : '—'}
                />
              </div>

              {/* Messages: plain conversation record */}
              <section className="card p-4">
                <div className="mb-3 flex items-center justify-between">
                  <h3 className="text-[12.5px] font-semibold text-ink">对话记录</h3>
                  <span className="font-mono text-[10px] text-ink-400">{detail.messages.length} 条</span>
                </div>
                <MessageThread messages={detail.messages} />
              </section>

              {/* Rating */}
              <section className="card p-4">
                <div className="mb-3 flex items-center justify-between">
                  <h3 className="text-[12.5px] font-semibold text-ink">用户满意度</h3>
                  {detail.rating && (
                    <span className="font-mono text-[10px] text-ink-400">更新于 {formatDateTime(detail.rating.updated_at)}</span>
                  )}
                </div>
                {detail.rating ? (
                  <div className="rounded-xl border border-sand-200 bg-sand-50 p-3.5">
                    <div className="flex flex-wrap items-center gap-3">
                      <StarRating value={detail.rating.score} size="md" />
                      <span className="font-mono text-[16px] font-semibold text-ink">{detail.rating.score}.0</span>
                      <span
                        className={`rounded-md px-1.5 py-[3px] font-mono text-[10px] leading-none ${
                          detail.rating.score >= 4 ? 'bg-brand-50 text-brand-600' : 'bg-coral-50 text-coral-600'
                        }`}
                      >
                        {detail.rating.score >= 4 ? '好评' : '待改进'}
                      </span>
                    </div>
                    <p className="mt-3 whitespace-pre-wrap text-[12.5px] leading-relaxed text-ink-600">
                      {detail.rating.comment ? detail.rating.comment : '用户未填写文字评价'}
                    </p>
                  </div>
                ) : (
                  <p className="rounded-xl border border-dashed border-sand-300 px-4 py-4 text-center text-[11.5px] text-ink-400">
                    用户尚未对该会话进行评价
                  </p>
                )}
              </section>

              {/* Ticket */}
              {detail.ticket && (
                <section className="card p-4">
                  <div className="mb-3 flex items-center justify-between">
                    <h3 className="text-[12.5px] font-semibold text-ink">人工工单</h3>
                    <span className="font-mono text-[10px] text-ink-400">#{shortId(detail.ticket.id)}</span>
                  </div>
                  <dl className="grid grid-cols-2 gap-x-4 gap-y-3 text-[11.5px]">
                    <div>
                      <dt className="font-mono text-[9.5px] uppercase tracking-wide text-ink-400">工单状态</dt>
                      <dd className="mt-1 font-medium text-ink">
                        {detail.ticket.status === 'waiting' ? '待接入' : detail.ticket.status === 'active' ? '服务中' : '已结束'}
                      </dd>
                    </div>
                    <div>
                      <dt className="font-mono text-[9.5px] uppercase tracking-wide text-ink-400">转接原因</dt>
                      <dd className="mt-1 font-medium text-ink">{handoffReasonLabel(detail.ticket.reason)}</dd>
                    </div>
                    <div>
                      <dt className="font-mono text-[9.5px] uppercase tracking-wide text-ink-400">负责客服</dt>
                      <dd className="mt-1 font-medium text-ink">{detail.ticket.assigned_name || '尚未接入'}</dd>
                    </div>
                    <div>
                      <dt className="font-mono text-[9.5px] uppercase tracking-wide text-ink-400">首次响应</dt>
                      <dd className="mt-1 font-medium text-ink">
                        {detail.ticket.first_response_at ? formatDateTime(detail.ticket.first_response_at) : '—'}
                      </dd>
                    </div>
                    <div>
                      <dt className="font-mono text-[9.5px] uppercase tracking-wide text-ink-400">创建时间</dt>
                      <dd className="mt-1 font-medium text-ink">{formatDateTime(detail.ticket.created_at)}</dd>
                    </div>
                    <div>
                      <dt className="font-mono text-[9.5px] uppercase tracking-wide text-ink-400">结束时间</dt>
                      <dd className="mt-1 font-medium text-ink">
                        {detail.ticket.resolved_at ? formatDateTime(detail.ticket.resolved_at) : '—'}
                      </dd>
                    </div>
                  </dl>
                </section>
              )}
            </div>
          ) : null}
        </div>

        <footer className="flex items-center justify-end gap-3 border-t border-sand-200 px-5 py-3">
          <button type="button" onClick={onClose} className="btn-outline btn-sm">
            关闭
          </button>
        </footer>
      </aside>
    </div>
  );
}
