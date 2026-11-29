import { post } from '🍎/lib/api.ts';
import { cached, revalidate } from '🍎/lib/swr.svelte.ts';
import { as_admin, Cancelled } from '🍎/state/admin.svelte.ts';
import { data } from '🍎/state/app_preload.ts';

// What the panes of Settings share: the device's settings (agent
// /api/settings, the same files and commands as the CardputerZero launcher),
// the one being saved, and the last error.

export type NetDev = { device: string; type: string; state: string; connection: string; ip?: string };
export type DeviceSettings = {
	hostname: string;
	display: { brightness: number; screen_on: boolean; timeout: number };
	sound: { volume: number; muted: boolean };
	wifi: { enabled: boolean };
	network: NetDev[] | null;
	ports: { ext5v: boolean; grove5v: boolean };
	battery: Record<string, number | string> | null;
	time: { now: string; ntp?: boolean | null; can_ntp?: boolean; ntp_service?: string; synced?: boolean; timezone?: string };
	adb: boolean;
	port80: boolean;
};

export const sx = $state({
	/** last known settings paint the window at once; a refresh follows (lib/swr) */
	s: (cached<DeviceSettings>('settings') ?? null) as DeviceSettings | null,
	error: '',
	/** the setting being saved */
	busy: null as string | null,
	/** a Wi-Fi network being joined: the periodic refresh waits */
	joining: null as string | null,
});

export async function load_settings() {
	try {
		sx.s = (await revalidate('settings', data.settings)) as DeviceSettings;
		sx.error = '';
	} catch (e) {
		sx.error = (e as Error).message;
	}
}

/** Saves one setting (asking for the device user's password when needed), then reads them all back. */
export async function set_setting(key: string, value: unknown) {
	sx.busy = key;
	try {
		await as_admin((password) => post('/api/settings', { key, value, password }));
		sx.error = '';
	} catch (e) {
		if (!(e instanceof Cancelled)) sx.error = (e as Error).message;
	}
	sx.busy = null;
	await load_settings();
}
