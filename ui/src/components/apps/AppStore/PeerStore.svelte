<script lang="ts">
	import { onDestroy } from 'svelte';
	import { api, post } from '🍎/lib/api.ts';
	import type { Peer } from '🍎/state/devices.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';

	// Another device's store inside this App Store window: that device's own
	// App Store page (?embed=appstore&nested=1), through a window capability
	// of this desktop (agent/peers.go, /p/<cap>/), sandboxed without
	// allow-same-origin exactly like PeerApp.svelte. The title bar inside is
	// this window's (data-window): presses and drags in it move this window.
	let { peer, frame = $bindable() }: { peer: Peer; frame?: HTMLIFrameElement } = $props();

	const look = { scheme: preferences.theme.scheme, lang: preferences.lang };
	let cap = $state('');
	let failed = $state('');
	$effect(() => {
		if (cap || failed) return;
		post<{ cap: string }>(`/api/peers/${encodeURIComponent(peer.id)}/window`, {})
			.then((r) => (cap = r.cap))
			.catch((e: Error) => (failed = e.message));
	});
	onDestroy(() => {
		if (cap) api(`/api/peers/windows/${cap}`, { method: 'DELETE' }).catch(() => {});
	});

	const src = $derived(cap ? `/p/${cap}/?${new URLSearchParams({ embed: 'appstore', nested: '1', scheme: look.scheme, lang: look.lang })}` : '');
</script>

{#if failed}
	<p class="empty">{failed}</p>
{:else if src}
	<iframe
		bind:this={frame}
		{src}
		data-peer={peer.id}
		data-window="appstore"
		title={peer.name}
		sandbox="allow-scripts allow-forms allow-modals allow-popups allow-downloads allow-pointer-lock"
		allow="clipboard-read *; clipboard-write *; focus-without-user-activation *"
	></iframe>
{/if}

<style>
	iframe {
		display: block;
		flex: 1;
		width: 100%;
		min-height: 0;
		border: 0;
		background: transparent;
	}

	.empty {
		flex: 1;
		display: grid;
		place-items: center;
		padding: 24px;
		text-align: center;
		font-size: 13px;
		color: var(--zd-text-secondary);
	}
</style>
