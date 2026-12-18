import { request, qs, ApiError } from '../../shared/http';
import type { ChatResult, Conversation, ConversationDetail, ConversationSummary } from './types';

export { ApiError } from '../../shared/http';

/** Customer-facing conversation API client (chat + own history). */
export const conversationApi = {
  listConversations: (limit = 30, offset = 0) =>
    request<{ items: ConversationSummary[]; total: number }>(`/conversations${qs({ limit, offset })}`),
  createConversation: () => request<{ conversation: Conversation }>('/conversations', { method: 'POST' }),
  getConversation: (id: string) => request<{ conversation: ConversationDetail }>(`/conversations/${id}`),
  sendMessage: (id: string, content: string) =>
    request<ChatResult>(`/conversations/${id}/messages`, { method: 'POST', body: JSON.stringify({ content }) }),
  requestHandoff: (id: string) => request<ChatResult>(`/conversations/${id}/handoff`, { method: 'POST' }),
  resolveConversation: (id: string) =>
    request<{ conversation: ConversationDetail }>(`/conversations/${id}/resolve`, { method: 'POST' }),
  rateConversation: (id: string, score: number, comment: string) =>
    request<{ conversation: ConversationDetail }>(`/conversations/${id}/rating`, {
      method: 'POST',
      body: JSON.stringify({ score, comment }),
    }),
  deleteConversation: (id: string) => request<{ ok: boolean }>(`/conversations/${id}`, { method: 'DELETE' }),
  exportAccount: async (): Promise<{ blob: Blob; filename: string }> => {
    type ExportJob = { id: string; status: string; error?: string };
    const created = await request<{ export: ExportJob }>('/account/exports', { method: 'POST' });
    let job = created.export;
    for (let attempt = 0; attempt < 30 && job.status !== 'completed'; attempt += 1) {
      if (job.status === 'failed' || job.status === 'expired') {
        throw new ApiError(500, 'export_failed', job.error || '导出任务失败，请稍后重试');
      }
      await new Promise((resolve) => setTimeout(resolve, 1000));
      job = (await request<{ export: ExportJob }>(`/account/exports/${job.id}`)).export;
    }
    if (job.status !== 'completed') {
      throw new ApiError(504, 'export_timeout', '导出任务仍在处理中，请稍后重试');
    }
    const token = await request<{ download_url: string }>(`/account/exports/${job.id}/token`, { method: 'POST' });
    let res: Response;
    try {
      res = await fetch(token.download_url, { credentials: 'omit' });
    } catch {
      throw new ApiError(0, 'network_error', '网络连接失败，请检查网络后重试');
    }
    if (!res.ok) {
      let message = '导出个人数据失败';
      try {
        const data = (await res.json()) as { error?: { message?: string } };
        message = data.error?.message || message;
      } catch {
        // Keep the generic message for non-JSON responses.
      }
      throw new ApiError(res.status, 'export_failed', message);
    }
    const disposition = res.headers.get('Content-Disposition') || '';
    const match = /filename="([^"]+)"/.exec(disposition);
    return { blob: await res.blob(), filename: match?.[1] || 'aster-account-export.json' };
  },
  deleteAccount: (password: string) =>
    request<{ ok: boolean }>('/auth/account', {
      method: 'DELETE',
      body: JSON.stringify({ password, confirm: 'DELETE' }),
    }),
};
