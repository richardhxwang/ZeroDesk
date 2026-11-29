<script lang="ts">
	import { onMount } from 'svelte';
	import type { ApiError } from '🍎/lib/api.ts';
	import { as_admin, Cancelled } from '🍎/state/admin.svelte.ts';
	import { tailscale, TS_DOWNLOAD, TS_KEYS, type TSStatus } from '🍎/state/connectors.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';

	// Settings › Connectors › Tailscale (agent/tailscale.go): sign in with an
	// auth key, or with the sign-in link tailscale prints, opened in this
	// browser. The key goes to the device once and never comes back.

	let st = $state<TSStatus | null>(null);
	let auth_key = $state('');
	let busy = $state<'' | 'install' | 'login' | 'key' | 'up' | 'cancel' | 'logout' | 'uninstall'>('');
	let error = $state('');
	let confirm = $state<'' | 'logout' | 'uninstall'>('');

	const ERRORS: Record<string, MsgKey> = {
		ts_missing: 'conn.err_ts_missing',
		ts_daemon: 'conn.err_ts_daemon',
		ts_denied: 'conn.err_ts_denied',
		ts_key: 'conn.err_ts_key',
		ts_bad_key: 'conn.err_ts_bad_key',
		ts_no_url: 'conn.err_ts_no_url',
		ts_unsupported: 'conn.err_ts_unsupported',
		ts_signing_key: 'conn.err_ts_signing_key',
		ts_install: 'conn.err_ts_install',
		ts_failed: 'conn.err_ts_failed',
		ts_signed_out: 'conn.err_ts_signed_out',
	};
	const said = (code?: string) => (code && ERRORS[code] ? t(ERRORS[code]) : '');
	const message = (e: unknown) => said((e as ApiError).code) || (e as Error).message;

	async function refresh() {
		try {
			st = await tailscale.status();
		} catch (e) {
			error = message(e);
		}
	}

	onMount(() => {
		refresh();
		// while a sign-in waits for the browser, see when it is done
		const id = setInterval(() => {
			if (st?.pending) refresh();
		}, 2000);
		return () => clearInterval(id);
	});

	async function act(kind: typeof busy, fn: () => Promise<TSStatus>) {
		busy = kind;
		error = '';
		try {
			st = await fn();
			confirm = '';
		} catch (e) {
			if (!(e instanceof Cancelled)) error = message(e);
		} finally {
			busy = '';
		}
	}

	const admin_prompt = (title: MsgKey, action: MsgKey) => ({ title: t(title), action: t(action) });

	const install = () => act('install', () => as_admin((p) => tailscale.install(p), admin_prompt('conn.ts_install_title', 'conn.install')));

	// the sign-in link opens in a new tab of this browser
	const sign_in = () => act('login', () => as_admin((p) => tailscale.login('', p), admin_prompt('conn.ts_admin_title', 'conn.sign_in')));

	function use_key(e: SubmitEvent) {
		e.preventDefault();
		const key = auth_key.trim();
		if (!key || busy) return;
		act('key', () => as_admin((p) => tailscale.login(key, p), admin_prompt('conn.ts_admin_title', 'conn.connect'))).then(() => {
			if (st?.state?.logged_in) auth_key = '';
		});
	}

	// signed in, stopped (tailscale down): switch the tunnel on again
	const bring_up = () => act('up', () => as_admin((p) => tailscale.up(p), admin_prompt('conn.ts_admin_title', 'conn.connect')));
	const cancel = () => act('cancel', () => tailscale.cancel());
	const logout = () => act('logout', () => as_admin((p) => tailscale.logout(p), admin_prompt('conn.ts_admin_title', 'conn.sign_out')));
	const uninstall = () => act('uninstall', () => as_admin((p) => tailscale.uninstall(p), admin_prompt('conn.ts_uninstall_title', 'conn.uninstall')));

	const tunnel = $derived<MsgKey>(st?.state?.backend === 'Starting' ? 'conn.ts_starting' : st?.state?.running ? 'conn.ts_running' : 'conn.ts_stopped');
	const v4 = $derived(st?.state?.addresses?.find((a) => a.includes('.')) ?? st?.state?.addresses?.[0] ?? '');
</script>

