import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowRight,
  History,
  LogIn,
  MessageSquareText,
  Plus,
  RefreshCw,
  Search,
  X,
  type LucideIcon,
} from 'lucide-react';
import { conversationApi, ApiError } from './api';
import type { ConversationStatus, ConversationSummary } from './types';
import { clampText, relativeTime } from '../../shared/lib/format';
import { INTENT_META, STATUS_LIST, STATUS_META } from './meta';
import { useAuth } from '../auth';
import { StatusBadge } from './components/Badges';
import { StarRating } from '../../shared/ui/StarRating';
import { Spinner } from '../../shared/ui/Modal';

function EmptyBlock({ icon: Icon, title, action }: { icon: LucideIcon; title: string; action: ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center px-6 py-16 text-center">
      <span className="grid h-11 w-11 place-items-center rounded-xl border border-sand-200 bg-sand-50 text-ink-400">
        <Icon className="h-[18px] w-[18px]" strokeWidth={1.8} />
      </span>
      <h3 className="mt-4 text-[14px] font-semibold text-ink">{title}</h3>
      <div className="mt-5">{action}</div>
    </div>
  );
}

function ErrorBlock({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="flex flex-col items-center justify-center px-6 py-14 text-center">
      <span className="grid h-10 w-10 place-items-center rounded-xl border border-coral-200 bg-coral-50 text-coral-500">
        <AlertTriangle className="h-[18px] w-[18px]" strokeWidth={1.9} />
      </span>
      <p className="mt-3.5 text-[13px] font-medium text-ink">{message}</p>
      <button type="button" onClick={onRetry} className="btn-outline btn-sm mt-4">
        <RefreshCw className="h-3.5 w-3.5" />
        重新加载
      </button>
    </div>
  );
}

