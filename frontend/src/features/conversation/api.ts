import { request, qs } from '../../shared/http';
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
};
