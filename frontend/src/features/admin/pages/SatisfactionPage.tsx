import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Bar,
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import {
  ArrowUpRight,
  MessageCircle,
  MessageSquare,
  RefreshCw,
  Star,
  ThumbsUp,
} from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { SatisfactionOverview } from '../types';
import { clampText, fixed, formatDateTime, pct } from '../../../shared/lib/format';
import { INTENT_META } from '../../conversation';
import { Avatar } from '../../../shared/ui/Avatar';
import { IntentBadge } from '../../conversation';
import { StarRating } from '../../../shared/ui/StarRating';
import { Spinner } from '../../../shared/ui/Modal';
import {
  AdminPageHeader,
  EmptyState,
  ErrorState,
  LoadingBlock,
  SectionCard,
  Segmented,
  StatCard,
} from '../components/AdminUI';

const RANGE_OPTIONS = [
  { label: '近 14 天', value: 14 },
  { label: '近 30 天', value: 30 },
  { label: '近 90 天', value: 90 },
];

function dayTick(d: string): string {
  const parts = String(d).split('-');
  return parts.length === 3 ? `${Number(parts[1])}/${Number(parts[2])}` : String(d);
}

interface TooltipPayloadItem {
  payload?: Record<string, unknown>;
}

function SatisfactionTooltip({
  active,
  payload,
  label,
}: {
  active?: boolean;
  payload?: TooltipPayloadItem[];
  label?: string | number;
}) {
  if (!active || !payload || payload.length === 0) return null;
  const row = payload[0]?.payload || {};
  const ratings = Number(row.ratings ?? 0);
  return (
    <div className="min-w-[170px] rounded-2xl border border-sand-200 bg-paper px-4 py-3 shadow-lift">
      <p className="text-[11px] font-bold text-ink-400">{label}</p>
      <div className="mt-2 space-y-1.5 text-xs">
        <div className="flex items-center justify-between gap-6">
          <span className="inline-flex items-center gap-1.5 font-semibold text-ink-500">
            <span className="h-2 w-2 rounded-full bg-warn-500" />
            新增评价
          </span>
          <span className="font-num font-extrabold text-ink">{ratings} 条</span>
        </div>
        <div className="flex items-center justify-between gap-6">
          <span className="inline-flex items-center gap-1.5 font-semibold text-ink-500">
            <span className="h-2 w-2 rounded-full bg-brand-500" />
            平均评分
          </span>
          <span className="font-num font-extrabold text-ink">
            {ratings > 0 ? `${fixed(Number(row.avg_rating ?? 0), 2)} 分` : '—'}
          </span>
        </div>
        <div className="flex items-center justify-between gap-6 border-t border-sand-200 pt-1.5">
          <span className="font-semibold text-ink-500">好评（4–5 星）</span>
          <span className="font-num font-extrabold text-ink">{Number(row.good_ratings ?? 0)} 条</span>
        </div>
      </div>
    </div>
  );
}