export function HistoryPage() {
  const navigate = useNavigate();
  const { user, loading: authLoading, authVersion, openAuth } = useAuth();

  const [items, setItems] = useState<ConversationSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState<'all' | ConversationStatus>('all');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await conversationApi.listConversations(100, 0);
      setItems(res.items || []);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '加载历史对话失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (authLoading) return;
    if (!user) {
      setItems([]);
      setError('');
      setLoading(false);
      return;
    }
    load();
  }, [authLoading, authVersion, user, load]);

  const filtered = useMemo(() => {
    const kw = search.trim().toLowerCase();
    return items.filter((c) => {
      if (statusFilter !== 'all' && c.status !== statusFilter) return false;
      if (!kw) return true;
      return (
        c.title.toLowerCase().includes(kw) ||
        (c.last_message || '').toLowerCase().includes(kw) ||
        INTENT_META[c.intent]?.label.includes(kw)
      );
    });
  }, [items, search, statusFilter]);

  return (
    <div className="mx-auto w-full max-w-[1000px] px-4 pb-16 pt-3 sm:px-7">
      <div className="flex items-center justify-between gap-4">
        <h1 className="min-w-0 text-[24px] font-bold leading-tight tracking-[-0.02em] text-ink sm:text-[28px]">我的对话</h1>
        {user && (
          <button type="button" onClick={() => navigate('/')} className="btn-primary shrink-0 px-4 py-2.5">
            <Plus className="h-4 w-4" strokeWidth={2.2} />
            发起新咨询
          </button>
        )}
      </div>

      {user && items.length > 0 && (
        <div className="mt-5 flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <div className="no-scrollbar -mx-1 flex items-center gap-1 overflow-x-auto px-1 pb-1">
            <button
              type="button"
              onClick={() => setStatusFilter('all')}
              className={`shrink-0 rounded-full px-3.5 py-1.5 text-[12px] font-medium transition ${
                statusFilter === 'all' ? 'bg-ink text-canvas' : 'text-ink-500 hover:bg-ink/[0.05] hover:text-ink'
              }`}
            >
              全部
            </button>
            {STATUS_LIST.map((s) => {
              const meta = STATUS_META[s];
              const active = statusFilter === s;
              return (
                <button
                  key={s}
                  type="button"
                  onClick={() => setStatusFilter(s)}
                  className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-3.5 py-1.5 text-[12px] font-medium transition ${
                    active ? 'bg-ink text-canvas' : 'text-ink-500 hover:bg-ink/[0.05] hover:text-ink'
                  }`}
                >
                  <span className={`h-1.5 w-1.5 rounded-full ${meta.dot}`} />
                  {meta.label}
                </button>
              );
            })}
          </div>
          <div className="relative w-full lg:w-[260px]">
            <Search className="pointer-events-none absolute left-3.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-ink-300" />
            <input
              className="input rounded-full py-2 pl-9 pr-9 text-[12.5px]"
              placeholder="搜索标题或消息内容…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              aria-label="搜索我的对话"
            />
            {search && (
              <button
                type="button"
                onClick={() => setSearch('')}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-lg p-1.5 text-ink-300 transition hover:bg-sand-100 hover:text-ink"
                aria-label="清空搜索"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        </div>
      )}

      <div className="mt-4">
        {!authLoading && !user ? (
          <div className="card">
            <EmptyBlock
              icon={LogIn}
              title="登录后查看对话记录"
              action={
                <button type="button" onClick={() => openAuth('login')} className="btn-primary px-4 py-2.5">
                  <LogIn className="h-4 w-4" />
                  登录 / 注册
                </button>
              }
            />
          </div>
        ) : loading && items.length === 0 ? (
          <div className="space-y-2.5">
            {[0, 1, 2].map((i) => (
              <div key={i} className="card flex items-center gap-4 p-4 sm:p-5">
                <div className="flex-1 space-y-2.5">
                  <div className="skeleton h-3.5 w-1/3 rounded" />
                  <div className="skeleton h-3 w-2/3 rounded" />
                </div>
              </div>
            ))}
          </div>
        ) : error && items.length === 0 ? (
          <div className="card">
            <ErrorBlock message={error} onRetry={load} />
          </div>
        ) : items.length === 0 ? (
          <div className="card">
            <EmptyBlock
              icon={History}
              title="还没有对话记录"
              action={
                <button type="button" onClick={() => navigate('/')} className="btn-primary px-4 py-2.5">
                  <MessageSquareText className="h-4 w-4" />
                  开始第一次咨询
                </button>
              }
            />
          </div>
        ) : filtered.length === 0 ? (
          <div className="card">
            <EmptyBlock
              icon={Search}
              title="没有找到匹配的对话"
              action={
                <button
                  type="button"
                  onClick={() => {
                    setSearch('');
                    setStatusFilter('all');
                  }}
                  className="btn-outline btn-sm"
                >
                  清空筛选条件
                </button>
              }
            />
          </div>
        ) : (
          <div className="space-y-2.5">
            {filtered.map((c) => (
              <button
                key={c.id}
                type="button"
                onClick={() => navigate(`/?c=${c.id}`)}
                className="card group flex w-full items-center gap-4 p-4 text-left transition-all duration-200 hover:-translate-y-0.5 hover:border-sand-300 hover:shadow-lift sm:p-5"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5">
                    <h3 className="min-w-0 truncate text-[14px] font-semibold tracking-[-0.01em] text-ink">{c.title}</h3>
                    <StatusBadge status={c.status} size="sm" />
                  </div>
                  <p className="mt-1.5 line-clamp-2 text-[12.5px] leading-relaxed text-ink-400">
                    {clampText(c.last_message || '暂无消息', 120)}
                  </p>
                  <div className="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-ink-400">
                    <span>{relativeTime(c.updated_at)}</span>
                    {typeof c.rating_score === 'number' && c.rating_score > 0 && (
                      <span className="inline-flex items-center gap-1.5">
                        <StarRating value={c.rating_score} size="xs" />
                        <span className="font-mono text-ink-500">{c.rating_score}.0</span>
                      </span>
                    )}
                  </div>
                </div>
                <ArrowRight className="h-4 w-4 shrink-0 text-ink-300 transition group-hover:translate-x-0.5 group-hover:text-ink" />
              </button>
            ))}
            {loading && (
              <p className="flex items-center justify-center gap-2 py-3 text-xs font-medium text-ink-400">
                <Spinner className="h-3.5 w-3.5" />
                正在刷新…
              </p>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
