import type { Mode } from '🍎/state/presets.svelte.ts';

export const MONO = '"SF Mono", ui-monospace, Menlo, "Noto Sans Mono CJK SC", monospace';
// the built-in scheme, drawn like the others: bg, fg, red, green, yellow, blue, magenta, cyan
export const ZERODESK: Record<Mode, string[]> = {
	light: ['#fafafa', '#1c1c1e', '#cd3131', '#00bc00', '#949800', '#0451a5', '#bc05bc', '#0598bc'],
	dark: ['#1e1e20', '#ececec', '#f14c4c', '#23d18b', '#f5f543', '#3b8eea', '#d670d6', '#29b8db'],
};
