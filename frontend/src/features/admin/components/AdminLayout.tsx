import { Suspense, useCallback, useEffect, useState, type ComponentType } from 'react';
import { Navigate, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import {
  BookOpen,
  FileText,
  FlaskConical,
  Headset,
  LayoutDashboard,
  LogOut,
  Menu,
  MessagesSquare,
  Plug,
  Settings2,
  ShieldCheck,
  Star,
  X,
  type LucideProps,
} from 'lucide-react';
import { Logo } from '../../../shared/ui/Logo';
import { Avatar } from '../../../shared/ui/Avatar';
import { Spinner } from '../../../shared/ui/Modal';
import { useAdminAuth } from '../AdminAuthContext';
import { useToast } from '../../../shared/providers/ToastContext';
import { adminApi } from '../api';
import { useRealtime } from '../../../shared/lib/realtime';

interface NavItem {
  to: string;
  label: string;
  icon: ComponentType<LucideProps>;
  end?: boolean;
  badge?: 'handoffs';
  permission?: string;
}

const NAV_ITEMS: NavItem[] = [
  { to: '/admin', label: '运营总览', icon: LayoutDashboard, end: true },
  { to: '/admin/conversations', label: '对话记录', icon: MessagesSquare },
  { to: '/admin/handoffs', label: '人工工单', icon: Headset, badge: 'handoffs' },
  { to: '/admin/satisfaction', label: '满意度分析', icon: Star },
  { to: '/admin/faqs', label: 'FAQ 知识库', icon: BookOpen },
  { to: '/admin/documents', label: '来源文档', icon: FileText },
  { to: '/admin/knowledge', label: '知识运营', icon: FlaskConical, permission: 'faq:read' },
  { to: '/admin/team', label: '团队与审计', icon: ShieldCheck, permission: 'audit:read' },
  { to: '/admin/integrations', label: '集成与 API', icon: Plug, permission: 'integration:manage' },
  { to: '/admin/settings', label: '服务配置', icon: Settings2, permission: 'settings:manage' },
];

function AdminShell() {
  const { user, loading, logout } = useAdminAuth();
  const toast = useToast();
  const navigate = useNavigate();
  const location = useLocation();
  const [pending, setPending] = useState(0);
  const [drawerOpen, setDrawerOpen] = useState(false);

  const isAdmin = user?.role === 'admin';

  const refreshPending = useCallback(async () => {
    if (!isAdmin) return;
    try {
      const { items } = await adminApi.tickets('waiting');
      setPending(items.length);
    } catch {
      // Non-critical badge; ignore transient errors.
    }
  }, [isAdmin]);

  // Push updates arrive instantly; the interval is only a safety net (and the
  // primary mechanism while the realtime stream is unavailable).
  const live = useRealtime(isAdmin ? '/api/admin/events' : null, (ev) => {
    if (ev.type === 'tickets' || ev.type === 'ready') refreshPending();
  });

  useEffect(() => {
    if (!isAdmin) return;
    refreshPending();
    const timer = window.setInterval(refreshPending, live ? 30000 : 15000);
    return () => window.clearInterval(timer);
  }, [isAdmin, refreshPending, live]);

  useEffect(() => {
    setDrawerOpen(false);
    window.scrollTo({ top: 0, behavior: 'auto' });
  }, [location.pathname]);

  if (loading) {
    return (
      <div className="grid min-h-screen place-items-center">
        <Spinner className="h-5 w-5 text-ink-400" />
      </div>
    );
  }

  if (!isAdmin) {
    return <Navigate to="/admin/login" replace state={{ from: location.pathname + location.search }} />;
  }

  async function handleLogout() {
    await logout();
    toast.info('已退出管理控制台');
    navigate('/admin/login', { replace: true });
  }

  const sidebar = (
    <div className="flex h-full flex-col">
      <div className="flex items-center justify-between px-4 pb-2 pt-5">
        <Logo to="/admin" />
        <button
          type="button"
          onClick={() => setDrawerOpen(false)}
          className="rounded-lg p-1.5 text-ink-400 transition hover:bg-sand-100 hover:text-ink lg:hidden"
          aria-label="关闭菜单"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <nav className="mt-5 flex-1 space-y-0.5 px-2.5">
        <p className="px-2.5 pb-2 font-mono text-[10px] uppercase tracking-[0.16em] text-ink-400">工作台</p>
        {NAV_ITEMS.filter((item) => !item.permission || user?.permissions?.includes(item.permission)).map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.end}
            className={({ isActive }) =>
              `group flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] font-medium transition-colors ${
                isActive ? 'bg-ink/[0.06] text-ink' : 'text-ink-500 hover:bg-ink/[0.04] hover:text-ink'
              }`
            }
          >
            {({ isActive }) => (
              <>
                <item.icon
                  className={`h-[15px] w-[15px] shrink-0 ${isActive ? 'text-ink' : 'text-ink-400 group-hover:text-ink'}`}
                  strokeWidth={1.9}
                />
                <span className="flex-1">{item.label}</span>
                {item.badge === 'handoffs' && pending > 0 && (
                  <span className="inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-coral px-1 font-mono text-[10px] font-semibold text-canvas">
                    {pending}
                  </span>
                )}
              </>
            )}
          </NavLink>
        ))}
      </nav>

      <div className="mx-2.5 mb-3 border-t border-sand-200 pt-3">
        <div className="flex items-center gap-2.5 px-1.5">
          <Avatar name={user.name} size="sm" />
          <div className="min-w-0 flex-1">
            <p className="truncate text-[12.5px] font-medium text-ink">{user.name}</p>
            <p className="truncate font-mono text-[10px] text-ink-400">{user.email || '管理员'}</p>
          </div>
          <button
            type="button"
            onClick={handleLogout}
            className="rounded-lg p-1.5 text-ink-400 transition hover:bg-sand-100 hover:text-ink"
            title="退出登录"
            aria-label="退出登录"
          >
            <LogOut className="h-4 w-4" />
          </button>
        </div>
      </div>
    </div>
  );

  return (
    <div className="min-h-screen bg-canvas">
      {/* Desktop sidebar */}
      <aside className="fixed inset-y-0 left-0 z-40 hidden w-[232px] border-r border-sand-200 bg-canvas lg:block">{sidebar}</aside>

      {/* Mobile drawer */}
      {drawerOpen && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <div className="absolute inset-0 animate-fade-in bg-black/60" onClick={() => setDrawerOpen(false)} />
          <aside className="absolute inset-y-0 left-0 w-[248px] animate-slide-in-left border-r border-sand-200 bg-canvas">{sidebar}</aside>
        </div>
      )}

      <div className="lg:pl-[232px]">
        {/* Mobile top bar */}
        <header className="sticky top-0 z-30 flex h-12 items-center justify-between border-b border-sand-200 bg-canvas/95 px-3 backdrop-blur lg:hidden">
          <button
            type="button"
            onClick={() => setDrawerOpen(true)}
            className="rounded-lg border border-sand-200 p-1.5 text-ink-500"
            aria-label="打开菜单"
          >
            <Menu className="h-[18px] w-[18px]" />
          </button>
          <div className="flex items-center gap-2 font-mono text-[11px] tracking-wide text-ink-500">
            <span className="h-1.5 w-1.5 rounded-full bg-brand-500" />
            管理控制台
          </div>
          <button
            type="button"
            onClick={() => {
              if (pending > 0) navigate('/admin/handoffs');
            }}
            className="relative rounded-lg border border-sand-200 p-1.5 text-ink-500"
            aria-label="待接入工单"
          >
            <Headset className="h-[18px] w-[18px]" />
            {pending > 0 && (
              <span className="absolute -right-1 -top-1 grid h-4 min-w-[16px] place-items-center rounded-full bg-coral px-1 font-mono text-[9px] font-semibold text-canvas">
                {pending}
              </span>
            )}
          </button>
        </header>

        <main className="mx-auto w-full max-w-[1360px] px-4 py-5 sm:px-6 lg:px-8 lg:py-7">
          <Suspense
            fallback={
              <div className="flex items-center justify-center gap-2.5 py-28 font-mono text-[11px] text-ink-400">
                <Spinner className="h-4 w-4" />
                正在加载页面…
              </div>
            }
          >
            <Outlet />
          </Suspense>
        </main>
      </div>
    </div>
  );
}

export function AdminLayout() {
  return <AdminShell />;
}
