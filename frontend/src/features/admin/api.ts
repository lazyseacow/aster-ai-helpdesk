import { request, qs } from '../../shared/http';
import type { ConversationDetail, Message, Ticket } from '../conversation';
import type {
  AdminConversationList,
  ConversationFilters,
  FAQ,
  FAQInput,
  FAQResult,
  Overview,
  SatisfactionOverview,
  TicketSummary,
  User,
} from './types';

export { ApiError } from '../../shared/http';

/**
 * Admin console API client. It lives apart from the customer client so the
 * admin bundle never carries customer endpoints (and vice versa); the two
 * sessions are isolated server-side by cookie + JWT scope.
 */
export const adminApi = {
  // ---- admin session ----
  me: () => request<{ user: User }>('/admin/auth/me'),
  login: (input: { email: string; password: string }) =>
    request<{ user: User }>('/admin/auth/login', { method: 'POST', body: JSON.stringify(input) }),
  logout: () => request<{ ok: boolean }>('/admin/auth/logout', { method: 'POST' }),

  // ---- console data ----
  overview: (days: number) => request<Overview>(`/admin/overview${qs({ days })}`),
  conversations: (filters: ConversationFilters) =>
    request<AdminConversationList>(`/admin/conversations${qs({ ...filters })}`),
  conversationDetail: (id: string) =>
    request<{ conversation: ConversationDetail; user: User }>(`/admin/conversations/${id}`),
  tickets: (status = '') => request<{ items: TicketSummary[] }>(`/admin/handoffs${qs({ status })}`),
  claimTicket: (id: string) => request<{ ticket: Ticket }>(`/admin/handoffs/${id}/claim`, { method: 'POST' }),
  replyTicket: (id: string, content: string) =>
    request<{ message: Message; ticket: Ticket }>(`/admin/handoffs/${id}/messages`, {
      method: 'POST',
      body: JSON.stringify({ content }),
    }),
  resolveTicket: (id: string) =>
    request<{ ticket: Ticket }>(`/admin/handoffs/${id}/resolve`, { method: 'POST' }),
  satisfaction: (days: number) => request<SatisfactionOverview>(`/admin/analytics/satisfaction${qs({ days })}`),
  faqs: () => request<{ items: FAQ[]; total: number }>('/admin/faqs'),
  createFAQ: (input: FAQInput) => request<FAQResult>('/admin/faqs', { method: 'POST', body: JSON.stringify(input) }),
  updateFAQ: (id: string, input: FAQInput) =>
    request<FAQResult>(`/admin/faqs/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteFAQ: (id: string) => request<FAQResult>(`/admin/faqs/${id}`, { method: 'DELETE' }),
  reindex: () => request<{ indexed: number; message: string }>('/admin/faqs/reindex', { method: 'POST' }),
};
