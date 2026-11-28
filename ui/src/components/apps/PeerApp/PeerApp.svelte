<script lang="ts">
	import { peer_windows, type AppID } from '🍎/state/apps.svelte.ts';
	import { devices, peer_of } from '🍎/state/devices.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';

	// A window of another device: that device's own ZeroDesk, reached through
	// /d/<id>/ on this one, showing just this one window (?embed=, Embed.svelte).
	const { window_id, is_being_dragged }: { window_id: AppID; is_being_dragged: boolean } = $props();

	const w = $derived(peer_windows[window_id]);
	const peer = $derived(w ? peer_of(w.peer) : undefined);
	const offline = $derived(devices.loaded && (!peer || !peer.online));
	const src = $derived(w ? `/d/${w.peer}/?embed=${encodeURIComponent(w.app)}${w.name ? `&name=${encodeURIComponent(w.name)}` : ''}` : '');
</script>

{#if offline}
	<div class="empty">
		<p>{t('devices.offline', { name: peer?.name ?? '' })}</p>
	</div>
{:else if src}
	<iframe {src} data-peer={w.peer} data-window={window_id} title={peer?.name ?? ''} class:no-pointer={is_being_dragged} allow="fullscreen; clipboard-read; clipboard-write; microphone"></iframe>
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
