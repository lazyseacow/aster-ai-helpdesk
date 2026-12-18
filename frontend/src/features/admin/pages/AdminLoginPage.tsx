import { useState, type FormEvent } from 'react';
import { Navigate, useLocation } from 'react-router-dom';
import { Building2, Eye, EyeOff, LockKeyhole, Mail } from 'lucide-react';
import { Logo } from '../../../shared/ui/Logo';
import { Spinner } from '../../../shared/ui/Modal';
import { useAdminAuth } from '../AdminAuthContext';
import { getStoredWorkspace, isValidWorkspaceSlug, normalizeWorkspaceSlug } from '../../auth';
import { ApiError } from '../api';

export function AdminLoginPage() {
  const { user, loading, login } = useAdminAuth();
  const location = useLocation();
  const from = (location.state as { from?: string } | null)?.from || '/admin';

  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [workspace, setWorkspace] = useState(getStoredWorkspace());
  const [showPw, setShowPw] = useState(false);
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  if (loading) {
    return (
      <div className="grid min-h-dvh place-items-center">
        <Spinner className="h-5 w-5 text-ink-400" />
      </div>
    );
  }
  if (user) return <Navigate to={from} replace />;

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError('');
    if (!email.trim() || !password) {
      setError('请输入管理员邮箱和密码');
      return;
    }
    if (!isValidWorkspaceSlug(workspace)) {
      setError('工作区标识需为 2–32 位小写字母、数字或连字符，且以字母开头');
      return;
    }
    setSubmitting(true);
    try {
      await login(email.trim(), password, normalizeWorkspaceSlug(workspace));
      // Always reload after admin sign-in so an admin who switched workspace
      // gets the new workspace's data rather than stale cached lists.
      window.location.assign(from);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '登录失败，请稍后重试');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="flex min-h-dvh items-center justify-center px-4 py-10">
      <div className="w-full max-w-[380px]">
        <Logo to="/admin" />
        <h1 className="mt-8 text-[20px] font-semibold tracking-[-0.01em] text-ink">管理控制台</h1>

        <form onSubmit={handleSubmit} className="mt-6 space-y-4" noValidate>
          <div>
            <label className="label" htmlFor="admin-workspace">
              工作区
            </label>
            <div className="relative">
              <Building2
                className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300"
                strokeWidth={1.9}
              />
              <input
                id="admin-workspace"
                type="text"
                autoComplete="organization"
                className="input pl-10"
                placeholder="default"
                value={workspace}
                onChange={(e) => setWorkspace(e.target.value)}
                maxLength={32}
              />
            </div>
            <p className="mt-1.5 text-[11px] leading-relaxed text-ink-400">
              默认工作区填 <code>default</code>；多工作区部署请填写管理员所属工作区的 slug。
            </p>
          </div>
          <div>
            <label className="label" htmlFor="admin-email">
              邮箱
            </label>
            <div className="relative">
              <Mail
                className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300"
                strokeWidth={1.9}
              />
              <input
                id="admin-email"
                type="email"
                autoComplete="username"
                className="input pl-10"
                placeholder="admin@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="admin-password">
              密码
            </label>
            <div className="relative">
              <LockKeyhole
                className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300"
                strokeWidth={1.9}
              />
              <input
                id="admin-password"
                type={showPw ? 'text' : 'password'}
                autoComplete="current-password"
                className="input pl-10 pr-11"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
              <button
                type="button"
                onClick={() => setShowPw((v) => !v)}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-lg p-1.5 text-ink-300 transition hover:bg-sand-100 hover:text-ink"
                aria-label={showPw ? '隐藏密码' : '显示密码'}
              >
                {showPw ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </button>
            </div>
          </div>

          {error && (
            <div
              className="rounded-xl border border-coral-200 bg-coral-50 px-3.5 py-2.5 text-[12px] font-medium leading-relaxed text-coral-600"
              role="alert"
            >
              {error}
            </div>
          )}

          <button type="submit" className="btn-primary w-full py-3" disabled={submitting}>
            {submitting && <Spinner />}
            登录
          </button>
        </form>

      </div>
    </div>
  );
}
