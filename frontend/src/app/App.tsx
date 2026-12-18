import { lazy, Suspense, useEffect, useState } from 'react';
import { Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { Loader2 } from 'lucide-react';
import { ToastProvider } from '../shared/providers/ToastContext';
import { AuthProvider, AuthModal, workspaceQuery } from '../features/auth';
import { UserLayout } from './UserLayout';
import { ChatPage } from '../features/conversation/ChatPage';
import { HistoryPage } from '../features/conversation/HistoryPage';
import { configureProfile } from '../features/conversation/meta';
import type { MetaResponse } from '../features/conversation/types';
import { request } from '../shared/http';

// The admin console is a separate application: its own entry, auth session and
// bundle. Customer code never links to it and never loads it.
const AdminApp = lazy(() => import('./AdminApp').then((m) => ({ default: m.AdminApp })));
const EmbedChatPage = lazy(() =>
  import('../features/embed/EmbedChatPage').then((m) => ({ default: m.EmbedChatPage })),
);

const TITLES: Record<string, string> = {
  '/': '在线咨询 · Aster AI Helpdesk',
  '/history': '我的对话 · Aster AI Helpdesk',
};

function RouteFallback() {
  return (
    <div className="flex min-h-screen items-center justify-center gap-2.5 bg-canvas text-sm font-semibold text-ink-400">
      <Loader2 className="h-4 w-4 animate-spin" />
      正在加载…
    </div>
  );
}

function TitleSync() {
  const { pathname } = useLocation();
  useEffect(() => {
    document.title = TITLES[pathname] || 'Aster AI Helpdesk';
  }, [pathname]);
  return null;
}

function CustomerApp() {
  return (
    <AuthProvider>
      <TitleSync />
      <Routes>
        <Route element={<UserLayout />}>
          <Route index element={<ChatPage />} />
          <Route path="history" element={<HistoryPage />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
      <AuthModal />
    </AuthProvider>
  );
}

export default function App() {
  const [profileReady, setProfileReady] = useState(false);

  useEffect(() => {
    let cancelled = false;
    request<MetaResponse>('/meta' + workspaceQuery())
      .then((meta) => {
        if (!cancelled) configureProfile(meta.profile);
      })
      .catch(() => {
        // The built-in generic profile remains usable when metadata is briefly unavailable.
      })
      .finally(() => {
        if (!cancelled) setProfileReady(true);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  if (!profileReady) return <RouteFallback />;

  return (
    <ToastProvider>
      <Suspense fallback={<RouteFallback />}>
        <Routes>
          <Route path="/admin/*" element={<AdminApp />} />
          <Route path="/embed" element={<EmbedChatPage />} />
          <Route path="*" element={<CustomerApp />} />
        </Routes>
      </Suspense>
    </ToastProvider>
  );
}
