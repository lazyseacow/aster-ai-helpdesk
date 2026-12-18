import { initials } from '../lib/format';

export function Avatar({
  name,
  size = 'md',
  className = '',
  square = false,
}: {
  name: string;
  size?: 'xs' | 'sm' | 'md' | 'lg';
  className?: string;
  square?: boolean;
}) {
  const sizes = {
    xs: 'h-6 w-6 text-[9px]',
    sm: 'h-7 w-7 text-[10px]',
    md: 'h-9 w-9 text-[11px]',
    lg: 'h-11 w-11 text-[13px]',
  } as const;
  return (
    <span
      className={`inline-flex shrink-0 items-center justify-center border border-sand-200 bg-sand-100 font-semibold tracking-tight text-ink-600 ${sizes[size]} ${
        square ? 'rounded-lg' : 'rounded-full'
      } ${className}`}
      aria-hidden
    >
      {initials(name)}
    </span>
  );
}
