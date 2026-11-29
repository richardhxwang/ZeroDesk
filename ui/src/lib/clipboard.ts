import { t } from '🍎/state/i18n.svelte.ts';

// Copies text. navigator.clipboard exists only on secure pages, and ZeroDesk
// on a local network may be plain HTTP, so a hidden text area with
// execCommand('copy') is the fallback. Throws when neither works.
export async function copy_text(text: string): Promise<void> {
	if (navigator.clipboard?.writeText) {
		try {
			return await navigator.clipboard.writeText(text);
		} catch {
			/* fall back below */
		}
	}
	const area = document.createElement('textarea');
	area.value = text;
	area.setAttribute('readonly', '');
	area.style.cssText = 'position:fixed;left:-9999px;top:0';
	document.body.append(area);
	area.select();
	const ok = document.execCommand('copy');
	area.remove();
	if (!ok) throw new Error(t('devices.copy_failed'));
}
