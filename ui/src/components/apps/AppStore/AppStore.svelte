<script lang="ts">
	import { onMount } from 'svelte';
	import { EMBED } from '🍎/lib/base.ts';
	import { caps } from '🍎/state/capabilities.svelte.ts';
	import { devices, here, peer_has, peer_of } from '🍎/state/devices.svelte.ts';
	import { store_state } from '🍎/state/appstore.svelte.ts';
	import PeerStore from './PeerStore.svelte';
	import StoreAlert from './StoreAlert.svelte';
	import type { StoreDevice } from './StoreDevices.svelte';
	import StoreDevices from './StoreDevices.svelte';
	import StoreMain from './StoreMain.svelte';
	import StoreSidebar from './StoreSidebar.svelte';
	import StoreTabs from './StoreTabs.svelte';

	// The App Store window, laid out like the Mac App Store: a sidebar
	// (devices, search, Discover, Categories, Updates) and the store's pages.
	// It shows the store of the device picked in the sidebar: this one's
	// (StoreMain.svelte: the CardputerZero Store, or Flathub on a generic
	// machine), or a connected device's own store page in a frame
	// (PeerStore.svelte). That frame is this same component with `nested`:
	// only the pages, driven by this window's sidebar over postMessage.

	type Pane = 'discover' | 'categories' | 'updates';

	const nested = EMBED === 'appstore' && new URLSearchParams(location.search).get('nested') === '1';

	let device = $state('');
	let pane = $state<Pane>('discover');
	let query = $state('');
	let reset = $state(0);
	let updates = $state(0);
	let browsing = $state(true);
	let frame = $state<HTMLIFrameElement>();

	// every device on this desktop that has a store, this one first; none inside another device's window
	const list = $derived.by((): StoreDevice[] => {
		if (EMBED) return [];
		const peers = devices.peers.filter((p) => p.capabilities?.app_store || p.capabilities?.store);
		return [{ id: '', name: here().name, platform: caps.platform, online: true }, ...peers.map((p) => ({ id: p.id, name: p.name, platform: p.platform ?? 'generic', online: p.online }))];
	});
	const several = $derived(list.length > 1);
	const peer = $derived(device ? peer_of(device) : undefined);
	// the device left the desktop or went offline: back to this one
	$effect(() => {
		if (device && (!peer || !peer.online || !(peer_has(peer, 'app_store') || peer_has(peer, 'store')))) pick('');
	});

	function pick(id: string) {
		if (id === device) return;
		device = id;
		pane = 'discover';
		query = '';
		updates = 0;
		reset++;
	}

	// ---- the connected device's frame: this window's sidebar drives it ----

	const tell_frame = (reset_page: boolean) =>
		// '*': the frame has an opaque origin; nothing in the message is secret
		frame?.contentWindow?.postMessage({ zerodesk: 'store-nav', pane, query, reset: reset_page }, '*');

	function go(p: Pane) {
		pane = p;
		query = '';
		reset++;
		if (peer) tell_frame(true);
	}

	function searched() {
		// after the field's binding has the new text
		if (peer) queueMicrotask(() => tell_frame(false));
	}

	onMount(() => {
		const on_message = (e: MessageEvent) => {
			const d = e.data;
			if (nested) {
				// inside the frame: only from the window around it
				if (e.source !== window.parent || d?.zerodesk !== 'store-nav') return;
				if (d.pane === 'discover' || d.pane === 'categories' || d.pane === 'updates') pane = d.pane;
				if (typeof d.query === 'string') query = d.query.slice(0, 200);
				if (d.reset) reset++;
			} else if (frame && e.source === frame.contentWindow && d?.zerodesk === 'store-state') {
				if (d.pane === 'discover' || d.pane === 'categories' || d.pane === 'updates') pane = d.pane;
				if (typeof d.query === 'string') query = d.query.slice(0, 200);
				updates = Math.max(0, Math.min(999, Number(d.updates) || 0));
			}
		};
		addEventListener('message', on_message);
		return () => removeEventListener('message', on_message);
	});

	// inside the frame: tell the window around it which page shows and the Updates badge
	$effect(() => {
		if (!nested || window.parent === window) return;
		window.parent.postMessage({ zerodesk: 'store-state', pane, query, updates }, '*');
	});
</script>

<div class="store" class:nested class:several>
	{#if !nested}
		<StoreSidebar {pane} bind:query browsing={peer ? !query : browsing} {updates} ongo={go} onsearch={searched} devices={list} {device} onpick={pick} />
	{/if}

	<div class="column">
		{#if several}
			<!-- a narrow window: the devices (and for another device, its pages) above the page -->
			<div class="bar">
				<div class="bar-top app-window-drag-handle"><StoreDevices row devices={list} {device} onpick={pick} /></div>
				{#if peer}<StoreTabs {pane} bind:query {updates} ongo={go} onsearch={searched} />{/if}
			</div>
		{/if}
		{#if peer}
			{#key peer.id}
				<PeerStore {peer} bind:frame />
			{/key}
		{:else}
			<StoreMain bind:pane bind:query bind:updates bind:browsing {reset} top={!several && !nested} {nested} />
		{/if}
	</div>
</div>

{#if store_state.alert}
	<StoreAlert alert={store_state.alert} />
{/if}

<style>
	.store {
		position: relative;
		display: grid;
		grid-template-columns: 220px minmax(0, 1fr);
		height: 100%;
		min-height: 0;

		&.nested {
			grid-template-columns: minmax(0, 1fr);
		}
	}

	.column {
		display: flex;
		flex-direction: column;
		min-width: 0;
		min-height: 0;
	}

	.bar {
		display: none;
		flex: none;
		flex-direction: column;
		gap: 10px;
		padding: 0 16px 8px;
	}

	.bar-top {
		display: flex;
		align-items: center;
		height: var(--zd-titlebar);
		padding-left: 76px;
		min-width: 0;
	}

	@container (max-width: 560px) {
		.store {
			grid-template-columns: minmax(0, 1fr);
		}

		.bar {
			display: flex;
		}
	}
</style>
