export interface User {
  id: string;
  name: string;
  email?: string | null;
  role: 'customer' | 'admin';
  is_guest: boolean;
  created_at: string;
}
