<script lang="ts">
	import { onMount } from 'svelte';
	import { portmap, type PMStatus } from '🍎/state/connectors.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import Toggle from './Toggle.svelte';

	// Settings › Connectors › Port forwarding (agent/portmap.go): with this
	// switch on, the device asks the router (UPnP or NAT-PMP) to forward its
	// port, and removes the forwarding when it goes off.

	let st = $state<PMStatus | null>(null);
	let busy = $state(false);
	let error = $state('');

	async function refresh() {
		try {
			st = await portmap.status();
		} catch (e) {
			error = (e as Error).message;
		}
	}

	onMount(() => {
		refresh();
		const id = setInterval(() => {
			if (st?.enabled) refresh();
		}, 3000);
		return () => clearInterval(id);
	});

	async function toggle(on: boolean) {
		busy = true;
		error = '';
		try {
			st = await portmap.set(on);
		} catch (e) {
			error = (e as Error).message;
		} finally {
			busy = false;
		}
	}

	const method = (m?: string) => (m === 'upnp' ? 'UPnP' : m === 'natpmp' ? 'NAT-PMP' : '');
	const manual = $derived(st ? t('conn.pm_manual_steps', { port: st.port, ip: st.lan_address || '—' }) : '');
</script>

<h2>{t('conn.pm_title')}</h2>
{#if !st}
	<div class="card skeleton" aria-busy="true"><div class="row"></div></div>
{:else}
	<div class="card">
		<div class="row">
			<span class="grow">{t('conn.pm_switch')}</span>
			<Toggle on={st.enabled} label={t('conn.pm_switch')} disabled={busy} onchange={toggle} />
		</div>
		{#if st.enabled}
			<div class="row">
				<span class="grow">{t('conn.pm_router')}</span>
				<span class="value wrap">
					{#if st.status === 'working'}{t('conn.pm_searching')}{:else if st.status === 'no_router'}{t('conn.pm_no_router')}{:else}{method(st.method)}{/if}
				</span>
			</div>
			{#if st.status === 'mapped'}
				<div class="row">
					<span class="grow">{t('conn.pm_external')}</span>
					<span class="value wrap">{st.external}:{st.external_port}</span>
				</div>
				<div class="row">
					<span class="grow">{t('conn.pm_reachability')}</span>
					<span class="value" class:ok={st.reachable === true} class:bad={st.reachable === false}>
						{st.reachable === true ? t('conn.pm_reachable') : st.reachable === false ? t('conn.pm_unreachable') : t('conn.pm_unchecked')}
					</span>
				</div>
			{:else if st.status === 'cgnat'}
				<div class="row">
					<span class="grow">{t('conn.pm_external')}</span>
					<span class="value wrap">{st.external}</span>
				</div>
			{/if}
		{/if}
	</div>
	{#if st.enabled && st.status === 'cgnat'}
		<p class="note">{t('conn.pm_cgnat')}</p>
	{:else if st.enabled && (st.status === 'no_router' || st.status === 'failed')}
		<p class="note">{t('conn.pm_note', { reason: st.status === 'no_router' ? t('conn.pm_no_upnp') : st.error === 'pm_no_external' ? t('conn.pm_no_external') : t('conn.pm_refused'), steps: manual })}</p>
	{:else if st.enabled && st.status === 'mapped' && st.reachable === false}
		<p class="note">{t('conn.pm_unreachable_note', { port: st.external_port ?? st.port })}</p>
	{/if}
{/if}
{#if error}<p class="err">{error}</p>{/if}

<style>
	/* long names wrap instead of being cut off */
	.wrap {
		min-width: 0;
		overflow-wrap: anywhere;
	}

	.row .value.bad {
		color: var(--zd-red);
	}

	.note {
		margin: -4px 4px 0;
		font-size: 12px;
		line-height: 1.45;
		color: var(--zd-text-secondary);
	}
</style>
