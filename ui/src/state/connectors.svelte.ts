import { api, post } from '🍎/lib/api.ts';

// Settings › Connectors: Tailscale, router port forwarding and a Cloudflare
// Tunnel (agent/tailscale.go, portmap.go, cftunnel.go). Secrets go to the
// device once and never come back.

export type TSState = {
	backend: string;
	logged_in: boolean;
	running: boolean; // the tunnel is up (signed in is logged_in)
	tailnet?: string;
	dns_name?: string;
	addresses?: string[];
};

export type TSStatus = {
	installed: boolean;
	install?: string;
	daemon: boolean;
	state?: TSState;
	login_url?: string;
	pending: boolean;
	key_waiting: boolean;
	error?: string;
};

export type PMStatus = {
	enabled: boolean;
	status: 'off' | 'working' | 'mapped' | 'cgnat' | 'no_router' | 'failed';
	method?: 'upnp' | 'natpmp';
	external?: string;
	external_port?: number;
	renews?: string;
	error?: string;
	lan_address?: string;
	port: number;
	reachable?: boolean;
};

export type CFStatus = {
	installed: boolean;
	install?: string;
	configured: boolean;
	tunnel?: string;
	hostname?: string;
	service: string;
	running: boolean;
	connections: number;
	error?: string;
};

const json = (method: string, body: unknown): RequestInit => ({
	method,
	headers: { 'Content-Type': 'application/json' },
	body: JSON.stringify(body),
});

export const tailscale = {
	status: () => api<TSStatus>('/api/connectors/tailscale'),
	install: (password?: string) => post<TSStatus>('/api/connectors/tailscale/install', { password }),
	login: (auth_key: string, password?: string) => post<TSStatus>('/api/connectors/tailscale/login', { auth_key, password }),
	up: (password?: string) => post<TSStatus>('/api/connectors/tailscale/up', { password }),
	cancel: () => post<TSStatus>('/api/connectors/tailscale/cancel', {}),
	logout: (password?: string) => post<TSStatus>('/api/connectors/tailscale/logout', { password }),
	uninstall: (password?: string) => post<TSStatus>('/api/connectors/tailscale/uninstall', { password }),
};

export const portmap = {
	status: () => api<PMStatus>('/api/connectors/portmap'),
	set: (enabled: boolean) => api<PMStatus>('/api/connectors/portmap', json('PUT', { enabled })),
};

export const cftunnel = {
	status: () => api<CFStatus>('/api/connectors/cloudflare-tunnel'),
	install: (password?: string) => post<CFStatus>('/api/connectors/cloudflare-tunnel/install', { password }),
	connect: (token: string, hostname: string) => api<CFStatus>('/api/connectors/cloudflare-tunnel', json('PUT', { token, hostname })),
	hostname: (hostname: string) => api<CFStatus>('/api/connectors/cloudflare-tunnel/hostname', json('PUT', { hostname })),
	remove: () => api<CFStatus>('/api/connectors/cloudflare-tunnel', { method: 'DELETE' }),
};

export const TS_DOWNLOAD = 'https://tailscale.com/download/linux';
export const CF_DOWNLOAD = 'https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/';
export const CF_DASHBOARD = 'https://one.dash.cloudflare.com/';
export const TS_KEYS = 'https://login.tailscale.com/admin/settings/keys';
