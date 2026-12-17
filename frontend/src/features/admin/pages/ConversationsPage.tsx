import { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  CalendarDays,
  MessagesSquare,
  RefreshCw,
  RotateCcw,
  Search,
  X,
} from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { AdminConversationList } from '../types';
import type { ConversationSummary, Intent } from '../../conversation';
import { formatDateTime, relativeTime, shortId } from '../../../shared/lib/format';
import { INTENT_LIST, INTENT_META } from '../../conversation';
import { Avatar } from '../../../shared/ui/Avatar';
import { IntentBadge, StatusBadge } from '../../conversation';
import { StarRating } from '../../../shared/ui/StarRating';
import { Spinner } from '../../../shared/ui/Modal';
import {
  AdminPageHeader,
  EmptyState,
  ErrorState,
  LoadingBlock,
  Pagination,
} from '../components/AdminUI';
import { ConversationDrawer } from '../components/ConversationDrawer';

const PAGE_SIZE = 15;

const RATING_OPTIONS = [
  { value: '', label: '全部评价' },
  { value: 'good', label: '好评（4–5 星）' },
  { value: 'bad', label: '差评（1–3 星）' },
  { value: 'rated', label: '已评价' },
  { value: 'unrated', label: '未评价' },
  { value: '5', label: '5 星' },
  { value: '4', label: '4 星' },
  { value: '3', label: '3 星' },
  { value: '2', label: '2 星' },
  { value: '1', label: '1 星' },
];

const STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'active', label: 'AI 服务中' },
  { value: 'handoff_pending', label: '等待人工接入' },
  { value: 'human', label: '人工服务中' },
  { value: 'resolved', label: '已结束' },
];

