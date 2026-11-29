<script lang="ts">
	import { onMount } from 'svelte';
	import { api, post, type ApiError } from '🍎/lib/api.ts';
	import { as_admin, Cancelled } from '🍎/state/admin.svelte.ts';
	import { here, load_onepassword, onepassword, type OPStatus, type OPVault } from '🍎/state/devices.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';
	import { locale_of, preferences } from '🍎/state/preferences.svelte.ts';
	import CloudflareTunnelCard from './CloudflareTunnelCard.svelte';
	import PortForwardCard from './PortForwardCard.svelte';
	import TailscaleCard from './TailscaleCard.svelte';

	// Settings › Connectors: services this device works with. 1Password keeps
	// this device's access token and those of the others (agent/onepassword.go);
	// the service account token goes to the device once and never comes back.
	// Tailscale, port forwarding and a Cloudflare Tunnel make it reachable from
	// another network (their own cards).

	const st = $derived(onepassword.status);
	let sa_token = $state('');
	let vaults = $state<OPVault[]>([]);
	let busy = $state<'' | 'install' | 'connect' | 'vault' | 'save' | 'disconnect'>('');
	let error = $state('');
	let confirm_disconnect = $state(false);

	const ERRORS: Record<string, MsgKey> = {
		op_token: 'conn.err_op_token',
		op_missing: 'conn.err_op_missing',
		op_not_found: 'conn.err_op_not_found',
		op_key: 'conn.err_op_key',
		op_unsupported: 'conn.err_op_unsupported',
	};
	const message = (e: unknown) => {
		const key = ERRORS[(e as ApiError).code ?? ''];
		return key ? t(key) : (e as Error).message;
	};

	async function load_vaults() {
		if (!st?.connected || !st.installed) return;
		try {
			vaults = await api<OPVault[]>('/api/connectors/1password/vaults');
		} catch (e) {
			error = message(e);
		}
	}

	onMount(async () => {
		await load_onepassword();
		if (st?.vaults) vaults = st.vaults;
		else await load_vaults();
	});

	async function act(kind: typeof busy, fn: () => Promise<OPStatus>) {
		busy = kind;
		error = '';
		try {
			const s = await fn();
			onepassword.status = s;
			if (s.vaults) vaults = s.vaults;
		} catch (e) {
			if (!(e instanceof Cancelled)) error = message(e);
		} finally {
			busy = '';
		}
	}

	const install = () =>
		act('install', () =>
			as_admin((password) => post<OPStatus>('/api/connectors/1password/install', { password }), {
				title: t('conn.install_title'),
				action: t('conn.install'),
			}),
		);

	function connect(e: SubmitEvent) {
		e.preventDefault();
		const token = sa_token.trim();
		if (!token || busy) return;
		act('connect', () => api<OPStatus>('/api/connectors/1password', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token }) })).then(() => {
			if (st?.connected) sa_token = '';
		});
	}

	const choose_vault = (vault_id: string) =>
		act('vault', () => api<OPStatus>('/api/connectors/1password/vault', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ vault_id }) }));

	const save = () => act('save', () => post<OPStatus>('/api/connectors/1password/save', {}));

	const disconnect = () =>
		act('disconnect', () => api<OPStatus>('/api/connectors/1password', { method: 'DELETE' })).then(() => {
			confirm_disconnect = false;
			vaults = [];
		});

	const saved_when = (iso: string) => new Date(iso).toLocaleString(locale_of(preferences.lang), { dateStyle: 'medium', timeStyle: 'short' });
</script>

<div class="pane">
	<h2>1Password</h2>

	{#if !st}
		<div class="card skeleton" aria-busy="true">
			{#each [0, 1, 2] as i (i)}<div class="row"></div>{/each}
		</div>
	{:else}
		<div class="card">
			{#if !st.installed}
				<div class="row">
					<span class="grow">
						<span class="name">{t('conn.op_cli')}</span>
						<small class="muted">{t('conn.not_installed')}</small>
					</span>
					{#if st.install}
						<button class="btn" disabled={!!busy} onclick={install}>{busy === 'install' ? t('conn.installing') : t('conn.install')}</button>
					{:else}
						<a class="btn link-btn" href={st.download} target="_blank" rel="noopener noreferrer">{t('conn.download')}</a>
					{/if}
				</div>
			{/if}

			{#if !st.connected && st.installed}
				<form class="row" onsubmit={connect}>
					<span class="label">{t('conn.sa_token')}</span>
					<input class="field grow-field" type="password" bind:value={sa_token} placeholder="ops_…" autocomplete="off" spellcheck="false" aria-label={t('conn.sa_token')} />
					<button class="btn primary" type="submit" disabled={!sa_token.trim() || !!busy}>{busy === 'connect' ? t('conn.connecting') : t('conn.connect')}</button>
				</form>
			{:else if st.connected}
				<div class="row">
					<span class="grow">{t('conn.account')}</span>
					<span class="value wrap">{st.account}</span>
				</div>
				<div class="row">
					<span class="grow">{t('conn.vault')}</span>
					<label class="popup">
						<select value={st.vault?.id ?? ''} disabled={!!busy || !vaults.length} aria-label={t('conn.vault')} onchange={(e) => choose_vault(e.currentTarget.value)}>
							{#if !st.vault}<option value="" disabled>{t('conn.choose_vault')}</option>{/if}
							{#if st.vault && !vaults.some((v) => v.id === st.vault?.id)}<option value={st.vault.id}>{st.vault.name}</option>{/if}
							{#each vaults as v (v.id)}<option value={v.id}>{v.name}</option>{/each}
						</select>
						<i class="f7-icons" aria-hidden="true">chevron_up_chevron_down</i>
					</label>
				</div>
				{#if st.vault}
					<div class="row">
						<span class="grow">
							<span>{t('conn.device_token', { name: here().name })}</span>
							{#if st.save_error}
								<small class="err-text">{st.save_error}</small>
							{:else if st.saved_at}
								<small class="muted">{t('conn.saved', { when: saved_when(st.saved_at) })}</small>
							{:else}
								<small class="muted">{t('conn.not_saved')}</small>
							{/if}
						</span>
						<button class="btn" disabled={!!busy || !st.installed} onclick={save}>{busy === 'save' ? t('conn.saving') : t('conn.save')}</button>
					</div>
				{/if}
				<div class="row end">
					{#if confirm_disconnect}
						<button class="btn" onclick={() => (confirm_disconnect = false)}>{t('settings.cancel')}</button>
						<button class="btn danger" disabled={!!busy} onclick={disconnect}>{t('conn.disconnect')}</button>
					{:else}
						<button class="btn" disabled={!!busy} onclick={() => (confirm_disconnect = true)}>{t('conn.disconnect')}</button>
					{/if}
				</div>
			{/if}
		</div>
	{/if}
	{#if error}<p class="err">{error}</p>{/if}

	<!-- reaching this device from another network, without a ZeroDesk relay -->
	<TailscaleCard />
	<PortForwardCard />
	<CloudflareTunnelCard />
</div>

<style>
	/* cards, rows, buttons and fields come from settings.css */
	.row.end {
		justify-content: flex-end;
		gap: 8px;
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

	.popup {
		min-width: 0;
		max-width: 60%;

		select {
			max-width: 100%;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	.err-text {
		color: var(--zd-red);
		min-width: 0;
		overflow-wrap: anywhere;
	}

	.link-btn {
		display: inline-flex;
		align-items: center;
		text-decoration: none;
	}
</style>
