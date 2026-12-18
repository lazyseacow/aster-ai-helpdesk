import { request } from '../../shared/http';
import type { User } from './types';
import { getStoredWorkspace, normalizeWorkspaceSlug } from './workspace';

export { ApiError } from '../../shared/http';

/** Customer session API client. Admin sessions live in features/admin/api. */
export const authApi = {
  me: () => request<{ user: User }>('/auth/me'),
  register: (input: { name: string; email: string; password: string; workspace?: string }) =>
    request<{ user: User }>('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ ...input, workspace: normalizeWorkspaceSlug(input.workspace ?? getStoredWorkspace()) }),
    }),
  login: (input: { email: string; password: string; workspace?: string }) =>
    request<{ user: User }>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ ...input, workspace: normalizeWorkspaceSlug(input.workspace ?? getStoredWorkspace()) }),
    }),
  logout: () => request<{ ok: boolean }>('/auth/logout', { method: 'POST' }),
};
