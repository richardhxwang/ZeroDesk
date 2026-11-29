<script lang="ts">
	import { format_bytes, format_date, t } from '🍎/state/i18n.svelte.ts';
	import FileGlyph from './FileGlyph.svelte';
	import type { FinderState } from './finder_state.svelte.ts';

	// A real folder: the column header, the rows, and the path bar under them.
	let { f }: { f: FinderState } = $props();
</script>

<div class="header-row">
	<span class="c-name">{t('finder.name')}</span>
	<span class="c-date">{t('finder.modified')}</span>
	<span class="c-size">{t('finder.size')}</span>
</div>

{#key f.path}
	<div class="list" class:loading={f.loading} style:--dir={f.direction}>
		{#each f.visible as e (e.path)}
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<div
				class="row"
				class:selected={f.selected === e.path}
				data-path={e.path}
				role="row"
				tabindex="-1"
				draggable={f.renaming !== e.path}
				onclick={() => (f.selected = e.path)}
				ondblclick={() => f.open(e)}
				oncontextmenu={(ev) => f.row_menu(ev, e)}
				ondragstart={(ev) => f.row_drag(ev, e)}
			>
				<span class="c-name">
					<FileGlyph name={e.name} dir={e.dir} />
					{#if f.renaming === e.path}
						<input
							class="rename"
							bind:value={f.rename_value}
							onkeydown={(ev) => {
								ev.stopPropagation();
								if (ev.key === 'Enter') f.commit_rename();
								if (ev.key === 'Escape') f.renaming = null;
							}}
							onblur={f.commit_rename}
						/>
					{:else}
						<span class="name">{e.name}</span>
					{/if}
				</span>
				<span class="c-date">{format_date(e.modified)}</span>
				<span class="c-size">{e.dir ? '—' : format_bytes(e.size)}</span>
			</div>
		{:else}
			{#if !f.loading}
				<p class="empty">{f.error || t('finder.empty')}</p>
			{/if}
		{/each}
	</div>
{/key}

<footer class="pathbar">
	{#each f.crumbs as c, i}
		{#if i > 0}<span class="sep">›</span>{/if}
		<button onclick={() => f.go(c)}>{c === '/' ? '/' : c.split('/').pop()}</button>
	{/each}
</footer>

<style>
	.header-row,
	.row {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 170px 84px;
		align-items: center;
		gap: 12px;
		padding: 0 16px;
	}

	/* narrow window: only the name column (Finder.svelte sets .narrow) */
	:global(.finder.narrow) {
		.c-date,
		.c-size {
			display: none;
		}

		.header-row,
		.row {
			grid-template-columns: minmax(0, 1fr);
		}
	}

	.header-row {
		height: 28px;
		flex: none;
		font-size: 11px;
		font-weight: 500;
		color: var(--zd-text-secondary);
		box-shadow: 0 0.5px 0 var(--zd-hairline);
	}

	.list {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		padding: 4px 8px 8px;
		animation: list-in 300ms var(--zd-ease-out);
		transition: opacity 200ms ease;

		&.loading {
			opacity: 0.5;
		}
	}

	.row {
		height: 30px;
		padding: 0 8px;
		border-radius: var(--zd-radius-control);
		font-size: 13px;
		transition: background-color 80ms ease;

		&:nth-child(even) {
			background: hsla(0, 0%, 50%, 0.035);
		}

		&.selected {
			background: var(--system-color-primary);
			color: var(--system-color-primary-contrast);

			.c-date,
			.c-size {
				color: inherit;
				opacity: 0.75;
			}
		}
	}

	.c-name {
		display: flex;
		align-items: center;
		gap: 10px;
		min-width: 0;
	}

	.name {
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.c-date,
	.c-size {
		color: var(--zd-text-secondary);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.c-size {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}

	.rename {
		flex: 1;
		min-width: 0;
		height: 22px;
		padding: 0 6px;
		border: 0;
		border-radius: 4px;
		background: var(--zd-window-bg);
		color: var(--zd-text);
		box-shadow: 0 0 0 2px hsla(var(--system-color-primary-hsl), 0.35);
	}

	.empty {
		padding: 60px 0;
		text-align: center;
		color: var(--zd-text-tertiary);
	}

	.pathbar {
		flex: none;
		display: flex;
		align-items: center;
		gap: 2px;
		height: 28px;
		padding: 0 12px;
		font-size: 11px;
		color: var(--zd-text-secondary);
		box-shadow: 0 -0.5px 0 var(--zd-hairline);
		overflow: hidden;
		white-space: nowrap;

		button {
			padding: 2px 5px;
			border-radius: 4px;

			&:hover {
				background: var(--zd-hover);
				color: var(--zd-text);
			}
		}

		.sep {
			color: var(--zd-text-tertiary);
		}
	}

	@keyframes list-in {
		from {
			opacity: 0;
			transform: translateX(calc(var(--dir) * 12px));
		}
	}
</style>
