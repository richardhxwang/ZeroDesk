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
	// connected interfaces (agent/system.go), link-local-only ones included; an
	// older agent sends only addrs
	type Iface = { name: string; wireless: boolean; addrs: string[]; link_local_only: boolean };
	const ifaces = $derived.by((): Iface[] => {
		const sys = session.sys as (typeof session.sys & { ifaces?: Iface[] }) | null | undefined;
		if (sys?.ifaces) return sys.ifaces;
		return (sys?.addrs ?? []).map((a) => ({ name: a.iface, wireless: /^wl/.test(a.iface), addrs: [a.addr], link_local_only: false }));
	});
	// no answer yet is not "not connected"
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
			{#each ifaces as i (i.name + i.addrs[0])}
				<div class="row">
					<Tile icon={i.wireless || /^wl/.test(i.name) ? 'wifi' : 'globe'} tint="#0a84ff" size={28} />
					<span class="grow"><b class="name">{i.name}</b><small class="ok">● {t('settings.connected')}</small></span>
					<span class="value">{i.addrs[0] ?? ''}</span>
				</div>
			{:else}
				<div class="row"><span class="grow muted">{known ? t('settings.not_connected') : ''}</span></div>
			{/each}
		</div>
	{/if}
</div>
