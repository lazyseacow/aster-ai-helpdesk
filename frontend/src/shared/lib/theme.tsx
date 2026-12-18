import { createContext, useContext } from 'react';

export type SurfaceTheme = 'light' | 'dark';

/**
 * Customer pages render on the light surface; the admin console flips every
 * token by wrapping its tree in `.theme-dark`. Portalled UI (modals, drawers)
 * escapes the DOM tree, so it reads the theme from React context instead.
 */
export const ThemeContext = createContext<SurfaceTheme>('light');

export function useTheme(): SurfaceTheme {
  return useContext(ThemeContext);
}
