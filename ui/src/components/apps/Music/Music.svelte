<script lang="ts">
	import { onDestroy, tick } from 'svelte';
	import { apps } from '🍎/state/apps.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import MusicGlyph from './MusicGlyph.svelte';
	import MusicSidebar from './MusicSidebar.svelte';
	import SongList from './SongList.svelte';
	import PlayerBar from './PlayerBar.svelte';
	import { MusicState } from './music_state.svelte.ts';

	// Layout follows Music on macOS 26/27 (docs/macos-reference.md): a floating
	// sidebar, a large title over the song table, and the player as a floating
	// glass capsule at the bottom of the content. Library and playback state
	// live in music_state.svelte.ts.

	const m = new MusicState();
	let drag_over = $state(false);
	let list_el = $state<HTMLElement>();
	let search_el = $state<HTMLInputElement>();

	async function on_key(e: KeyboardEvent) {
		if ((e.target as HTMLElement).closest('input')) return;
		const shown = m.shown;
		const i = shown.findIndex((x) => x.path === m.selected);
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			const n = shown[Math.max(0, Math.min(shown.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))];
			if (n) {
				m.selected = n.path;
				await tick();
				list_el?.querySelector('.row.selected')?.scrollIntoView({ block: 'nearest' });
			}
		} else if (e.key === ' ') {
			e.preventDefault();
			m.toggle();
		} else if (e.key === 'Enter' && i >= 0) {
			m.play(shown[i]);
		} else if ((e.key === 'Backspace' || e.key === 'Delete') && e.metaKey && i >= 0) {
			m.move_to_trash(shown[i]);
		} else if (e.key === 'ArrowRight' && e.metaKey) {
			m.step(1);
		} else if (e.key === 'ArrowLeft' && e.metaKey) {
			m.step(-1);
		} else if (e.key === 'f' && e.metaKey) {
			e.preventDefault();
			search_el?.focus();
		}
	}

	function on_drop(e: DragEvent) {
		e.preventDefault();
		drag_over = false;
		m.add([...(e.dataTransfer?.files ?? [])]);
	}

	// pick up files added elsewhere (Finder, the Zero) when the window comes back to front
	$effect(() => {
		if (apps.active === 'music') m.load();
	});
	onDestroy(() => m.destroy());

	const title = $derived(m.view === 'recent' ? t('music.recent') : t('music.songs'));
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="music" tabindex="0" role="application" aria-label={t('app.music')} onkeydown={on_key}>
	<MusicSidebar {m} on_search={() => search_el?.focus()} />

	<section
		class="main"
		class:drag-over={drag_over}
		aria-label={title}
		ondragover={(e) => {
			if (!e.dataTransfer?.types.includes('Files')) return;
			e.preventDefault();
			drag_over = true;
		}}
		ondragleave={(e) => !(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node) && (drag_over = false)}
		ondrop={on_drop}
	>
		<header class="bar app-window-drag-handle">
			<button class="glass round" aria-label={t('music.add')} onclick={m.pick_files}><MusicGlyph name="plus" size={16} /></button>
			<label class="glass search">
				<MusicGlyph name="search" size={15} />
				<input bind:this={search_el} placeholder={t('music.search')} bind:value={m.query} spellcheck="false" />
			</label>
		</header>

		<SongList {m} {title} bind:list_el />

		<PlayerBar {m} />

		{#if m.upload_pct !== null}
			<div class="progress"><span style:width="{m.upload_pct}%"></span></div>
		{/if}
	</section>
</div>

<style>
	.music {
		--tint: #fa2d48;
		display: grid;
		grid-template-columns: 228px minmax(0, 1fr);
		height: 100%;
		min-height: 0;
		outline: none;
	}

	.main {
		position: relative;
		display: flex;
		flex-direction: column;
		min-width: 0;
		min-height: 0;

		&.drag-over::after {
			content: '';
			position: absolute;
			inset: var(--zd-titlebar) 12px 12px;
			border-radius: var(--zd-radius-sidebar);
			box-shadow: inset 0 0 0 2px var(--tint);
			pointer-events: none;
		}
	}

	.bar {
		position: absolute;
		top: 0;
		left: 0;
		right: 0;
		z-index: 2;
		height: var(--zd-titlebar);
		display: flex;
		align-items: center;
		justify-content: flex-end;
		gap: 12px;
		padding: 0 14px;
	}

	.glass {
		height: 36px;
		border-radius: 18px;
		background: var(--zd-glass);
		backdrop-filter: blur(24px) saturate(1.6);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 0 0 0.5px var(--zd-hairline),
			0 2px 8px hsla(0, 0%, 0%, 0.06);
		color: var(--zd-text-secondary);
	}

	.round {
		width: 36px;
		display: grid;
		place-items: center;
		color: var(--zd-text);
	}

	.search {
		display: flex;
		align-items: center;
		gap: 8px;
		width: min(280px, 46%);
		padding: 0 14px;

		input {
			flex: 1;
			min-width: 0;
			border: 0;
			outline: 0;
			background: none;
			font: inherit;
			font-size: 13px;
			color: var(--zd-text);
		}
	}

	.progress {
		position: absolute;
		left: 40px;
		right: 40px;
		bottom: 8px;
		height: 3px;
		border-radius: 2px;
		background: var(--zd-hairline-strong);

		span {
			display: block;
			height: 100%;
			border-radius: 2px;
			background: var(--tint);
			transition: width 120ms linear;
		}
	}

	@container (max-width: 640px) {
		.music {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
