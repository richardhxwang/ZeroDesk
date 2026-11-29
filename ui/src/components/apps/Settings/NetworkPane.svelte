<script lang="ts">
	import { caps } from '🍎/state/capabilities.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { session } from '🍎/state/session.svelte.ts';
	import { sx } from './settings_state.svelte.ts';
	import Tile from './Tile.svelte';

	// Settings › Network. The CardputerZero reports its Wi-Fi and Ethernet
	// through NetworkManager; any other machine shows its interfaces and addresses.
	const wifi_dev = $derived(sx.s?.network?.find((d) => d.type === 'wifi'));
	const eth_dev = $derived(sx.s?.network?.find((d) => d.type === 'ethernet'));
	const addrs = $derived(session.sys?.addrs ?? []);
	const known = $derived(!!session.sys);
</script>

<div class="pane">
	{#if caps.platform === 'cp0'}
		<div class="card">
			<div class="row">
				<Tile icon="wifi" tint="#0a84ff" size={28} />
				<span class="grow"><b class="name">Wi-Fi</b><small class={wifi_dev?.state === 'connected' ? 'ok' : 'muted'}>● {wifi_dev?.state === 'connected' ? t('settings.connected') : t('settings.not_connected')}</small></span>
				<span class="value">{wifi_dev?.ip ?? ''}</span>
			</div>
			<div class="row">
				<Tile icon="globe" tint="#0a84ff" size={28} />
				<span class="grow"><b class="name">{t('settings.ethernet')}</b><small class={eth_dev?.state === 'connected' ? 'ok' : 'muted'}>● {eth_dev?.state === 'connected' ? t('settings.connected') : t('settings.not_connected')}</small></span>
				<span class="value">{eth_dev?.ip ?? ''}</span>
			</div>
		</div>
	{:else}
		<div class="card">
			{#each addrs as a (a.iface + a.addr)}
				<div class="row">
					<Tile icon={/^wl/.test(a.iface) ? 'wifi' : 'globe'} tint="#0a84ff" size={28} />
					<span class="grow"><b class="name">{a.iface}</b><small class="ok">● {t('settings.connected')}</small></span>
					<span class="value">{a.addr}</span>
				</div>
			{:else}
				<div class="row"><span class="grow muted">{known ? t('settings.not_connected') : ''}</span></div>
			{/each}
		</div>
	{/if}
</div>
