import type { ComponentType, ReactNode } from 'react';
import { AlertTriangle, ChevronLeft, ChevronRight, Inbox, RefreshCw, type LucideProps } from 'lucide-react';
import { Spinner } from '../../../shared/ui/Modal';

export function AdminPageHeader({ title, actions }: { title: string; actions?: ReactNode }) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <h1 className="min-w-0 truncate text-[22px] font-semibold leading-tight tracking-[-0.01em] text-ink sm:text-[24px]">{title}</h1>
      {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}

type Tone = 'ink' | 'brand' | 'coral' | 'amber' | 'sky' | 'violet';

const TONES: Record<Tone, { dot: string }> = {
  ink: { dot: 'bg-ink-400' },
  brand: { dot: 'bg-brand-500' },
  coral: { dot: 'bg-coral-500' },
  amber: { dot: 'bg-warn-500' },
  sky: { dot: 'bg-info-500' },
  violet: { dot: 'bg-violets-500' },
};

export function StatCard({
  label,
  value,
  suffix,
  hint,
  icon: Icon,
  tone = 'brand',
  loading = false,
  emphasis = false,
}: {
  label: string;
  value: ReactNode;
  suffix?: string;
  hint?: ReactNode;
  icon: ComponentType<LucideProps>;
  tone?: Tone;
  loading?: boolean;
  emphasis?: boolean;
}) {
  const t = TONES[tone];
  return (
    <div className={`card relative p-4 transition-colors hover:border-sand-300 ${emphasis ? 'border-coral-200' : ''}`}>
      <div className="flex items-start justify-between gap-3">
        <p className="inline-flex items-center gap-1.5 text-[11.5px] font-medium text-ink-400">
          <span className={`h-1.5 w-1.5 rounded-full ${t.dot}`} />
          {label}
        </p>
        <Icon className="h-[15px] w-[15px] shrink-0 text-ink-300" strokeWidth={1.8} />
      </div>
      {loading ? (
        <div className="mt-3 h-7 w-20 rounded-md skeleton" />
      ) : (
        <p className="mt-2 flex items-baseline gap-1.5">
          <span className="font-mono text-[26px] font-semibold leading-none tracking-[-0.03em] text-ink">{value}</span>
          {suffix && <span className="font-mono text-[11px] text-ink-400">{suffix}</span>}
        </p>
      )}
      {hint && <div className="mt-2.5 text-[11px] leading-relaxed text-ink-400">{hint}</div>}
    </div>
  );
}

export function Segmented<T extends string | number>({
  options,
  value,
  onChange,
  ariaLabel,
}: {
  options: { label: string; value: T }[];
  value: T;
  onChange: (v: T) => void;
  ariaLabel?: string;
}) {
  return (
    <div
      className="inline-flex items-center gap-0.5 rounded-lg border border-sand-200 bg-paper p-0.5"
      role="tablist"
      aria-label={ariaLabel}
    >
      {options.map((o) => {
        const active = o.value === value;
        return (
          <button
            key={String(o.value)}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={() => onChange(o.value)}
            className={`rounded-md px-2.5 py-1.5 text-[11.5px] font-medium transition-colors ${
              active ? 'bg-ink text-canvas' : 'text-ink-400 hover:bg-sand-100 hover:text-ink'
            }`}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}

export function EmptyState({
  icon: Icon = Inbox,
  title,
  action,
}: {
  icon?: ComponentType<LucideProps>;
  title: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center justify-center px-6 py-14 text-center">
      <span className="grid h-11 w-11 place-items-center rounded-xl border border-sand-200 bg-sand-50 text-ink-400">
        <Icon className="h-[18px] w-[18px]" strokeWidth={1.8} />
      </span>
      <h3 className="mt-4 text-[14px] font-semibold text-ink">{title}</h3>
      {action && <div className="mt-5">{action}</div>}
    </div>
  );
}

export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="flex flex-col items-center justify-center px-6 py-12 text-center">
      <span className="grid h-10 w-10 place-items-center rounded-xl border border-coral-200 bg-coral-50 text-coral-500">
        <AlertTriangle className="h-[18px] w-[18px]" strokeWidth={1.9} />
      </span>
      <p className="mt-3.5 text-[13px] font-medium text-ink">{message}</p>
      {onRetry && (
        <button type="button" onClick={onRetry} className="btn-outline btn-sm mt-4">
          <RefreshCw className="h-3.5 w-3.5" />
          重新加载
        </button>
      )}
    </div>
  );
}

export function LoadingBlock({ label = '正在加载…' }: { label?: string }) {
  return (
    <div className="flex items-center justify-center gap-2.5 px-6 py-14 font-mono text-[11px] text-ink-400">
      <Spinner className="h-4 w-4" />
      {label}
    </div>
  );
}

export function Pagination({
  page,
  pageSize,
  total,
  onChange,
}: {
  page: number;
  pageSize: number;
  total: number;
  onChange: (page: number) => void;
}) {
  if (total <= 0) return null;
  const pages = Math.max(1, Math.ceil(total / pageSize));
  const from = (page - 1) * pageSize + 1;
  const to = Math.min(total, page * pageSize);
  return (
    <div className="flex flex-col items-center justify-between gap-3 border-t border-sand-200 px-4 py-3 sm:flex-row">
      <p className="font-mono text-[10.5px] text-ink-400">
        第 <span className="text-ink">{from}</span>–<span className="text-ink">{to}</span> 条，共{' '}
        <span className="text-ink">{total}</span> 条
      </p>
      <div className="flex items-center gap-1">
        <button
          type="button"
          className="btn-outline btn-sm px-2"
          disabled={page <= 1}
          onClick={() => onChange(page - 1)}
          aria-label="上一页"
        >
          <ChevronLeft className="h-4 w-4" />
        </button>
        {Array.from({ length: pages }, (_, i) => i + 1)
          .filter((p) => p === 1 || p === pages || Math.abs(p - page) <= 1)
          .map((p, idx, arr) => (
            <span key={p} className="inline-flex items-center gap-1">
              {idx > 0 && p - arr[idx - 1] > 1 && <span className="px-0.5 font-mono text-[11px] text-ink-300">…</span>}
              <button
                type="button"
                onClick={() => onChange(p)}
                className={`h-7 min-w-[28px] rounded-full px-2 font-mono text-[11px] font-medium transition ${
                  p === page ? 'bg-ink text-canvas' : 'text-ink-500 hover:bg-sand-100'
                }`}
              >
                {p}
              </button>
            </span>
          ))}
        <button
          type="button"
          className="btn-outline btn-sm px-2"
          disabled={page >= pages}
          onClick={() => onChange(page + 1)}
          aria-label="下一页"
        >
          <ChevronRight className="h-4 w-4" />
        </button>
      </div>
    </div>
  );
}

export function SectionCard({
  title,
  right,
  children,
  className = '',
  bodyClassName = 'p-4',
}: {
  title: ReactNode;
  right?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
}) {
  return (
    <section className={`card overflow-hidden ${className}`}>
      <div className="flex flex-wrap items-center justify-between gap-3 px-4 pb-1 pt-4">
        <h2 className="min-w-0 text-[13.5px] font-semibold tracking-[-0.005em] text-ink">{title}</h2>
        {right && <div className="shrink-0">{right}</div>}
      </div>
      <div className={bodyClassName}>{children}</div>
    </section>
  );
}
