/** What the machine behind this desktop offers. The CardputerZero has its LCD,
 * keyboard and launcher; a generic Linux machine has its own desktop apps. It
 * comes with GET /api/session, so there is no second request that could fail
 * on its own. */
export type CapabilityKey =
	| 'device_screen'
	| 'device_keyboard'
	| 'launcher_apps'
	| 'virtual_screen'
	| 'desktop_apps'
	| 'graphical_session'
	| 'linux_desktop'
	| 'store'
	| 'app_store'
	| 'flatpak'
	| 'deb_packages'
	| 'microphone'
	| 'zagent';

export type CapabilitiesInfo = {
	platform: 'cp0' | 'generic';
	os_family?: string;
	arch?: string;
	agent_version?: string;
	edition?: string;
	start_command?: string;
	/** the App Store this machine has */
	store_kind?: 'cp0' | 'flathub';
	capabilities: Partial<Record<CapabilityKey, boolean>>;
};

export const caps = $state({
	/** false for an agent that does not report capabilities: everything counts as available, as on a CardputerZero */
	loaded: false,
	platform: 'cp0' as CapabilitiesInfo['platform'],
	arch: '',
	agent_version: '',
	/** how the service is started again after Shut Down, on a computer */
	start_command: '',
	store_kind: '' as '' | 'cp0' | 'flathub',
	has: {} as Partial<Record<CapabilityKey, boolean>>,
});

/** Whether a window or action that needs `key` can work here. */
export function available(key?: CapabilityKey): boolean {
	if (!key || !caps.loaded) return true;
	return caps.has[key] === true;
}

/** Takes the capabilities from the /api/session answer. */
export function set_capabilities(info: CapabilitiesInfo | undefined) {
	if (!info?.capabilities) return; // an older agent: a CardputerZero
	caps.platform = info.platform;
	caps.arch = info.arch ?? '';
	caps.agent_version = info.agent_version ?? '';
	caps.start_command = info.start_command ?? '';
	caps.store_kind = info.store_kind ?? '';
	caps.has = info.capabilities;
	caps.loaded = true;
}
