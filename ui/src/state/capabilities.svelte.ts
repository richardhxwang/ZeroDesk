/** What the machine behind this desktop offers (GET /api/capabilities): the CardputerZero
 * has its LCD, keyboard and launcher; a generic Linux machine has its own desktop apps. */
export type CapabilityKey =
	| 'device_screen'
	| 'device_keyboard'
	| 'launcher_apps'
	| 'virtual_screen'
	| 'desktop_apps'
	| 'graphical_session'
	| 'linux_desktop'
	| 'store';

type CapabilitiesInfo = {
	platform: 'cp0' | 'generic';
	os_family: string;
	arch: string;
	agent_version: string;
	edition: string;
	capabilities: Partial<Record<CapabilityKey, boolean>>;
};

export const caps = $state({
	/** false until the first answer: everything counts as available, as on a CardputerZero */
	loaded: false,
	platform: 'cp0' as CapabilitiesInfo['platform'],
	arch: '',
	agent_version: '',
	has: {} as Partial<Record<CapabilityKey, boolean>>,
});

/** Whether a window or action that needs `key` can work here. */
export function available(key?: CapabilityKey): boolean {
	if (!key || !caps.loaded) return true;
	return caps.has[key] === true;
}

export async function load_capabilities(): Promise<void> {
	try {
		const res = await fetch('/api/capabilities', { credentials: 'same-origin', cache: 'no-store' });
		if (!res.ok) return; // an agent without the endpoint is a CardputerZero
		const info: CapabilitiesInfo = await res.json();
		caps.platform = info.platform;
		caps.arch = info.arch;
		caps.agent_version = info.agent_version;
		caps.has = info.capabilities ?? {};
		caps.loaded = true;
	} catch {
		/* offline: keep the defaults */
	}
}
