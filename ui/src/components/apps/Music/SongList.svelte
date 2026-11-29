<script lang="ts">
	import { EMBED, devpath } from '🍎/lib/base.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { fmt_time } from './library.ts';
	import MusicGlyph from './MusicGlyph.svelte';
	import type { MusicState } from './music_state.svelte.ts';

	// The large title over the song table; scrolls under the floating bar and player.
	let { m, title, list_el = $bindable() }: { m: MusicState; title: string; list_el?: HTMLElement } = $props();
</script>

<div class="scroll" bind:this={list_el}>
	<h1>{title}</h1>
	{#if m.shown.length}
		<div class="header-row">
			<span>{t('music.title')}</span>
			<span>{t('music.kind')}</span>
			<span class="r">{t('music.time')}</span>
		</div>
		{#each m.shown as track (track.path)}
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<div
				class="row"
				class:selected={m.selected === track.path}
				class:now={m.current?.path === track.path}
				role="row"
				tabindex="-1"
				draggable="true"
				ondragstart={(e) => {
					// a link to the song works only from this device's own page: in a window on
					// another desktop it would carry that window's capability to wherever it is dropped
					if (!EMBED) e.dataTransfer?.setData('text/uri-list', location.origin + devpath(`/api/fs/get?path=${encodeURIComponent(track.path)}&download=1`));
				}}
				onclick={() => (m.selected = track.path)}
				ondblclick={() => m.play(track)}
			>
				<span class="c-title">
					<span class="eq" aria-hidden="true">
						{#if m.current?.path === track.path}
							<span class:on={m.playing}></span><span class:on={m.playing}></span><span class:on={m.playing}></span>
						{/if}
					</span>
					<span class="name">{track.title}</span>
				</span>
				<span class="c-sub">{track.ext.toUpperCase()}</span>
				<span class="c-sub r tnum">{track.duration ? fmt_time(track.duration) : ''}</span>
			</div>
		{/each}
	{:else if !m.loading}
		<div class="empty">
			<span class="empty-glyph"><MusicGlyph name={m.query ? 'search' : 'note'} size={88} /></span>
			<p>{m.query ? t('music.no_results') : t('music.empty')}</p>
		</div>
	{/if}
</div>

<style>
	.scroll {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		scrollbar-width: none;
		/* content scrolls under the floating bar and the player */
		padding: calc(var(--zd-titlebar) + 4px) 20px 96px;
	}

	h1 {
		margin: 0 4px 14px;
		font-size: 26px;
		font-weight: 700;
		letter-spacing: -0.3px;
	}

	.header-row,
	.row {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 72px 64px;
		align-items: center;
		gap: 12px;
		padding: 0 12px;
	}

	.header-row {
		height: 26px;
		font-size: 11px;
		font-weight: 500;
		color: var(--zd-text-secondary);
		box-shadow: 0 0.5px 0 var(--zd-hairline);
		margin-bottom: 2px;
	}

	.r {
		text-align: right;
	}

	.row {
		height: 32px;
		border-radius: 8px;
		font-size: 13px;
		cursor: default;

		&:nth-child(even of .row) {
			background: hsla(0, 0%, 50%, 0.045);
		}

		&.now .name {
			color: var(--tint);
			font-weight: 600;
		}

		&.selected {
			background: var(--zd-selected);
		}
	}

	.c-title {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
	}

	.eq {
		width: 14px;
		height: 12px;
		flex: none;
		display: flex;
		align-items: flex-end;
		gap: 2px;
		color: var(--tint);

		span {
			width: 3px;
			height: 4px;
			border-radius: 1px;
			background: currentColor;

			&.on {
				animation: eq 0.9s ease-in-out infinite alternate;
			}

			&:nth-child(2).on {
				animation-delay: -0.3s;
			}

			&:nth-child(3).on {
				animation-delay: -0.6s;
			}
		}
	}

	@keyframes eq {
		to {
			height: 12px;
		}
	}

	.name {
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.c-sub {
		color: var(--zd-text-secondary);
		white-space: nowrap;
	}

	.tnum {
		font-variant-numeric: tabular-nums;
	}

	.empty {
		height: calc(100% - 60px);
		min-height: 220px;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 18px;
		color: var(--zd-text-tertiary);

		p {
			font-size: 26px;
			font-weight: 700;
			color: var(--zd-text-secondary);
		}
	}

	@container (max-width: 640px) {
		.header-row span:nth-child(2),
		.row .c-sub:nth-child(2) {
			visibility: hidden;
		}
	}
</style>
