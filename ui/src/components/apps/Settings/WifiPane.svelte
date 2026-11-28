<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { api, post } from '🍎/lib/api.ts';
	import { cached, revalidate, store } from '🍎/lib/swr.svelte.ts';
	import { data } from '🍎/state/app_preload.ts';
	import { apps } from '🍎/state/apps.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { load_settings, set_setting, sx, type DeviceSettings } from './settings_state.svelte.ts';
	import Tile from './Tile.svelte';
	import Toggle from './Toggle.svelte';

	type Net = { ssid: string; signal: number; security: string; in_use: boolean; known: boolean };

	// Settings › Wi-Fi (CardputerZero): the radio, the network in use, and the others in range
	// shown once the settings are in (Settings.svelte waits for them)
	const s = $derived(sx.s as DeviceSettings);
	let nets = $state<Net[]>(cached<Net[]>('wifi') ?? []);
	let scanning = $state(false);
	let pw_for = $state<string | null>(null);
	let password = $state('');
	let wifi_error = $state('');

	async function scan(rescan = false) {
		if (!sx.s?.wifi.enabled) return;
		scanning = true;
		try {
			nets = rescan ? await api<Net[]>('/api/wifi/networks?rescan=1') : ((await revalidate('wifi', data.wifi)) as Net[]);
			if (rescan) store('wifi', nets);
		} catch {
			/* keep the last list */
		}
		scanning = false;
	}

	async function join(n: Net, pw = '') {
		if (n.in_use) return;
		if (!pw && !n.known && n.security && n.security !== '--') {
			pw_for = n.ssid;
			password = '';
			wifi_error = '';
			await tick();
			document.querySelector<HTMLInputElement>('.settings input.pw')?.focus();
			return;
		}
		sx.joining = n.ssid;
		wifi_error = '';
		try {
			await post('/api/wifi/connect', { ssid: n.ssid, password: pw });
			pw_for = null;
		} catch (e) {
			wifi_error = (e as Error).message;
		}
		sx.joining = null;
		await Promise.all([load_settings(), scan()]);
	}

	async function disconnect() {
		await post('/api/wifi/disconnect', {}).catch((e) => (wifi_error = (e as Error).message));
		await Promise.all([load_settings(), scan()]);
	}

	const bars = (signal: number) => (signal >= 70 ? 3 : signal >= 45 ? 2 : 1);

	// the list refreshes while the pane is open, like the settings around it
	onMount(() => {
		scan();
		const timer = setInterval(() => {
			if (apps.active === 'settings' && !sx.busy && !sx.joining) scan();
		}, 8000);
		return () => clearInterval(timer);
	});
</script>

<div class="pane">
	{#snippet wifi_glyph(signal: number)}
		<span class="wifi-bars b{bars(signal)}" aria-hidden="true"><i class="f7-icons back">wifi</i><i class="f7-icons front">wifi</i></span>
	{/snippet}

	<div class="hero">
		<Tile icon="wifi" tint="#0a84ff" size={44} />
		<div class="hero-text">
			<b>Wi-Fi</b>
		</div>
		<Toggle on={s.wifi.enabled} label="Wi-Fi" onchange={(v) => set_setting('wifi', v).then(() => scan(true))} disabled={sx.busy === 'wifi'} />
	</div>
	{#if s.wifi.enabled}
		{@const cur = nets.find((n) => n.in_use)}
		{#if cur}
			<div class="card">
				<div class="row">
					{@render wifi_glyph(cur.signal)}
					<span class="grow"><b class="name">{cur.ssid}</b><small class="ok">● {t('settings.wifi_connected')}</small></span>
					<button class="btn" onclick={disconnect}>{t('settings.wifi_disconnect')}</button>
				</div>
			</div>
		{/if}
		<h2>
			{t('settings.wifi_other')}
			<button class="icon-btn" aria-label="Refresh" class:spin={scanning} onclick={() => scan(true)}><i class="f7-icons">arrow_clockwise</i></button>
		</h2>
		<div class="card">
			{#each nets.filter((n) => !n.in_use) as n (n.ssid)}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<div class="row net" role="button" tabindex="-1" onclick={() => pw_for !== n.ssid && join(n)}>
					{@render wifi_glyph(n.signal)}
					<span class="grow name">{n.ssid}</span>
					{#if sx.joining === n.ssid}<small class="muted">{t('settings.wifi_joining')}</small>{/if}
					{#if n.security && n.security !== '--'}<i class="f7-icons lock">lock_fill</i>{/if}
				</div>
				{#if pw_for === n.ssid}
					<form class="row pw-row" onsubmit={(e) => (e.preventDefault(), join(n, password))}>
						<input class="pw field" type="password" bind:value={password} placeholder={t('settings.wifi_password')} autocomplete="off" />
						<button type="button" class="btn" onclick={() => (pw_for = null)}>{t('settings.cancel')}</button>
						<button class="btn primary" disabled={!password || sx.joining === n.ssid}>{t('settings.wifi_join')}</button>
					</form>
				{/if}
			{:else}
				<div class="row"><span class="muted">{t('settings.wifi_searching')}</span></div>
			{/each}
		</div>
		{#if wifi_error}<p class="err">{wifi_error}</p>{/if}
	{:else}
		<p class="empty-note">{t('settings.wifi_off')}</p>
	{/if}
</div>

<style>

	/* Wi-Fi strength: a dim full glyph with the strong part on top, clipped by bars */
	.wifi-bars {
		position: relative;
		width: 18px;
		height: 16px;
		flex: none;
		font-size: 16px;

		i {
			position: absolute;
			inset: 0;
			text-align: center;
		}

		.back {
			opacity: 0.25;
		}

		&.b1 .front {
			clip-path: inset(62% 0 0 0);
		}

		&.b2 .front {
			clip-path: inset(32% 0 0 0);
		}
	}

	.pw-row {
		gap: 8px;

		.pw {
			flex: 1;
			min-width: 0;
		}
	}
</style>
