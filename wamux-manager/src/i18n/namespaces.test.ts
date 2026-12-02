import { describe, expect, it } from 'vitest';

import { translations } from './translations';

const nsModules = import.meta.glob<{ [name: string]: unknown }>('./namespaces/*.ts', {
  eager: true,
});

/** namespace file name (e.g. "dashboard") → the keys it defines. */
const namespaceKeys = new Map<string, Set<string>>();
for (const [file, mod] of Object.entries(nsModules)) {
  const ns = Object.values(mod)[0] as { pt: Record<string, string> };
  namespaceKeys.set(file.replace(/^.*\/|\.ts$/g, ''), new Set(Object.keys(ns.pt)));
}

// Every app source file as text, read through Vite rather than node:fs so the
// test typechecks with the app's (browser-only) tsconfig.
const sources = Object.entries(
  import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}', '!../i18n/**'], {
    query: '?raw',
    import: 'default',
    eager: true,
  })
);

// A literal key in quotes, or the static prefix of a template key like `ns.x.${y}`.
const KEY = /['"`]([a-zA-Z]+\.[a-zA-Z0-9_.]+?)(?:['"`]|\.?\$\{)/g;

describe('i18n namespaces', () => {
  it('has every key in both languages', () => {
    const missing = (from: 'pt' | 'en', to: 'pt' | 'en') =>
      Object.keys(translations[from]).filter((key) => !(key in translations[to]));

    expect(missing('pt', 'en')).toEqual([]);
    expect(missing('en', 'pt')).toEqual([]);
  });

  it('is imported by every file that uses its keys', () => {
    const problems: string[] = [];

    for (const [file, code] of sources) {
      for (const [ns, keys] of namespaceKeys) {
        const uses = [...code.matchAll(KEY)].some(([, key]) =>
          keys.has(key) || [...keys].some((k) => k.startsWith(key + '.'))
        );
        // A real side-effect import at the start of a line, not a mention in a comment.
        const imports = new RegExp(`^import '@/i18n/namespaces/${ns}';`, 'm').test(code);
        if (uses && !imports) {
          problems.push(`${file.replace('../', '')} uses ${ns}.* without importing '@/i18n/namespaces/${ns}'`);
        }
      }
    }

    expect(problems).toEqual([]);
  });
});
