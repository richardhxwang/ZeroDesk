<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { https, load_https, save_https, type HTTPSMode } from '🍎/state/https.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';

	// Settings › General › Secure address (agent/https.go): the device's
	// HTTPS name, from ZeroDesk's issuing service, the owner's domain or
	// their own issuing server; HTTP keeps working in every mode.

	const st = $derived(https.status);
	let mode = $state<HTTPSMode>('zerodesk');
	let domain = $state('');
	let token = $state('');
	let server = $state('');
	let saving = $state(false);
	let error = $state('');
	let timer: ReturnType<typeof setInterval> | undefined;

	function take(s: typeof st) {
		if (!s) return;
		mode = s.mode;
		domain = s.own_domain ?? '';
		server = s.server ?? '';
		token = '';
	}

	onMount(async () => {
		take(await load_https());
		// while a certificate is on its way, follow it
		timer = setInterval(() => {
			if (document.visibilityState === 'visible' && https.status?.state === 'working') void load_https();
		}, 5000);
	});
	onDestroy(() => clearInterval(timer));

	const dirty = $derived(
		!!st && (mode !== st.mode || (mode === 'domain' && (domain.trim() !== st.own_domain || !!token.trim())) || (mode === 'server' && server.trim() !== st.server)),
	);
	const can_save = $derived(dirty && !saving && (mode !== 'domain' || (!!domain.trim() && (!!token.trim() || (st?.has_token && domain.trim() === st.own_domain)))) && (mode !== 'server' || !!server.trim()));

	async function save() {
		if (!can_save) return;
		saving = true;
		error = '';
		try {
			take(await save_https({ mode, domain: domain.trim(), server: server.trim(), token: token.trim() }));
		} catch (e) {
			error = (e as Error).message;
		} finally {
			saving = false;
		}
	}

	function pick(v: HTTPSMode) {
		mode = v;
		error = '';
		// nothing to fill in: applied at once
		if ((v === 'zerodesk' || v === 'off') && v !== st?.mode) void save();
	}

	const address = $derived.by(() => {
		if (!st) return '';
		if (st.state === 'off') return t('https.state_off');
		if (st.ready) return st.url.replace(/\/$/, '');
		if (st.state === 'error') return t('https.state_error');
		return t('https.state_working');
	});
</script>

<h2>{t('https.title')}</h2>
<div class="card">
	<div class="row">
		<span class="grow">{t('https.mode')}</span>
		<label class="popup">
			<select value={mode} aria-label={t('https.mode')} disabled={saving || !st} onchange={(e) => pick(e.currentTarget.value as HTTPSMode)}>
				<option value="zerodesk">{t('https.mode_zerodesk')}</option>
				<option value="domain">{t('https.mode_domain')}</option>
				<option value="server">{t('https.mode_server')}</option>
				<option value="off">{t('https.mode_off')}</option>
			</select>
			<i class="f7-icons" aria-hidden="true">chevron_up_chevron_down</i>
		</label>
	</div>
	{#if st && mode === st.mode}
		<div class="row">
			<span class="label">{t('https.address')}</span>
			<span class="value addr" class:ready={st.ready} title={address}>{address}</span>
		</div>
		{#if st.ready && st.reachable === false}
			<div class="row"><span class="grow warn">{t('https.port_closed', { port: String(st.port) })}</span></div>
		{/if}
		{#if st.state === 'error' && st.error}
			<div class="row"><span class="grow muted small">{st.error}</span></div>
		{/if}
	{/if}
	{#if mode === 'domain'}
		<label class="row">
			<span class="label">{t('https.domain')}</span>
			<input class="field" bind:value={domain} placeholder="home.example.com" autocomplete="off" spellcheck="false" autocapitalize="off" />
		</label>
		<label class="row">
			<span class="label">{t('https.cf_token')}</span>
			<input class="field" type="password" bind:value={token} placeholder={st?.has_token && domain.trim() === st.own_domain ? t('https.token_saved') : t('https.cf_token_ph')} autocomplete="off" spellcheck="false" />
		</label>
	{:else if mode === 'server'}
		<label class="row">
			<span class="label">{t('https.server')}</span>
			<input class="field" bind:value={server} placeholder="https://cert.example.com" autocomplete="off" spellcheck="false" autocapitalize="off" />
		</label>
	{/if}
	{#if dirty && (mode === 'domain' || mode === 'server')}
		<div class="row end">
			{#if error}<span class="err grow">{error}</span>{/if}
			<button class="btn primary" disabled={!can_save} onclick={save}>{saving ? t('https.saving') : t('https.save')}</button>
		</div>
	{:else if error}
		<div class="row"><span class="err grow">{error}</span></div>
	{/if}
</div>

<style>
	/* one width for every label, so the fields line up */
	.label {
		width: 124px;
		flex: none;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.field {
		flex: 1;
		min-width: 0;
	}

	.addr {
		flex: 1;
		min-width: 0;
		text-align: right;
		word-break: break-all;

		&.ready {
			color: var(--zd-text);
			user-select: text;
			-webkit-user-select: text;
		}
	}

	.warn {
		color: var(--zd-orange, #c2620a);
		font-size: 12px;
	}

	.small {
		font-size: 11px;
		overflow-wrap: anywhere;
	}

	.row.end {
		justify-content: flex-end;
	}
</style>
