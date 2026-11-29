<script lang="ts">
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { onMount } from 'svelte';
	import { close_app, load_web_apps, open_app, open_peer_app, window_controls, type AppID } from '🍎/state/apps.svelte.ts';
	import { load_peers } from '🍎/state/devices.svelte.ts';
	import { preload_everything } from '🍎/state/app_preload.ts';
	import { check_session, session } from '🍎/state/session.svelte.ts';
	import Dock from '../Dock/Dock.svelte';
	import Launchpad from '../Launchpad/Launchpad.svelte';
	import Banners from '../SystemUI/Banners.svelte';
	import DropToInstall from '../SystemUI/DropToInstall.svelte';
	import Installer from '../SystemUI/Installer.svelte';
	import PasswordSheet from '../SystemUI/PasswordSheet.svelte';
	import PowerAlert from '../SystemUI/PowerAlert.svelte';
	import Login from '../SystemUI/Login.svelte';
	import TopBar from '../TopBar/TopBar.svelte';
	import ContextMenu from './ContextMenu.svelte';
	import ContextMenuHost from './ContextMenuHost.svelte';
	import Wallpaper from './Wallpaper.svelte';
	import PhoneShell from '../Phone/PhoneShell.svelte';
	import { phone } from '🍎/state/phone.svelte.ts';
	import WindowsArea from './Window/WindowsArea.svelte';

	let main_el = $state<HTMLElement>();

	onMount(() => {
		check_session();
		// a window of another device (Embed.svelte) asks to open a window, which
		// opens here as a window of that device, or to close itself
		const on_message = (e: MessageEvent) => {
			// windows of other devices are sandboxed: opaque origin ("null"); the frame is what identifies them
			if (e.origin !== 'null' && e.origin !== location.origin) return;
			const frame = [...document.querySelectorAll<HTMLIFrameElement>('iframe[data-peer]')].find((f) => f.contentWindow === e.source);
			if (!frame?.dataset.peer) return;
			if (e.data?.zerodesk === 'open' && typeof e.data.window === 'string') {
				open_peer_app(frame.dataset.peer, e.data.window, typeof e.data.name === 'string' ? e.data.name : undefined, typeof e.data.pane === 'string' ? e.data.pane : undefined);
			} else if (frame.dataset.window) {
				// the window's own title bar is inside the frame: it reports presses, drags and double-clicks
				const id = frame.dataset.window as AppID;
				if (e.data?.zerodesk === 'close') close_app(id);
				else if (e.data?.zerodesk === 'focus') open_app(id);
				else if (e.data?.zerodesk === 'drag') window_controls[id]?.move_by(Number(e.data.dx) || 0, Number(e.data.dy) || 0);
				else if (e.data?.zerodesk === 'zoom') window_controls[id]?.zoom();
			}
		};
		addEventListener('message', on_message);
		return () => removeEventListener('message', on_message);
	});
	// windows of other devices follow this desktop's light/dark and language (Embed.svelte)
	$effect(() => {
		const msg = { zerodesk: 'prefs', scheme: preferences.theme.scheme, lang: preferences.lang };
		for (const f of document.querySelectorAll<HTMLIFrameElement>('iframe[data-peer]')) f.contentWindow?.postMessage(msg, '*');
	});
	$effect(() => {
		if (session.authed) {
			load_web_apps();
			load_peers();
			preload_everything();
		}
	});
</script>

<div bind:this={main_el} class="container">
	<Wallpaper />
	{#if session.authed}
		{#if phone.active}
			<PhoneShell />
		{:else}
			<main>
				<TopBar />
				<WindowsArea />
				<Launchpad />
				<Dock />
			</main>
		{/if}
		<Banners />
		<DropToInstall />
		<Installer />
		<PasswordSheet />
		<PowerAlert />
		<ContextMenu target_element={main_el} />
		<ContextMenuHost />
	{:else if session.authed === false}
		<Login />
	{/if}
</div>

<style>
	.container {
		height: 100%;
		width: 100%;
	}

	main {
		height: 100%;
		width: 100%;
		display: grid;
		grid-template-rows: auto 1fr auto;
	}
</style>
