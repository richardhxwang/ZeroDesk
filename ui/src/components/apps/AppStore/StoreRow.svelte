<script lang="ts">
	import { format_date } from '🍎/state/i18n.svelte.ts';
	import type { StoreApp } from '🍎/state/appstore.svelte.ts';
	import GetButton from './GetButton.svelte';
	import StoreIcon from './StoreIcon.svelte';
	import { summary, title } from './catalog.ts';

	// One app in a list: icon, name and summary, Get button. The Updates page's
	// rows show the version change instead of the summary; without an app it is
	// the grey placeholder row shown while the catalogue loads.
	let { app: a, update = false, onshow }: { app?: StoreApp; update?: boolean; onshow?: (a: StoreApp) => void } = $props();
</script>

{#if !a}
	<div class="row ghost"><StoreIcon size={52} /><span class="text"><b></b><small></small></span></div>
{:else}
	<div class={update ? 'update' : 'row'} role="button" tabindex="0" onclick={() => onshow?.(a)} onkeydown={(e) => e.key === 'Enter' && onshow?.(a)}>
		<StoreIcon src={a.icon} size={52} />
		<span class="text">
			<b>{title(a)}</b>
			{#if update}
				<small>{a.installed} → {a.version} · {format_date(a.updated_at)}</small>
			{:else}
				<small>{summary(a)}</small>
			{/if}
		</span>
		<GetButton app={a} />
	</div>
{/if}

<style>
	.row,
	.update {
		display: flex;
		align-items: center;
		gap: 12px;
		min-width: 0;
		padding: 10px 0;
		border-bottom: 0.5px solid var(--zd-hairline);
		cursor: default;
	}

	.text {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;

		b {
			font-size: 13px;
			font-weight: 600;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}

		small {
			font-size: 12px;
			color: var(--zd-text-secondary);
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	/* the placeholder's icon is StoreIcon's empty tile, already var(--zd-hover) */
	.ghost {
		b,
		small {
			display: block;
			height: 10px;
			border-radius: 5px;
			background: var(--zd-hover);
		}

		b {
			width: 50%;
		}

		small {
			width: 80%;
		}
	}
</style>
