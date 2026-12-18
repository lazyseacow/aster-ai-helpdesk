// Eager admin shell surface. Route pages are intentionally not re-exported
// here so the app layer can keep each page in its own lazy-loaded chunk.
export { AdminAuthProvider, useAdminAuth } from './AdminAuthContext';
export { AdminLayout } from './components/AdminLayout';
export { AdminLoginPage } from './pages/AdminLoginPage';
export { adminApi } from './api';
