<script lang="ts">
	import 'framework7-icons/css/framework7-icons.css';
	import { onDestroy, onMount } from 'svelte';
	import ZagentChat from './ZagentChat.svelte';
	import ZagentPane from './ZagentPane.svelte';
	import ZagentSidebar from './ZagentSidebar.svelte';
	import { ZagentSettings } from './zagent_settings.svelte.ts';
	import { preferences } from '🍎/state/preferences.svelte.ts';
	import { zagent_lang } from '🍎/state/app_preload.ts';

	// Zagent (the CardputerZero agent client) settings, laid out like System
	// Settings. Groups and rows come from the device tool zagent-settings via
	// the agent (/api/zagent/*, zagent_settings.svelte.ts); this window only
	// renders and edits them: the sidebar (ZagentSidebar), then Chat
	// (ZagentChat) or one section's rows (ZagentPane).

	// The window asks Zagent for ZeroDesk's language (Zagent has English and
	// Chinese). The rows come back in the language Zagent actually used (an
	// older Zagent ignores the request), and the window follows that, so row
	// labels and buttons never mix.
	const wanted = $derived(zagent_lang(preferences.lang));
	const z = new ZagentSettings(() => wanted);
	const lang = $derived(z.device_lang || wanted);
	const L = (en: string, zh: string) => (lang === 'zh' ? zh : en);
	let pane = $state('chat');

	const current = $derived(z.sections?.find((s) => s.id === pane));
	const chatting = $derived(pane === 'chat');

	// ZeroDesk's language changed while the window is open: ask again
	let asked = '';
	$effect(() => {
		const l = wanted;
		if (asked && asked !== l) void z.load();
		asked = l;
	});

	$effect(() => {
		for (const row of current?.rows ?? []) if (row.dynamic_options) z.load_options(row);
	});

	// narrow window: the sidebar becomes an overlay opened from the title bar
	let root_width = $state(800);
	const narrow = $derived(root_width < 520);
	let show_list = $state(false);

	function pick(p: string) {
		pane = p;
		show_list = false;
	}

	let timer: ReturnType<typeof setInterval>;
	onMount(() => {
		z.load();
		timer = setInterval(() => !z.busy && z.load(), 30000);
	});
	onDestroy(() => clearInterval(timer));
</script>

<div class="settings" class:narrow class:show-list={show_list} bind:clientWidth={root_width}>
	<ZagentSidebar sections={z.sections} error={z.error} {pane} {L} onpick={pick} />

	<section class="detail">
		<header class="titlebar app-window-drag-handle">
			{#if narrow}
				<button class="list-btn" aria-label={L('Sections', '分类')} onclick={() => (show_list = true)}><i class="f7-icons">sidebar_left</i></button>
			{/if}
			<h1>{chatting ? L('Chat', '对话') : (current?.title ?? L('Settings', '设置'))}</h1>
		</header>

		<div class="content" class:chat-pane={chatting}>
			{#if chatting}
				<ZagentChat {lang} />
			{:else}
				<ZagentPane {z} {current} {L} />
			{/if}
		</div>
	</section>
</div>

<style>
	.settings {
		position: relative;
		display: grid;
		grid-template-columns: 236px minmax(0, 1fr);
		height: 100%;
		min-height: 0;
	}

	.f7-icons {
		font-size: inherit;
		line-height: 1;
		font-style: normal;
	}

	/* ---- detail ---- */

	.detail {
		display: flex;
		flex-direction: column;
		min-width: 0;
		min-height: 0;
	}

	.titlebar {
		flex: none;
		height: var(--zd-titlebar);
		display: flex;
		align-items: center;
		padding: 0 24px;

		h1 {
			font-size: 15px;
			font-weight: 600;
		}
	}

	.content.chat-pane {
		padding: 0;
		overflow: hidden;
	}

	.content {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		scrollbar-width: none;
		padding: 4px 24px 28px;
		display: flex;
		flex-direction: column;
		gap: 12px;
	}

	@container (max-width: 600px) {
		.settings {
			grid-template-columns: 180px minmax(0, 1fr);
		}

		.content {
			padding: 4px 14px 20px;
		}
	}

	.list-btn {
		flex: none;
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		margin-right: 10px;
		border-radius: 50%;
		font-size: 17px;
		color: var(--zd-text-secondary);
		background: var(--zd-glass);
		box-shadow:
			inset 0 0 0 0.5px var(--zd-glass-border),
			0 1px 4px hsla(0, 0%, 0%, 0.08);
	}

	/* the sidebar (ZagentSidebar) and rows (ZagentPane) restyle themselves under .settings.narrow */
	.settings.narrow {
		grid-template-columns: minmax(0, 1fr);

		.titlebar {
			padding-left: 92px;
		}

		.content {
			padding: 4px 14px 20px;
		}
	}
</style>
