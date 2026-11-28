/**
 * Where this page's device lives. The page normally belongs to the device that
 * served it (BASE = ''). A window that shows another device loads that
 * device's own ZeroDesk under /d/<id>/ on this one (agent/peers.go); every
 * absolute path the page uses must then carry that prefix, so it reaches the
 * other device and not this one.
 */
export const BASE: string = /^\/d\/[a-f0-9]{8}(?=\/)/.exec(location.pathname)?.[0] ?? '';

/** An absolute path of this page's device ("/api/…", "/ws/…", "/icons/…"). */
export function devpath(path: string): string {
	return path.startsWith('/') && !path.startsWith('//') ? BASE + path : path;
}

/** The window this page shows on its own, inside another device's desktop
 * (?embed=<window id>), or '' for a whole desktop. */
export const EMBED: string = new URLSearchParams(location.search).get('embed') ?? '';
