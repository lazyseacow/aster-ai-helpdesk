import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { conversationApi, ApiError } from './api';
import type { ConversationSummary } from './types';
import { useAuth } from '../auth';
import { useToast } from '../../shared/providers/ToastContext';

interface ConversationsValue {
  conversations: ConversationSummary[];
  loading: boolean;
  /** True while a message is in flight, so navigation cannot swap the thread mid-send. */
  busy: boolean;
  refresh: (silent?: boolean) => Promise<void>;
  setBusy: (v: boolean) => void;
}

const ConversationsContext = createContext<ConversationsValue | null>(null);

export function ConversationsProvider({ children }: { children: ReactNode }) {
  const { user, loading: authLoading, authVersion } = useAuth();
  const toast = useToast();
  const [conversations, setConversations] = useState<ConversationSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusyState] = useState(false);
  const busyRef = useRef(false);

  const refresh = useCallback(
    async (silent = false) => {
      // History belongs to a signed-in customer; anonymous visitors have none.
      if (!user) {
        setConversations([]);
        setLoading(false);
        return;
      }
      if (!silent) setLoading(true);
      try {
        const res = await conversationApi.listConversations(50, 0);
        setConversations(res.items || []);
      } catch (err) {
        if (!silent) toast.error(err instanceof ApiError ? err.message : '加载对话记录失败');
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [toast, user],
  );

  useEffect(() => {
    if (!authLoading) void refresh();
  }, [authLoading, authVersion, refresh]);

  const setBusy = useCallback((v: boolean) => {
    busyRef.current = v;
    setBusyState(v);
  }, []);

  const value = useMemo<ConversationsValue>(
    () => ({ conversations, loading, busy, refresh, setBusy }),
    [conversations, loading, busy, refresh, setBusy],
  );

  return <ConversationsContext.Provider value={value}>{children}</ConversationsContext.Provider>;
}

export function useConversations(): ConversationsValue {
  const ctx = useContext(ConversationsContext);
  if (!ctx) throw new Error('useConversations must be used inside ConversationsProvider');
  return ctx;
}
