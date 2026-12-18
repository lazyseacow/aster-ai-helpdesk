import { Link } from 'react-router-dom';

export function Logo({ compact = false, to = '/' }: { dark?: boolean; compact?: boolean; to?: string }) {
  return (
    <Link to={to} className="inline-flex shrink-0 items-center gap-2" aria-label="Aster AI Helpdesk">
      <span className="grid h-[26px] w-[26px] shrink-0 place-items-center rounded-[7px] bg-ink text-[13px] font-extrabold leading-none text-canvas">
        A
      </span>
      {!compact && (
        <span className="flex items-center gap-1.5 leading-none">
          <span className="text-[16px] font-bold tracking-[-0.02em] text-ink">Aster</span>
          <span className="rounded-md border border-sand-300 px-1.5 py-[3px] text-[10px] font-medium leading-none text-ink-400">
            客服
          </span>
        </span>
      )}
    </Link>
  );
}
