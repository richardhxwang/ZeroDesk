<script lang="ts">
	import { onMount } from 'svelte';
	import { EMBED } from '🍎/lib/base.ts';
	import { api, post } from '🍎/lib/api.ts';
	import AppIcon from '🍎/components/SVG/AppIcon.svelte';
	import { available, caps } from '🍎/state/capabilities.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { locale_of, preferences } from '🍎/state/preferences.svelte.ts';
	import { logout } from '🍎/state/session.svelte.ts';
	import Segmented from '../common/Segmented.svelte';
	import { set_setting, sx, type DeviceSettings } from './settings_state.svelte.ts';
	import Toggle from './Toggle.svelte';
	import SecureAddress from './SecureAddress.svelte';

	// Settings › General: the device, ZeroDesk's own settings, signed-in
	// browsers and the names this device answers to
	const s = $derived(sx.s as DeviceSettings);
	const cp0 = $derived(caps.platform === 'cp0');

	let confirm_restart = $state(false);
	let restarting = $state(false);
	async function restart() {
		restarting = true;
		await post('/api/system/reboot', {}).catch(() => {});
	}

	// ---- ZeroDesk › signed-in browsers and names ----
	type Browser = { id: string; method: string; user_agent: string; ip: string; created_at: string; last_seen: string; current: boolean };
	let browsers = $state<Browser[]>([]);
	let names = $state<string[]>([]);
	// zerodesk.local while this device holds it (agent/lanname.go), else ""
	let shared = $state('');
	// what the device reported; null until read, or when it cannot be read
	let pair_confirm = $state<'code' | 'ok' | null>(null);
	let name_draft = $state('');
	let confirm_reset = $state(false);

	async function load_access() {
		if (EMBED) return; // reached with the token: no sessions list or names of its own here
		const n = ++pair_seq;
		try {
			const [b, h] = await Promise.all([api<{ sessions: Browser[] }>('/api/sessions'), api<{ hosts: string[]; shared?: string }>('/api/hosts')]);
			browsers = b.sessions;
			names = h.hosts ?? [];
			shared = h.shared ?? '';
		} catch (e) {
			sx.error = (e as Error).message;
		}
		// pairing is confirmed on the CardputerZero's screen; a generic machine has none
		if (cp0 && n === pair_seq) await read_pair_confirm();
	}
	onMount(() => void load_access());

	/** "Chrome on macOS" from a user agent, enough to tell browsers apart */
	function browser_label(ua: string): string {
		const name = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : '';
		const os = /iPhone|iPad/.test(ua) ? 'iOS' : /Android/.test(ua) ? 'Android' : /Mac OS X/.test(ua) ? 'macOS' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : '';
		if (name && os) return t('settings.browser_on', { name, os });
		return name || os || t('settings.browser_unknown');
	}

	async function sign_out_browser(b: Browser) {
		if (b.current) return void logout();
		try {
			await api(`/api/sessions/${encodeURIComponent(b.id)}`, { method: 'DELETE' });
		} catch (e) {
			sx.error = (e as Error).message;
		}
		await load_access();
	}

	async function reset_access() {
		confirm_reset = false;
		try {
			await post('/api/sessions/reset', {});
		} catch (e) {
			sx.error = (e as Error).message;
		}
		await load_access();
	}

	// The page only ever shows what the device reports. After every save,
	// whether it seemed to work or not, the setting is read back; if that
	// fails too the control is locked and the page says it cannot tell.
	let pair_saving = $state(false);
	// Every read and save takes a number; only the newest one's answer is
	// shown, so a slow earlier read cannot overwrite a later one.
	let pair_seq = 0;
	async function read_pair_confirm() {
		const n = ++pair_seq;
		let v: 'code' | 'ok' | null;
		try {
			v = (await api<{ confirm: 'code' | 'ok' }>('/api/pairing')).confirm;
		} catch {
			v = null;
		}
		if (n === pair_seq) pair_confirm = v;
	}
	async function set_pair_confirm(v: 'code' | 'ok') {
		if (pair_saving || pair_confirm === null || v === pair_confirm) return;
		pair_saving = true;
		pair_seq++; // any read already on its way is now out of date
		try {
			await api('/api/pairing', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ confirm: v }) });
		} catch (e) {
			sx.error = (e as Error).message;
		}
		await read_pair_confirm();
		pair_saving = false;
	}

	async function save_names(list: string[]) {
		try {
			names = (await api<{ hosts: string[] }>('/api/hosts', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ hosts: list }) })).hosts ?? [];
			name_draft = '';
		} catch (e) {
			sx.error = (e as Error).message;
		}
	}
</script>

