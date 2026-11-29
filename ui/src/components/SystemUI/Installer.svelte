<script lang="ts">
	import { t } from '🍎/state/i18n.svelte.ts';
	import { close_installer, installer } from '🍎/state/installer.svelte.ts';
	import FileGlyph from '../apps/Finder/FileGlyph.svelte';
	import InstallerDrop from './InstallerDrop.svelte';
	import InstallerPanel from './InstallerPanel.svelte';
	import { InstallerFlow } from './installer_flow.svelte.ts';

	// A .deb opens like a disk image on a Mac (support.apple.com/guide/mac-help/mh35835):
	// "Opening…" while it is copied over and read, then a plain window with
	// the app and an Applications alias side by side. Dragging the app onto
	// Applications installs it: the authorization panel, then Finder's copy
	// progress. A package already installed asks before replacing it, like
	// Finder does for an item that already exists.
	// This file is the window; installer_flow.svelte.ts the steps, InstallerDrop
	// the app and Applications, InstallerPanel the progress and alert panels.

	const flow = new InstallerFlow();

	// window position (the title bar drags it)
	let pos = $state({ x: 0, y: 0 });
	let move: { x: number; y: number } | null = null;

	$effect(() => {
		if (installer.open) {
			pos = { x: 0, y: 0 };
			flow.open();
		}
	});

	function key(e: KeyboardEvent) {
		if (!installer.open) return;
		if (e.key === 'Escape' && (flow.phase === 'ready' || flow.phase === 'error')) close_installer();
	}
</script>

<svelte:window
	onkeydown={key}
	onpointermove={(e) => move && (pos = { x: pos.x + e.movementX, y: pos.y + e.movementY })}
	onpointerup={() => (move = null)}
/>

{#if installer.open}
	<div class="layer">
		<section class="window" style:translate="{pos.x}px {pos.y}px" role="dialog" aria-label={flow.title}>
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<header onpointerdown={(e) => e.button === 0 && (move = { x: e.clientX, y: e.clientY })}>
				<div class="lights">
					<button class="close" aria-label={t('installer.stop')} disabled={flow.phase === 'installing' || flow.phase === 'restarting'} onclick={close_installer}></button>
					<span></span>
					<span></span>
				</div>
				<h2><FileGlyph name="x.deb" dir={false} size={15} /><span>{flow.title}</span></h2>
			</header>

			<InstallerDrop {flow} />
			<InstallerPanel {flow} />
		</section>
	</div>
{/if}

<style>
	.layer {
		position: fixed;
		inset: 0;
		z-index: 9400;
		display: grid;
		place-items: center;
		padding: 16px;
		pointer-events: none;
	}

	.window {
		position: relative;
		width: min(560px, 100%);
		border-radius: var(--zd-radius-window, 24px);
		background: var(--zd-window-bg);
		box-shadow:
			0 0 0 0.5px var(--zd-hairline-strong),
			0 22px 70px hsla(0, 0%, 0%, 0.3);
		pointer-events: auto;
		animation: open 240ms var(--zd-spring);
		overflow: hidden;
	}

	header {
		position: relative;
		display: flex;
		align-items: center;
		height: 40px;
		padding: 0 16px;
		cursor: default;
		user-select: none;
		touch-action: none;
	}

	.lights {
		display: flex;
		gap: 8px;

		button,
		span {
			width: 12px;
			height: 12px;
			border-radius: 50%;
			background: var(--zd-hover);
			box-shadow: inset 0 0 0 0.5px var(--zd-hairline-strong);
		}

		.close {
			background: #ff5f57;
			box-shadow: inset 0 0 0 0.5px hsla(0, 0%, 0%, 0.15);

			&:disabled {
				background: var(--zd-hover);
				box-shadow: inset 0 0 0 0.5px var(--zd-hairline-strong);
			}
		}
	}

	h2 {
		position: absolute;
		left: 50%;
		translate: -50% 0;
		display: flex;
		align-items: center;
		gap: 6px;
		max-width: calc(100% - 140px);
		margin: 0;
		font-size: 13px;
		font-weight: 700;

		span {
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	@keyframes open {
		from {
			opacity: 0;
			scale: 0.96;
		}
	}
</style>
