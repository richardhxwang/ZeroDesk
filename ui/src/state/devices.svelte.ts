import { apps_config } from '🍎/configs/apps/apps-config';
import type { AppConfig } from '🍎/helpers/create-app-config.ts';
import { api, post } from '🍎/lib/api.ts';
import { caps, type CapabilityKey } from '🍎/state/capabilities.svelte.ts';
import { session } from '🍎/state/session.svelte.ts';

/** Another device shown on this desktop (agent/peers.go). Its windows load
 * that device's own ZeroDesk through /d/<id>/ on this one. */
export type Peer = {
	id: string;
	name: string;
	url: string;
	platform?: 'cp0' | 'generic';
	online: boolean;
	error?: string;
	agent_version?: string;
	capabilities?: Partial<Record<CapabilityKey, boolean>>;
};

export const devices = $state({
	peers: [] as Peer[],
	loaded: false,
	loading: false,
});

let inflight: Promise<void> | null = null;

/** Reads the connected devices (and asks each whether it is reachable). */
export function load_peers(): Promise<void> {
	if (inflight) return inflight;
	devices.loading = true;
	inflight = api<Peer[]>('/api/peers')
		.then((list) => {
			devices.peers = list ?? [];
			devices.loaded = true;
		})
		.catch(() => {
			/* keep the last list */
		})
		.finally(() => {
			devices.loading = false;
			inflight = null;
		});
	return inflight;
}

/** Connect a device. `via: 'ssh'`: url is user@host[:port] and the agent
 * keeps an SSH tunnel to it; remote_port is ZeroDesk's port there (8686). */
export async function add_peer(url: string, token: string, opts: { via?: 'ssh'; remote_port?: number } = {}): Promise<Peer> {
	const p = await post<Peer>('/api/peers', { url, token, ...opts });
	await load_peers();
	return p;
}

/** How a device's address reads in a list: "pi.local:8686", "SSH · pi@box:22". */
export function peer_address(url: string): string {
	return url.startsWith('ssh://') ? `SSH · ${url.slice(6)}` : url.replace(/^https?:\/\//, '').replace(/\/$/, '');
}

// ---- the 1Password connector (agent/onepassword.go) ----

export type OPVault = { id: string; name: string };
/** GET /api/connectors/1password: never holds a token. */
export type OPStatus = {
	installed: boolean;
	connected: boolean;
	account?: string;
	vault?: OPVault;
	saved_at?: string;
	save_error?: string;
	/** how Install installs the 1Password CLI here; '' or missing: link to `download` */
	install?: 'apt' | 'dnf' | 'yum' | 'zypper' | '';
	download: string;
	vaults?: OPVault[];
};
/** A ZeroDesk item in the vault: a device and its addresses (the token stays in 1Password). */
export type OPDevice = { id: string; name: string; urls: string[] };

export const onepassword = $state({ status: null as OPStatus | null });

export async function load_onepassword(): Promise<OPStatus | null> {
	try {
		onepassword.status = await api<OPStatus>('/api/connectors/1password');
	} catch {
		/* keep the last answer */
	}
	return onepassword.status;
}

/** Devices saved in 1Password, for Settings › Devices. */
export const onepassword_devices = () => api<OPDevice[]>('/api/connectors/1password/devices');

/** Connect a device of a 1Password item: the agent reads its token there. */
export async function add_peer_from_1password(item_id: string, url: string): Promise<Peer> {
	const p = await post<Peer>('/api/connectors/1password/connect', { item_id, url });
	await load_peers();
	return p;
}

export async function rename_peer(id: string, name: string): Promise<void> {
	await api(`/api/peers/${encodeURIComponent(id)}`, {
		method: 'PATCH',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ name }),
	});
	await load_peers();
}

export async function remove_peer(id: string): Promise<void> {
	await api(`/api/peers/${encodeURIComponent(id)}`, { method: 'DELETE' });
	await load_peers();
}

export const peer_of = (id: string) => devices.peers.find((p) => p.id === id);

/** Whether a connected device offers something (online and reported). */
export function peer_has(p: Peer, key: CapabilityKey): boolean {
	return p.online && p.capabilities?.[key] === true;
}

/** The first reachable device that offers `key`, for a window this device cannot fill itself. */
export function peer_with(key: CapabilityKey): Peer | undefined {
	return devices.peers.find((p) => peer_has(p, key));
}

/** More than one device on this desktop: every window then says which one it belongs to. */
export const several = () => devices.peers.length > 0;

/** The device whose ZeroDesk served this page: one device among the others, listed first. */
export function here(): { name: string; platform: 'cp0' | 'generic' } {
	return { name: session.sys?.hostname ?? session.hostname ?? '', platform: caps.platform };
}

/** The windows a device can show (the Devices menu, the phone's home screen), by what it offers. */
export function windows_for(has: (key: CapabilityKey) => boolean): (keyof typeof apps_config)[] {
	return (Object.keys(apps_config) as (keyof typeof apps_config)[]).filter((id) => {
		const c = apps_config[id] as AppConfig;
		return id !== 'launchpad' && (!c.requires || has(c.requires));
	});
}

export const peer_windows_for = (p: Peer) => windows_for((key) => peer_has(p, key));

/** This device's access token, to connect it from another ZeroDesk desktop. */
export function access_token(): Promise<string> {
	return api<{ token: string }>('/api/access-token').then((r) => r.token);
}