<div class="pane">
	<div class="hero">
		<AppIcon id={cp0 ? 'device' : 'about'} size={64} />
		<div class="hero-text">
			<b class="big">{s.hostname}</b>
			<small>{cp0 ? 'Cardputer Zero' : t('devices.platform_generic')}</small>
		</div>
	</div>
	<div class="card">
		<div class="row"><span class="grow">{t('settings.name')}</span><span class="value">{s.hostname}</span></div>
		{#if cp0}
			<div class="row">
				<span class="grow">{t('settings.adb')}</span>
				<Toggle on={s.adb} label={t('settings.adb')} onchange={(v) => set_setting('adb', v)} disabled={sx.busy === 'adb'} />
			</div>
			<div class="row">
				<span class="grow">{t('settings.web_address')}</span>
				{#if s.port80}
					<span class="value">{s.hostname}.local</span>
				{:else}
					<button class="btn" disabled={sx.busy === 'port80'} onclick={() => set_setting('port80', true)}>{t('settings.turn_on')}</button>
				{/if}
			</div>
		{/if}
	</div>
	<h2>{t('settings.zerodesk')}</h2>
	<div class="card">
		{#if available('device_screen')}
			<div class="row">
				<span class="grow">{t('settings.open_cardputer')}</span>
				<Toggle on={preferences.open_cardputer} label={t('settings.open_cardputer')} onchange={(v) => (preferences.open_cardputer = v)} />
			</div>
		{/if}
		<!-- a window of this device inside another desktop has no sign-in of its own to end: that desktop connects with this device's token -->
		{#if !EMBED}
			<div class="row">
				<span class="grow">{t('settings.session')}</span>
				<button class="btn" onclick={logout}>{t('settings.logout')}</button>
			</div>
		{/if}
		{#if cp0 && !EMBED}
			<div class="row">
				<span class="grow">{t('settings.pair_confirm')}<small class="muted">{pair_confirm === null ? t('settings.pair_confirm_unknown') : pair_confirm === 'code' ? t('settings.pair_confirm_code_note') : t('settings.pair_confirm_ok_note')}</small></span>
				{#if pair_confirm !== null}
					<!-- shown only when the device said which mode it uses -->
					<span class="pair-mode" inert={pair_saving}>
						<Segmented
							options={[
								{ value: 'code', label: t('settings.pair_confirm_code') },
								{ value: 'ok', label: t('settings.pair_confirm_ok') },
							]}
							value={pair_confirm}
							onchange={(v) => set_pair_confirm(v as 'code' | 'ok')}
						/>
					</span>
				{:else}
					<button class="btn" onclick={read_pair_confirm}>{t('desktop.retry')}</button>
				{/if}
			</div>
		{/if}
	</div>
	<!-- whose browsers and which names: only on this device's own page, not in a window on another desktop -->
	{#if !EMBED}
		<h2>{t('settings.browsers')}</h2>
		<div class="card">
			{#each browsers as b (b.id)}
				<div class="row browser">
					<span class="grow">
						<span>{browser_label(b.user_agent)}{#if b.current}<span class="tag">{t('settings.this_browser')}</span>{/if}</span>
						<small class="muted">{b.ip} · {new Date(b.last_seen).toLocaleString(locale_of(), { dateStyle: 'medium', timeStyle: 'short' })}</small>
					</span>
					<button class="btn" onclick={() => sign_out_browser(b)}>{t('settings.logout')}</button>
				</div>
			{/each}
			<div class="row">
				{#if confirm_reset}
					<span class="grow muted">{t('settings.reset_access_confirm')}</span>
					<button class="btn" onclick={() => (confirm_reset = false)}>{t('settings.cancel')}</button>
					<button class="btn danger" onclick={reset_access}>{t('settings.reset_access')}</button>
				{:else}
					<span class="grow">{t('settings.reset_access_label')}</span>
					<button class="btn" onclick={() => (confirm_reset = true)}>{t('settings.reset_access')}</button>
				{/if}
			</div>
		</div>
		<SecureAddress />
		<h2>{t('settings.names')}</h2>
		<div class="card">
			<div class="row"><span class="grow">{s.hostname}.local</span></div>
			{#if shared}
				<div class="row"><span class="grow">{shared}</span></div>
			{/if}
			{#each names as n (n)}
				<div class="row">
					<span class="grow">{n}</span>
					<button class="btn" onclick={() => save_names(names.filter((x) => x !== n))}>{t('settings.remove')}</button>
				</div>
			{/each}
			<form class="row" onsubmit={(e) => (e.preventDefault(), name_draft.trim() && save_names([...names, name_draft]))}>
				<!-- Add appears only once there is something to add, inside the field so nothing moves -->
				<span class="add-field grow">
					<input class="field" placeholder={t('settings.name_placeholder')} aria-label={t('settings.names')} bind:value={name_draft} />
					<button class="add" type="submit" class:shown={!!name_draft.trim()} tabindex={name_draft.trim() ? 0 : -1} aria-hidden={!name_draft.trim()}>{t('settings.add')}</button>
				</span>
			</form>
		</div>
	{/if}
	{#if cp0}
		<div class="restart-bar">
			{#if restarting}
				<span class="muted">{t('settings.restarting')}</span>
			{:else if confirm_restart}
				<span class="muted">{t('settings.restart_confirm')}</span>
				<button class="btn" onclick={() => (confirm_restart = false)}>{t('settings.cancel')}</button>
				<button class="btn danger" onclick={restart}>{t('settings.restart_now')}</button>
			{:else}
				<button class="btn" onclick={() => (confirm_restart = true)}>{t('settings.restart')}</button>
			{/if}
		</div>
	{/if}
</div>

<style>

	.pair-mode[inert] {
		opacity: 0.6;
	}

	.row.browser {
		padding: 10px 0;

		.grow {
			gap: 3px;
		}

		.tag {
			margin-left: 8px;
			color: var(--zd-text-secondary);
			font-size: 11px;
		}
	}

	.add-field {
		position: relative;
		flex-direction: row;

		.field {
			width: 100%;
			padding-right: 64px;
		}

		.add {
			position: absolute;
			top: 3px;
			right: 3px;
			height: 20px;
			padding: 0 10px;
			border-radius: 5px;
			background: var(--zd-hover);
			color: var(--zd-text);
			font-size: 12px;
			font-weight: 500;
			opacity: 0;
			transform: scale(0.92);
			pointer-events: none;
			transition:
				opacity 0.14s ease,
				transform 0.14s ease;

			&.shown {
				opacity: 1;
				transform: none;
				pointer-events: auto;
			}
		}
	}

	.restart-bar {
		display: flex;
		justify-content: flex-end;
		align-items: center;
		gap: 8px;
		margin-top: 4px;
		font-size: 13px;
	}
</style>
