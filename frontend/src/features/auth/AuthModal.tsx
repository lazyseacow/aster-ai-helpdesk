import { useEffect, useState, type FormEvent } from 'react';
import { Building2, Eye, EyeOff, LockKeyhole, Mail, UserRound, X } from 'lucide-react';
import { Logo } from '../../shared/ui/Logo';
import { Modal, Spinner } from '../../shared/ui/Modal';
import { useAuth } from './AuthContext';
import { useToast } from '../../shared/providers/ToastContext';
import { ApiError } from './api';
import { getStoredWorkspace, isValidWorkspaceSlug, normalizeWorkspaceSlug } from './workspace';

export function AuthModal() {
  const { modalMode, closeAuth, setModalMode, login, register } = useAuth();
  const toast = useToast();
  const open = modalMode !== null;
  const mode = modalMode || 'login';

  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [workspace, setWorkspace] = useState(getStoredWorkspace());
  const [showPw, setShowPw] = useState(false);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (open) {
      setError('');
      setPassword('');
      setShowPw(false);
      setWorkspace(getStoredWorkspace());
    }
  }, [open, mode]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError('');
    if (mode === 'register') {
      if (name.trim().length < 2) {
        setError('昵称至少需要 2 个字符');
        return;
      }
    }
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email.trim())) {
      setError('请输入有效的邮箱地址');
      return;
    }
    if (!isValidWorkspaceSlug(workspace)) {
      setError('工作区标识需为 2–32 位小写字母、数字或连字符，且以字母开头');
      return;
    }
    if (mode === 'register') {
      if (password.length < 8) {
        setError('密码长度至少 8 位');
        return;
      }
      if (!/[A-Za-z]/.test(password) || !/\d/.test(password)) {
        setError('密码需同时包含字母和数字');
        return;
      }
    } else if (!password) {
      setError('请输入密码');
      return;
    }
    setLoading(true);
    try {
      if (mode === 'login') {
        await login(email.trim(), password, normalizeWorkspaceSlug(workspace));
        toast.success('登录成功，欢迎回来');
      } else {
        await register(name.trim(), email.trim(), password, normalizeWorkspaceSlug(workspace));
        toast.success('账号创建成功，历史会话已为你保留');
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '操作失败，请稍后重试');
    } finally {
      setLoading(false);
    }
  }

  return (
    <Modal open={open} onClose={closeAuth} size="sm" bodyClassName="p-0">
      <div className="relative px-6 pb-6 pt-6 sm:px-7 sm:pb-7 sm:pt-7">
        <button
          type="button"
          onClick={closeAuth}
          className="absolute right-4 top-4 rounded-lg p-2 text-ink-400 transition hover:bg-sand-100 hover:text-ink"
          aria-label="关闭"
        >
          <X className="h-[17px] w-[17px]" />
        </button>
        <Logo />
        <div className="mt-6">
          <h2 className="text-[20px] font-bold tracking-[-0.02em] text-ink">
            {mode === 'login' ? '欢迎回来' : '创建你的 Aster 账号'}
          </h2>
        </div>

        <div className="mt-5 grid grid-cols-2 rounded-full border border-sand-200 bg-sand-50 p-1">
          {(['login', 'register'] as const).map((m) => (
            <button
              key={m}
              type="button"
              onClick={() => setModalMode(m)}
              className={`rounded-full py-2 text-[12.5px] font-medium transition ${
                mode === m ? 'bg-paper text-ink shadow-card' : 'text-ink-400 hover:text-ink'
              }`}
            >
              {m === 'login' ? '登录' : '注册'}
            </button>
          ))}
        </div>

        <form onSubmit={handleSubmit} className="mt-5 space-y-4">
          <div>
            <label className="label" htmlFor="auth-workspace">工作区</label>
            <div className="relative">
              <Building2 className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300" strokeWidth={1.9} />
              <input
                id="auth-workspace"
                className="input pl-10"
                placeholder="default"
                value={workspace}
                onChange={(e) => setWorkspace(e.target.value)}
                maxLength={32}
                autoComplete="organization"
              />
            </div>
          </div>
          {mode === 'register' && (
            <div>
              <label className="label" htmlFor="auth-name">昵称</label>
              <div className="relative">
                <UserRound className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300" strokeWidth={1.9} />
                <input
                  id="auth-name"
                  className="input pl-10"
                  placeholder="你的昵称"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  maxLength={30}
                  autoComplete="nickname"
                />
              </div>
            </div>
          )}
          <div>
            <label className="label" htmlFor="auth-email">邮箱</label>
            <div className="relative">
              <Mail className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300" strokeWidth={1.9} />
              <input
                id="auth-email"
                type="email"
                className="input pl-10"
                placeholder="name@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                autoComplete="email"
              />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="auth-password">密码</label>
            <div className="relative">
              <LockKeyhole className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300" strokeWidth={1.9} />
              <input
                id="auth-password"
                type={showPw ? 'text' : 'password'}
                className="input px-10"
                placeholder={mode === 'register' ? '至少 8 位，包含字母和数字' : '请输入密码'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoComplete={mode === 'register' ? 'new-password' : 'current-password'}
              />
              <button
                type="button"
                onClick={() => setShowPw((v) => !v)}
                className="absolute right-3 top-1/2 -translate-y-1/2 rounded-md p-1 text-ink-300 transition hover:text-ink"
                aria-label={showPw ? '隐藏密码' : '显示密码'}
              >
                {showPw ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </button>
            </div>
          </div>

          {error && (
            <div
              className="rounded-xl border border-coral-200 bg-coral-50 px-3.5 py-2.5 text-[12.5px] font-medium leading-relaxed text-coral-600"
              role="alert"
            >
              {error}
            </div>
          )}

          <button type="submit" className="btn-primary w-full py-3" disabled={loading}>
            {loading && <Spinner />}
            {mode === 'login' ? '登录' : '创建账号并继续'}
          </button>
        </form>
      </div>
    </Modal>
  );
}
