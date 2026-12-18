import { request, qs } from '../../shared/http';
import type { ConversationDetail, Message, ServiceProfile, Ticket } from '../conversation';
import { getStoredWorkspace, normalizeWorkspaceSlug } from '../auth';
import type {
  AdminConversationList,
  AdminRole,
  AdminUser,
  APIKey,
  AuditLog,
  ConversationFilters,
  ChannelCreated,
  ChannelIntegration,
  Team,
  SLAPolicy,
  EvaluationSummary,
  FAQ,
  FAQInput,
  FAQRevision,
  FAQResult,
  ImportFAQResult,
  KnowledgeDocument,
  KnowledgeDocumentInput,
  Overview,
  ProfileRevision,
  SatisfactionOverview,
  TicketSummary,
  UsageOverview,
  User,
  Webhook,
  WebhookDelivery,
  Widget,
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
  login: (input: { email: string; password: string; workspace?: string }) =>
    request<{ user: User }>('/admin/auth/login', {
      method: 'POST',
      body: JSON.stringify({ ...input, workspace: normalizeWorkspaceSlug(input.workspace ?? getStoredWorkspace()) }),
    }),
  logout: () => request<{ ok: boolean }>('/admin/auth/logout', { method: 'POST' }),
  logoutAll: () => request<{ ok: boolean }>('/admin/auth/logout-all', { method: 'POST' }),

  // ---- console data ----
  overview: (days: number) => request<Overview>(`/admin/overview${qs({ days })}`),
  usage: (days: number) => request<UsageOverview>(`/admin/analytics/usage${qs({ days })}`),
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
  getProfile: () => request<{ profile: ServiceProfile }>('/admin/settings/profile'),
  updateProfile: (profile: ServiceProfile, note = '') =>
    request<{ profile: ServiceProfile; revision?: ProfileRevision }>('/admin/settings/profile', {
      method: 'PUT',
      body: JSON.stringify({ ...profile, note }),
    }),
  resetProfile: () =>
    request<{ profile: ServiceProfile; revision?: ProfileRevision }>('/admin/settings/profile/reset', { method: 'POST' }),
  profileRevisions: (params: { limit?: number; offset?: number } = {}) =>
    request<{ items: ProfileRevision[]; total: number }>(`/admin/settings/profile/revisions${qs(params)}`),
  rollbackProfile: (version: number, note = '') =>
    request<{ profile: ServiceProfile; revision: ProfileRevision }>('/admin/settings/profile/rollback', {
      method: 'POST',
      body: JSON.stringify({ version, note }),
    }),
  faqRevisions: (params: { faq_id?: string; status?: string } = {}) =>
    request<{ items: FAQRevision[]; total: number }>(`/admin/faqs/revisions${qs(params)}`),
  importFAQs: (input: { items: FAQInput[]; mode: 'draft' | 'publish'; note?: string }) =>
    request<ImportFAQResult>('/admin/faqs/import', { method: 'POST', body: JSON.stringify(input) }),
  publishRevision: (id: string) =>
    request<{ faq: FAQ; indexed: boolean; warning?: string; revision: FAQRevision }>(
      `/admin/faq-revisions/${id}/publish`,
      { method: 'POST' },
    ),
  rollbackFAQ: (id: string, version: number) =>
    request<{ faq: FAQ; indexed: boolean; warning?: string; revision: FAQRevision }>(`/admin/faqs/${id}/rollback`, {
      method: 'POST',
      body: JSON.stringify({ version }),
    }),
  evaluateRetrieval: (input: {
    cases: { query: string; expected_faq_ids: string[]; expected_intent?: string }[];
    top_k?: number;
    min_hit_rate?: number;
  }) =>
    request<EvaluationSummary>('/admin/evaluations/retrieval', { method: 'POST', body: JSON.stringify(input) }),

  knowledgeDocuments: () =>
    request<{ items: KnowledgeDocument[]; total: number }>('/admin/knowledge-documents'),
  knowledgeDocument: (id: string) =>
    request<{ document: KnowledgeDocument }>(`/admin/knowledge-documents/${id}`),
  createKnowledgeDocument: (input: KnowledgeDocumentInput) =>
    request<{ document: KnowledgeDocument }>('/admin/knowledge-documents', { method: 'POST', body: JSON.stringify(input) }),
  updateKnowledgeDocument: (id: string, input: KnowledgeDocumentInput) =>
    request<{ document: KnowledgeDocument }>(`/admin/knowledge-documents/${id}`, {
      method: 'PUT',
      body: JSON.stringify(input),
    }),
  newKnowledgeDocumentVersion: (id: string) =>
    request<{ document: KnowledgeDocument }>(`/admin/knowledge-documents/${id}/new-version`, { method: 'POST' }),
  publishKnowledgeDocument: (id: string) =>
    request<{ document: KnowledgeDocument; faqs: FAQ[]; warnings?: KnowledgeDocument['warnings'] }>(
      `/admin/knowledge-documents/${id}/publish`,
      { method: 'POST' },
    ),

  // ---- team & audit ----
  users: () => request<{ items: AdminUser[]; total: number }>('/admin/users'),
  createUser: (input: { name: string; email: string; password: string; admin_role: AdminRole }) =>
    request<{ user: AdminUser }>('/admin/users', { method: 'POST', body: JSON.stringify(input) }),
  updateUser: (id: string, input: { admin_role: AdminRole; disabled: boolean }) =>
    request<{ user: AdminUser }>(`/admin/users/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  resetUserPassword: (id: string, new_password: string) =>
    request<{ ok: boolean }>(`/admin/users/${id}/password`, {
      method: 'POST',
      body: JSON.stringify({ new_password }),
    }),
  auditLogs: (params: { limit?: number; offset?: number; action?: string; actor_id?: string } = {}) =>
    request<{ items: AuditLog[]; total: number }>(`/admin/audit-logs${qs(params)}`),

  // ---- integrations ----
  apiKeys: () => request<{ items: APIKey[]; total: number }>('/admin/api-keys'),
  createApiKey: (input: { name: string; scopes: string[]; expires_at?: string }) =>
    request<APIKey>('/admin/api-keys', { method: 'POST', body: JSON.stringify(input) }),
  revokeApiKey: (id: string) => request<{ ok: boolean }>(`/admin/api-keys/${id}`, { method: 'DELETE' }),
  webhooks: () => request<{ items: Webhook[]; total: number; events: string[] }>('/admin/webhooks'),
  createWebhook: (input: { name: string; url: string; events: string[] }) =>
    request<Webhook>('/admin/webhooks', { method: 'POST', body: JSON.stringify(input) }),
  deleteWebhook: (id: string) => request<{ ok: boolean }>(`/admin/webhooks/${id}`, { method: 'DELETE' }),
  webhookDeliveries: (params: { webhook_id?: string; limit?: number } = {}) =>
    request<{ items: WebhookDelivery[]; total: number }>(`/admin/webhook-deliveries${qs(params)}`),
  channels: () => request<{ items: ChannelIntegration[]; total: number }>('/admin/channels'),
  createChannel: (input: { name: string; channel_type: 'email' | 'im' | 'webhook' | 'dingtalk' | 'feishu' | 'wecom'; reply_url?: string; provider_secret?: string; provider_verify_token?: string; provider_encrypt_key?: string; provider_corp_id?: string; connection_mode?: 'http' | 'stream'; provider_app_id?: string }) =>
    request<ChannelCreated>('/admin/channels', { method: 'POST', body: JSON.stringify(input) }),
  deleteChannel: (id: string) => request<{ ok: boolean }>(`/admin/channels/${id}`, { method: 'DELETE' }),
  teams: () => request<{ items: Team[]; total: number }>('/admin/teams'),
  createTeam: (input: { name: string; slug: string; description: string; is_active: boolean }) =>
    request<{ team: Team }>('/admin/teams', { method: 'POST', body: JSON.stringify(input) }),
  updateTeam: (id: string, input: { name: string; slug: string; description: string; is_active: boolean }) =>
    request<{ team: Team }>(`/admin/teams/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  addTeamMember: (teamId: string, userId: string) =>
    request<{ team: Team }>(`/admin/teams/${teamId}/members`, { method: 'POST', body: JSON.stringify({ user_id: userId }) }),
  removeTeamMember: (teamId: string, userId: string) =>
    request<{ team: Team }>(`/admin/teams/${teamId}/members/${userId}`, { method: 'DELETE' }),
  slaPolicy: () => request<{ sla: SLAPolicy }>('/admin/sla-policy'),
  updateSlaPolicy: (input: { name: string; first_response_minutes: number; resolution_minutes: number }) =>
    request<{ sla: SLAPolicy }>('/admin/sla-policy', { method: 'PUT', body: JSON.stringify(input) }),
  widgets: () => request<{ items: Widget[]; total: number }>('/admin/widgets'),
  createWidget: (input: { name: string; allowed_origins: string[]; greeting: string; is_active: boolean }) =>
    request<Widget>('/admin/widgets', { method: 'POST', body: JSON.stringify(input) }),
  updateWidget: (
    id: string,
    input: { name: string; allowed_origins: string[]; greeting: string; is_active: boolean },
  ) => request<Widget>(`/admin/widgets/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteWidget: (id: string) => request<{ ok: boolean }>(`/admin/widgets/${id}`, { method: 'DELETE' }),
};
