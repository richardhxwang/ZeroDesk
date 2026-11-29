<script lang="ts">
	import { onMount } from 'svelte';
	import { finder_nav, APPS_LOCATION, TRASH_LOCATION } from '🍎/state/finder_nav.svelte.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { session } from '🍎/state/session.svelte.ts';
	import AppsView from './AppsView.svelte';
	import TrashView from './TrashView.svelte';
	import QuickLook from './QuickLook.svelte';
	import FinderSidebar from './FinderSidebar.svelte';
	import FinderToolbar from './FinderToolbar.svelte';
	import FileList from './FileList.svelte';
	import DeleteSheet from './DeleteSheet.svelte';
	import { FinderState, is_virtual } from './finder_state.svelte.ts';

	// The window: sidebar, toolbar and the current location (a folder, the
	// Applications view or the Trash). Folder state and file operations live in
	// finder_state.svelte.ts.

	const HOME = session.home;
	const f = new FinderState(HOME);

	// narrow window: no sidebar and only the name column, like a narrow Finder window
	let finder_width = $state(800);
	const narrow = $derived(finder_width < 520);
	let drag_over = $state(false);
	let file_input = $state<HTMLInputElement>();

	let trash_view = $state<TrashView>();
	let trash_count = $state(0);
	let search = $state('');

	// The Dock's Trash icon (or anything else) can steer Finder.
	let last_nav = finder_nav.seq;
	$effect(() => {
		if (finder_nav.seq !== last_nav) {
			last_nav = finder_nav.seq;
			if (finder_nav.target) f.go(finder_nav.target);
		}
	});

	function on_external_trash() {
		if (f.path === TRASH_LOCATION) trash_view?.load();
		else if (!is_virtual(f.path)) f.load(f.path);
	}

	function on_drop(e: DragEvent) {
		e.preventDefault();
		drag_over = false;
		f.upload([...(e.dataTransfer?.files ?? [])]);
	}

	onMount(() => {
		f.load(finder_nav.target || HOME);
		last_nav = finder_nav.seq;
		window.addEventListener('zerodesk-trash-changed', on_external_trash);
		return () => window.removeEventListener('zerodesk-trash-changed', on_external_trash);
	});
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="finder" class:narrow tabindex="0" role="application" onkeydown={f.on_keydown} bind:clientWidth={finder_width}>
	<FinderSidebar {f} home={HOME} />

	<section
		class="main"
		class:drag-over={drag_over}
		role="region"
		ondragover={(e) => {
			if (is_virtual(f.path) || !e.dataTransfer?.types.includes('Files')) return;
			e.preventDefault();
			drag_over = true;
		}}
		ondragleave={(e) => !(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node) && (drag_over = false)}
		ondrop={on_drop}
	>
		<FinderToolbar {f} {narrow} {trash_count} bind:search on_empty_trash={() => trash_view?.ask_empty()} on_upload={() => file_input?.click()} />

		<input type="file" multiple hidden bind:this={file_input} onchange={(e) => f.upload([...((e.currentTarget as HTMLInputElement).files ?? [])])} />

		{#if f.path === APPS_LOCATION}
			<AppsView query={search} />
		{:else if f.path === TRASH_LOCATION}
			<TrashView bind:this={trash_view} bind:count={trash_count} />
		{:else}
			<FileList {f} />
		{/if}

		{#if drag_over}
			<div class="drop-hint"><span>{t('finder.drop')}</span></div>
		{/if}
		{#if f.upload_pct !== null}
			<div class="progress">
				<span>{t('finder.uploading', { p: f.upload_pct })}</span>
				<span class="bar"><span style:width="{f.upload_pct}%"></span></span>
			</div>
		{/if}
	</section>

	{#if f.confirm_delete}
		<DeleteSheet entry={f.confirm_delete} on_cancel={() => (f.confirm_delete = null)} on_delete={f.do_delete} />
	{/if}

	{#if f.preview}
		<QuickLook entry={f.preview} on_close={() => (f.preview = null)} on_download={() => f.preview && f.download(f.preview)} />
	{/if}

</div>

<style>
	.finder {
		position: relative;
		height: 100%;
		min-height: 0;
		display: grid;
		grid-template-columns: 188px 1fr;
		outline: none;

		/* the sidebar and the extra columns hide themselves (FinderSidebar, FileList) */
		&.narrow {
			grid-template-columns: minmax(0, 1fr);
		}
	}

	.main {
		position: relative;
		display: flex;
		flex-direction: column;
		min-width: 0;
		min-height: 0;
	}

	.drop-hint {
		position: absolute;
		inset: var(--zd-titlebar) 8px 8px;
		display: grid;
		place-items: center;
		border-radius: var(--zd-radius-panel);
		background: hsla(var(--system-color-primary-hsl), 0.05);
		box-shadow: inset 0 0 0 2px hsla(var(--system-color-primary-hsl), 0.3);
		pointer-events: none;
		animation: fade 160ms ease;

		span {
			padding: 6px 12px;
			border-radius: 8px;
			background: var(--zd-glass);
			backdrop-filter: blur(20px);
			font-weight: 500;
		}
	}

	.progress {
		position: absolute;
		right: 16px;
		bottom: 40px;
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 8px 12px;
		border-radius: var(--zd-radius-panel);
		background: var(--zd-glass);
		backdrop-filter: blur(30px);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 6px 20px hsla(0, 0%, 0%, 0.15);
		font-size: 12px;
		font-variant-numeric: tabular-nums;
		animation: rise 300ms var(--zd-spring);

		.bar {
			width: 120px;
			height: 4px;
			border-radius: 2px;
			background: var(--zd-hover);
			overflow: hidden;

			span {
				display: block;
				height: 100%;
				background: var(--system-color-primary);
				transition: width 200ms ease;
			}
		}
	}

	:global(.finder .btn),
	:global(.zd-btn) {
		height: 28px;
		border-radius: var(--zd-radius-control);
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);
		font-size: 13px;
		font-weight: 500;
		transition: transform 200ms var(--zd-spring);

		&:active {
			transform: scale(0.97);
		}
	}

	@keyframes fade {
		from {
			opacity: 0;
		}
	}

	@keyframes rise {
		from {
			opacity: 0;
			transform: translateY(8px);
		}
	}
</style>
