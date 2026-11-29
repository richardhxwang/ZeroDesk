<script lang="ts">
	import { ICONS, type Zone } from './screen_input.ts';

	// What a tap on the launcher's home screen would open or move to, shown
	// while the mouse is over it. Drawn inside ScreenView's .screen, which
	// positions these boxes.
	const { hover_zone }: { hover_zone: Zone } = $props();
</script>

{#each Object.entries(ICONS) as [z, [x0, y0, x1, y1]] (z)}
	<span
		class="hint-box"
		class:on={hover_zone === z}
		style:left="{(x0 / 320) * 100}%"
		style:top="{(y0 / 170) * 100}%"
		style:width="{((x1 - x0) / 320) * 100}%"
		style:height="{((y1 - y0) / 170) * 100}%"
		aria-hidden="true"
	></span>
{/each}
<span class="hint left" class:on={hover_zone === 'prev'} aria-hidden="true">
	<svg viewBox="0 0 12 20"><path d="M9 3 3 10l6 7" /></svg>
</span>
<span class="hint right" class:on={hover_zone === 'next'} aria-hidden="true">
	<svg viewBox="0 0 12 20"><path d="M3 3l6 7-6 7" /></svg>
</span>

<style>
	.hint-box {
		position: absolute;
		border-radius: 10%;
		background: hsla(0, 0%, 100%, 0.1);
		box-shadow: inset 0 0 0 1.5px hsla(0, 0%, 100%, 0.35);
		opacity: 0;
		transition: opacity 140ms ease;
		pointer-events: none;

		&.on {
			opacity: 1;
		}
	}

	.hint {
		position: absolute;
		top: 50%;
		display: grid;
		place-items: center;
		width: 28px;
		height: 28px;
		margin-top: -14px;
		border-radius: 50%;
		background: hsla(0, 0%, 100%, 0.16);
		backdrop-filter: blur(8px);
		opacity: 0;
		transition: opacity 140ms ease;
		pointer-events: none;

		&.left {
			left: 0;
		}

		&.right {
			right: 0;
		}

		&.on {
			opacity: 1;
		}

		svg {
			width: 9px;
			height: 15px;
			fill: none;
			stroke: #fff;
			stroke-width: 2.4;
			stroke-linecap: round;
			stroke-linejoin: round;
		}
	}
</style>
