import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { ArrowUp, CornerDownRight, Headset, RotateCw } from 'lucide-react';
import { request, ApiError } from '../../shared/http';
import type { ChatResult, ConversationDetail, Message, RetrievalRef } from '../conversation/types';

interface SessionInfo {
  token: string;
  greeting: string;
  widget_name: string;
}

function auth(token: string): Record<string, string> {
  return { Authorization: `Bearer ${token}` };
}

function RefLine({ refs }: { refs: RetrievalRef[] }) {
  if (!refs.length) return null;
  return (
    <div className="mt-2 space-y-1">
      {refs.slice(0, 3).map((r, i) => (
        <div key={`${r.faq_id}-${i}`} className="rounded-lg border border-sand-200 bg-paper px-2.5 py-1.5 text-[10.5px] leading-relaxed text-ink-500">
          <div className="flex items-center gap-1.5 font-medium">
            <CornerDownRight className="h-3 w-3 shrink-0 text-ink-300" />
            <span className="min-w-0 flex-1">{r.question}</span>
            {r.version ? <span className="font-mono text-ink-300">v{r.version}</span> : null}
          </div>
          {r.source_title && (
            <p className="mt-1 pl-[18px] text-[10px] text-ink-400">
              来源：{r.source_title}
              {r.chunk_id ? ` · 分块 ${r.chunk_id.slice(0, 8)}` : ''}
            </p>
          )}
          {r.answer_excerpt && <p className="mt-1 pl-[18px] text-ink-400">{r.answer_excerpt}</p>}
        </div>
      ))}
    </div>
  );
}

function Bubble({ message }: { message: Message }) {
  if (message.role === 'system') {
    return <p className="py-1 text-center text-[10.5px] leading-relaxed text-ink-400">{message.content}</p>;
  }
  const mine = message.role === 'user';
  const agent = message.role === 'agent';
  return (
    <div className={`flex ${mine ? 'justify-end' : 'justify-start'}`}>
      <div className={`max-w-[88%] rounded-2xl px-3 py-2 text-[12.5px] leading-relaxed ${
        mine ? 'rounded-br-md bg-ink text-canvas' : agent ? 'rounded-bl-md border border-coral-200 bg-coral-50 text-ink' : 'rounded-bl-md border border-sand-200 bg-paper text-ink'
      }`}>
        {agent && <p className="mb-1 text-[10px] font-semibold text-coral-600">人工客服</p>}
        <p className="whitespace-pre-wrap break-words">{message.content}</p>
        {!mine && <RefLine refs={message.retrieval || []} />}
      </div>
    </div>
  );
}

