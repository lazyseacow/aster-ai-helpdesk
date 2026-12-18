export { AuthProvider, useAuth } from './AuthContext';
export { AuthModal } from './AuthModal';
export { authApi } from './api';
export type { User } from './types';
export {
  DEFAULT_WORKSPACE,
  getStoredWorkspace,
  isValidWorkspaceSlug,
  normalizeWorkspaceSlug,
  setStoredWorkspace,
  workspaceQuery,
} from './workspace';
