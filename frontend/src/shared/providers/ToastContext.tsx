import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from 'react';
import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from 'lucide-react';

type ToastType = 'success' | 'error' | 'info' | 'warning';

interface ToastItem {
  id: number;
  type: ToastType;
  message: string;
}

interface ToastContextValue {
  push: (message: string, type?: ToastType) => void;
  success: (message: string) => void;
  error: (message: string) => void;
  info: (message: string) => void;
  warning: (message: string) => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

const STYLES: Record<ToastType, { icon: typeof Info; ring: string; iconColor: string }> = {
  success: { icon: CheckCircle2, ring: 'border-brand-200', iconColor: 'text-brand-500' },
  error: { icon: AlertCircle, ring: 'border-coral-200', iconColor: 'text-coral-500' },
  warning: { icon: AlertTriangle, ring: 'border-warn-200', iconColor: 'text-warn-500' },
  info: { icon: Info, ring: 'border-sand-300', iconColor: 'text-ink-500' },
};

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const seq = useRef(0);

  const remove = useCallback((id: number) => {
    setToasts((list) => list.filter((t) => t.id !== id));
  }, []);

  const push = useCallback(
    (message: string, type: ToastType = 'info') => {
      const id = ++seq.current;
      setToasts((list) => [...list.slice(-3), { id, type, message }]);
      window.setTimeout(() => remove(id), type === 'error' ? 5200 : 3800);
    },
    [remove],
  );

  const value = useMemo<ToastContextValue>(
    () => ({
      push,
      success: (m) => push(m, 'success'),
      error: (m) => push(m, 'error'),
      info: (m) => push(m, 'info'),
      warning: (m) => push(m, 'warning'),
    }),
    [push],
  );

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="pointer-events-none fixed right-4 top-4 z-[120] flex w-[calc(100%-2rem)] max-w-sm flex-col gap-2.5 sm:right-6 sm:top-6">
        {toasts.map((t) => {
          const s = STYLES[t.type];
          const Icon = s.icon;
          return (
            <div
              key={t.id}
              className={`pointer-events-auto flex animate-scale-in items-start gap-3 rounded-2xl border bg-paper px-4 py-3 shadow-lift ${s.ring}`}
              role="status"
            >
              <Icon className={`mt-0.5 h-[18px] w-[18px] shrink-0 ${s.iconColor}`} strokeWidth={2.2} />
              <p className="flex-1 text-sm font-medium leading-relaxed text-ink">{t.message}</p>
              <button
                onClick={() => remove(t.id)}
                className="-mr-1 mt-0.5 rounded-md p-0.5 text-ink-300 transition hover:bg-sand-100 hover:text-ink"
                aria-label="关闭提示"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
          );
        })}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast(): ToastContextValue {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error('useToast must be used inside ToastProvider');
  return ctx;
}