export function EmbedChatPage() {
  const [token, setToken] = useState('');
  const [greeting, setGreeting] = useState('您好，请问有什么可以帮您？');
  const [widgetName, setWidgetName] = useState('在线咨询');
  const [conversationId, setConversationId] = useState('');
  const [status, setStatus] = useState('');
  const [messages, setMessages] = useState<Message[]>([]);
  const [content, setContent] = useState('');
  const [booting, setBooting] = useState(true);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState('');
  const listRef = useRef<HTMLDivElement>(null);
  const params = new URLSearchParams(window.location.search);
  const key = params.get('key') || '';
  const parentOrigin = params.get('origin') || (document.referrer ? (() => { try { return new URL(document.referrer).origin; } catch { return ''; } })() : '');

  useEffect(() => {
    let cancelled = false;
    (async () => {
      if (!key) {
        setError('缺少组件 key，无法启动会话');
        setBooting(false);
        return;
      }
      try {
        const saved = sessionStorage.getItem(`aster_embed_${key}`);
        if (saved) {
          try {
            const existing = await request<{ items: { id: string }[] }>('/embed/conversations', { headers: auth(saved) });
            if (existing.items?.length) {
              const detail = await request<{ conversation: ConversationDetail }>(`/embed/conversations/${existing.items[0].id}`, { headers: auth(saved) });
              if (!cancelled) {
                setToken(saved);
                setConversationId(detail.conversation.id);
                setStatus(detail.conversation.status);
                setMessages(detail.conversation.messages || []);
              }
              return;
            }
          } catch {
            sessionStorage.removeItem(`aster_embed_${key}`);
          }
        }
        const session = await request<SessionInfo>('/embed/session', {
          method: 'POST',
          body: JSON.stringify({ key, origin: parentOrigin, visitor_name: '访客' }),
        });
        if (cancelled) return;
        sessionStorage.setItem(`aster_embed_${key}`, session.token);
        setToken(session.token);
        setGreeting(session.greeting || '您好，请问有什么可以帮您？');
        setWidgetName(session.widget_name || '在线咨询');
      } catch (err) {
        if (!cancelled) setError(err instanceof ApiError ? err.message : '无法连接在线客服，请稍后重试');
      } finally {
        if (!cancelled) setBooting(false);
      }
    })();
    return () => { cancelled = true; };
  }, [key, parentOrigin]);

  useEffect(() => {
    listRef.current?.scrollTo({ top: listRef.current.scrollHeight, behavior: 'smooth' });
  }, [messages, sending]);

  useEffect(() => {
    if (!token || !conversationId || (status !== 'handoff_pending' && status !== 'human')) return;
    const timer = window.setInterval(async () => {
      try {
        const detail = await request<{ conversation: ConversationDetail }>(`/embed/conversations/${conversationId}`, { headers: auth(token) });
        setMessages(detail.conversation.messages || []);
        setStatus(detail.conversation.status);
      } catch {
        // A transient poll failure is harmless; the next tick retries.
      }
    }, 3000);
    return () => window.clearInterval(timer);
  }, [token, conversationId, status]);

  async function send() {
    const draft = content.trim();
    if (!draft || !token || sending) return;
    setContent('');
    setSending(true);
    setError('');
    try {
      let convID = conversationId;
      if (!convID) {
        const created = await request<{ conversation: { id: string } }>('/embed/conversations', { method: 'POST', headers: auth(token) });
        convID = created.conversation.id;
        setConversationId(convID);
      }
      const res = await request<ChatResult>(`/embed/conversations/${convID}/messages`, {
        method: 'POST',
        headers: auth(token),
        body: JSON.stringify({ content: draft }),
      });
      setMessages(res.conversation.messages || []);
      setStatus(res.conversation.status);
    } catch (err) {
      setContent(draft);
      setError(err instanceof ApiError ? err.message : '发送失败，请稍后重试');
      if (err instanceof ApiError && err.status === 401) {
        sessionStorage.removeItem(`aster_embed_${key}`);
        setToken('');
      }
    } finally {
      setSending(false);
    }
  }

  async function requestHuman() {
    if (!token || !conversationId || sending) return;
    try {
      const res = await request<ChatResult>(`/embed/conversations/${conversationId}/handoff`, { method: 'POST', headers: auth(token) });
      setMessages(res.conversation.messages || []);
      setStatus(res.conversation.status);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '暂时无法转接人工');
    }
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      send();
    }
  }

  const waiting = status === 'handoff_pending' || status === 'human';

  return (
    <div className="flex h-dvh min-h-[420px] flex-col bg-canvas font-sans text-ink">
      <header className="flex items-center gap-2.5 border-b border-sand-200 bg-paper px-4 py-3">
        <span className="grid h-8 w-8 place-items-center rounded-xl bg-ink text-[11px] font-bold text-canvas">A</span>
        <div className="min-w-0">
          <p className="truncate text-[13px] font-semibold">{widgetName}</p>
          <p className="flex items-center gap-1.5 text-[10px] text-ink-400">
            <span className={`h-1.5 w-1.5 rounded-full ${waiting ? 'bg-coral-500' : 'bg-brand-500'}`} />
            {status === 'human' ? '人工客服服务中' : status === 'handoff_pending' ? '正在等待人工客服' : '智能助手在线'}
          </p>
        </div>
      </header>

      <div ref={listRef} className="flex-1 space-y-3 overflow-y-auto px-4 py-4">
        {booting ? (
          <p className="py-12 text-center text-[12px] text-ink-400">正在连接客服…</p>
        ) : error && !token ? (
          <div className="mx-auto mt-10 max-w-[260px] text-center">
            <Headset className="mx-auto h-6 w-6 text-ink-300" />
            <p className="mt-3 text-[12.5px] leading-relaxed text-ink-500">{error}</p>
            <button type="button" className="btn-outline btn-sm mt-4" onClick={() => window.location.reload()}><RotateCw className="h-3.5 w-3.5" />重试</button>
          </div>
        ) : messages.length === 0 ? (
          <div className="ml-1 max-w-[92%] rounded-2xl rounded-bl-md border border-sand-200 bg-paper px-3 py-2 text-[12.5px] leading-relaxed">{greeting}</div>
        ) : (
          messages.map((m) => <Bubble key={m.id} message={m} />)
        )}
        {sending && <p className="text-[11px] text-ink-400">智能助手正在思考…</p>}
        {waiting && <p className="rounded-xl border border-coral-200 bg-coral-50 px-3 py-2 text-[11px] leading-relaxed text-coral-700">已转入人工队列，页面会自动刷新客服回复，请稍候。</p>}
      </div>

      {token && (
        <div className="border-t border-sand-200 bg-paper p-3">
          {status === 'active' && messages.length > 0 && (
            <button type="button" className="mb-2 text-[10.5px] font-medium text-ink-400 hover:text-ink" onClick={requestHuman}>转接人工客服</button>
          )}
          {error && <p className="mb-2 text-[10.5px] text-coral-600">{error}</p>}
          <div className="flex items-end gap-2 rounded-2xl border border-sand-200 bg-canvas px-3 py-2 focus-within:border-ink/30">
            <textarea
              rows={1}
              value={content}
              onChange={(e) => setContent(e.target.value)}
              onKeyDown={onKeyDown}
              maxLength={2000}
              placeholder="请输入您的问题…"
              aria-label="输入问题"
              className="max-h-24 min-h-[24px] flex-1 resize-none bg-transparent text-[12.5px] leading-relaxed outline-none placeholder:text-ink-300"
            />
            <button type="button" onClick={send} disabled={!content.trim() || sending} aria-label="发送" className="grid h-7 w-7 shrink-0 place-items-center rounded-full bg-ink text-canvas disabled:opacity-30">
              <ArrowUp className="h-3.5 w-3.5" />
            </button>
          </div>
          <p className="mt-2 text-center text-[9.5px] text-ink-300">由 Aster AI Helpdesk 提供支持</p>
        </div>
      )}
    </div>
  );
}
