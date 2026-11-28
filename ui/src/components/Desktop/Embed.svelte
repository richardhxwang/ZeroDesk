<script lang="ts">
	import { onMount } from 'svelte';
	import { EMBED } from '🍎/lib/base.ts';
	import { apps, device_windows, is_device_window, is_web_window, load_web_apps, web_windows } from '🍎/state/apps.svelte.ts';
	import { check_session, session } from '🍎/state/session.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import AppNexus from '../apps/AppNexus.svelte';
	import Banners from '../SystemUI/Banners.svelte';
	import Installer from '../SystemUI/Installer.svelte';
	import PasswordSheet from '../SystemUI/PasswordSheet.svelte';
	import ContextMenu from './ContextMenu.svelte';
	import ContextMenuHost from './ContextMenuHost.svelte';

	// One window of this device inside another device's desktop (PeerApp.svelte
	// there loads /d/<id>/?embed=<window id>). Only the window's content shows;
	// the desktop around it draws the frame, and windows this one opens are
	// handed to it (apps.svelte.ts open_in_host).
	const name = new URLSearchParams(location.search).get('name') ?? '';
	if (is_device_window(EMBED)) device_windows[EMBED] = { app: EMBED.slice(4), name };
	if (is_web_window(EMBED)) web_windows[EMBED] = {};
	// this page is that one window, open from the start; close_app marks it closed
	apps.open[EMBED] = true;
	apps.active = EMBED;

	let root = $state<HTMLElement>();

	onMount(() => {
		check_session();
		// the desktop around this window shares the browser's preferences: follow
		// its light/dark and language changes
		const on_storage = (e: StorageEvent) => {
			if (e.key !== 'zerodesk:preferences' || !e.newValue) return;
			try {
				const v = JSON.parse(e.newValue);
				if (v?.theme?.scheme && v.theme.scheme !== preferences.theme.scheme) preferences.theme.scheme = v.theme.scheme;
				if (v?.lang && v.lang !== preferences.lang) preferences.lang = v.lang;
			} catch {
				/* not ours */
			}
		};
		addEventListener('storage', on_storage);
		return () => removeEventListener('storage', on_storage);
	});

	$effect(() => {
		if (session.authed && is_web_window(EMBED)) load_web_apps();
	});
</script>

<div class="embed" bind:this={root}>
	{#if session.authed}
		<!-- once the window closed itself (its last terminal tab ended) the desktop around it removes the frame -->
		{#if apps.open[EMBED]}
			<AppNexus app_id={EMBED} is_being_dragged={false} />
		{/if}
		<Banners />
		<Installer />
		<PasswordSheet />
		<ContextMenu target_element={root} />
		<ContextMenuHost />
	{:else if session.authed === false}
		<p class="refused">{t('devices.refused')}</p>
	{/if}
</div>

<style>
	.embed {
		position: fixed;
		inset: 0;
		overflow: hidden;
		background: var(--zd-window-bg);
	}

	.refused {
		height: 100%;
		display: grid;
		place-items: center;
		padding: 24px;
		text-align: center;
	}
</style>
