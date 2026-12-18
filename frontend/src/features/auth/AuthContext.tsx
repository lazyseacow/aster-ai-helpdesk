import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { authApi } from './api';
import type { User } from './types';
import { getStoredWorkspace, normalizeWorkspaceSlug, setStoredWorkspace } from './workspace';

type AuthModalMode = 'login' | 'register';

interface AuthContextValue {
  user: User | null;
  loading: boolean;
  authVersion: number;
  modalMode: AuthModalMode | null;
  openAuth: (mode?: AuthModalMode) => void;
  closeAuth: () => void;
  setModalMode: (mode: AuthModalMode) => void;
  login: (email: string, password: string, workspace?: string) => Promise<void>;
  register: (name: string, email: string, password: string, workspace?: string) => Promise<void>;
  logout: () => Promise<void>;
  refreshUser: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [authVersion, setAuthVersion] = useState(0);
  const [modalMode, setModalMode] = useState<AuthModalMode | null>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const { user: me } = await authApi.me();
        if (!cancelled) setUser(me);
      } catch {
        // Not signed in (or a transient failure): stay anonymous. Asking a
        // question requires a registered account, so no implicit guest session
        // is created here.
        if (!cancelled) setUser(null);
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const openAuth = useCallback((mode: AuthModalMode = 'login') => setModalMode(mode), []);
  const closeAuth = useCallback(() => setModalMode(null), []);

  const login = useCallback(async (email: string, password: string, workspace?: string) => {
    const previous = getStoredWorkspace();
    const target = normalizeWorkspaceSlug(workspace ?? previous);
    const { user: u } = await authApi.login({ email, password, workspace: target });
    setStoredWorkspace(target);
    setUser(u);
    setAuthVersion((v) => v + 1);
    setModalMode(null);
    // The public service profile is workspace-scoped; reload once when the
    // selected workspace changes so branding/taxonomy match the new session.
    if (target !== previous) window.location.reload();
  }, []);

  const register = useCallback(async (name: string, email: string, password: string, workspace?: string) => {
    const previous = getStoredWorkspace();
    const target = normalizeWorkspaceSlug(workspace ?? previous);
    const { user: u } = await authApi.register({ name, email, password, workspace: target });
    setStoredWorkspace(target);
    setUser(u);
    setAuthVersion((v) => v + 1);
    setModalMode(null);
    if (target !== previous) window.location.reload();
  }, []);

  const logout = useCallback(async () => {
    try {
      await authApi.logout();
    } catch {
      // Ignore network errors on logout; clear local auth state anyway.
    }
    setUser(null);
    setAuthVersion((v) => v + 1);
  }, []);

  const refreshUser = useCallback(async () => {
    try {
      const { user: me } = await authApi.me();
      setUser(me);
    } catch {
      // keep current user
    }
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      loading,
      authVersion,
      modalMode,
      openAuth,
      closeAuth,
      setModalMode,
      login,
      register,
      logout,
      refreshUser,
    }),
    [user, loading, authVersion, modalMode, openAuth, closeAuth, login, register, logout, refreshUser],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider');
  return ctx;
}
