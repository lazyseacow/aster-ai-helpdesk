import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Bar,
  CartesianGrid,
  Cell,
  ComposedChart,
  Line,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import {
  ArrowRight,
  ArrowUpRight,
  BookOpen,
  Bot,
  Headset,
  MessagesSquare,
  RefreshCw,
  Star,
} from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { Overview, UsageOverview } from '../types';
import { fixed, pct, relativeTime, clampText } from '../../../shared/lib/format';
import { INTENT_META, STATUS_META, STATUS_LIST } from '../../conversation';
import type { ConversationStatus, Intent } from '../../conversation';
import { IntentBadge, StatusBadge } from '../../conversation';
import { StarRating } from '../../../shared/ui/StarRating';
import { Avatar } from '../../../shared/ui/Avatar';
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
  { label: '近 7 天', value: 7 },
  { label: '近 14 天', value: 14 },
  { label: '近 30 天', value: 30 },
];

function dayTick(d: string): string {
  const parts = String(d).split('-');
  return parts.length === 3 ? `${Number(parts[1])}/${Number(parts[2])}` : String(d);
}

interface TooltipPayloadItem {
  name?: string | number;
  value?: number | string;
  color?: string;
  dataKey?: string | number;
  payload?: Record<string, unknown>;
}

function TrendTooltip({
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
  return (
    <div className="min-w-[168px] rounded-2xl border border-sand-200 bg-paper px-4 py-3 shadow-lift">
      <p className="text-[11px] font-bold text-ink-400">{label}</p>
      <div className="mt-2 space-y-1.5">
        <div className="flex items-center justify-between gap-6 text-xs">
          <span className="inline-flex items-center gap-1.5 font-semibold text-ink-500">
            <span className="h-2 w-2 rounded-full bg-brand-500" />
            对话量
          </span>
          <span className="font-num font-extrabold text-ink">{Number(row.conversations ?? 0)}</span>
        </div>
        <div className="flex items-center justify-between gap-6 text-xs">
          <span className="inline-flex items-center gap-1.5 font-semibold text-ink-500">
            <span className="h-2 w-2 rounded-full bg-coral" />
            转人工
          </span>
          <span className="font-num font-extrabold text-ink">{Number(row.handoffs ?? 0)}</span>
        </div>
        <div className="flex items-center justify-between gap-6 border-t border-sand-200 pt-1.5 text-xs">
          <span className="font-semibold text-ink-500">平均评分</span>
          <span className="font-num font-extrabold text-ink">
            {Number(row.ratings ?? 0) > 0 ? `${fixed(Number(row.avg_rating ?? 0), 2)} 分` : '暂无评价'}
          </span>
        </div>
      </div>
    </div>
  );
}

function IntentTooltip({ active, payload }: { active?: boolean; payload?: TooltipPayloadItem[] }) {
  if (!active || !payload || payload.length === 0) return null;
  const item = payload[0];
  const row = (item?.payload || {}) as { intent?: Intent; count?: number };
  const meta = row.intent ? INTENT_META[row.intent] : null;
  return (
    <div className="rounded-2xl border border-sand-200 bg-paper px-3.5 py-2.5 shadow-lift">
      <p className="text-xs font-extrabold text-ink">{meta?.label || '会话'}</p>
      <p className="mt-0.5 text-[11px] font-semibold text-ink-400">
        {row.count ?? 0} 个会话
      </p>
    </div>
  );
}

function CardSkeleton() {
  return (
    <div className="card p-5">
      <div className="h-4 w-28 rounded skeleton" />
      <div className="mt-5 h-[240px] w-full rounded-2xl skeleton" />
    </div>
  );
}

export function OverviewPage() {
  const [days, setDays] = useState(14);
  const [data, setData] = useState<Overview | null>(null);
  const [usage, setUsage] = useState<UsageOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState('');
  // Guards against out-of-order responses when the range is switched quickly.
  const requestSeqRef = useRef(0);

  const load = useCallback(
    async (range: number, silent = false) => {
      const seq = ++requestSeqRef.current;
      if (silent) setRefreshing(true);
      else setLoading(true);
      setError('');
      try {
        const [res, usageRes] = await Promise.all([adminApi.overview(range), adminApi.usage(range)]);
        if (seq !== requestSeqRef.current) return;
        setData(res);
        setUsage(usageRes);
      } catch (err) {
        if (seq !== requestSeqRef.current) return;
        setError(err instanceof ApiError ? err.message : '加载运营数据失败');
      } finally {
        if (seq === requestSeqRef.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [],
  );

  useEffect(() => {
    load(days);
  }, [days, load]);

  const totals = data?.totals;
  const trend = data?.trend || [];
  const intents = data?.intent_distribution || [];
  const totalIntentCount = intents.reduce((sum, i) => sum + i.count, 0);
  const pieData = intents.filter((i) => i.count > 0);
  const ratingDist = data?.rating_distribution || [];
  const ratingTotal = ratingDist.reduce((sum, r) => sum + r.count, 0);
  const statusMap: Record<string, number> = {};
  (data?.status_distribution || []).forEach((s) => {
    statusMap[s.key] = s.count;
  });
  const totalStatus = Object.values(statusMap).reduce((a, b) => a + b, 0);

  return (
    <div className="space-y-6">
      <AdminPageHeader
        title="运营总览"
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
          {/* KPI row */}
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-5">
            <StatCard
              label="累计对话"
              value={totals ? totals.conversations : '—'}
              icon={MessagesSquare}
              tone="ink"
              loading={loading && !data}
              hint={
                totals ? (
                  <>
                    今日新增 <span className="font-num text-ink">{totals.today_conversations}</span> 条 · 累计消息{' '}
                    <span className="font-num text-ink">{totals.messages}</span> 条
                  </>
                ) : undefined
              }
            />
            <StatCard
              label="AI 自动解决率"
              value={totals ? pct(totals.auto_resolution_rate, 1) : '—'}
              icon={Bot}
              tone="brand"
              loading={loading && !data}
              hint={
                totals ? (
                  <>
                    自动解决 <span className="font-num text-ink">{totals.auto_resolved_count}</span> 个 · 转人工{' '}
                    <span className="font-num text-ink">{totals.handoff_count}</span> 个
                  </>
                ) : undefined
              }
            />
            <StatCard
              label="平均满意度"
              value={totals && totals.rating_count > 0 ? fixed(totals.avg_rating, 2) : '—'}
              suffix={totals && totals.rating_count > 0 ? '/ 5' : undefined}
              icon={Star}
              tone="amber"
              loading={loading && !data}
              hint={
                totals ? (
                  <>
                    共 <span className="font-num text-ink">{totals.rating_count}</span> 条评价 · 好评率{' '}
                    <span className="font-num text-ink">{pct(totals.satisfaction_rate, 0)}</span>
                  </>
                ) : undefined
              }
            />
            <StatCard
              label="待接入工单"
              value={totals ? totals.pending_handoffs : '—'}
              icon={Headset}
              tone="coral"
              emphasis={!!totals && totals.pending_handoffs > 0}
              loading={loading && !data}
              hint={
                totals ? (
                  <>
                    人工服务中 <span className="font-num text-ink">{totals.active_handoffs}</span> 个 · 转人工率{' '}
                    <span className="font-num text-ink">{pct(totals.handoff_rate, 1)}</span>
                  </>
                ) : undefined
              }
            />
            <StatCard
              label="知识库 FAQ"
              value={totals ? totals.faqs : '—'}
              suffix="条"
              icon={BookOpen}
              tone="violet"
              loading={loading && !data}
              hint={
                <Link to="/admin/faqs" className="inline-flex items-center gap-0.5 font-bold text-brand-600 hover:underline">
                  管理
                  <ArrowUpRight className="h-3 w-3" />
                </Link>
              }
            />
          </div>

          <SectionCard
            title="模型用量与成本"
            right={<span className="text-[11px] font-medium text-ink-400">近 {days} 天 · 供应商实际返回的 Token</span>}
          >
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
              <div className="rounded-2xl border border-sand-200 bg-sand-50/60 p-4">
                <p className="text-[11px] font-bold text-ink-400">总 Token</p>
                <p className="mt-1 font-num text-[22px] font-extrabold text-ink">
                  {usage ? usage.total_tokens.toLocaleString('zh-CN') : '—'}
                </p>
                <p className="mt-1 text-[11px] text-ink-400">
                  输入 {usage ? usage.prompt_tokens.toLocaleString('zh-CN') : '—'} · 输出{' '}
                  {usage ? usage.completion_tokens.toLocaleString('zh-CN') : '—'}
                </p>
              </div>
              <div className="rounded-2xl border border-sand-200 bg-sand-50/60 p-4">
                <p className="text-[11px] font-bold text-ink-400">估算成本</p>
                <p className="mt-1 font-num text-[22px] font-extrabold text-ink">
                  {usage ? `$${fixed(usage.estimated_cost_usd, 4)}` : '—'}
                </p>
                <p className="mt-1 text-[11px] text-ink-400">按部署方配置单价估算，未定价时为 0</p>
              </div>
              <div className="rounded-2xl border border-sand-200 bg-sand-50/60 p-4">
                <p className="text-[11px] font-bold text-ink-400">平均首字延迟</p>
                <p className="mt-1 font-num text-[22px] font-extrabold text-ink">
                  {usage && usage.avg_first_token_ms > 0 ? `${fixed(usage.avg_first_token_ms, 0)} ms` : '—'}
                </p>
                <p className="mt-1 text-[11px] text-ink-400">仅统计实际流式发出的回答</p>
              </div>
              <div className="rounded-2xl border border-sand-200 bg-sand-50/60 p-4">
                <p className="text-[11px] font-bold text-ink-400">模型消息</p>
                <p className="mt-1 font-num text-[22px] font-extrabold text-ink">
                  {usage ? usage.model_messages.toLocaleString('zh-CN') : '—'}
                </p>
                <p className="mt-1 text-[11px] text-ink-400">
                  平均回答耗时 {usage && usage.avg_answer_ms > 0 ? `${fixed(usage.avg_answer_ms, 0)} ms` : '—'}
                </p>
              </div>
            </div>
            {usage && usage.models.length > 0 && (
              <div className="mt-4 overflow-hidden rounded-xl border border-sand-200">
                {usage.models.map((m) => (
                  <div key={m.model} className="flex flex-wrap items-center justify-between gap-2 border-b border-sand-200/70 px-3.5 py-2 text-[11.5px] last:border-b-0">
                    <span className="font-mono font-semibold text-ink">{m.model}</span>
                    <span className="text-ink-400">
                      {m.model_messages} 条 · {m.total_tokens.toLocaleString('zh-CN')} Token · ${fixed(m.estimated_cost_usd, 4)}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </SectionCard>

          {/* Trend + intent */}
          <div className="grid gap-5 xl:grid-cols-[1.6fr_1fr]">
            {loading && !data ? (
              <CardSkeleton />
            ) : (
              <SectionCard
                title="对话量与转人工趋势"
                right={
                  <div className="flex items-center gap-4 text-[11px] font-bold text-ink-400">
                    <span className="inline-flex items-center gap-1.5">
                      <span className="h-2 w-2 rounded-full bg-brand-500" />
                      对话量
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                      <span className="h-2 w-2 rounded-full bg-coral" />
                      转人工
                    </span>
                  </div>
                }
              >
                <div className="h-[268px] w-full">
                  <ResponsiveContainer width="100%" height="100%">
                    <ComposedChart data={trend} margin={{ top: 10, right: 6, left: -22, bottom: 0 }}>
                      <defs>
                        <linearGradient id="barBrand" x1="0" y1="0" x2="0" y2="1">
                          <stop offset="0%" stopColor="#4FBF7A" stopOpacity={0.85} />
                          <stop offset="100%" stopColor="#4FBF7A" stopOpacity={0.28} />
                        </linearGradient>
                      </defs>
                      <CartesianGrid vertical={false} stroke="#262626" strokeDasharray="3 5" />
                      <XAxis
                        dataKey="date"
                        tickFormatter={dayTick}
                        tickLine={false}
                        axisLine={false}
                        minTickGap={14}
                        dy={6}
                      />
                      <YAxis allowDecimals={false} tickLine={false} axisLine={false} width={44} />
                      <Tooltip content={<TrendTooltip />} cursor={{ fill: 'rgba(255,255,255,0.04)' }} />
                      <Bar dataKey="conversations" name="对话量" fill="url(#barBrand)" radius={[6, 6, 2, 2]} barSize={16} />
                      <Line
                        type="monotone"
                        dataKey="handoffs"
                        name="转人工"
                        stroke="#F5AE66"
                        strokeWidth={2.4}
                        dot={{ r: 3, fill: '#171717', stroke: '#F5AE66', strokeWidth: 2 }}
                        activeDot={{ r: 5, fill: '#F5AE66', stroke: '#171717', strokeWidth: 2 }}
                      />
                    </ComposedChart>
                  </ResponsiveContainer>
                </div>
              </SectionCard>
            )}

            {loading && !data ? (
              <CardSkeleton />
            ) : (
              <SectionCard title="意图分布">
                {pieData.length === 0 ? (
                  <EmptyState title="暂无会话数据" />
                ) : (
                  <div className="flex flex-col items-center gap-4 sm:flex-row sm:items-center xl:flex-col">
                    <div className="relative h-[196px] w-[196px] shrink-0">
                      <ResponsiveContainer width="100%" height="100%">
                        <PieChart>
                          <Pie
                            data={pieData}
                            dataKey="count"
                            nameKey="intent"
                            innerRadius={62}
                            outerRadius={88}
                            paddingAngle={3}
                            cornerRadius={6}
                            stroke="none"
                          >
                            {pieData.map((entry) => (
                              <Cell key={entry.intent} fill={INTENT_META[entry.intent]?.color || '#7E7E79'} />
                            ))}
                          </Pie>
                          <Tooltip content={<IntentTooltip />} />
                        </PieChart>
                      </ResponsiveContainer>
                      <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
                        <span className="font-num text-[26px] font-extrabold leading-none tracking-[-0.04em] text-ink">
                          {totalIntentCount}
                        </span>
                        <span className="mt-1 text-[10px] font-bold tracking-wide text-ink-400">总会话</span>
                      </div>
                    </div>
                    <div className="w-full flex-1 space-y-2">
                      {intents.map((it) => {
                        const meta = INTENT_META[it.intent] || INTENT_META.other;
                        const Icon = meta.icon;
                        const share = totalIntentCount > 0 ? it.count / totalIntentCount : 0;
                        return (
                          <div key={it.intent} className="flex items-center gap-2.5 rounded-xl px-2 py-1.5 hover:bg-sand-50">
                            <span className={`grid h-7 w-7 shrink-0 place-items-center rounded-lg ${meta.soft} ${meta.text}`}>
                              <Icon className="h-3.5 w-3.5" strokeWidth={2.2} />
                            </span>
                            <div className="min-w-0 flex-1">
                              <div className="flex items-center justify-between gap-2">
                                <span className="truncate text-xs font-bold text-ink">{meta.label}</span>
                                <span className="font-num text-xs font-extrabold text-ink">{it.count}</span>
                              </div>
                              <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-ink/[0.06]">
                                <div
                                  className="h-full rounded-full transition-all duration-500"
                                  style={{ width: `${Math.max(share * 100, it.count > 0 ? 4 : 0)}%`, backgroundColor: meta.color }}
                                />
                              </div>
                            </div>
                            <span className="w-10 shrink-0 text-right font-num text-[11px] font-bold text-ink-400">
                              {pct(share, 0)}
                            </span>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                )}
              </SectionCard>
            )}
          </div>

          {/* Recent + distributions */}
          <div className="grid gap-5 xl:grid-cols-[1.6fr_1fr]">
            <SectionCard
              title="最近对话"
              bodyClassName="p-0"
              right={
                <Link to="/admin/conversations" className="btn-ghost btn-sm -mr-1 text-brand-600 hover:bg-brand-50">
                  查看全部
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              }
            >
              {loading && !data ? (
                <LoadingBlock />
              ) : !data || data.recent_conversations.length === 0 ? (
                <EmptyState title="还没有对话记录" />
              ) : (
                <div className="divide-y divide-sand-200/70">
                  {data.recent_conversations.map((c) => (
                    <Link
                      key={c.id}
                      to={`/admin/conversations?open=${c.id}`}
                      className="group flex items-center gap-3 px-5 py-3.5 transition hover:bg-sand-50/70"
                    >
                      <Avatar name={c.user_name || '访客'} size="sm" />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <p className="truncate text-[13px] font-bold text-ink group-hover:text-brand-700">{c.title}</p>
                          {c.user_is_guest && (
                            <span className="chip shrink-0 bg-sand-100 px-1.5 py-0.5 text-[9px] text-ink-400">游客</span>
                          )}
                        </div>
                        <p className="mt-0.5 truncate text-xs text-ink-400">
                          {c.user_name || '访客'} · {clampText(c.last_message || '暂无消息', 34)}
                        </p>
                      </div>
                      <div className="hidden shrink-0 items-center gap-2 sm:flex">
                        <IntentBadge intent={c.intent} size="sm" />
                        <StatusBadge status={c.status} size="sm" />
                      </div>
                      <div className="hidden w-[86px] shrink-0 text-right md:block">
                        {c.rating_score ? (
                          <StarRating value={c.rating_score} size="xs" />
                        ) : (
                          <span className="text-[11px] font-semibold text-ink-300">未评价</span>
                        )}
                        <p className="mt-1 text-[10px] font-medium text-ink-300">{relativeTime(c.updated_at)}</p>
                      </div>
                      <ArrowUpRight className="hidden h-4 w-4 shrink-0 text-ink-300 transition group-hover:text-brand-600 lg:block" />
                    </Link>
                  ))}
                </div>
              )}
            </SectionCard>

            <div className="space-y-5">
              <SectionCard
                title="会话状态分布"
                right={<span className="font-mono text-[11px] font-medium text-ink-400">共 {totalStatus} 个会话</span>}
              >
                <div className="space-y-3">
                  {STATUS_LIST.map((status: ConversationStatus) => {
                    const meta = STATUS_META[status];
                    const count = statusMap[status] || 0;
                    const share = totalStatus > 0 ? count / totalStatus : 0;
                    return (
                      <div key={status}>
                        <div className="flex items-center justify-between gap-2">
                          <span className="inline-flex items-center gap-2 text-xs font-bold text-ink-500">
                            <span className={`h-2 w-2 rounded-full ${meta.dot}`} />
                            {meta.label}
                          </span>
                          <span className="font-num text-xs font-extrabold text-ink">
                            {count}
                            <span className="ml-1.5 font-semibold text-ink-300">{pct(share, 0)}</span>
                          </span>
                        </div>
                        <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-ink/[0.05]">
                          <div
                            className={`h-full rounded-full transition-all duration-500 ${meta.dot}`}
                            style={{ width: `${share * 100}%` }}
                          />
                        </div>
                      </div>
                    );
                  })}
                </div>
              </SectionCard>

              <SectionCard
                title="评分分布"
                right={
                  ratingTotal > 0 ? (
                    <span className="font-mono text-[11px] font-medium text-ink-400">共 {ratingTotal} 条评价</span>
                  ) : undefined
                }
              >
                {ratingTotal === 0 ? (
                  <EmptyState icon={Star} title="暂无评价" />
                ) : (
                  <div className="space-y-2.5">
                    {ratingDist.map((r) => {
                      const score = Number(r.key);
                      const share = ratingTotal > 0 ? r.count / ratingTotal : 0;
                      const barColor = score >= 4 ? 'bg-warn-500' : score === 3 ? 'bg-sand-300' : 'bg-coral';
                      return (
                        <div key={r.key} className="flex items-center gap-2.5">
                          <span className="inline-flex w-9 shrink-0 items-center gap-1 text-[11px] font-bold text-ink-500">
                            {score}
                            <Star className="h-3 w-3 fill-warn-500 text-warn-500" />
                          </span>
                          <div className="h-2 flex-1 overflow-hidden rounded-full bg-ink/[0.05]">
                            <div
                              className={`h-full rounded-full transition-all duration-500 ${barColor}`}
                              style={{ width: `${share * 100}%` }}
                            />
                          </div>
                          <span className="w-8 shrink-0 text-right font-num text-xs font-extrabold text-ink">{r.count}</span>
                          <span className="w-9 shrink-0 text-right font-num text-[10px] font-semibold text-ink-300">
                            {pct(share, 0)}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                )}
              </SectionCard>
            </div>
          </div>
        </>
      )}
    </div>
  );
}
