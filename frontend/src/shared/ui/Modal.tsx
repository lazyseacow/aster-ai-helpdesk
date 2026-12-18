import { useEffect, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { AlertTriangle, Loader2, X } from 'lucide-react';
import { useTheme } from '../lib/theme';

export function Spinner({ className = 'h-4 w-4' }: { className?: string }) {
  return <Loader2 className={`animate-spin ${className}`} strokeWidth={2.2} />;
}

export function Modal({
  open,
  onClose,
  title,
  subtitle,
  children,
  footer,
  size = 'md',
  bodyClassName = '',
}: {
  open: boolean;
  onClose: () => void;
  title?: ReactNode;
  subtitle?: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
  size?: 'sm' | 'md' | 'lg' | 'xl';
  bodyClassName?: string;
}) {
  const theme = useTheme();

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    document.addEventListener('keydown', onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      document.removeEventListener('keydown', onKey);
      document.body.style.overflow = prev;
    };
  }, [open, onClose]);

  if (!open) return null;
  const widths = { sm: 'max-w-md', md: 'max-w-xl', lg: 'max-w-3xl', xl: 'max-w-5xl' } as const;

  return createPortal(
    <div className={theme === 'dark' ? 'theme-dark' : undefined}>
      <div
        className="fixed inset-0 z-[100] flex items-end justify-center p-0 sm:items-center sm:p-6"
        role="dialog"
        aria-modal="true"
        aria-label={typeof title === 'string' && title.trim() ? title : '对话框'}
      >
        <div className="absolute inset-0 animate-fade-in bg-black/45 backdrop-blur-[2px]" onClick={onClose} />
        <div
          className={`relative flex max-h-[92vh] w-full ${widths[size]} animate-scale-in flex-col overflow-hidden rounded-t-2xl border border-sand-200 bg-paper shadow-lift sm:rounded-2xl`}
        >
          {(title || subtitle) && (
            <div className="flex items-start justify-between gap-4 border-b border-sand-200 px-6 py-4">
              <div>
                {title && <h3 className="text-[15px] font-bold tracking-tight text-ink">{title}</h3>}
                {subtitle && <p className="mt-1 text-[13px] text-ink-400">{subtitle}</p>}
              </div>
              <button
                onClick={onClose}
                className="-mr-1.5 -mt-1 rounded-lg p-2 text-ink-400 transition hover:bg-sand-100 hover:text-ink"
                aria-label="关闭"
              >
                <X className="h-[17px] w-[17px]" />
              </button>
            </div>
          )}
          <div className={`flex-1 overflow-y-auto scrollbar-thin px-6 py-5 ${bodyClassName}`}>{children}</div>
          {footer && <div className="flex items-center justify-end gap-2 border-t border-sand-200 bg-sand-50 px-6 py-3.5">{footer}</div>}
        </div>
      </div>
    </div>,
    document.body,
  );
}

export function ConfirmModal({
  open,
  onClose,
  onConfirm,
  title,
  message,
  confirmLabel = '确认',
  cancelLabel = '取消',
  danger = false,
  loading = false,
}: {
  open: boolean;
  onClose: () => void;
  onConfirm: () => void;
  title: string;
  message: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  danger?: boolean;
  loading?: boolean;
}) {
  return (
    <Modal
      open={open}
      onClose={loading ? () => undefined : onClose}
      size="sm"
      footer={
        <>
          <button className="btn-outline" onClick={onClose} disabled={loading}>
            {cancelLabel}
          </button>
          <button className={danger ? 'btn-coral' : 'btn-primary'} onClick={onConfirm} disabled={loading}>
            {loading && <Spinner />}
            {confirmLabel}
          </button>
        </>
      }
    >
      <div className="flex items-start gap-3.5">
        <span
          className={`grid h-10 w-10 shrink-0 place-items-center rounded-xl ${
            danger ? 'bg-coral-50 text-coral-500' : 'bg-sand-100 text-ink-500'
          }`}
        >
          <AlertTriangle className="h-[18px] w-[18px]" strokeWidth={2} />
        </span>
        <div>
          <h3 className="text-[15px] font-bold text-ink">{title}</h3>
          <div className="mt-1.5 text-[13px] leading-relaxed text-ink-500">{message}</div>
        </div>
      </div>
    </Modal>
  );
}
