import { Star } from 'lucide-react';

export function StarRating({
  value,
  size = 'sm',
  showValue = false,
  className = '',
}: {
  value: number;
  size?: 'xs' | 'sm' | 'md' | 'lg';
  showValue?: boolean;
  className?: string;
}) {
  const px = { xs: 12, sm: 14, md: 18, lg: 24 }[size];
  return (
    <span className={`inline-flex items-center gap-0.5 ${className}`} aria-label={`${value} 星`}>
      {[1, 2, 3, 4, 5].map((i) => (
        <Star
          key={i}
          style={{ width: px, height: px }}
          strokeWidth={1.6}
          className={i <= Math.round(value) ? 'fill-ink text-ink' : 'fill-transparent text-sand-300'}
        />
      ))}
      {showValue && <span className="ml-1 font-mono text-xs font-semibold text-ink">{value.toFixed(1)}</span>}
    </span>
  );
}

export function InteractiveStars({
  value,
  onChange,
  size = 28,
  disabled = false,
}: {
  value: number;
  onChange: (v: number) => void;
  size?: number;
  disabled?: boolean;
}) {
  return (
    <div className="inline-flex items-center gap-1" role="radiogroup" aria-label="满意度评分">
      {[1, 2, 3, 4, 5].map((i) => (
        <button
          key={i}
          type="button"
          role="radio"
          aria-checked={value === i}
          aria-label={`${i} 星`}
          disabled={disabled}
          onClick={() => onChange(i)}
          className="group rounded-md p-0.5 transition-transform hover:scale-110 focus-visible:outline-none disabled:cursor-not-allowed"
        >
          <Star
            style={{ width: size, height: size }}
            strokeWidth={1.5}
            className={`transition-colors ${
              i <= value ? 'fill-ink text-ink' : 'fill-transparent text-sand-300 group-hover:text-ink-400'
            }`}
          />
        </button>
      ))}
    </div>
  );
}
