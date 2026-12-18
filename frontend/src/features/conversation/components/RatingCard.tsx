import { useEffect, useState } from 'react';
import { Check, PencilLine } from 'lucide-react';
import { InteractiveStars, StarRating } from '../../../shared/ui/StarRating';
import { Spinner } from '../../../shared/ui/Modal';
import type { ConversationDetail } from '../types';

interface Props {
  detail: ConversationDetail;
  onSubmit: (score: number, comment: string) => Promise<boolean>;
}

export function RatingCard({ detail, onSubmit }: Props) {
  const existing = detail.rating;
  const [editing, setEditing] = useState(false);
  const [score, setScore] = useState(existing?.score || 0);
  const [comment, setComment] = useState(existing?.comment || '');
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    setEditing(false);
    setScore(existing?.score || 0);
    setComment(existing?.comment || '');
  }, [detail.id, existing?.score, existing?.comment]);

  async function submit() {
    if (!score || submitting) return;
    setSubmitting(true);
    try {
      const ok = await onSubmit(score, comment);
      if (ok) setEditing(false);
    } finally {
      setSubmitting(false);
    }
  }

  if (existing && !editing) {
    return (
      <div className="rate-card animate-fade-up">
        <div className="flex items-center gap-2">
          <span className="grid h-5 w-5 shrink-0 place-items-center rounded-full bg-ink text-canvas">
            <Check className="h-3 w-3" strokeWidth={2.6} />
          </span>
          <span className="shrink-0 text-[13px] font-semibold text-ink">已评价</span>
          <StarRating value={existing.score} size="sm" className="shrink-0" />
          {existing.comment && (
            <span className="min-w-0 flex-1 truncate text-[12px] text-ink-500" title={existing.comment}>
              “{existing.comment}”
            </span>
          )}
          <button
            type="button"
            onClick={() => setEditing(true)}
            className="ml-auto inline-flex shrink-0 items-center gap-1 rounded-lg px-2 py-1 text-[11.5px] font-medium text-ink-500 transition hover:bg-ink/[0.05] hover:text-ink"
          >
            <PencilLine className="h-3 w-3" />
            修改评价
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="rate-card animate-fade-up">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-[13.5px] font-semibold text-ink">这次服务您满意吗？</p>
        <InteractiveStars value={score} onChange={setScore} size={26} disabled={submitting} />
      </div>

      {(score > 0 || editing) && (
        <div className="mt-3 space-y-2.5">
          <textarea
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            rows={2}
            maxLength={500}
            placeholder="可以告诉我们更多感受或建议（选填）"
            className="input resize-none text-[13px]"
            disabled={submitting}
          />
          <div className="flex items-center justify-between gap-2">
            <span className="font-mono text-[10.5px] text-ink-300">{comment.length}/500</span>
            <div className="flex items-center gap-1.5">
              {existing && (
                <button
                  type="button"
                  onClick={() => {
                    setEditing(false);
                    setScore(existing.score);
                    setComment(existing.comment || '');
                  }}
                  className="btn-ghost btn-sm"
                  disabled={submitting}
                >
                  取消
                </button>
              )}
              <button type="button" onClick={submit} disabled={!score || submitting} className="btn-primary btn-sm px-3.5">
                {submitting && <Spinner className="h-3.5 w-3.5" />}
                {existing ? '更新评价' : '提交评价'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
