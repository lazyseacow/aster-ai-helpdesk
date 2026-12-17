/** @type {import('tailwindcss').Config} */
// Every colour resolves through a CSS variable so the customer-facing app
// (Codex-like light) and the admin console (Harness-like dark) share one
// component vocabulary. Light values live on :root, dark values on .theme-dark.
const v = (name) => `rgb(var(--c-${name}) / <alpha-value>)`;

export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        canvas: v('canvas'),
        stage: v('stage'),
        paper: v('paper'),
        ink: {
          DEFAULT: v('ink'),
          950: v('ink-950'),
          900: v('ink'),
          800: v('ink-800'),
          700: v('ink-700'),
          600: v('ink-600'),
          500: v('ink-500'),
          400: v('ink-400'),
          300: v('ink-300'),
          200: v('ink-200'),
        },
        brand: {
          DEFAULT: v('brand'),
          700: v('brand-700'),
          600: v('brand-600'),
          500: v('brand-500'),
          400: v('brand-400'),
          200: v('brand-200'),
          100: v('brand-100'),
          50: v('brand-50'),
        },
        coral: {
          DEFAULT: v('coral'),
          600: v('coral-600'),
          500: v('coral-500'),
          400: v('coral-400'),
          200: v('coral-200'),
          100: v('coral-100'),
          50: v('coral-50'),
        },
        info: {
          DEFAULT: v('info'),
          700: v('info-700'),
          600: v('info-600'),
          500: v('info-500'),
          200: v('info-200'),
          100: v('info-100'),
          50: v('info-50'),
        },
        warn: {
          DEFAULT: v('warn'),
          600: v('warn-600'),
          500: v('warn-500'),
          200: v('warn-200'),
          100: v('warn-100'),
          50: v('warn-50'),
        },
        violets: {
          DEFAULT: v('violets'),
          600: v('violets-600'),
          500: v('violets-500'),
          200: v('violets-200'),
          100: v('violets-100'),
          50: v('violets-50'),
        },
        sand: {
          50: v('sand-50'),
          100: v('sand-100'),
          200: v('sand-200'),
          300: v('sand-300'),
        },
      },
      fontFamily: {
        sans: [
          '"Inter Variable"',
          'Inter',
          '"PingFang SC"',
          '"Microsoft YaHei"',
          '"Noto Sans SC"',
          'system-ui',
          'sans-serif',
        ],
        mono: [
          '"JetBrains Mono Variable"',
          '"JetBrains Mono"',
          'ui-monospace',
          'SFMono-Regular',
          'Menlo',
          'Consolas',
          '"PingFang SC"',
          'monospace',
        ],
        num: [
          '"JetBrains Mono Variable"',
          '"JetBrains Mono"',
          'ui-monospace',
          'SFMono-Regular',
          'Menlo',
          'Consolas',
          'monospace',
        ],
      },
      boxShadow: {
        card: '0 1px 2px rgba(20,20,20,0.04)',
        lift: '0 2px 4px rgba(20,20,20,0.03), 0 22px 44px -26px rgba(20,20,20,0.24)',
        drawer: '-24px 0 60px -24px rgba(0,0,0,0.45)',
        pill: '0 6px 16px -8px rgba(20,20,20,0.45)',
        composer: '0 2px 6px rgba(20,20,20,0.04), 0 18px 40px -22px rgba(20,20,20,0.22)',
      },
      borderRadius: {
        '4xl': '28px',
        '5xl': '36px',
      },
      keyframes: {
        'fade-up': {
          '0%': { opacity: '0', transform: 'translateY(6px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' },
        },
        'fade-in': {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' },
        },
        'slide-in-right': {
          '0%': { transform: 'translateX(100%)' },
          '100%': { transform: 'translateX(0)' },
        },
        'slide-in-left': {
          '0%': { transform: 'translateX(-100%)' },
          '100%': { transform: 'translateX(0)' },
        },
        'scale-in': {
          '0%': { opacity: '0', transform: 'scale(0.97) translateY(6px)' },
          '100%': { opacity: '1', transform: 'scale(1) translateY(0)' },
        },
        typing: {
          '0%, 60%, 100%': { transform: 'translateY(0)', opacity: '0.3' },
          '30%': { transform: 'translateY(-3px)', opacity: '1' },
        },
        shimmer: {
          '0%': { backgroundPosition: '-400px 0' },
          '100%': { backgroundPosition: '400px 0' },
        },
      },
      animation: {
        'fade-up': 'fade-up 0.32s cubic-bezier(0.22,1,0.36,1) both',
        'fade-in': 'fade-in 0.2s ease-out both',
        'slide-in-right': 'slide-in-right 0.28s cubic-bezier(0.22,1,0.36,1) both',
        'slide-in-left': 'slide-in-left 0.28s cubic-bezier(0.22,1,0.36,1) both',
        'scale-in': 'scale-in 0.2s cubic-bezier(0.22,1,0.36,1) both',
        typing: 'typing 1.2s infinite ease-in-out',
      },
    },
  },
  plugins: [],
};
