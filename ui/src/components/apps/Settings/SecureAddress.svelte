<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { https, is_no_way_back, load_https, save_https, type HTTPSChange, type HTTPSMode, type HTTPSStatus } from '🍎/state/https.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { with_tour_state } from '🍎/state/session.svelte.ts';

	// Settings › General › Secure address (agent/https.go): the device's
	// HTTPS name, from ZeroDesk's issuing service, the owner's domain or
	// their own issuing server; HTTP keeps working in every mode.

	// Unknown until a read made here worked: a setting cached from an earlier
	// visit, or a failed read, is not shown as the device's setting.
	let fresh = $state(false);
	const st = $derived(fresh ? https.status : null);
	/** '' while the setting is unknown */
	let mode = $state<HTTPSMode | 'invalid' | ''>('');
	let domain = $state('');
	let token = $state('');
	let server = $state('');
	/** what the form was last filled with: until it is changed, a later read corrects it */
	let filled = { mode: '', domain: '', server: '' };
	let saving = $state(false);
	let error = $state('');
	// the address this browser can go on at after a change took its HTTPS
	// address away, when that address is not encrypted over the internet
	let move_public = $state('');
	// the change took this page's HTTPS address away and the device knows no
	// other address this browser reaches: it stays, and is told so
	let move_stay = $state(false);
	// the device asked first: the change takes this page's address away and it knows no
	// other address this browser reaches; the change waits here until the user agrees
	let leave_ask = $state<HTTPSChange | null>(null);
	let timer: ReturnType<typeof setInterval> | undefined;

	function take(s: HTTPSStatus) {
		fresh = true;
		mode = s.mode;
		domain = s.own_domain ?? '';
		server = s.server ?? '';
		token = '';
		filled = { mode, domain, server };
	}

	const edited = () => mode !== filled.mode || domain !== filled.domain || server !== filled.server || !!token;

	async function reload() {
		const s = await load_https();
		// only a read that worked fills the form, and only while it is not being edited
		if (s && (!fresh || !edited())) take(s);
	}

	onMount(async () => {
		await reload();
		// while a certificate is on its way, a removal is still to be done,
		// or the setting could not be read, follow it
		timer = setInterval(() => {
			if (document.visibilityState !== 'visible') return;
			if (!fresh || https.failed || !https.status || https.status.state === 'working' || (https.status.cleanup?.length ?? 0) > 0) void reload();
		}, 5000);
	});
	onDestroy(() => clearInterval(timer));

	const dirty = $derived(
		!!st && (mode !== st.mode || (mode === 'domain' && (domain.trim() !== st.own_domain || !!token.trim())) || (mode === 'server' && server.trim() !== st.server)),
	);
	const can_save = $derived(dirty && !saving && (mode !== 'domain' || (!!domain.trim() && (!!token.trim() || (st?.has_token && domain.trim() === st.own_domain)))) && (mode !== 'server' || !!server.trim()));

	async function save() {
		if (!can_save) return;
		await send({ mode: mode as HTTPSMode, domain: domain.trim(), server: server.trim(), token: token.trim() });
	}

	async function send(body: HTTPSChange) {
		saving = true;
		error = '';
		move_stay = false;
		leave_ask = null;
		try {
			const res = await save_https(body);
			take(res);
			// this page's HTTPS address went away with the change: go on at
			// the device's plain address, signed in there
			if (res.move?.stay) move_stay = true;
			else if (res.move?.url) {
				if (res.move.public) move_public = res.move.url;
				else location.replace(with_tour_state(res.move.url));
			}
		} catch (e) {
			if (is_no_way_back(e)) leave_ask = body;
			else error = (e as Error).message;
		} finally {
			saving = false;
		}
	}

	/** the same change again, now agreed to */
	function leave() {
		if (leave_ask) void send({ ...leave_ask, leave: true });
	}

	/** nothing was changed: a mode applied on picking goes back to the one in force */
	function stay() {
		if (leave_ask && (leave_ask.mode === 'zerodesk' || leave_ask.mode === 'off')) mode = filled.mode as HTTPSMode;
		leave_ask = null;
	}

	function pick(v: HTTPSMode) {
		mode = v;
		error = '';
		leave_ask = null;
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
				{#if !st}<option value="" disabled>{t('https.mode_unknown')}</option>{/if}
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
		{:else if st.ready && st.error}
			<div class="row"><span class="grow warn">{t('https.renew_failed', { error: st.error })}</span></div>
		{/if}
	{/if}
	{#each st?.cleanup ?? [] as c (c.what)}
		<div class="row"><span class="grow warn">{t(c.stopped ? 'https.cleanup_stopped' : 'https.cleanup_left', { what: c.what, error: c.error ?? '' })}</span></div>
	{/each}
	{#if !st && https.failed}
		<div class="row">
			<span class="grow warn">{t('https.load_failed')}</span>
			<button class="btn" onclick={reload}>{t('https.retry')}</button>
		</div>
	{/if}
	{#if leave_ask}
		<div class="row ask">
			<span class="grow warn">{t('https.leave_confirm')}</span>
			<span class="actions">
				<button class="btn" onclick={stay}>{t('settings.cancel')}</button>
				<button class="btn danger" disabled={saving} onclick={leave}>{t('https.leave')}</button>
			</span>
		</div>
	{/if}
	{#if move_stay}
		<div class="row"><span class="grow warn">{t('https.move_stay')}</span></div>
	{/if}
	{#if move_public}
		<div class="row">
			<span class="grow warn">{t('https.move_public', { url: move_public.replace(/\/q\/.*$/, '') })}</span>
			<button class="btn" onclick={() => location.replace(with_tour_state(move_public))}>{t('https.move_open')}</button>
		</div>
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

	/* a long question: the buttons go under it when the row is narrow */
	.row.ask {
		flex-wrap: wrap;
		row-gap: 12px;

		.warn {
			flex: 1 1 240px;
		}
	}

	.actions {
		display: flex;
		gap: 12px;
		margin-left: auto;
	}
</style>
