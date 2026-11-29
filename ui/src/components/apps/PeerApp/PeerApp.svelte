<script lang="ts">
	import { onDestroy } from 'svelte';
	import { api, post } from '🍎/lib/api.ts';
	import { apps, peer_windows, type AppID } from '🍎/state/apps.svelte.ts';
	import { devices, peer_of } from '🍎/state/devices.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';

	// A window of another device: that device's own ZeroDesk, showing just this
	// one window (?embed=, Embed.svelte). It is reached through a capability
	// this desktop hands out for the window (agent/peers.go, /p/<cap>/) and runs
	// in a frame sandboxed without allow-same-origin: its page cannot use this
	// desktop's sign-in, API or storage, whatever that device serves.
	const { window_id, is_being_dragged }: { window_id: AppID; is_being_dragged: boolean } = $props();

	const w = $derived(peer_windows[window_id]);
	const peer = $derived(w ? peer_of(w.peer) : undefined);
	const offline = $derived(devices.loaded && (!peer || !peer.online));

	// appearance and language as the window opens; later changes arrive as messages (Desktop.svelte)
	const look = { scheme: preferences.theme.scheme, lang: preferences.lang };
	let cap = $state('');
	let failed = $state('');
	$effect(() => {
		const id = w?.peer;
		if (!id || cap || failed) return;
		post<{ cap: string }>(`/api/peers/${encodeURIComponent(id)}/window`, {})
			.then((r) => (cap = r.cap))
			.catch((e: Error) => (failed = e.message));
	});
	onDestroy(() => {
		if (cap) api(`/api/peers/windows/${cap}`, { method: 'DELETE' }).catch(() => {});
	});

	const src = $derived.by(() => {
		if (!w || !cap) return '';
		const q = new URLSearchParams({ embed: w.app, scheme: look.scheme, lang: look.lang });
		if (w.name) q.set('name', w.name);
		if (w.pane) q.set('pane', w.pane);
		return `/p/${cap}/?${q}`;
	});
</script>

{#if offline}
	<div class="empty">
		<p>{t('devices.offline', { name: peer?.name ?? '' })}</p>
	</div>
{:else if failed}
	<div class="empty">
		<p>{failed}</p>
	</div>
{:else if src}
	<iframe
		{src}
		data-peer={w.peer}
		data-window={window_id}
		title={peer?.name ?? ''}
		class:no-pointer={is_being_dragged}
		sandbox="allow-scripts allow-forms allow-modals allow-popups allow-downloads allow-pointer-lock"
		allow="fullscreen *; clipboard-read *; clipboard-write *; focus-without-user-activation *"
		onload={(e) => apps.active === window_id && (e.currentTarget as HTMLIFrameElement).focus()}
	></iframe>
{/if}

<style>
	iframe {
		display: block;
		width: 100%;
		height: 100%;
		border: 0;
		background: transparent;
	}

	.no-pointer {
		pointer-events: none;
	}

	.empty {
		height: 100%;
		display: grid;
		place-items: center;
		padding: 24px;
		
		text-align: center;
	}
</style>