<h2>Tailscale</h2>
{#if !st}
	<div class="card skeleton" aria-busy="true"><div class="row"></div></div>
{:else}
	<div class="card">
		{#if !st.installed}
			<div class="row">
				<span class="grow">
					<span class="name">Tailscale</span>
					<small class="muted">{t('conn.not_installed')}</small>
				</span>
				{#if st.install}
					<button class="btn" disabled={!!busy} onclick={install}>{busy === 'install' ? t('conn.installing') : t('conn.install')}</button>
				{:else}
					<a class="btn link-btn" href={TS_DOWNLOAD} target="_blank" rel="noopener noreferrer">{t('conn.download')}</a>
				{/if}
			</div>
		{:else if st.state?.logged_in}
			<div class="row">
				<span class="grow">{t('conn.ts_account')}</span>
				<span class="value wrap">{st.state.tailnet || t('conn.ts_signed_in')}</span>
			</div>
			<div class="row">
				<span class="grow">{t('conn.ts_tunnel')}</span>
				<span class="value">{t(tunnel)}</span>
			</div>
			{#if v4}
				<div class="row">
					<span class="grow">{t('conn.ts_address')}</span>
					<span class="value wrap">{v4}</span>
				</div>
			{/if}
			{#if st.state.dns_name}
				<div class="row">
					<span class="grow">{t('conn.ts_name')}</span>
					<span class="value wrap">{st.state.dns_name}</span>
				</div>
			{/if}
			<div class="row end">
				{#if confirm}
					<button class="btn" onclick={() => (confirm = '')}>{t('settings.cancel')}</button>
					<button class="btn danger" disabled={!!busy} onclick={confirm === 'logout' ? logout : uninstall}>{confirm === 'logout' ? t('conn.sign_out') : t('conn.uninstall')}</button>
				{:else}
					<button class="btn" disabled={!!busy} onclick={() => (confirm = 'uninstall')}>{t('conn.uninstall')}</button>
					<button class="btn" disabled={!!busy} onclick={() => (confirm = 'logout')}>{t('conn.sign_out')}</button>
					{#if !st.state.running}
						<button class="btn primary" disabled={!!busy} onclick={bring_up}>{busy === 'up' ? t('conn.connecting') : t('conn.connect')}</button>
					{/if}
				{/if}
			</div>
		{:else}
			{#if st.pending && st.login_url}
				<div class="row">
					<span class="grow">
						<span class="name">{t('conn.ts_login_link')}</span>
						<small class="muted wrap">{t('conn.ts_waiting')}</small>
					</span>
					<button class="btn" disabled={!!busy} onclick={cancel}>{t('settings.cancel')}</button>
					<a class="btn primary link-btn" href={st.login_url} target="_blank" rel="noopener noreferrer">{t('conn.open')}</a>
				</div>
			{:else}
				<div class="row">
					<span class="grow">
						<span class="name">Tailscale</span>
						<small class="muted">{st.daemon ? t('conn.signed_out') : t('conn.not_running')}</small>
					</span>
					{#if st.key_waiting}
						<button class="btn primary" disabled={!!busy} onclick={sign_in}>{busy === 'login' ? t('conn.signing_in') : t('conn.ts_use_saved_key')}</button>
					{:else}
						<button class="btn primary" disabled={!!busy} onclick={sign_in}>{busy === 'login' ? t('conn.signing_in') : t('conn.sign_in')}</button>
					{/if}
				</div>
			{/if}
			<form class="row" onsubmit={use_key}>
				<span class="label">{t('conn.ts_auth_key')}</span>
				<input class="field grow-field" type="password" bind:value={auth_key} placeholder="tskey-auth-…" autocomplete="off" spellcheck="false" aria-label={t('conn.ts_auth_key')} />
				<button class="btn" type="submit" disabled={!auth_key.trim() || !!busy}>{busy === 'key' ? t('conn.connecting') : t('conn.connect')}</button>
			</form>
			{#if st.installed && !st.pending}
				<div class="row end">
					<a class="text-link" href={TS_KEYS} target="_blank" rel="noopener noreferrer">{t('conn.ts_keys_page')}</a>
					{#if confirm === 'uninstall'}
						<button class="btn" onclick={() => (confirm = '')}>{t('settings.cancel')}</button>
						<button class="btn danger" disabled={!!busy} onclick={uninstall}>{t('conn.uninstall')}</button>
					{:else}
						<button class="btn" disabled={!!busy} onclick={() => (confirm = 'uninstall')}>{t('conn.uninstall')}</button>
					{/if}
				</div>
			{/if}
		{/if}
	</div>
	{#if st.state?.logged_in}<p class="foot">{t('conn.ts_note')}</p>{/if}
	{#if st.error && !error}<p class="err">{said(st.error)}</p>{/if}
{/if}
{#if error}<p class="err">{error}</p>{/if}

<style>
	.row.end {
		justify-content: flex-end;
		gap: 12px;
	}

	.label {
		flex: none;
		white-space: nowrap;
	}

	.grow-field {
		flex: 1;
		min-width: 0;
	}

	/* long names wrap instead of being cut off */
	.wrap {
		min-width: 0;
		overflow-wrap: anywhere;
	}

	.link-btn {
		display: inline-flex;
		flex: none;
		align-items: center;
		text-decoration: none;
	}

	.text-link {
		margin-right: auto;
		font-size: 12px;
		color: var(--zd-text-secondary);
		text-decoration: underline;
		text-underline-offset: 2px;
	}
</style>
