import { describe, expect, it } from 'vitest';
import { DEFAULT_WORKSPACE, getStoredWorkspace, isValidWorkspaceSlug, normalizeWorkspaceSlug, workspaceQuery } from './workspace';

describe('workspace slug helpers', () => {
  it('normalizes empty or padded input to the default workspace', () => {
    expect(normalizeWorkspaceSlug('')).toBe(DEFAULT_WORKSPACE);
    expect(normalizeWorkspaceSlug('  Acme-Team  ')).toBe('acme-team');
    expect(getStoredWorkspace()).toBe(DEFAULT_WORKSPACE);
  });

  it('validates tenant slug shape before submit', () => {
    expect(isValidWorkspaceSlug('acme')).toBe(true);
    expect(isValidWorkspaceSlug('default')).toBe(true);
    expect(isValidWorkspaceSlug('Acme-2')).toBe(true);
    expect(isValidWorkspaceSlug('a')).toBe(false);
    expect(isValidWorkspaceSlug('bad slug')).toBe(false);
    expect(isValidWorkspaceSlug('_private')).toBe(false);
    expect(isValidWorkspaceSlug('a'.repeat(33))).toBe(false);
  });

  it('builds a workspace query for public meta', () => {
    expect(workspaceQuery()).toBe('?workspace=default');
  });
});