export function SatisfactionPage() {
  const navigate = useNavigate();
  const [days, setDays] = useState(30);
  const [data, setData] = useState<SatisfactionOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState('');
  // Guards against out-of-order responses when the range is switched quickly.
  const requestSeqRef = useRef(0);

  const load = useCallback(async (range: number, silent = false) => {
    const seq = ++requestSeqRef.current;
    if (silent) setRefreshing(true);
    else setLoading(true);
    setError('');
    try {
      const res = await adminApi.satisfaction(range);
      if (seq !== requestSeqRef.current) return;
      setData(res);
    } catch (err) {
      if (seq !== requestSeqRef.current) return;
      setError(err instanceof ApiError ? err.message : '加载满意度数据失败');
    } finally {
      if (seq === requestSeqRef.current) {
        setLoading(false);
        setRefreshing(false);
      }
    }
  }, []);

  useEffect(() => {
    load(days);
  }, [days, load]);

  const trend = data?.trend || [];
  const chartTrend = trend.map((t) => ({ ...t, avg_rating: t.ratings > 0 ? t.avg_rating : null }));
  const distribution = data?.distribution || [];
  const byIntent = data?.by_intent || [];
  const comments = data?.recent_comments || [];
  const distTotal = distribution.reduce((s, d) => s + d.count, 0);
  const periodRatings = trend.reduce((s, t) => s + t.ratings, 0);

  return (
    <div className="space-y-6">
      <AdminPageHeader
        title="满意度分析"
        actions={
          <>
            <Segmented options={RANGE_OPTIONS} value={days} onChange={setDays} ariaLabel="统计周期" />
            <button
              onClick={() => load(days, true)}
              className="btn-outline btn-sm px-3 py-2"
              disabled={loading || refreshing}
            >
              {refreshing ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
              刷新
            </button>
          </>
        }
      />

      {error && !data ? (
        <div className="card">
          <ErrorState message={error} onRetry={() => load(days)} />
        </div>
      ) : (
        <>
          {/* KPI */}
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard
              label="平均评分"
              value={data && data.rating_count > 0 ? fixed(data.avg_rating, 2) : '—'}
              suffix={data && data.rating_count > 0 ? '/ 5' : undefined}
              icon={Star}
              tone="amber"
              loading={loading && !data}
              hint={
                data && data.rating_count > 0 ? (
                  <span className="inline-flex items-center gap-2">
                    <StarRating value={data.avg_rating} size="xs" />
                    共 <span className="font-num text-ink">{data.rating_count}</span> 条评价
                  </span>
                ) : (
                  '暂无用户评价'
                )
              }
            />
            <StatCard
              label="好评率"
              value={data ? pct(data.satisfaction_rate, 1) : '—'}
              icon={ThumbsUp}
              tone="brand"
              loading={loading && !data}
              hint={
                data ? (
                  <>
                    好评（4–5 星）<span className="font-num text-ink">{data.good_rating_count}</span> 条 · 差评（1–3 星）
                    <span className="font-num text-ink">{data.bad_rating_count}</span> 条
                  </>
                ) : undefined
              }
            />
            <StatCard
              label="评价覆盖率"
              value={data ? pct(data.coverage_rate, 1) : '—'}
              icon={MessageSquare}
              tone="sky"
              loading={loading && !data}
              hint={
                data ? (
                  <>
                    已评价 <span className="font-num text-ink">{data.rated_conversations}</span> 个会话 · 总会话{' '}
                    <span className="font-num text-ink">{data.total_conversations}</span> 个
                  </>
                ) : undefined
              }
            />
            <StatCard
              label="本期新增评价"
              value={periodRatings}
              suffix="条"
              icon={MessageCircle}
              tone="violet"
              loading={loading && !data}
              hint={`近 ${data?.range_days ?? days} 天 · 累计评价 ${data?.rating_count ?? 0} 条`}
            />
          </div>

          {/* Trend */}
          {loading && !data ? (
            <div className="card p-5">
              <div className="h-4 w-32 rounded skeleton" />
              <div className="mt-5 h-[260px] w-full rounded-2xl skeleton" />
            </div>
          ) : (
            <SectionCard
              title="满意度趋势"
              right={
                <div className="flex items-center gap-4 text-[11px] font-bold text-ink-400">
                  <span className="inline-flex items-center gap-1.5">
                    <span className="h-2 w-2 rounded-full bg-warn-500" />
                    新增评价数
                  </span>
                  <span className="inline-flex items-center gap-1.5">
                    <span className="h-2 w-2 rounded-full bg-brand-500" />
                    平均评分
                  </span>
                </div>
              }
            >
              <div className="h-[280px] w-full">
                <ResponsiveContainer width="100%" height="100%">
                  <ComposedChart data={chartTrend} margin={{ top: 10, right: 4, left: -20, bottom: 0 }}>
                    <CartesianGrid vertical={false} stroke="#262626" strokeDasharray="3 5" />
                    <XAxis dataKey="date" tickFormatter={dayTick} tickLine={false} axisLine={false} minTickGap={14} dy={6} />
                    <YAxis yAxisId="count" allowDecimals={false} tickLine={false} axisLine={false} width={44} />
                    <YAxis
                      yAxisId="score"
                      orientation="right"
                      domain={[0, 5]}
                      ticks={[0, 1, 2, 3, 4, 5]}
                      tickLine={false}
                      axisLine={false}
                      width={30}
                    />
                    <Tooltip content={<SatisfactionTooltip />} cursor={{ fill: 'rgba(255,255,255,0.04)' }} />
                    <Bar
                      yAxisId="count"
                      dataKey="ratings"
                      name="新增评价"
                      fill="#F0C070"
                      fillOpacity={0.8}
                      radius={[6, 6, 2, 2]}
                      barSize={16}
                    />
                    <Line
                      yAxisId="score"
                      type="monotone"
                      dataKey="avg_rating"
                      name="平均评分"
                      stroke="#6FD996"
                      strokeWidth={2.4}
                      connectNulls
                      dot={{ r: 3, fill: '#171717', stroke: '#6FD996', strokeWidth: 2 }}
                      activeDot={{ r: 5, fill: '#6FD996', stroke: '#171717', strokeWidth: 2 }}
                    />
                  </ComposedChart>
                </ResponsiveContainer>
              </div>
            </SectionCard>
          )}

          {/* Distribution + by intent */}
          <div className="grid gap-5 xl:grid-cols-[1fr_1.45fr]">
            <SectionCard
              title="评分分布"
              right={
                distTotal > 0 ? (
                  <span className="font-mono text-[11px] font-medium text-ink-400">共 {distTotal} 条评价</span>
                ) : undefined
              }
            >
              {distTotal === 0 ? (
                <EmptyState icon={Star} title="还没有评分数据" />
              ) : (
                <div className="space-y-3.5">
                  {distribution.map((d) => {
                    const score = Number(d.key);
                    const share = distTotal > 0 ? d.count / distTotal : 0;
                    const barColor = score >= 4 ? 'bg-warn-500' : score === 3 ? 'bg-sand-300' : 'bg-coral';
                    return (
                      <div key={d.key} className="flex items-center gap-3">
                        <span className="inline-flex w-12 shrink-0 items-center gap-1 text-xs font-bold text-ink-600">
                          {score}
                          <Star className="h-3 w-3 fill-warn-500 text-warn-500" />
                          <span className="text-[10px] font-semibold text-ink-300">星</span>
                        </span>
                        <div className="h-2.5 flex-1 overflow-hidden rounded-full bg-ink/[0.05]">
                          <div
                            className={`h-full rounded-full transition-all duration-500 ${barColor}`}
                            style={{ width: `${share * 100}%` }}
                          />
                        </div>
                        <span className="font-num w-8 shrink-0 text-right text-sm font-extrabold text-ink">{d.count}</span>
                        <span className="font-num w-11 shrink-0 text-right text-[11px] font-semibold text-ink-400">
                          {pct(share, 1)}
                        </span>
                      </div>
                    );
                  })}
                </div>
              )}
            </SectionCard>

            <SectionCard
              title="按意图维度对比"
              bodyClassName="p-0"
            >
              {byIntent.length === 0 ? (
                <EmptyState title="暂无意图统计数据" />
              ) : (
                <>
                  <div className="hidden grid-cols-[minmax(0,1.5fr)_72px_72px_minmax(0,1.4fr)_72px] gap-3 border-b border-sand-200/80 bg-sand-50/60 px-5 py-2.5 text-[11px] font-bold tracking-wide text-ink-400 md:grid">
                    <span>意图分类</span>
                    <span className="text-right">会话数</span>
                    <span className="text-right">评价数</span>
                    <span>满意度（好评率）</span>
                    <span className="text-right">转人工</span>
                  </div>
                  <div className="divide-y divide-sand-200/70">
                    {byIntent.map((it) => {
                      const meta = INTENT_META[it.intent] || INTENT_META.other;
                      const Icon = meta.icon;
                      return (
                        <div
                          key={it.intent}
                          className="grid grid-cols-2 gap-x-3 gap-y-2.5 px-5 py-3.5 md:grid-cols-[minmax(0,1.5fr)_72px_72px_minmax(0,1.4fr)_72px] md:items-center md:gap-3"
                        >
                          <div className="col-span-2 flex items-center gap-2.5 md:col-span-1">
                            <span className={`grid h-8 w-8 shrink-0 place-items-center rounded-xl ${meta.soft} ${meta.text}`}>
                              <Icon className="h-4 w-4" strokeWidth={2.1} />
                            </span>
                            <p className="min-w-0 truncate text-[13px] font-bold text-ink">{meta.label}</p>
                          </div>
                          <div className="text-left md:text-right">
                            <span className="font-num text-sm font-extrabold text-ink">{it.count}</span>
                            <span className="ml-1 text-[10px] font-semibold text-ink-300 md:hidden">会话</span>
                          </div>
                          <div className="text-right">
                            <span className="font-num text-sm font-extrabold text-ink">{it.ratings}</span>
                            <span className="ml-1 text-[10px] font-semibold text-ink-300 md:hidden">评价</span>
                          </div>
                          <div className="col-span-2 md:col-span-1">
                            {it.ratings > 0 ? (
                              <>
                                <div className="flex items-center justify-between gap-2">
                                  <span className="inline-flex items-center gap-1.5">
                                    <StarRating value={it.avg_rating} size="xs" />
                                    <span className="font-num text-[11px] font-extrabold text-ink">
                                      {fixed(it.avg_rating, 2)}
                                    </span>
                                  </span>
                                  <span
                                    className={`font-num text-[11px] font-extrabold ${
                                      it.satisfaction_rate >= 0.8 ? 'text-brand-600' : it.satisfaction_rate >= 0.6 ? 'text-warn-600' : 'text-coral-600'
                                    }`}
                                  >
                                    {pct(it.satisfaction_rate, 0)}
                                  </span>
                                </div>
                                <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-ink/[0.05]">
                                  <div
                                    className="h-full rounded-full transition-all duration-500"
                                    style={{
                                      width: `${it.satisfaction_rate * 100}%`,
                                      backgroundColor: it.satisfaction_rate >= 0.8 ? '#6FD996' : it.satisfaction_rate >= 0.6 ? '#F0C070' : '#F5AE66',
                                    }}
                                  />
                                </div>
                              </>
                            ) : (
                              <span className="text-[11px] font-semibold text-ink-300">暂无评价</span>
                            )}
                          </div>
                          <div className="text-right">
                            <span className="font-num text-sm font-extrabold text-ink-500">{it.handoffs}</span>
                            <span className="ml-1 text-[10px] font-semibold text-ink-300 md:hidden">次</span>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </>
              )}
            </SectionCard>
          </div>

          {/* Recent comments */}
          <SectionCard
            title="最近评价"
            bodyClassName="p-0"
            right={
              <button
                onClick={() => navigate('/admin/conversations?rating=rated')}
                className="btn-ghost btn-sm -mr-1 text-brand-600 hover:bg-brand-50"
              >
                查看全部评价会话
                <ArrowUpRight className="h-3.5 w-3.5" />
              </button>
            }
          >
            {loading && !data ? (
              <LoadingBlock />
            ) : comments.length === 0 ? (
              <EmptyState
                icon={MessageSquare}
                title="还没有用户评价"
              />
            ) : (
              <div className="divide-y divide-sand-200/70">
                {comments.map((c) => (
                  <button
                    key={c.id}
                    onClick={() => navigate(`/admin/conversations?open=${c.conversation_id}`)}
                    className="group flex w-full items-start gap-3 px-5 py-4 text-left transition hover:bg-sand-50/70"
                  >
                    <Avatar name={c.user_name || '用户'} size="sm" />
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                        <span className="text-[13px] font-extrabold text-ink">{c.user_name || '用户'}</span>
                        <StarRating value={c.score} size="xs" />
                        <span
                          className={`chip px-2 py-0.5 text-[10px] ${
                            c.score >= 4 ? 'bg-brand-50 text-brand-700' : 'bg-coral-50 text-coral-600'
                          }`}
                        >
                          {c.score} 星 · {c.score >= 4 ? '好评' : '待改进'}
                        </span>
                        <IntentBadge intent={c.intent} size="sm" subtle />
                        <span className="text-[10px] font-semibold text-ink-300">{formatDateTime(c.created_at)}</span>
                      </div>
                      <p className="mt-1.5 text-[13px] leading-relaxed text-ink-600">
                        {c.comment ? clampText(c.comment, 160) : <span className="text-ink-300">用户未填写文字评价</span>}
                      </p>
                      <p className="mt-1.5 flex items-center gap-1 text-[11px] font-semibold text-ink-400">
                        <MessageSquare className="h-3 w-3" />
                        {c.conversation_title}
                        <ArrowUpRight className="ml-0.5 h-3 w-3 opacity-0 transition group-hover:opacity-100" />
                      </p>
                    </div>
                  </button>
                ))}
              </div>
            )}
          </SectionCard>
        </>
      )}
    </div>
  );
}
