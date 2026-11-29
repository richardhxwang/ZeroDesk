<script lang="ts">
	import { type Section } from './zagent_settings.svelte.ts';

	// Zagent's sidebar, like System Settings: search, Chat, then the settings
	// sections (placeholders while they load).

	let {
		sections,
		error,
		pane,
		L,
		onpick,
	}: {
		sections: Section[] | null;
		error: string;
		pane: string;
		L: (en: string, zh: string) => string;
		onpick: (pane: string) => void;
	} = $props();

	const LOOK: Record<string, { icon: string; tint: string }> = {
		model: { icon: 'cube_box_fill', tint: '#ff9500' },
		voice: { icon: 'mic_fill', tint: '#ff2d55' },
		net: { icon: 'globe', tint: '#34c759' },
		perm: { icon: 'checkmark_shield_fill', tint: '#8e8e93' },
	};

	let query = $state('');
	const shown = $derived(
		(sections ?? []).filter((s) => !query.trim() || s.title.toLowerCase().includes(query.trim().toLowerCase()) ||
			s.rows.some((r) => r.label.toLowerCase().includes(query.trim().toLowerCase()))),
	);
</script>

{#snippet tile(icon: string, tint: string, size = 20)}
	<span class="tile" style:--tint={tint} style:--s="{size}px"><i class="f7-icons">{icon}</i></span>
{/snippet}

<aside class="sidebar">
	<div class="lights-band app-window-drag-handle"></div>
	<label class="search">
		<i class="f7-icons">search</i>
		<input bind:value={query} placeholder={L('Search', '搜索')} />
	</label>
	<nav class="panes">
		<button class="item" class:active={pane === 'chat'} onclick={() => onpick('chat')}>
			{@render tile('chat_bubble_2_fill', '#636366')}
			<span>{L('Chat', '对话')}</span>
		</button>
		{#if !sections && !error}
			{#each Array(4) as _, i (i)}
				<div class="item placeholder" aria-hidden="true"><span class="ph-tile"></span><span class="ph-bar" style:width="{[64, 52, 58, 46][i]}%"></span></div>
			{/each}
		{/if}
		{#if !sections && error}
			<button class="item" class:active={pane === 'settings'} onclick={() => onpick('settings')}>
				{@render tile('gear_alt_fill', '#8e8e93')}
				<span>{L('Settings', '设置')}</span>
			</button>
		{/if}
		{#each shown as s (s.id)}
			<button class="item" class:active={pane === s.id} onclick={() => onpick(s.id)}>
				{@render tile(LOOK[s.id]?.icon ?? 'gear_alt_fill', LOOK[s.id]?.tint ?? '#8e8e93')}
				<span>{s.title}</span>
			</button>
		{/each}
	</nav>
</aside>

<style>
	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	.sidebar {
		display: flex;
		flex-direction: column;
		gap: 2px;
		margin: var(--zd-sidebar-inset);
		margin-right: 0;
		padding: 0 10px 10px;
		border-radius: var(--zd-radius-sidebar);
		background: var(--zd-sidebar-bg);
		backdrop-filter: blur(30px) saturate(1.4);
		box-shadow: 0 0 0 0.5px var(--zd-hairline);
		min-height: 0;
		overflow-y: auto;
		scrollbar-width: none;
	}

	.lights-band {
		height: calc(var(--zd-titlebar) - var(--zd-sidebar-inset));
		flex: none;
	}

	.search {
		flex: none;
		display: flex;
		align-items: center;
		gap: 6px;
		height: 28px;
		padding: 0 10px;
		margin-bottom: 8px;
		border-radius: 14px;
		background: var(--zd-hover);
		color: var(--zd-text-tertiary);
		font-size: 13px;

		input {
			flex: 1;
			min-width: 0;
			border: 0;
			outline: 0;
			background: none;
			font: inherit;
			color: var(--zd-text);
		}
	}

	.panes {
		display: flex;
		flex-direction: column;
		gap: 1px;
	}

	.item.placeholder {
		pointer-events: none;

		.ph-tile,
		.ph-bar {
			background: var(--zd-hover);
			animation: ph-pulse 1.4s ease-in-out infinite;
		}

		.ph-tile {
			flex: none;
			width: 20px;
			height: 20px;
			border-radius: 5px;
		}

		.ph-bar {
			height: 9px;
			border-radius: 5px;
		}
	}

	@keyframes ph-pulse {
		50% {
			opacity: 0.45;
		}
	}

	.item {
		justify-content: flex-start;
		gap: 9px;
		height: 30px;
		padding: 0 8px;
		border-radius: 8px;
		font-size: 13px;

		&.active {
			background: var(--zd-selected);
			font-weight: 600;
		}
	}

	.tile {
		flex: none;
		width: var(--s);
		height: var(--s);
		display: grid;
		place-items: center;
		border-radius: calc(var(--s) * 0.24);
		background: var(--tint);
		box-shadow: inset 0 0 0 0.5px hsla(0, 0%, 0%, 0.12);
		color: #fff;

		:global(body.dark) & {
			box-shadow: inset 0 0 0 0.5px hsla(0, 0%, 100%, 0.18);
		}
		font-size: calc(var(--s) * 0.6);
	}

	/* narrow window (Zagent.svelte): the sidebar becomes an overlay opened from the title bar */
	:global(.settings.narrow) .sidebar {
		display: none;
		position: absolute;
		inset: 0;
		z-index: 6;
		margin: var(--zd-sidebar-inset);
	}

	:global(.settings.narrow.show-list) .sidebar {
		display: flex;
	}
</style>
