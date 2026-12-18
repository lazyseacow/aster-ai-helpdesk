import { lazy, Suspense, useEffect } from 'react';
import { Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { Loader2 } from 'lucide-react';
import { AdminAuthProvider } from '../features/admin';
import { ThemeContext } from '../shared/lib/theme';
import { AdminLayout } from '../features/admin';
import { AdminLoginPage } from '../features/admin';

// Each console screen is its own chunk; the customer bundle never imports the
// admin application, and the admin application never imports customer pages.
const OverviewPage = lazy(() => import('../features/admin/pages/OverviewPage').then((m) => ({ default: m.OverviewPage })));
const ConversationsPage = lazy(() =>
  import('../features/admin/pages/ConversationsPage').then((m) => ({ default: m.ConversationsPage })),
);
const HandoffsPage = lazy(() => import('../features/admin/pages/HandoffsPage').then((m) => ({ default: m.HandoffsPage })));
const SatisfactionPage = lazy(() =>
  import('../features/admin/pages/SatisfactionPage').then((m) => ({ default: m.SatisfactionPage })),
);
const FAQsPage = lazy(() => import('../features/admin/pages/FAQsPage').then((m) => ({ default: m.FAQsPage })));
const DocumentsPage = lazy(() =>
  import('../features/admin/pages/DocumentsPage').then((m) => ({ default: m.DocumentsPage })),
);
const KnowledgeOpsPage = lazy(() =>
  import('../features/admin/pages/KnowledgeOpsPage').then((m) => ({ default: m.KnowledgeOpsPage })),
);
const TeamPage = lazy(() => import('../features/admin/pages/TeamPage').then((m) => ({ default: m.TeamPage })));
const IntegrationsPage = lazy(() =>
  import('../features/admin/pages/IntegrationsPage').then((m) => ({ default: m.IntegrationsPage })),
);
const ServiceProfilePage = lazy(() =>
  import('../features/admin/pages/ServiceProfilePage').then((m) => ({ default: m.ServiceProfilePage })),
);

const TITLES: Record<string, string> = {
  '/admin': '运营总览 · Aster 管理控制台',
  '/admin/login': '登录 · Aster 管理控制台',
  '/admin/conversations': '对话记录 · Aster 管理控制台',
  '/admin/handoffs': '人工工单 · Aster 管理控制台',
  '/admin/satisfaction': '满意度分析 · Aster 管理控制台',
  '/admin/faqs': 'FAQ 知识库 · Aster 管理控制台',
  '/admin/documents': '来源文档 · Aster 管理控制台',
  '/admin/knowledge': '知识运营 · Aster 管理控制台',
  '/admin/team': '团队与审计 · Aster 管理控制台',
  '/admin/integrations': '集成与 API · Aster 管理控制台',
  '/admin/settings': '服务配置 · Aster 管理控制台',
};

function TitleSync() {
  const { pathname } = useLocation();
  useEffect(() => {
    document.title = TITLES[pathname] || 'Aster 管理控制台';
  }, [pathname]);
  return null;
}

function Fallback() {
  return (
    <div className="flex min-h-dvh items-center justify-center gap-2.5 font-mono text-[11px] text-ink-400">
      <Loader2 className="h-4 w-4 animate-spin" />
      正在加载…
    </div>
  );
}

export function AdminApp() {
  return (
    <AdminAuthProvider>
      <ThemeContext.Provider value="dark">
        <div className="theme-dark min-h-dvh bg-canvas font-sans text-ink antialiased">
          <TitleSync />
          <Suspense fallback={<Fallback />}>
            <Routes>
              <Route path="login" element={<AdminLoginPage />} />
              <Route element={<AdminLayout />}>
                <Route index element={<OverviewPage />} />
                <Route path="conversations" element={<ConversationsPage />} />
                <Route path="handoffs" element={<HandoffsPage />} />
                <Route path="satisfaction" element={<SatisfactionPage />} />
              <Route path="faqs" element={<FAQsPage />} />
              <Route path="documents" element={<DocumentsPage />} />
                <Route path="knowledge" element={<KnowledgeOpsPage />} />
                <Route path="team" element={<TeamPage />} />
                <Route path="integrations" element={<IntegrationsPage />} />
                <Route path="settings" element={<ServiceProfilePage />} />
              </Route>
              <Route path="*" element={<Navigate to="/admin" replace />} />
            </Routes>
          </Suspense>
        </div>
      </ThemeContext.Provider>
    </AdminAuthProvider>
  );
}
