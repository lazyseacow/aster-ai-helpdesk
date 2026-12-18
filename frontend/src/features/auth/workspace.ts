const STORAGE_KEY = 'aster.workspace';
export const DEFAULT_WORKSPACE = 'default';

export function normalizeWorkspaceSlug(raw: string): string {
  const slug = raw.trim().toLowerCase();
  return slug || DEFAULT_WORKSPACE;
}

export function isValidWorkspaceSlug(raw: string): boolean {
  return /^[a-z][a-z0-9-]{1,31}$/.test(normalizeWorkspaceSlug(raw));
}

export function getStoredWorkspace(): string {
  try {
    const saved = normalizeWorkspaceSlug(localStorage.getItem(STORAGE_KEY) || '');
    return isValidWorkspaceSlug(saved) ? saved : DEFAULT_WORKSPACE;
  } catch {
    return DEFAULT_WORKSPACE;
  }
}

export function setStoredWorkspace(raw: string): string {
  const slug = normalizeWorkspaceSlug(raw);
  try {
    localStorage.setItem(STORAGE_KEY, slug);
  } catch {
    // Private-mode/storage-disabled browsers simply keep the default workspace.
  }
  return slug;
}

export function workspaceQuery(): string {
  return `?workspace=${encodeURIComponent(getStoredWorkspace())}`;
}
