<script lang="ts">
	import { onMount } from 'svelte';
	import type { ApiError } from '🍎/lib/api.ts';
	import { as_admin, Cancelled } from '🍎/state/admin.svelte.ts';
	import { CF_DASHBOARD, CF_DOWNLOAD, cftunnel, type CFStatus } from '🍎/state/connectors.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';

	// Settings › Connectors › Cloudflare Tunnel (agent/cftunnel.go): the token
	// of a tunnel made in the user's own Cloudflare dashboard. The device runs
	// cloudflared with it; the token never comes back to the browser.

	let st = $state<CFStatus | null>(null);
	let token = $state('');
	let hostname = $state('');
	let busy = $state<'' | 'install' | 'connect' | 'hostname' | 'remove'>('');
	let error = $state('');
	let confirm_remove = $state(false);

	const ERRORS: Record<string, MsgKey> = {
		cf_bad_token: 'conn.err_cf_bad_token',
		cf_token: 'conn.err_cf_token',
		cf_missing: 'conn.err_cf_missing',
		cf_exited: 'conn.err_cf_exited',
		cf_hostname: 'conn.err_cf_hostname',
		cf_unsupported: 'conn.err_cf_unsupported',
		cf_signing_key: 'conn.err_cf_signing_key',
		cf_install: 'conn.err_cf_install',
		cf_not_set_up: 'conn.err_cf_not_set_up',
	};
	const said = (code?: string) => (code && ERRORS[code] ? t(ERRORS[code]) : '');
	const message = (e: unknown) => said((e as ApiError).code) || (e as Error).message;

	async function refresh() {
		try {
			st = await cftunnel.status();
			if (busy !== 'hostname' && document.activeElement?.id !== 'cf-hostname') hostname = st.hostname ?? '';
		} catch (e) {
			error = message(e);
		}
	}

	onMount(() => {
		refresh();
		const id = setInterval(() => {
			if (st?.configured) refresh();
		}, 3000);
		return () => clearInterval(id);
	});

	async function act(kind: typeof busy, fn: () => Promise<CFStatus>) {
		busy = kind;
		error = '';
		try {
			st = await fn();
			hostname = st.hostname ?? '';
			confirm_remove = false;
		} catch (e) {
			if (!(e instanceof Cancelled)) error = message(e);
		} finally {
			busy = '';
		}
	}

	const install = () =>
		act('install', () => as_admin((p) => cftunnel.install(p), { title: t('conn.cf_install_title'), action: t('conn.install') }));

	function connect(e: SubmitEvent) {
		e.preventDefault();
		const tok = token.trim();
		if (!tok || busy) return;
		act('connect', () => cftunnel.connect(tok, hostname.trim())).then(() => {
			if (st?.configured) token = '';
		});
	}

	function save_hostname(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		act('hostname', () => cftunnel.hostname(hostname.trim()));
	}

	const remove = () => act('remove', () => cftunnel.remove());

	const state_text = $derived.by(() => {
		if (!st?.configured) return '';
		if (st.running && st.connections > 0) return t('conn.cf_connected', { n: st.connections });
		if (st.error) return t('conn.cf_not_connected');
		return t('conn.cf_starting');
	});
</script>

<h2>Cloudflare Tunnel</h2>
{#if !st}
	<div class="card skeleton" aria-busy="true"><div class="row"></div></div>
{:else}
	<div class="card">
		{#if !st.installed}
			<div class="row">
				<span class="grow">
					<span class="name">cloudflared</span>
					<small class="muted">{t('conn.not_installed')}</small>
				</span>
				{#if st.install}
					<button class="btn" disabled={!!busy} onclick={install}>{busy === 'install' ? t('conn.installing') : t('conn.install')}</button>
				{:else}
					<a class="btn link-btn" href={CF_DOWNLOAD} target="_blank" rel="noopener noreferrer">{t('conn.download')}</a>
				{/if}
			</div>
		{/if}
		{#if !st.configured}
			<form class="row" onsubmit={connect}>
				<span class="label">{t('conn.cf_token')}</span>
				<input class="field grow-field" type="password" bind:value={token} placeholder="eyJ…" autocomplete="off" spellcheck="false" aria-label={t('conn.cf_token')} />
				<button class="btn primary" type="submit" disabled={!token.trim() || !!busy}>{busy === 'connect' ? t('conn.connecting') : t('conn.connect')}</button>
			</form>
			<div class="row end">
				<a class="text-link" href={CF_DASHBOARD} target="_blank" rel="noopener noreferrer">{t('conn.cf_dashboard')}</a>
			</div>
		{:else}
			<div class="row">
				<span class="grow">{t('conn.cf_tunnel')}</span>
				<span class="value wrap">{st.tunnel ?? ''}</span>
			</div>
			<div class="row">
				<span class="grow">{t('conn.cf_status')}</span>
				<span class="value wrap" class:ok={st.running && st.connections > 0} class:bad={!!st.error && st.connections === 0}>{state_text}</span>
			</div>
			<form class="row" onsubmit={save_hostname}>
				<span class="label">{t('conn.cf_hostname')}</span>
				<input id="cf-hostname" class="field grow-field" bind:value={hostname} placeholder="desk.example.com" autocomplete="off" spellcheck="false" aria-label={t('conn.cf_hostname')} />
				<button class="btn" type="submit" disabled={!!busy || hostname.trim() === (st.hostname ?? '')}>{busy === 'hostname' ? t('conn.saving') : t('conn.save')}</button>
			</form>
			<div class="row">
				<span class="grow">{t('conn.cf_service')}</span>
				<span class="value wrap">{st.service}</span>
			</div>
			<div class="row end">
				<a class="text-link" href={CF_DASHBOARD} target="_blank" rel="noopener noreferrer">{t('conn.cf_dashboard')}</a>
				{#if confirm_remove}
					<button class="btn" onclick={() => (confirm_remove = false)}>{t('settings.cancel')}</button>
					<button class="btn danger" disabled={!!busy} onclick={remove}>{t('conn.remove')}</button>
				{:else}
					<button class="btn" disabled={!!busy} onclick={() => (confirm_remove = true)}>{t('conn.remove')}</button>
				{/if}
			</div>
		{/if}
	</div>
	{#if st.configured && st.error && st.connections === 0 && !error}<p class="err">{said(st.error)}</p>{/if}
	{#if st.configured}<p class="note">{t('conn.cf_service_note', { service: st.service })}</p>{/if}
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

	.note {
		margin: -4px 4px 0;
		font-size: 12px;
		line-height: 1.45;
		color: var(--zd-text-secondary);
	}

	.row .value.bad {
		color: var(--zd-red);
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
