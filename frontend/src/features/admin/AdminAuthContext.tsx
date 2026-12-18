import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { adminApi } from './api';
import type { User } from './types';
import { getStoredWorkspace, normalizeWorkspaceSlug, setStoredWorkspace } from '../auth';

interface AdminAuthValue {
  user: User | null;
  loading: boolean;
  login: (email: string, password: string, workspace?: string) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
}

const AdminAuthContext = createContext<AdminAuthValue | null>(null);

/**
 * Admin console session. It is intentionally not derived from the customer
 * AuthContext: admins authenticate through /api/admin/auth/* with their own
 * HttpOnly cookie, so a customer session on the same browser is unaffected
 * (and vice versa). Unauthenticated visitors get `user === null` — never an
 * implicit guest session.
 */
export function AdminAuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    adminApi
      .me()
      .then(({ user: me }) => {
        if (!cancelled) setUser(me);
      })
      .catch(() => {
        if (!cancelled) setUser(null);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const login = useCallback(async (email: string, password: string, workspace?: string) => {
    const target = normalizeWorkspaceSlug(workspace ?? getStoredWorkspace());
    const { user: me } = await adminApi.login({ email, password, workspace: target });
    setStoredWorkspace(target);
    setUser(me);
  }, []);

  const logout = useCallback(async () => {
    try {
      await adminApi.logout();
    } catch {
      // Local state must be cleared even if the request fails.
    }
    setUser(null);
  }, []);

  const refresh = useCallback(async () => {
    try {
      const { user: me } = await adminApi.me();
      setUser(me);
    } catch {
      // Keep the current session; protected calls surface auth errors themselves.
    }
  }, []);

  const value = useMemo<AdminAuthValue>(
    () => ({ user, loading, login, logout, refresh }),
    [user, loading, login, logout, refresh],
  );

  return <AdminAuthContext.Provider value={value}>{children}</AdminAuthContext.Provider>;
}

export function useAdminAuth(): AdminAuthValue {
  const ctx = useContext(AdminAuthContext);
  if (!ctx) throw new Error('useAdminAuth must be used inside AdminAuthProvider');
  return ctx;
}
