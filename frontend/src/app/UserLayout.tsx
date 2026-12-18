import { useEffect, useState } from 'react';
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { History, LogOut, Menu, MessageSquareText, X } from 'lucide-react';
import { Logo } from '../shared/ui/Logo';
import { ConversationSidebar } from '../features/conversation/components/ConversationSidebar';
import { ConversationsProvider, useConversations } from '../features/conversation/ConversationsContext';
import { useAuth } from '../features/auth';
import { useToast } from '../shared/providers/ToastContext';

function Shell() {
  const { user, openAuth, logout } = useAuth();
  const { conversations, loading, busy } = useConversations();
  const toast = useToast();
  const navigate = useNavigate();
  const location = useLocation();
  const [drawer, setDrawer] = useState(false);

  const activeId = new URLSearchParams(location.search).get('c');

  useEffect(() => {
    setDrawer(false);
  }, [location.pathname, location.search]);

  async function handleLogout() {
    await logout();
    toast.info('已退出登录');
    navigate('/');
  }

  function handleSelect(id: string) {
    if (busy) return;
    navigate(`/?c=${id}`);
  }

  function handleNew() {
    if (busy) return;
    navigate('/');
  }

  const sidebar = (
    <div className="flex h-full min-h-0 flex-col px-3 pb-3 pt-4">
      <div className="px-1 pb-4">
        <Logo />
      </div>
      <ConversationSidebar
        conversations={conversations}
        activeId={location.pathname === '/' ? activeId : null}
        loading={loading}
        disabled={busy}
        onSelect={handleSelect}
        onNew={handleNew}
      />
    </div>
  );

  const tabClass = ({ isActive }: { isActive: boolean }) =>
    `inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-3 py-1.5 text-[12.5px] font-medium transition-colors ${
      isActive
        ? 'border border-sand-200 bg-paper text-ink shadow-card'
        : 'border border-transparent text-ink-500 hover:text-ink'
    }`;

  return (
    <div className="flex h-dvh overflow-hidden bg-canvas">
      {/* Desktop sidebar */}
      <aside className="hidden w-[256px] shrink-0 lg:block">{sidebar}</aside>

      {/* Stage */}
      <div className="flex min-w-0 flex-1 flex-col overflow-hidden bg-stage lg:rounded-l-[22px] lg:border-l lg:border-sand-200">
        <header className="flex h-[52px] shrink-0 items-center justify-between gap-2 px-3 sm:px-5">
          <div className="flex min-w-0 items-center gap-1.5">
            <button
              type="button"
              onClick={() => setDrawer(true)}
              className="grid h-8 w-8 shrink-0 place-items-center rounded-lg text-ink-500 transition hover:bg-ink/[0.05] hover:text-ink lg:hidden"
              aria-label="打开对话记录"
            >
              <Menu className="h-[18px] w-[18px]" />
            </button>
            <nav className="flex items-center gap-0.5" aria-label="主导航">
              <NavLink to="/" end className={tabClass} aria-label="在线咨询">
                <MessageSquareText className="h-3.5 w-3.5" strokeWidth={2} />
                <span className="hidden sm:inline">在线咨询</span>
              </NavLink>
              <NavLink to="/history" className={tabClass} aria-label="我的对话">
                <History className="h-3.5 w-3.5" strokeWidth={2} />
                <span className="hidden sm:inline">我的对话</span>
              </NavLink>
            </nav>
          </div>

          <div className="flex shrink-0 items-center gap-1.5 sm:gap-2.5">
            {!user && (
              <button
                type="button"
                onClick={() => openAuth('login')}
                className="btn-outline whitespace-nowrap px-3 py-1.5 text-[12px]"
              >
                登录 / 注册
              </button>
            )}
            {user && (
              <>
                <span className="max-w-[96px] truncate text-[12.5px] font-medium text-ink-600 sm:max-w-[160px]">{user.name}</span>
                <button
                  type="button"
                  onClick={handleLogout}
                  className="rounded-lg p-1.5 text-ink-400 transition hover:bg-ink/[0.05] hover:text-ink"
                  title="退出登录"
                  aria-label="退出登录"
                >
                  <LogOut className="h-4 w-4" />
                </button>
              </>
            )}
          </div>
        </header>

        <main className="min-h-0 flex-1 overflow-y-auto scrollbar-thin">
          <Outlet />
        </main>
      </div>

      {/* Mobile sidebar drawer */}
      {drawer && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <div className="absolute inset-0 animate-fade-in bg-black/40" onClick={() => setDrawer(false)} />
          <div className="absolute inset-y-0 left-0 w-[288px] max-w-[86vw] animate-slide-in-left bg-canvas shadow-drawer">
            <button
              type="button"
              onClick={() => setDrawer(false)}
              className="absolute right-2 top-3 z-10 rounded-lg p-1.5 text-ink-400 transition hover:bg-ink/[0.05] hover:text-ink"
              aria-label="关闭对话记录"
            >
              <X className="h-4 w-4" />
            </button>
            {sidebar}
          </div>
        </div>
      )}
    </div>
  );
}

export function UserLayout() {
  return (
    <ConversationsProvider>
      <Shell />
    </ConversationsProvider>
  );
}
