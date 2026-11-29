<script module lang="ts">
	/** A device whose store this window can show: '' is this one. */
	export type StoreDevice = { id: string; name: string; platform: 'cp0' | 'generic'; online: boolean };
</script>

<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';

	// Which device's store the window shows: every device on this desktop,
	// this one first, as a sidebar section, or in a narrow window as a row of
	// buttons over the page.
	let { devices, device, onpick, row = false }: { devices: StoreDevice[]; device: string; onpick: (id: string) => void; row?: boolean } = $props();

	const icon = (d: StoreDevice) => (d.platform === 'cp0' ? 'device_phone_landscape' : 'desktopcomputer');
</script>

{#if row}
	<div class="row">
		{#each devices as d (d.id)}
			<button class="chip" class:on={d.id === device} disabled={!d.online} title={d.online ? d.name : t('devices.offline', { name: d.name })} onclick={() => onpick(d.id)}>
				<i class="f7-icons">{icon(d)}</i><span>{d.name}</span>
			</button>
		{/each}
	</div>
{:else}
	<p class="section">{t('store.devices')}</p>
	<nav class="list">
		{#each devices as d (d.id)}
			<button class="item" class:active={d.id === device} disabled={!d.online} title={d.online ? undefined : t('devices.offline', { name: d.name })} onclick={() => onpick(d.id)}>
				<i class="f7-icons">{icon(d)}</i><span>{d.name}</span>
			</button>
		{/each}
	</nav>
{/if}

<style>
	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	.section {
		margin: 0 8px 4px;
		font-size: 11px;
		font-weight: 600;
		color: var(--zd-text-tertiary);
	}

	.list {
		display: flex;
		flex-direction: column;
		gap: 1px;
		margin-bottom: 14px;
	}

	/* the same rows as the sidebar's pages (StoreSidebar.svelte) */
	.item {
		display: flex;
		align-items: center;
		justify-content: flex-start;
		gap: 9px;
		height: 30px;
		min-width: 0;
		padding: 0 8px;
		border-radius: 8px;
		font-size: 13px;
		color: var(--zd-text);

		i {
			flex: none;
			width: 18px;
			font-size: 16px;
			color: var(--zd-text-secondary);
			text-align: center;
		}

		span {
			min-width: 0;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}

		&.active {
			background: var(--zd-selected);
			font-weight: 600;
		}

		&:disabled {
			opacity: 0.45;
		}
	}

	.row {
		display: flex;
		gap: 6px;
		min-width: 0;
		overflow-x: auto;
		scrollbar-width: none;
	}

	/* whole names; more devices than fit scroll sideways */
	.chip {
		flex: none;
		display: flex;
		align-items: center;
		gap: 6px;
		min-width: 0;
		max-width: 160px;
		height: 26px;
		padding: 0 12px;
		border-radius: 13px;
		font-size: 12px;
		font-weight: 500;
		color: var(--zd-text-secondary);
		background: var(--zd-hover);

		i {
			flex: none;
			font-size: 14px;
		}

		span {
			min-width: 0;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}

		&.on {
			color: var(--zd-text);
			background: var(--zd-selected);
			font-weight: 600;
		}

		&:disabled {
			opacity: 0.45;
		}
	}
</style>
