import { DEVICE_WALLPAPER, set_url, WALLPAPER_SETS } from '🍎/lib/wallpapers.ts';

/** Whether the agent has a desktop wallpaper of its own. A server without a
 * desktop has none (GET /api/wallpaper is 404); the desktop and the picker in
 * Settings then both show the first built-in picture. */
export const device_wallpaper = $state({ missing: false, checked: false });

/** Asks once whether /api/wallpaper loads. */
export function probe_device_wallpaper() {
	if (device_wallpaper.checked) return;
	device_wallpaper.checked = true;
	const img = new Image();
	img.onload = () => (device_wallpaper.missing = false);
	img.onerror = () => (device_wallpaper.missing = true);
	img.src = DEVICE_WALLPAPER;
}

/** The picture that stands for "Device": the agent's own, or the built-in fallback. */
export function device_wallpaper_url(scheme: 'light' | 'dark'): string {
	return device_wallpaper.missing ? set_url(WALLPAPER_SETS[0], scheme) : DEVICE_WALLPAPER;
}
