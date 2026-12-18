import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  CheckCheck,
  Clock3,
  ExternalLink,
  Headset,
  Inbox,
  RefreshCw,
  Send,
  UserRoundCheck,
} from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { TicketSummary } from '../types';
import type { ConversationDetail } from '../../conversation';
import { useRealtime } from '../../../shared/lib/realtime';
import { formatDateTime, relativeTime, shortId } from '../../../shared/lib/format';
import { handoffReasonLabel } from '../../conversation';
import { Avatar } from '../../../shared/ui/Avatar';
import { IntentBadge } from '../../conversation';
import { ConfirmModal, Spinner } from '../../../shared/ui/Modal';
import { useToast } from '../../../shared/providers/ToastContext';
import { useAdminAuth } from '../AdminAuthContext';
import {
  AdminPageHeader,
  EmptyState,
  ErrorState,
  LoadingBlock,
} from '../components/AdminUI';
import { MessageThread } from '../components/MessageThread';

type TabKey = 'waiting' | 'active' | 'resolved' | 'all';

const QUICK_REPLIES = [
  '您好，已收到您的问题，正在为您核实处理，请稍候。',
  '为了进一步核实，请补充与问题相关的必要信息，无需提供密码、验证码等敏感凭据。',
  '问题已为您处理完成，感谢您的耐心等待，欢迎为本次服务评分。',
];

const TAB_LABELS: Record<TabKey, string> = {
  waiting: '待接入',
  active: '服务中',
  resolved: '已结束',
  all: '全部',
};