function toDateInput(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function ConversationRow({ item, onOpen }: { item: ConversationSummary; onOpen: () => void }) {
  return (
    <button
      onClick={onOpen}
      className="group grid w-full grid-cols-[minmax(0,1fr)_auto] items-start gap-x-3 gap-y-2 border-b border-sand-200/70 px-5 py-3.5 text-left transition last:border-b-0 hover:bg-sand-50/70 md:grid-cols-[minmax(0,2.15fr)_minmax(0,1fr)_104px_112px_92px_52px_104px] md:items-center"
    >
      <div className="col-span-2 min-w-0 md:col-span-1">
        <div className="flex items-center gap-2">
          <p className="truncate text-[13.5px] font-bold text-ink transition group-hover:text-brand-700">{item.title}</p>
          <span className="hidden shrink-0 font-mono text-[10px] font-semibold text-ink-300 xl:inline">{shortId(item.id)}</span>
        </div>
        <p className="mt-1 truncate text-xs text-ink-400">{item.last_message || '暂无消息'}</p>
        <div className="mt-2 flex flex-wrap items-center gap-1.5 md:hidden">
          <IntentBadge intent={item.intent} size="sm" />
          <StatusBadge status={item.status} size="sm" />
          {item.rating_score ? <StarRating value={item.rating_score} size="xs" /> : null}
          <span className="text-[10px] font-semibold text-ink-300">{relativeTime(item.updated_at)}</span>
        </div>
      </div>

      <div className="hidden min-w-0 items-center gap-2 md:flex">
        <Avatar name={item.user_name || '访客'} size="xs" />
        <div className="min-w-0">
          <p className="truncate text-xs font-bold text-ink">{item.user_name || '访客'}</p>
          <p className="truncate text-[10px] font-medium text-ink-400">
            {item.user_is_guest ? '游客会话' : item.user_email || '注册用户'}
          </p>
        </div>
      </div>

      <div className="hidden md:block">
        <IntentBadge intent={item.intent} size="sm" />
      </div>

      <div className="hidden md:block">
        <StatusBadge status={item.status} size="sm" />
      </div>

      <div className="hidden md:block">
        {item.rating_score ? (
          <div className="flex items-center gap-1.5">
            <StarRating value={item.rating_score} size="xs" />
            <span className="font-num text-[11px] font-extrabold text-ink">{item.rating_score}.0</span>
          </div>
        ) : (
          <span className="text-[11px] font-semibold text-ink-300">未评价</span>
        )}
      </div>

      <div className="hidden md:block">
        <span className="font-num text-xs font-bold text-ink-500">{item.message_count}</span>
        <span className="ml-1 text-[10px] font-medium text-ink-300">条</span>
      </div>

      <div className="hidden text-right md:block">
        <p className="text-[11px] font-bold text-ink-500">{relativeTime(item.updated_at)}</p>
        <p className="mt-0.5 text-[10px] font-medium text-ink-300">{formatDateTime(item.updated_at)}</p>
      </div>
    </button>
  );
}

export function ConversationsPage() {
  const [searchParams, setSearchParams] = useSearchParams();

  const q = searchParams.get('q') || '';
  const intent = searchParams.get('intent') || '';
  const status = searchParams.get('status') || '';
  const rating = searchParams.get('rating') || '';
  const from = searchParams.get('from') || '';
  const to = searchParams.get('to') || '';
  const page = Math.max(1, Number(searchParams.get('page') || '1') || 1);
  const openId = searchParams.get('open');

  const [searchText, setSearchText] = useState(q);
  const [data, setData] = useState<AdminConversationList | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState('');

  const update = useCallback(
    (patch: Record<string, string | number | undefined>) => {
      const next = new URLSearchParams(searchParams);
      Object.entries(patch).forEach(([k, v]) => {
        if (v === undefined || v === '' || (k === 'page' && v === 1)) next.delete(k);
        else next.set(k, String(v));
      });
      setSearchParams(next, { replace: true });
    },
    [searchParams, setSearchParams],
  );

  // Keep the input in sync when the URL query changes externally (e.g. reset).
  useEffect(() => {
    setSearchText((cur) => (cur.trim() === q ? cur : q));
  }, [q]);

  // Debounced keyword search.
  useEffect(() => {
    const timer = window.setTimeout(() => {
      if (searchText.trim() !== q) {
        update({ q: searchText.trim() || undefined, page: undefined });
      }
    }, 350);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchText]);

  const load = useCallback(
    async (silent = false) => {
      if (silent) setRefreshing(true);
      else setLoading(true);
      setError('');
      try {
        const res = await adminApi.conversations({
          q: q || undefined,
          intent: intent || undefined,
          status: status || undefined,
          rating: rating || undefined,
          from: from || undefined,
          to: to || undefined,
          page,
          page_size: PAGE_SIZE,
        });
        setData(res);
      } catch (err) {
        setError(err instanceof ApiError ? err.message : '加载对话记录失败');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [q, intent, status, rating, from, to, page],
  );

  useEffect(() => {
    load();
  }, [load]);

  function resetFilters() {
    setSearchText('');
    setSearchParams(new URLSearchParams(), { replace: true });
  }

  function setQuickRange(days: number | 'today') {
    const now = new Date();
    if (days === 'today') {
      const d = toDateInput(now);
      update({ from: d, to: d, page: undefined });
      return;
    }
    const start = new Date(now);
    start.setDate(now.getDate() - (days - 1));
    update({ from: toDateInput(start), to: toDateInput(now), page: undefined });
  }

  const hasFilters = !!(q || intent || status || rating || from || to);
  const items = data?.items || [];
  const total = data?.total || 0;

  return (
    <div className="space-y-5">
      <AdminPageHeader
        title="对话记录"
        actions={
          <button onClick={() => load(true)} className="btn-outline btn-sm px-3 py-2" disabled={loading || refreshing}>
            {refreshing ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
            刷新
          </button>
        }
      />

      {/* Filters */}
      <div className="card p-4 sm:p-5">
        <div className="flex flex-col gap-3 lg:flex-row lg:items-center">
          <div className="relative flex-1">
            <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300" />
            <input
              className="input pl-10 pr-10"
              placeholder="搜索会话标题、消息内容或用户昵称…"
              value={searchText}
              onChange={(e) => setSearchText(e.target.value)}
              aria-label="搜索对话"
            />
            {searchText && (
              <button
                onClick={() => setSearchText('')}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-lg p-1.5 text-ink-300 transition hover:bg-sand-100 hover:text-ink"
                aria-label="清空搜索"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
          <div className="grid grid-cols-2 gap-2.5 sm:flex sm:items-center">
            <select
              className="input sm:w-[150px]"
              value={status}
              onChange={(e) => update({ status: e.target.value || undefined, page: undefined })}
              aria-label="按状态筛选"
            >
              {STATUS_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
            <select
              className="input sm:w-[160px]"
              value={rating}
              onChange={(e) => update({ rating: e.target.value || undefined, page: undefined })}
              aria-label="按满意度筛选"
            >
              {RATING_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>
        </div>

        {/* Intent quick chips */}
        <div className="mt-3.5 flex flex-wrap items-center gap-1.5">
          <span className="mr-1 text-[11px] font-bold text-ink-400">意图分类</span>
          <button
            onClick={() => update({ intent: undefined, page: undefined })}
            className={`rounded-full px-3 py-1.5 text-xs font-bold transition ${
              !intent ? 'bg-ink text-white shadow-sm' : 'bg-sand-100 text-ink-500 hover:bg-sand-200'
            }`}
          >
            全部意图
          </button>
          {INTENT_LIST.map((it: Intent) => {
            const meta = INTENT_META[it];
            const active = intent === it;
            return (
              <button
                key={it}
                onClick={() => update({ intent: active ? undefined : it, page: undefined })}
                className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-bold transition ${
                  active ? 'bg-ink text-white shadow-sm' : 'bg-sand-100 text-ink-500 hover:bg-sand-200'
                }`}
              >
                <span className={`h-1.5 w-1.5 rounded-full ${meta.dot}`} />
                {meta.label}
              </button>
            );
          })}
        </div>

        {/* Date range */}
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <span className="mr-1 inline-flex items-center gap-1 text-[11px] font-bold text-ink-400">
            <CalendarDays className="h-3.5 w-3.5" />
            日期范围
          </span>
          <input
            type="date"
            className="input w-[148px] px-3 py-1.5 text-xs"
            value={from}
            max={to || undefined}
            onChange={(e) => update({ from: e.target.value || undefined, page: undefined })}
            aria-label="开始日期"
          />
          <span className="text-xs font-bold text-ink-300">至</span>
          <input
            type="date"
            className="input w-[148px] px-3 py-1.5 text-xs"
            value={to}
            min={from || undefined}
            onChange={(e) => update({ to: e.target.value || undefined, page: undefined })}
            aria-label="结束日期"
          />
          <div className="flex items-center gap-1">
            {[
              { label: '今天', value: 'today' as const },
              { label: '近 7 天', value: 7 },
              { label: '近 30 天', value: 30 },
            ].map((p) => (
              <button
                key={p.label}
                onClick={() => setQuickRange(p.value)}
                className="rounded-lg px-2.5 py-1.5 text-[11px] font-bold text-ink-400 transition hover:bg-sand-100 hover:text-ink"
              >
                {p.label}
              </button>
            ))}
          </div>
          {hasFilters && (
            <button onClick={resetFilters} className="btn-ghost btn-sm ml-auto text-coral-600 hover:bg-coral-50">
              <RotateCcw className="h-3.5 w-3.5" />
              重置筛选
            </button>
          )}
        </div>
      </div>

      {/* List */}
      <div className="card overflow-hidden">
        {/* Table header (desktop) */}
        <div className="hidden border-b border-sand-200/80 bg-sand-50/60 px-5 py-2.5 text-[11px] font-bold tracking-wide text-ink-400 md:grid md:grid-cols-[minmax(0,2.15fr)_minmax(0,1fr)_104px_112px_92px_52px_104px] md:gap-3">
          <span>会话内容</span>
          <span>用户</span>
          <span>意图</span>
          <span>状态</span>
          <span>满意度</span>
          <span>消息</span>
          <span className="text-right">最近更新</span>
        </div>

        {loading && !data ? (
          <LoadingBlock label="正在加载对话记录…" />
        ) : error && !data ? (
          <ErrorState message={error} onRetry={() => load()} />
        ) : items.length === 0 ? (
          <EmptyState
            icon={MessagesSquare}
            title="没有符合条件的对话"
            action={
              hasFilters ? (
                <button onClick={resetFilters} className="btn-outline btn-sm">
                  <RotateCcw className="h-3.5 w-3.5" />
                  重置筛选
                </button>
              ) : undefined
            }
          />
        ) : (
          <>
            <div className={loading ? 'opacity-60 transition-opacity' : 'transition-opacity'}>
              {items.map((c) => (
                <ConversationRow key={c.id} item={c} onOpen={() => update({ open: c.id })} />
              ))}
            </div>
            <Pagination
              page={page}
              pageSize={PAGE_SIZE}
              total={total}
              onChange={(p) => update({ page: p })}
            />
          </>
        )}
      </div>

      <ConversationDrawer conversationId={openId} onClose={() => update({ open: undefined })} />
    </div>
  );
}
