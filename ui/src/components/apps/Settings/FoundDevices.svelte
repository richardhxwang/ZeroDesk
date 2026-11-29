<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { api, post, type ApiError } from '🍎/lib/api.ts';
	import { load_peers, peer_address } from '🍎/state/devices.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';

	// Settings › Devices › Found on this network: other ZeroDesk devices
	// that answer _zerodesk._tcp here (agent/discovery.go). Connecting one
	// takes its token from zerodesk.cc's vault when this page was opened from
	// there, otherwise the code that device shows.

	type Found = { name: string; id: string; url: string; addr: string };
	let found = $state<Found[]>([]);
	let own_id = $state('');
	let entry = $state('');
	let open = $state('');
	let code = $state('');
	let busy = $state(false);
	let error = $state('');
	let timer: ReturnType<typeof setInterval> | undefined;

	// set by the q/code page after a sign-in from zerodesk.cc (agent/https_pages.go)
	const from_cc = (() => {
		try {
			return sessionStorage.getItem('zd_from_cc') === '1';
		} catch {
			return false;
		}
	})();

	async function load() {
		try {
			const r = await api<{ devices: Found[]; id: string; entry: string }>('/api/discovered');
			found = r.devices ?? [];
			own_id = r.id ?? '';
			entry = r.entry ?? '';
		} catch {
			/* keep what was shown */
		}
	}
	onMount(() => {
		void load();
		timer = setInterval(() => document.visibilityState === 'visible' && void load(), 10_000);
	});
	onDestroy(() => clearInterval(timer));

	function b64url(s: string): string {
		return btoa(String.fromCharCode(...new TextEncoder().encode(s)))
			.replace(/\+/g, '-')
			.replace(/\//g, '_')
			.replace(/=+$/, '');
	}

	function connect(d: Found) {
		error = '';
		if (from_cc && entry && own_id && d.id) {
			// zerodesk.cc holds both tokens: it opens q/connect on this device
			location.assign(entry + '#connect=' + b64url(JSON.stringify({ v: 1, id: own_id, peer: d.id })));
			return;
		}
		open = open === d.url ? '' : d.url;
		code = '';
	}

	async function submit(e: SubmitEvent, d: Found) {
		e.preventDefault();
		if (busy || !code.trim()) return;
		busy = true;
		error = '';
		try {
			await post('/api/discovered/connect', { url: d.url, name: d.name, code: code.trim() });
			open = '';
			code = '';
			await Promise.all([load_peers(), load()]);
		} catch (err) {
			const e2 = err as ApiError;
			error = e2.code === 'unreachable' ? t('devices.found_unreachable') : e2.code === 'no_code_service' ? t('devices.found_need_token') : e2.message;
		} finally {
			busy = false;
		}
	}
</script>

{#if found.length}
	<h2>{t('devices.found')}</h2>
	<div class="card">
		{#each found as d (d.url)}
			<div class="row">
				<span class="grow">
					<span class="name">{d.name}</span>
					<small class="muted addr">{peer_address(d.url)}</small>
				</span>
				<button class="btn" onclick={() => connect(d)}>{t('devices.add')}</button>
			</div>
			{#if open === d.url}
				<form class="row" onsubmit={(e) => submit(e, d)}>
					<input class="field" bind:value={code} placeholder={t('devices.found_code_ph')} aria-label={t('devices.found_code')} autocomplete="off" spellcheck="false" autocapitalize="characters" />
					<button class="btn primary" type="submit" disabled={busy || !code.trim()}>{busy ? t('devices.adding') : t('devices.add')}</button>
				</form>
			{/if}
		{/each}
		{#if error}<div class="row"><span class="err grow">{error}</span></div>{/if}
	</div>
{/if}

<style>
	.addr {
		word-break: break-all;
	}

	.field {
		flex: 1;
		min-width: 0;
	}
</style>