export function HandoffsPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const { user } = useAdminAuth();

  const [tickets, setTickets] = useState<TicketSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [tab, setTab] = useState<TabKey>('waiting');
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const [detail, setDetail] = useState<ConversationDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState('');

  const [reply, setReply] = useState('');
  const [sending, setSending] = useState(false);
  const [claiming, setClaiming] = useState(false);
  const [resolveOpen, setResolveOpen] = useState(false);
  const [resolving, setResolving] = useState(false);

  const scrollRef = useRef<HTMLDivElement | null>(null);
  const selectedRef = useRef<TicketSummary | null>(null);
  const initializedRef = useRef(false);
  const ticketsBusyRef = useRef(false);
  const ticketsQueuedRef = useRef(false);
  const loadTicketsRef = useRef<(mode: 'initial' | 'manual' | 'silent') => void>(() => {});
  // Guards against out-of-order detail responses overwriting a newer selection.
  const detailSeqRef = useRef(0);

  const counts = useMemo(() => {
    const base: Record<TabKey, number> = { waiting: 0, active: 0, resolved: 0, all: tickets.length };
    tickets.forEach((t) => {
      if (t.status === 'waiting') base.waiting += 1;
      else if (t.status === 'active') base.active += 1;
      else if (t.status === 'resolved') base.resolved += 1;
    });
    return base;
  }, [tickets]);

  const filtered = useMemo(
    () => (tab === 'all' ? tickets : tickets.filter((t) => t.status === tab)),
    [tickets, tab],
  );

  const selected = useMemo(
    () => filtered.find((t) => t.id === selectedId) || tickets.find((t) => t.id === selectedId) || null,
    [filtered, tickets, selectedId],
  );
  selectedRef.current = selected;

  const loadDetail = useCallback(async (conversationId: string, silent = false) => {
    const seq = ++detailSeqRef.current;
    if (!silent) {
      setDetailLoading(true);
      setDetailError('');
    }
    try {
      const res = await adminApi.conversationDetail(conversationId);
      if (seq !== detailSeqRef.current) return;
      setDetail(res.conversation);
      setDetailError('');
    } catch (err) {
      if (seq !== detailSeqRef.current) return;
      if (!silent) setDetailError(err instanceof ApiError ? err.message : '加载对话内容失败');
    } finally {
      if (seq === detailSeqRef.current && !silent) setDetailLoading(false);
    }
  }, []);

  const loadTickets = useCallback(
    async (mode: 'initial' | 'manual' | 'silent') => {
      // Bursts of realtime events (handoff + message + claim) collapse into one
      // follow-up reload instead of piling up parallel requests.
      if (mode === 'silent' && ticketsBusyRef.current) {
        ticketsQueuedRef.current = true;
        return;
      }
      ticketsBusyRef.current = true;
      if (mode === 'initial') setLoading(true);
      if (mode === 'manual') setRefreshing(true);
      try {
        const { items } = await adminApi.tickets('');
        setTickets(items);
        setError('');
        // On first load, land on the tab that actually has work to do.
        if (!initializedRef.current) {
          initializedRef.current = true;
          const waiting = items.filter((t) => t.status === 'waiting').length;
          const active = items.filter((t) => t.status === 'active').length;
          if (waiting === 0 && active > 0) setTab('active');
        }
        const cur = selectedRef.current;
        if (cur) {
          const fresh = items.find((t) => t.id === cur.id);
          if (fresh) loadDetail(fresh.conversation_id, true);
        }
      } catch (err) {
        if (mode !== 'silent') setError(err instanceof ApiError ? err.message : '加载工单队列失败');
      } finally {
        ticketsBusyRef.current = false;
        setLoading(false);
        setRefreshing(false);
        if (ticketsQueuedRef.current) {
          ticketsQueuedRef.current = false;
          loadTicketsRef.current('silent');
        }
      }
    },
    [loadDetail],
  );
  loadTicketsRef.current = loadTickets;

  useEffect(() => {
    loadTickets('initial');
  }, [loadTickets]);

  // Server-sent events deliver new handoffs and customer messages immediately;
  // the interval below is only a safety net (and the fallback when offline).
  const live = useRealtime('/api/admin/events', (ev) => {
    if (ev.type === 'tickets' || ev.type === 'ready') loadTickets('silent');
  });

  useEffect(() => {
    const timer = window.setInterval(() => loadTickets('silent'), live ? 20000 : 5000);
    return () => window.clearInterval(timer);
  }, [loadTickets, live]);

  // Keep a sensible selection inside the active tab.
  useEffect(() => {
    if (filtered.length === 0) return;
    if (!selectedId || !filtered.some((t) => t.id === selectedId)) {
      setSelectedId(filtered[0].id);
    }
  }, [filtered, selectedId]);

  // Load conversation whenever the selection changes.
  useEffect(() => {
    if (!selected) {
      detailSeqRef.current += 1;
      setDetail(null);
      setDetailError('');
      return;
    }
    setDetail(null);
    setReply('');
    loadDetail(selected.conversation_id);
  }, [selected?.id, loadDetail]); // eslint-disable-line react-hooks/exhaustive-deps

  // Auto-scroll thread to the latest message.
  useEffect(() => {
    const el = scrollRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [detail?.messages.length, selected?.id]);

  async function handleClaim() {
    if (!selected) return;
    setClaiming(true);
    try {
      const { ticket } = await adminApi.claimTicket(selected.id);
      // Reflect the new status locally so switching tabs cannot jump the
      // selection to another conversation before the queue refresh lands.
      setTickets((prev) => prev.map((t) => (t.id === ticket.id ? { ...t, ...ticket } : t)));
      toast.success('已接入会话，可开始回复用户');
      setTab('active');
      await Promise.all([loadTickets('silent'), loadDetail(selected.conversation_id, true)]);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '接入会话失败');
      await loadTickets('silent');
    } finally {
      setClaiming(false);
    }
  }

  async function handleSend() {
    if (!selected || sending) return;
    const content = reply.trim();
    if (!content) {
      toast.warning('请输入回复内容');
      return;
    }
    setSending(true);
    const target = selected;
    try {
      const res = await adminApi.replyTicket(target.id, content);
      setReply('');
      // Keep the queue row in sync immediately (a waiting ticket becomes active
      // on first reply) so the tab switch keeps this conversation selected.
      setTickets((prev) => prev.map((t) => (t.id === res.ticket.id ? { ...t, ...res.ticket } : t)));
      // Append the reply immediately (deduped against the realtime refresh that
      // may already have loaded it) so the agent never waits on a round trip.
      setDetail((prev) => {
        if (!prev || prev.id !== target.conversation_id) return prev;
        if (prev.messages.some((m) => m.id === res.message.id)) return prev;
        return { ...prev, status: 'human', ticket: res.ticket, messages: [...prev.messages, res.message] };
      });
      if (target.status === 'waiting') setTab('active');
      toast.success(target.status === 'waiting' ? '已接入并回复用户' : '回复已发送');
      void loadTickets('silent');
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '发送回复失败');
      await loadTickets('silent');
    } finally {
      setSending(false);
    }
  }

  async function handleResolve() {
    if (!selected) return;
    setResolving(true);
    try {
      await adminApi.resolveTicket(selected.id);
      setResolveOpen(false);
      toast.success('工单已结束，会话已标记为已解决');
      await Promise.all([loadTickets('silent'), loadDetail(selected.conversation_id, true)]);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '结束工单失败');
      setResolveOpen(false);
      await loadTickets('silent');
    } finally {
      setResolving(false);
    }
  }

  function handleComposerKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      handleSend();
    }
  }

  const resolved = selected?.status === 'resolved';
  const isWaiting = selected?.status === 'waiting';
  const assignedToOther =
    !!selected && selected.status === 'active' && !!selected.assigned_name && selected.assigned_name !== (user?.name || '');

  return (
    <div className="space-y-5">
      <AdminPageHeader
        title="人工工单"
        actions={
          <>
            <span className="inline-flex items-center gap-1.5 rounded-full bg-brand-50 px-3 py-1.5 text-[11px] font-bold text-brand-700">
              <span className="relative flex h-1.5 w-1.5">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-brand-400 opacity-70" />
                <span className="relative inline-flex h-1.5 w-1.5 rounded-full bg-brand-500" />
              </span>
              {live ? '实时同步中' : '每 5 秒自动刷新'}
            </span>
            <button
              onClick={() => loadTickets('manual')}
              className="btn-outline btn-sm px-3 py-2"
              disabled={loading || refreshing}
            >
              {refreshing ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
              刷新
            </button>
          </>
        }
      />

      <div className="grid gap-5 lg:grid-cols-[350px_minmax(0,1fr)]">
        {/* Queue */}
        <section className="card flex min-h-[420px] flex-col overflow-hidden lg:h-[calc(100vh-212px)] lg:min-h-[560px]">
          <div className="border-b border-sand-200/80 px-4 pb-3 pt-4">
            <div className="flex items-center justify-between">
              <h2 className="flex items-center gap-2 text-sm font-extrabold text-ink">
                <Inbox className="h-4 w-4 text-brand-500" />
                工单队列
              </h2>
              <span className="font-num text-[11px] font-bold text-ink-400">{tickets.length} 个</span>
            </div>
            <div className="mt-3 grid grid-cols-4 gap-1 rounded-xl bg-sand-100 p-1">
              {(Object.keys(TAB_LABELS) as TabKey[]).map((k) => {
                const active = tab === k;
                return (
                  <button
                    key={k}
                    onClick={() => setTab(k)}
                    className={`relative rounded-lg px-1 py-1.5 text-[11px] font-bold transition ${
                      active ? 'bg-paper text-ink shadow-sm' : 'text-ink-400 hover:text-ink'
                    }`}
                  >
                    {TAB_LABELS[k]}
                    {counts[k] > 0 && k !== 'all' && (
                      <span
                        className={`ml-1 font-num text-[10px] ${
                          k === 'waiting' && active ? 'text-coral-600' : 'text-ink-300'
                        }`}
                      >
                        {counts[k]}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="flex-1 overflow-y-auto scrollbar-thin">
            {loading && tickets.length === 0 ? (
              <LoadingBlock label="正在加载工单…" />
            ) : error && tickets.length === 0 ? (
              <ErrorState message={error} onRetry={() => loadTickets('initial')} />
            ) : filtered.length === 0 ? (
              <EmptyState
                icon={Inbox}
                title={tab === 'waiting' ? '暂无待接入工单' : tab === 'active' ? '暂无服务中的工单' : '暂无工单'}
              />
            ) : (
              filtered.map((t) => {
                const active = t.id === selectedId;
                return (
                  <button
                    key={t.id}
                    onClick={() => setSelectedId(t.id)}
                    className={`w-full border-b border-sand-200/70 px-4 py-3.5 text-left transition last:border-b-0 ${
                      active
                        ? 'bg-brand-50/70 shadow-[inset_2px_0_0_0_rgb(var(--c-brand-500))]'
                        : 'hover:bg-sand-50/80'
                    }`}
                  >
                    <div className="flex items-start gap-2.5">
                      <Avatar name={t.user_name || '访客'} size="sm" />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between gap-2">
                          <p className="truncate text-xs font-extrabold text-ink">{t.user_name || '访客'}</p>
                          <span className="inline-flex shrink-0 items-center gap-1 text-[10px] font-semibold text-ink-300">
                            <Clock3 className="h-3 w-3" />
                            {relativeTime(t.created_at)}
                          </span>
                        </div>
                        <p className="mt-0.5 truncate text-[12.5px] font-bold text-ink-700">{t.conversation_title}</p>
                        <p className="mt-1 line-clamp-2 text-[11.5px] leading-relaxed text-ink-400">
                          {t.last_message || '暂无消息'}
                        </p>
                        <div className="mt-2 flex flex-wrap items-center gap-1.5">
                          <IntentBadge intent={t.conversation_intent} size="sm" />
                          <span className="chip bg-coral-50 px-2 py-0.5 text-[10px] text-coral-600">
                            {handoffReasonLabel(t.reason)}
                          </span>
                          {t.status === 'active' && (
                            <span className="chip bg-info-50 px-2 py-0.5 text-[10px] text-info-600">
                              {t.assigned_name || '服务中'}
                            </span>
                          )}
                          {t.status === 'resolved' && (
                            <span className="chip bg-sand-100 px-2 py-0.5 text-[10px] text-ink-400">已结束</span>
                          )}
                          {t.team_name && (
                            <span className="chip bg-sand-100 px-2 py-0.5 text-[10px] text-ink-500">{t.team_name}</span>
                          )}
                          {t.first_response_breached && (
                            <span className="chip bg-coral-50 px-2 py-0.5 text-[10px] text-coral-600">首响逾期</span>
                          )}
                          {!t.first_response_breached && t.resolution_breached && (
                            <span className="chip bg-coral-50 px-2 py-0.5 text-[10px] text-coral-600">解决逾期</span>
                          )}
                        </div>
                      </div>
                    </div>
                  </button>
                );
              })
            )}
          </div>
        </section>

        {/* Workspace */}
        <section className="card flex min-h-[520px] flex-col overflow-hidden lg:h-[calc(100vh-212px)] lg:min-h-[560px]">
          {!selected ? (
            <div className="flex flex-1 items-center justify-center">
              <EmptyState icon={Headset} title="未选择工单" />
            </div>
          ) : (
            <>
              {/* Workspace header */}
              <div className="border-b border-sand-200/80 bg-paper px-5 py-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="flex min-w-0 items-start gap-3">
                    <Avatar name={selected.user_name || '访客'} size="md" />
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="truncate text-[15px] font-extrabold tracking-tight text-ink">
                          {selected.conversation_title}
                        </h2>
                        <IntentBadge intent={selected.conversation_intent} size="sm" />
                        <span
                          className={`chip px-2 py-0.5 text-[10px] ${
                            resolved
                              ? 'bg-sand-100 text-ink-500'
                              : isWaiting
                                ? 'bg-coral-50 text-coral-600'
                                : 'bg-info-50 text-info-600'
                          }`}
                        >
                          {resolved ? '已结束' : isWaiting ? '等待接入' : '人工服务中'}
                        </span>
                      </div>
                      <p className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] font-semibold text-ink-400">
                        <span>{selected.user_name || '访客'}</span>
                        <span>{selected.user_is_guest ? '游客会话' : selected.user_email || '注册用户'}</span>
                        <span className="font-mono">工单 {shortId(selected.id)}</span>
                        <span>转接原因：{handoffReasonLabel(selected.reason)}</span>
                        {selected.first_response_at && (
                          <span>首次响应 {formatDateTime(selected.first_response_at)}</span>
                        )}
                      </p>
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    {isWaiting && (
                      <button onClick={handleClaim} className="btn-brand btn-sm px-3 py-2" disabled={claiming}>
                        {claiming ? <Spinner className="h-3.5 w-3.5" /> : <UserRoundCheck className="h-3.5 w-3.5" />}
                        接入会话
                      </button>
                    )}
                    {assignedToOther && (
                      <button onClick={handleClaim} className="btn-outline btn-sm px-3 py-2" disabled={claiming}>
                        {claiming ? <Spinner className="h-3.5 w-3.5" /> : <UserRoundCheck className="h-3.5 w-3.5" />}
                        转交给我（当前：{selected.assigned_name}）
                      </button>
                    )}
                    {!resolved && (
                      <button
                        onClick={() => setResolveOpen(true)}
                        className="btn-outline btn-sm px-3 py-2 text-coral-600 hover:border-coral-200 hover:bg-coral-50"
                      >
                        <CheckCheck className="h-3.5 w-3.5" />
                        结束工单
                      </button>
                    )}
                    <button
                      onClick={() => navigate(`/admin/conversations?open=${selected.conversation_id}`)}
                      className="btn-ghost btn-sm px-2.5 py-2"
                      title="在对话记录中查看"
                      aria-label="在对话记录中查看"
                    >
                      <ExternalLink className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              </div>

              {/* Message thread */}
              <div ref={scrollRef} className="flex-1 overflow-y-auto scrollbar-thin bg-sand-50/50 px-5 py-5">
                {detailLoading && !detail ? (
                  <LoadingBlock label="正在加载对话上下文…" />
                ) : detailError && !detail ? (
                  <ErrorState message={detailError} onRetry={() => loadDetail(selected.conversation_id)} />
                ) : detail ? (
                  <MessageThread messages={detail.messages} />
                ) : null}
              </div>

              {/* Composer */}
              {resolved ? (
                <div className="flex flex-wrap items-center justify-between gap-3 border-t border-sand-200/80 bg-paper px-5 py-4">
                  <p className="inline-flex items-center gap-2 text-xs font-semibold text-ink-400">
                    <CheckCheck className="h-4 w-4 text-brand-500" />
                    工单已结束
                  </p>
                  <button
                    onClick={() => navigate(`/admin/conversations?open=${selected.conversation_id}`)}
                    className="btn-outline btn-sm"
                  >
                    查看完整会话
                  </button>
                </div>
              ) : (
                <div className="border-t border-sand-200/80 bg-paper px-5 py-4">
                  <div className="mb-2.5 flex flex-wrap items-center gap-1.5">
                    <span className="mr-1 text-[10px] font-bold tracking-wide text-ink-400">快捷回复</span>
                    {QUICK_REPLIES.map((q, i) => (
                      <button
                        key={i}
                        type="button"
                        onClick={() => setReply((cur) => (cur ? `${cur}\n${q}` : q))}
                        className="max-w-full truncate rounded-lg border border-sand-200 bg-sand-50 px-2.5 py-1 text-[11px] font-semibold text-ink-500 transition hover:border-brand-200 hover:bg-brand-50 hover:text-brand-700"
                        title={q}
                      >
                        {i === 0 ? '核实中' : i === 1 ? '补充信息' : '处理完成'}
                      </button>
                    ))}
                  </div>
                  <textarea
                    className="input min-h-[84px] resize-none leading-relaxed"
                    placeholder="输入回复内容…"
                    value={reply}
                    onChange={(e) => setReply(e.target.value)}
                    onKeyDown={handleComposerKeyDown}
                    maxLength={2000}
                    aria-label="回复内容"
                  />
                  <div className="mt-2.5 flex flex-wrap items-center justify-end gap-2">
                    <button onClick={handleSend} className="btn-primary btn-sm px-4 py-2" disabled={sending || !reply.trim()}>
                      {sending ? <Spinner className="h-3.5 w-3.5" /> : <Send className="h-3.5 w-3.5" />}
                      {isWaiting ? '接入并回复' : '发送回复'}
                    </button>
                  </div>
                </div>
              )}
            </>
          )}
        </section>
      </div>

      <ConfirmModal
        open={resolveOpen}
        onClose={() => setResolveOpen(false)}
        onConfirm={handleResolve}
        title="结束本次人工工单？"
        message={
          <>
            结束后会话状态将变为「已结束」，系统会向用户发送结束提示，并邀请用户对本次服务进行满意度评价。
            {selected && (
              <span className="mt-2 block rounded-xl bg-sand-50 px-3 py-2 text-xs font-semibold text-ink-500">
                用户：{selected.user_name || '访客'} · {selected.conversation_title}
              </span>
            )}
          </>
        }
        confirmLabel="确认结束"
        danger
        loading={resolving}
      />
    </div>
  );
}
