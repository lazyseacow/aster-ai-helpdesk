export interface User {
  id: string;
  workspace_id?: string;
  name: string;
  email?: string | null;
  role: 'customer' | 'admin';
  admin_role?: 'owner' | 'admin' | 'supervisor' | 'agent' | 'analyst' | string;
  permissions?: string[];
  disabled_at?: string | null;
  is_guest: boolean;
  created_at: string;
}
