<script lang="ts">
	import { format_bytes, t } from '🍎/state/i18n.svelte.ts';
	import { installer } from '🍎/state/installer.svelte.ts';
	import FileGlyph from '../apps/Finder/FileGlyph.svelte';
	import AppIcon from '../SVG/AppIcon.svelte';
	import type { InstallerFlow } from './installer_flow.svelte.ts';

	// The disk-image window's content: the app and an Applications alias side
	// by side. Dragging the app onto Applications installs it.
	let { flow }: { flow: InstallerFlow } = $props();

	// dragging the app icon
	let drag = $state<{ x: number; y: number; dx: number; dy: number } | null>(null);
	let over_apps = $state(false);
	let returning = $state(false);
	let app_el = $state<HTMLElement>();
	let apps_el = $state<HTMLElement>();

	// --- dragging the app onto Applications ---------------------------------

	function hit(el: HTMLElement | undefined, x: number, y: number) {
		if (!el) return false;
		const r = el.getBoundingClientRect();
		return x >= r.left - 8 && x <= r.right + 8 && y >= r.top - 8 && y <= r.bottom + 8;
	}

	function drag_start(e: PointerEvent) {
		if (flow.phase !== 'ready' || flow.authorizing || e.button !== 0) return;
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		drag = { x: e.clientX, y: e.clientY, dx: 0, dy: 0 };
		returning = false;
	}

	function drag_move(e: PointerEvent) {
		if (!drag) return;
		drag = { ...drag, dx: e.clientX - drag.x, dy: e.clientY - drag.y };
		over_apps = hit(apps_el, e.clientX, e.clientY);
	}

	function drag_end(e: PointerEvent) {
		if (!drag) return;
		const moved = Math.hypot(drag.dx, drag.dy) > 4;
		const on_apps = over_apps;
		over_apps = false;
		if (moved && on_apps) {
			drag = null;
			flow.dropped_on_apps();
			return;
		}
		// not dropped on Applications: slide back, like Finder
		returning = true;
		drag = drag && { ...drag, dx: 0, dy: 0 };
		setTimeout(() => ((drag = null), (returning = false)), 260);
	}
</script>

<div class="content" class:dim={flow.phase !== 'ready'}>
	{#if flow.phase !== 'opening'}
		<div class="item">
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div
				bind:this={app_el}
				class="drag"
				class:dragging={!!drag && !returning}
				class:returning
				style:translate={drag ? `${drag.dx}px ${drag.dy}px` : null}
				onpointerdown={drag_start}
				onpointermove={drag_move}
				onpointerup={drag_end}
				onpointercancel={drag_end}
			>
				{#if flow.info?.has_icon}
					<img src={flow.icon_src} alt="" width="96" height="96" draggable="false" />
				{:else}
					<FileGlyph name={flow.file_name} dir={false} size={96} />
				{/if}
			</div>
			<span class="label">{flow.title}</span>
			{#if flow.info}<span class="sub">{t('installer.version', { v: flow.info.version })}{flow.info.size_kb ? ` · ${format_bytes(flow.info.size_kb * 1024)}` : ''}</span>{/if}
			<!-- where the package came from: a local file is not from the App Store -->
			<span class="sub source" title={installer.file ? flow.file_name : flow.path}>{installer.file ? t('installer.from_computer', { name: flow.file_name }) : t('installer.from_device', { path: flow.path.replace(/^\/home\/[^/]+/, '~') })}</span>
		</div>

		<svg class="arrow" viewBox="0 0 64 16" width="64" height="16" aria-hidden="true">
			<path d="M2 8h56m-8-6 8 6-8 6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
		</svg>

		<div class="item">
			<div bind:this={apps_el} class="target" class:over={over_apps}>
				<AppIcon id="launchpad" size={96} />
				<span class="alias" aria-hidden="true">
					<svg viewBox="0 0 12 12" width="12" height="12"><path d="M3.5 8.5 8 4m0 0H4.6M8 4v3.4" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" /></svg>
				</span>
			</div>
			<span class="label">{t('installer.applications')}</span>
			<span class="sub">&nbsp;</span>
		</div>
	{/if}
</div>

<style>
	.content {
		display: flex;
		align-items: flex-start;
		justify-content: center;
		gap: 36px;
		min-height: 220px;
		padding: 32px 32px 40px;
		transition: opacity 200ms ease;

		&.dim {
			opacity: 0.45;
		}
	}

	.item {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		width: 150px;
	}

	.drag,
	.target {
		display: grid;
		place-items: center;
		width: 112px;
		height: 112px;
		border-radius: 22px;
	}

	.drag {
		cursor: grab;
		touch-action: none;
		position: relative;
		z-index: 2;

		img {
			width: 96px;
			height: 96px;
			border-radius: 21px;
			pointer-events: none;
		}

		&.dragging {
			cursor: grabbing;
			opacity: 0.85;
			scale: 1.04;
		}

		&.returning {
			transition: translate 240ms var(--zd-spring);
		}
	}

	.target {
		position: relative;
		transition:
			background 120ms ease,
			scale 200ms var(--zd-spring);

		&.over {
			background: var(--zd-selection, var(--zd-hover));
			scale: 1.06;
		}
	}

	.alias {
		position: absolute;
		left: 10px;
		bottom: 10px;
		display: grid;
		place-items: center;
		width: 18px;
		height: 18px;
		border-radius: 5px;
		color: #1d1d1f;
		background: #fff;
		box-shadow: 0 0 0 0.5px hsla(0, 0%, 0%, 0.25);
	}

	.arrow {
		margin-top: 48px;
		color: var(--zd-text-tertiary);
	}

	.label {
		max-width: 100%;
		font-size: 13px;
		font-weight: 500;
		text-align: center;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.sub {
		font-size: 11px;
		color: var(--zd-text-secondary);
		white-space: nowrap;
	}

	.source {
		max-width: 200px;
		overflow: hidden;
		text-overflow: ellipsis;
	}
</style>
