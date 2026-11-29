<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { locale_of, preferences } from '🍎/state/preferences.svelte.ts';
	import { fmt_time, type Track } from '../Music/library.ts';

	// The recordings list on the left: 56 pt rows (rename in place), the red
	// record button floating at the bottom.

	let {
		shown,
		selected,
		renaming = $bindable(),
		rename_value = $bindable(),
		onselect,
		onrename,
		oncommit,
		onrecord,
	}: {
		shown: Track[];
		selected: string | null;
		renaming: string | null;
		rename_value: string;
		onselect: (it: Track) => void;
		onrename: (it: Track) => void;
		oncommit: () => void;
		onrecord: () => void;
	} = $props();

	let list_el = $state<HTMLElement>();
	const day_fmt = $derived(new Intl.DateTimeFormat(locale_of(preferences.lang), { month: 'short', day: 'numeric' }));

	/** the rename field just appeared: select its text */
	export function select_rename() {
		list_el?.querySelector<HTMLInputElement>('input.rename')?.select();
	}
</script>

<aside class="list-col">
	<header class="list-head app-window-drag-handle">
		<span class="head-title">{t('rec.all')}</span>
	</header>
	<div class="list" bind:this={list_el}>
		{#each shown as it (it.path)}
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<div class="row" class:selected={selected === it.path} role="option" aria-selected={selected === it.path} tabindex="-1" onclick={() => onselect(it)}>
				{#if renaming === it.path}
					<input
						class="rename"
						bind:value={rename_value}
						onblur={oncommit}
						onkeydown={(e) => {
							if (e.key === 'Enter') (e.currentTarget as HTMLInputElement).blur();
							if (e.key === 'Escape') renaming = null;
						}}
					/>
				{:else}
					<!-- svelte-ignore a11y_no_static_element_interactions -->
					<span class="title" ondblclick={() => onrename(it)}>{it.title}</span>
				{/if}
				<span class="meta">
					<span>{day_fmt.format(it.modified)}</span>
					<span class="tnum">{it.duration ? fmt_time(it.duration) : ''}</span>
				</span>
			</div>
		{/each}
		{#if !shown.length}
			<p class="empty">{t('rec.empty')}</p>
		{/if}
	</div>
	<div class="rec-fade">
		<button class="rec" aria-label={t('rec.record')} onclick={onrecord}></button>
	</div>
</aside>

<style>
	.list-col {
		position: relative;
		display: flex;
		flex-direction: column;
		min-height: 0;
		box-shadow: inset -0.5px 0 0 var(--zd-hairline-strong);
	}

	.list-head {
		flex: none;
		height: var(--zd-titlebar);
		display: flex;
		align-items: center;
		padding-left: 92px;
	}

	.head-title {
		font-size: 15px;
		font-weight: 600;
	}

	.list {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		scrollbar-width: none;
		padding: 2px 10px 90px;
	}

	.row {
		position: relative;
		height: 56px;
		display: flex;
		flex-direction: column;
		justify-content: center;
		gap: 3px;
		padding: 0 10px;
		border-radius: 10px;
		cursor: default;

		/* hairline separators, hidden next to the selection */
		& + .row::before {
			content: '';
			position: absolute;
			top: 0;
			left: 10px;
			right: 10px;
			height: 0.5px;
			background: var(--zd-hairline-strong);
		}

		&.selected::before,
		&.selected + .row::before {
			display: none;
		}

		&.selected {
			background: var(--zd-selected);
		}
	}

	.title {
		font-size: 13px;
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.rename {
		font: inherit;
		font-size: 13px;
		font-weight: 600;
		padding: 1px 4px;
		margin: -2px -5px;
		border: 0;
		border-radius: 4px;
		outline: 3px solid color-mix(in srgb, var(--system-color-primary) 45%, transparent);
		background: var(--zd-control-bg);
		color: var(--zd-text);
	}

	.meta {
		display: flex;
		justify-content: space-between;
		gap: 12px;
		font-size: 11px;
		color: var(--zd-text-secondary);
	}

	.tnum {
		font-variant-numeric: tabular-nums;
	}

	.empty {
		margin: 40px 0;
		text-align: center;
		font-size: 13px;
		color: var(--zd-text-tertiary);
	}

	.rec-fade {
		position: absolute;
		left: 0;
		right: 0.5px;
		bottom: 0;
		height: 96px;
		display: grid;
		place-items: center;
		padding-top: 16px;
		background: linear-gradient(to bottom, transparent, var(--zd-window-bg) 45%);
		pointer-events: none;
	}

	.rec {
		width: 40px;
		height: 40px;
		border-radius: 50%;
		background: var(--zd-red);
		box-shadow: 0 1px 4px hsla(0, 90%, 40%, 0.3);
		pointer-events: auto;
		transition: transform 160ms var(--zd-spring);

		&:active {
			transform: scale(0.9);
		}
	}

	/* a narrower window: the title moves to its own row under the traffic lights */
	@container (max-width: 620px) {
		.list-head {
			height: calc(var(--zd-titlebar) + 30px);
			padding-left: 14px;
			align-items: flex-end;
			padding-bottom: 6px;
		}
	}

	/* narrow window (Recorder.svelte): the list is an overlay over the memo */
	:global(.memos.narrow) .list-col {
		display: none;
		position: absolute;
		inset: 0;
		z-index: 6;
		background: var(--zd-window-bg);
	}

	:global(.memos.narrow.show-list) .list-col {
		display: flex;
	}

	:global(.memos.narrow) .list-head {
		padding: 0 0 0 92px;
		align-items: center;
	}
</style>
