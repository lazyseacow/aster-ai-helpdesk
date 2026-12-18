import { useCallback, useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { useSearchParams } from 'react-router-dom';
import { ArrowUp, CircleCheck, Headset, Plus, ShieldCheck, UserRoundCheck } from 'lucide-react';
import { conversationApi, ApiError } from './api';
import type { ConversationDetail, Message, RetrievalRef } from './types';
import { useAuth } from '../auth';
import { useConversations } from './ConversationsContext';
import { useToast } from '../../shared/providers/ToastContext';
import { useRealtime } from '../../shared/lib/realtime';
import { formatTime } from '../../shared/lib/format';
import { RichText } from '../../shared/ui/RichText';
import { WelcomeScreen } from './components/WelcomeScreen';
import { RatingCard } from './components/RatingCard';
import { SERVICE_PROFILE } from './meta';

interface OutboxItem {
  id: string;
  content: string;
  created_at: string;
}

const STAGE_LABEL: Record<string, string> = {
  classify: '正在识别意图…',
  retrieving: '正在检索知识库…',
  answering: '正在生成回答…',
};

function AssistantMark() {
  return (
    <span className="grid h-5 w-5 shrink-0 place-items-center rounded-md bg-ink text-[10px] font-bold leading-none text-canvas">
      A
    </span>
  );
}

function RefCard({ refs }: { refs: RetrievalRef[] }) {
  return (
    <div className="ref-card mt-4">
      <p className="px-1.5 pb-2 text-[12px] font-semibold text-ink">引用 {refs.length} 条</p>
      <ul className="space-y-1.5">
        {refs.map((r, i) => (
          <li
            key={`${r.faq_id}-${i}`}
            className="flex items-start gap-2 rounded-xl border border-sand-200 bg-paper px-3 py-2 text-[12.5px] leading-relaxed text-ink"
          >
            <span className="mt-[7px] h-1.5 w-1.5 shrink-0 rounded-full bg-ink-300" />
            <span className="min-w-0 flex-1">
              <span className="block">{r.question}</span>
              {r.source_title && (
                <span className="mt-0.5 block text-[10.5px] text-ink-400">
                  来源：{r.source_title}
                  {r.chunk_id ? ` · 分块 ${r.chunk_id.slice(0, 8)}` : ''}
                </span>
              )}
              {r.answer_excerpt && <span className="mt-1 block text-[11.5px] leading-relaxed text-ink-400">{r.answer_excerpt}</span>}
            </span>
            {r.version ? <span className="shrink-0 font-mono text-[10px] text-ink-300">v{r.version}</span> : null}
          </li>
        ))}
      </ul>
    </div>
  );
}

function MessageItem({ message }: { message: Message }) {
  if (message.role === 'system') {
    return (
      <div className="flex items-center gap-3 py-1">
        <span className="h-px flex-1 bg-sand-200" />
        <span className="max-w-[80%] text-center text-[11px] leading-relaxed text-ink-400">{message.content}</span>
        <span className="h-px flex-1 bg-sand-200" />
      </div>
    );
  }

  if (message.role === 'user') {
    return (
      <div className="flex animate-fade-up justify-end">
        <div className="max-w-[84%] sm:max-w-[78%]">
          <div className="bubble-user whitespace-pre-wrap break-words px-4 py-2.5 text-[14px] leading-[1.7]">
            {message.content}
          </div>
          <p className="mt-1 pr-1 text-right font-mono text-[10px] text-ink-300">
            {message._pending ? '发送中…' : formatTime(message.created_at)}
          </p>
        </div>
      </div>
    );
  }

  if (message.role === 'agent') {
    return (
      <div className="animate-fade-up">
        <div className="flex items-center gap-2">
          <span className="grid h-5 w-5 shrink-0 place-items-center rounded-md bg-coral-500 text-canvas">
            <Headset className="h-3 w-3" strokeWidth={2.2} />
          </span>
          <span className="text-[12.5px] font-semibold text-ink">人工客服</span>
          <time className="font-mono text-[10px] text-ink-300">{formatTime(message.created_at)}</time>
        </div>
        <div className="mt-2 pl-7">
          <div className="whitespace-pre-wrap break-words rounded-2xl rounded-tl-md border border-coral-200 bg-coral-50 px-4 py-3 text-[14px] leading-[1.8] text-ink-800">
            {message.content}
          </div>
        </div>
      </div>
    );
  }

  if (message.handoff) {
    return (
      <div className="animate-fade-up">
        <div className="flex items-center gap-2">
          <AssistantMark />
          <span className="text-[12.5px] font-semibold text-ink">{SERVICE_PROFILE.assistant_name}</span>
          <time className="font-mono text-[10px] text-ink-300">{formatTime(message.created_at)}</time>
        </div>
        <div className="mt-2 pl-7">
          <div className="rounded-2xl rounded-tl-md border border-coral-200 bg-coral-50 p-4">
            <div className="flex flex-wrap items-center gap-2.5">
              <span className="grid h-6 w-6 place-items-center rounded-lg bg-paper text-coral-500">
                <UserRoundCheck className="h-3.5 w-3.5" strokeWidth={2} />
              </span>
              <p className="min-w-0 flex-1 text-[13px] font-semibold text-ink">已为你转接人工客服</p>
              <span className="inline-flex items-center gap-1.5 rounded-full border border-coral-200 bg-paper px-2.5 py-1 text-[10.5px] font-medium text-coral-600">
                <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-coral-500" />
                人工队列
              </span>
            </div>
            <p className="mt-3 whitespace-pre-wrap text-[13.5px] leading-[1.8] text-ink-700">{message.content}</p>
          </div>
        </div>
      </div>
    );
  }

  const refs = message.retrieval || [];
  return (
    <div className="animate-fade-up">
      <div className="flex items-center gap-2">
        <AssistantMark />
        <span className="text-[12.5px] font-semibold text-ink">{SERVICE_PROFILE.assistant_name}</span>
        <time className="font-mono text-[10px] text-ink-300">{formatTime(message.created_at)}</time>
      </div>
      <div className="mt-2 pl-7">
        <RichText content={message.content} />
        {refs.length > 0 && <RefCard refs={refs} />}
      </div>
    </div>
  );
}

export function ChatPage() {
  const quickPrompts = SERVICE_PROFILE.quick_questions.map((q) => ({ label: q, text: q }));
  const { user, openAuth, modalMode } = useAuth();
  const { refresh, setBusy } = useConversations();
  const toast = useToast();
  const [searchParams, setSearchParams] = useSearchParams();
  const convParam = searchParams.get('c');
  // Asking questions requires a signed-in customer account; anonymous visitors
  // can read the welcome screen and are prompted to log in / register on their
  // first prompt or send attempt.
  const canChat = !!user && !user.is_guest;

  const [convId, setConvId] = useState<string | null>(convParam);
  const [detail, setDetail] = useState<ConversationDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  // Outbox holds messages the customer has submitted but the server has not yet
  // acknowledged. They render immediately and are delivered strictly in order,
  // so typing never blocks while the assistant (or an agent) is replying.
  const [outbox, setOutbox] = useState<OutboxItem[]>([]);
  const [stage, setStage] = useState<string | null>(null);
  // Text streamed token-by-token for the AI reply currently being generated.
  const [streamText, setStreamText] = useState('');
  const [sending, setSending] = useState(false);
  const [draft, setDraft] = useState('');
  const [quickOpen, setQuickOpen] = useState(false);

  const sendingRef = useRef(false);
  const drainingRef = useRef(false);
  const outboxRef = useRef<OutboxItem[]>([]);
  const convIdRef = useRef<string | null>(convParam);
  const pendingRefreshRef = useRef(false);
  const refreshBusyRef = useRef(false);
  const refreshQueuedRef = useRef(false);
  const tempSeqRef = useRef(0);
  // Set when drainOutbox creates a conversation internally so the [convId]
  // effect does not treat it as a user navigation and wipe the draft.
  const internalSwitchRef = useRef(false);
  const endRef = useRef<HTMLDivElement>(null);
  const taRef = useRef<HTMLTextAreaElement>(null);
  // Content the visitor tried to send before signing in (typed message or a
  // sample question). Delivered automatically once login / registration succeeds.
  const pendingSendRef = useRef<string | null>(null);

  const setSendingState = (v: boolean) => {
    sendingRef.current = v;
    setSending(v);
    setBusy(v);
  };

  // Keep selected conversation in sync with the URL (?c=id), supporting back/forward.
  useEffect(() => {
    setConvId(convParam);
  }, [convParam]);

  useEffect(() => {
    convIdRef.current = convId;
    if (internalSwitchRef.current) {
      internalSwitchRef.current = false;
      return;
    }
    setDraft('');
    setQuickOpen(false);
    setStage(null);
    setStreamText('');
  }, [convId]);

  // Coalesced re-fetch triggered by realtime events. Never regresses to an
  // older snapshot that is missing messages already on screen.
  const refreshDetail = useCallback(async (id: string) => {
    if (refreshBusyRef.current) {
      refreshQueuedRef.current = true;
      return;
    }
    refreshBusyRef.current = true;
    try {
      do {
        refreshQueuedRef.current = false;
        try {
          const { conversation } = await conversationApi.getConversation(id);
          if (convIdRef.current === id) {
            setDetail((prev) => {
              if (!prev || prev.id !== id) return prev;
              if (conversation.messages.length < prev.messages.length) return prev;
              return conversation;
            });
          }
        } catch {
          // Transient failure: the next event or the safety-net poll retries.
        }
      } while (refreshQueuedRef.current && convIdRef.current === id);
    } finally {
      refreshBusyRef.current = false;
    }
  }, []);

  // Load the selected conversation.
  useEffect(() => {
    if (!convId) {
      setDetail(null);
      setDetailLoading(false);
      return;
    }
    if (sendingRef.current) return;
    let cancelled = false;
    setDetailLoading(true);
    conversationApi
      .getConversation(convId)
      .then(({ conversation }) => {
        if (!cancelled) setDetail(conversation);
      })
      .catch((err) => {
        if (cancelled) return;
        toast.error(err instanceof ApiError ? err.message : '加载会话失败');
        setDetail(null);
        setConvId(null);
        setSearchParams(
          (prev) => {
            const next = new URLSearchParams(prev);
            next.delete('c');
            return next;
          },
          { replace: true },
        );
      })
      .finally(() => {
        if (!cancelled) setDetailLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [convId, setSearchParams, toast]);

  // Server-sent events: agent replies, handoff status changes and AI pipeline
  // stages arrive instantly instead of on a 2.5s poll tick.
  const live = useRealtime(convId ? `/api/conversations/${convId}/events` : null, (ev) => {
    if (ev.type === 'stage') {
      setStage(ev.stage || null);
      return;
    }
    if (ev.type === 'delta') {
      if (ev.delta) setStreamText((prev) => prev + ev.delta);
      return;
    }
    const id = ev.conversation_id || convIdRef.current;
    if (!id) return;
    if (ev.type === 'ready' || ev.type === 'message' || ev.type === 'conversation') {
      if (drainingRef.current) {
        // Our own send is in flight and will apply the authoritative snapshot.
        pendingRefreshRef.current = true;
        return;
      }
      void refreshDetail(id);
      if (ev.type === 'conversation' || ev.role === 'agent') void refresh(true);
    }
  });

  // Safety-net polling: fast fallback when the stream is down, slow heartbeat
  // when realtime delivery is healthy.
  const status = detail?.status;
  useEffect(() => {
    if (!convId || (status !== 'handoff_pending' && status !== 'human')) return;
    const interval = live ? 15000 : 2500;
    const timer = window.setInterval(async () => {
      if (sendingRef.current || convIdRef.current !== convId) return;
      try {
        const { conversation } = await conversationApi.getConversation(convId);
        if (convIdRef.current !== convId) return;
        setDetail((prev) => {
          if (!prev || prev.id !== convId) return prev;
          if (conversation.messages.length < prev.messages.length) return prev;
          return conversation;
        });
        if (conversation.status === 'resolved') void refresh(true);
      } catch {
        // Silent polling failure; the next tick retries.
      }
    }, interval);
    return () => window.clearInterval(timer);
  }, [convId, status, live, refresh]);

  // Messages rendered in the thread = acknowledged server history + local outbox.
  const pendingMessages: Message[] = outbox.map((item) => ({
    id: item.id,
    conversation_id: detail?.id || convId || '',
    role: 'user',
    content: item.content,
    retrieval: [],
    handoff: false,
    latency_ms: 0,
    created_at: item.created_at,
    _pending: true,
  }));
  const messages = outbox.length > 0 ? [...(detail?.messages ?? []), ...pendingMessages] : detail?.messages ?? [];
  const messageCount = messages.length;

  // Auto scroll to the newest message.
  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
  }, [messageCount, sending, convId]);

  // Keep the streaming answer in view as tokens arrive (instant, not smooth).
  useEffect(() => {
    if (streamText) endRef.current?.scrollIntoView({ block: 'end' });
  }, [streamText]);

  // Auto-grow textarea.
  useEffect(() => {
    const el = taRef.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  }, [draft]);

  // Delivers queued messages strictly in order. Each response is the
  // authoritative conversation snapshot; remaining queued items stay rendered
  // on top of it until they are acknowledged too.
  async function drainOutbox() {
    if (drainingRef.current || sendingRef.current) return;
    drainingRef.current = true;
    setSendingState(true);
    let failed = false;
    try {
      while (outboxRef.current.length > 0) {
        const item = outboxRef.current[0];
        let targetId = convIdRef.current;
        let createdNew = false;
        try {
          if (!targetId) {
            const { conversation } = await conversationApi.createConversation();
            targetId = conversation.id;
            createdNew = true;
            convIdRef.current = targetId;
            internalSwitchRef.current = true;
            setConvId(targetId);
            setSearchParams({ c: targetId }, { replace: true });
            setDetail({ ...conversation, messages: [], rating: null, ticket: null });
          }
          setStage(null);
          setStreamText('');
          const res = await conversationApi.sendMessage(targetId, item.content);
          outboxRef.current = outboxRef.current.filter((o) => o.id !== item.id);
          setOutbox(outboxRef.current);
          setStreamText('');
          setDetail(res.conversation);
          if (res.handoff && res.conversation.status === 'handoff_pending') {
            toast.info('已为你转接人工客服，完整对话上下文已同步');
          }
          void refresh(true);
        } catch (err) {
          failed = true;
          outboxRef.current = outboxRef.current.filter((o) => o.id !== item.id);
          const rest = outboxRef.current;
          outboxRef.current = [];
          setOutbox([]);
          const restore = [item.content, ...rest.map((o) => o.content)];
          setDraft((cur) => [...restore, cur].filter((s) => s.trim()).join('\n'));
          if (createdNew) {
            setDetail(null);
            internalSwitchRef.current = true;
            setConvId(null);
            convIdRef.current = null;
            setSearchParams({}, { replace: true });
          }
          toast.error(err instanceof ApiError ? err.message : '发送失败，请稍后重试');
          if (!createdNew) void refresh(true);
          break;
        }
      }
    } finally {
      drainingRef.current = false;
      setSendingState(false);
      setStage(null);
      setStreamText('');
      if (pendingRefreshRef.current) {
        pendingRefreshRef.current = false;
        if (!failed && convIdRef.current) void refreshDetail(convIdRef.current);
      }
    }
  }

  function sendContent(raw: string) {
    const content = raw.trim();
    if (!content) return;
    if (!canChat) {
      pendingSendRef.current = content;
      openAuth('login');
      return;
    }
    if (content.length > 2000) {
      toast.warning('单条消息不能超过 2000 个字符');
      return;
    }
    const item: OutboxItem = {
      id: `temp-${Date.now()}-${++tempSeqRef.current}`,
      content,
      created_at: new Date().toISOString(),
    };
    outboxRef.current = [...outboxRef.current, item];
    setOutbox(outboxRef.current);
    setDraft('');
    // Keep focus in the composer so the next message can be typed while waiting.
    taRef.current?.focus();
    void drainOutbox();
  }

  // Resume the interrupted send once the visitor has signed in; drop it if the
  // auth modal was dismissed without signing in.
  useEffect(() => {
    if (canChat) {
      const pending = pendingSendRef.current;
      if (pending) {
        pendingSendRef.current = null;
        sendContent(pending);
      }
      return;
    }
    if (modalMode === null && pendingSendRef.current) {
      pendingSendRef.current = null;
    }
  }, [canChat, modalMode]);

  async function handleRate(score: number, comment: string): Promise<boolean> {
    if (!detail) return false;
    try {
      const { conversation } = await conversationApi.rateConversation(detail.id, score, comment);
      setDetail(conversation);
      toast.success('感谢你的评价，已记录到满意度统计');
      void refresh(true);
      return true;
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '提交评价失败');
      return false;
    }
  }

  async function handleHandoff() {
    if (!detail || sending) return;
    setSendingState(true);
    try {
      const res = await conversationApi.requestHandoff(detail.id);
      setDetail(res.conversation);
      toast.info('正在为你转接人工客服');
      void refresh(true);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '转接人工失败');
    } finally {
      setSendingState(false);
      if (outboxRef.current.length > 0) void drainOutbox();
    }
  }

  async function handleResolve() {
    if (!detail || sending) return;
    setSendingState(true);
    try {
      const { conversation } = await conversationApi.resolveConversation(detail.id);
      setDetail(conversation);
      toast.success('会话已结束，欢迎为本次服务评分');
      void refresh(true);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '结束会话失败');
    } finally {
      setSendingState(false);
      if (outboxRef.current.length > 0) void drainOutbox();
    }
  }

  function handleKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      sendContent(draft);
    }
  }

  const hasServiceReply = !!detail?.messages.some((m) => (m.role === 'assistant' && !m.handoff) || m.role === 'agent');
  const canRate = !!detail && hasServiceReply && detail.status !== 'handoff_pending' && detail.status !== 'human';
  const isHumanMode = detail?.status === 'handoff_pending' || detail?.status === 'human';

  const placeholder = !detail
    ? SERVICE_PROFILE.placeholder
    : detail.status === 'handoff_pending'
        ? '人工客服接入中，你可以继续留言…'
      : detail.status === 'human'
        ? '回复人工客服…'
        : '继续追问…';

  const thinkingLabel = isHumanMode
    ? '正在发送给人工客服…'
    : stage && STAGE_LABEL[stage]
      ? STAGE_LABEL[stage]
      : '正在思考…';

  return (
    <div className="flex h-full min-h-0">
      <section className="flex min-w-0 flex-1 flex-col">
        {/* Scroll region: thread or welcome */}
        {detailLoading && !detail ? (
          <div className="min-h-0 flex-1 overflow-hidden px-4 py-6 sm:px-7">
            <div className="mx-auto max-w-[780px] space-y-7">
              <div className="skeleton h-6 w-1/2 rounded-lg" />
              <div className="ml-auto h-11 w-2/3 max-w-sm rounded-[20px] skeleton" />
              <div className="space-y-2.5">
                <div className="skeleton h-4 w-3/4 rounded" />
                <div className="skeleton h-4 w-full rounded" />
                <div className="skeleton h-4 w-5/6 rounded" />
              </div>
            </div>
          </div>
        ) : !detail && messageCount === 0 ? (
          <div className="min-h-0 flex-1 overflow-y-auto scrollbar-thin">
            <WelcomeScreen onPrompt={sendContent} disabled={false} />
          </div>
        ) : (
          <div className="min-h-0 flex-1 overflow-y-auto scrollbar-thin">
            <div className="mx-auto w-full max-w-[780px] px-4 pb-6 pt-1 sm:px-7">
              {detail && (
                <header className="flex items-start justify-between gap-3 border-b border-sand-200 pb-4">
                  <h1 className="min-w-0 text-[20px] font-bold leading-[1.35] tracking-[-0.02em] text-ink sm:text-[23px]">
                    {detail.title}
                  </h1>
                  {detail.status === 'active' && (
                    <div className="flex shrink-0 items-center gap-1.5">
                      <button
                        type="button"
                        onClick={handleHandoff}
                        disabled={sending}
                        className="inline-flex h-8 items-center gap-1.5 whitespace-nowrap rounded-full border border-sand-300 bg-paper px-3 text-[12px] font-medium text-ink transition hover:border-ink-300 disabled:opacity-50"
                      >
                        <Headset className="h-3.5 w-3.5" strokeWidth={2} />
                        转人工
                      </button>
                      <button
                        type="button"
                        onClick={handleResolve}
                        disabled={sending}
                        className="grid h-8 w-8 shrink-0 place-items-center rounded-full border border-sand-300 bg-paper text-ink-400 transition hover:border-ink-300 hover:text-ink disabled:opacity-50"
                        title="结束会话"
                        aria-label="结束会话"
                      >
                        <CircleCheck className="h-4 w-4" strokeWidth={2} />
                      </button>
                    </div>
                  )}
                </header>
              )}

              <div className="space-y-6 pt-5">
                {messages.map((m) => (
                  <MessageItem key={m.id} message={m} />
                ))}

                {sending && !isHumanMode && streamText && (
                  <div className="animate-fade-in">
                    <div className="flex items-center gap-2">
                      <AssistantMark />
                      <span className="text-[12.5px] font-semibold text-ink">{SERVICE_PROFILE.assistant_name}</span>
                      <span className="font-mono text-[10px] text-brand-600">生成中…</span>
                    </div>
                    <div className="mt-2 pl-7">
                      <RichText content={streamText} />
                      <span className="ml-0.5 inline-block h-4 w-[3px] animate-pulse rounded-full bg-brand-500 align-middle" aria-hidden="true" />
                    </div>
                  </div>
                )}

                {sending && (isHumanMode || !streamText) && (
                  <div className="flex animate-fade-in items-center gap-2">
                    <AssistantMark />
                    <span className="text-[12.5px] font-semibold text-ink">{SERVICE_PROFILE.assistant_name}</span>
                    <span className="ml-1 flex items-center gap-1">
                      <span className="typing-dot h-1.5 w-1.5 rounded-full bg-ink-400" />
                      <span className="typing-dot h-1.5 w-1.5 rounded-full bg-ink-400" />
                      <span className="typing-dot h-1.5 w-1.5 rounded-full bg-ink-400" />
                    </span>
                    <span className="text-[12px] text-ink-400">{thinkingLabel}</span>
                  </div>
                )}

                {canRate && (
                  <div className="pt-1">
                    <RatingCard detail={detail} onSubmit={handleRate} />
                  </div>
                )}

                {detail && detail.status === 'resolved' && !hasServiceReply && (
                  <div className="flex justify-center">
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-sand-100 px-3 py-1.5 text-[11px] font-medium text-ink-400">
                      <ShieldCheck className="h-3.5 w-3.5" />
                      会话已结束
                    </span>
                  </div>
                )}
                <div ref={endRef} className="h-1" />
              </div>
            </div>
          </div>
        )}

        {/* Composer */}
        <footer className="shrink-0 px-3 pb-3 sm:px-6 sm:pb-4">
          <div className="mx-auto w-full max-w-[780px]">
            {detail && isHumanMode && (
              <div
                className={`mb-2.5 flex items-center gap-2 rounded-xl border px-3 py-2 text-[11.5px] font-medium ${
                  detail.status === 'handoff_pending'
                    ? 'border-coral-200 bg-coral-50 text-coral-600'
                    : 'border-info-200 bg-info-50 text-info-600'
                }`}
              >
                <span className={`h-1.5 w-1.5 shrink-0 rounded-full ${detail.status === 'handoff_pending' ? 'animate-pulse bg-coral-500' : 'bg-info-500'}`} />
                <span className="min-w-0 truncate">
                  {detail.status === 'handoff_pending'
                    ? '正在为你转接人工客服'
                    : `人工客服${detail.ticket?.assigned_name ? ` ${detail.ticket.assigned_name} ` : ''}已接入`}
                </span>
              </div>
            )}

            {quickOpen && (
              <div className="mb-2 flex flex-wrap gap-1.5 px-1">
                {quickPrompts.map((q) => (
                  <button
                    key={q.label}
                    type="button"
                    onClick={() => {
                      setQuickOpen(false);
                      sendContent(q.text);
                    }}
                    className="rounded-full border border-sand-200 bg-paper px-3 py-1.5 text-[12px] text-ink-600 transition hover:border-sand-300 hover:text-ink"
                  >
                    {q.label}
                  </button>
                ))}
              </div>
            )}

            <div className="composer-box px-4 pb-2.5 pt-3">
              <textarea
                ref={taRef}
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                onKeyDown={handleKeyDown}
                rows={1}
                maxLength={2000}
                disabled={detailLoading}
                placeholder={placeholder}
                className="max-h-[160px] min-h-[26px] w-full resize-none bg-transparent text-[14.5px] leading-[1.7] text-ink outline-none placeholder:text-ink-300 disabled:opacity-60"
                aria-label="输入消息"
              />
              <div className="mt-1.5 flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setQuickOpen((v) => !v)}
                  aria-label="快捷提问"
                  aria-expanded={quickOpen}
                  className="grid h-7 w-7 shrink-0 place-items-center rounded-full border border-sand-300 text-ink-500 transition hover:border-ink-300 hover:text-ink"
                >
                  <Plus className={`h-3.5 w-3.5 transition-transform ${quickOpen ? 'rotate-45' : ''}`} strokeWidth={2.2} />
                </button>
                <button
                  type="button"
                  onClick={() => sendContent(draft)}
                  disabled={!draft.trim() || detailLoading}
                  className="ml-auto grid h-9 w-9 shrink-0 place-items-center rounded-full bg-ink text-canvas transition hover:opacity-90 active:scale-95 disabled:bg-sand-200 disabled:text-ink-300"
                  aria-label="发送消息"
                >
                  <ArrowUp className="h-4 w-4" strokeWidth={2.4} />
                </button>
              </div>
            </div>
            <p className="mt-2 px-2 text-center text-[10.5px] text-ink-300">
              内容由 AI 生成，仅供参考
            </p>
          </div>
        </footer>
      </section>
    </div>
  );
}
