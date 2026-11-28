<script lang="ts">
	import { onMount } from 'svelte';
	import { format_bytes, t } from '🍎/state/i18n.svelte.ts';
	import { preferences, type CursorStyle } from '🍎/state/preferences.svelte.ts';
	import {
		font_family_of,
		get_preset,
		load_presets,
		load_shell,
		local_font_available,
		presets,
		PROMPT_ADDON,
		remove_preset,
		set_shell,
		shell,
		variant_of,
		type Mode,
		type Prompt,
	} from '🍎/state/presets.svelte.ts';
	import type { MsgKey } from '🍎/state/i18n.svelte.ts';
	import Segmented from '../common/Segmented.svelte';

	// Settings › Terminal. Colour schemes and fonts that are not on the device
	// yet sit among the others with a small cloud mark. Picking a scheme shows
	// it in the preview first; nothing is downloaded (agent/presets.go) until
	// Download and Use. Downloaded ones can be removed again. The preview has
	// its own Light/Dark switch, apart from Appearance.

	const MONO = '"SF Mono", ui-monospace, Menlo, "Noto Sans Mono CJK SC", monospace';
	// the built-in scheme, drawn like the others: bg, fg, red, green, yellow, blue, magenta, cyan
	const ZERODESK: Record<Mode, string[]> = {
		light: ['#fafafa', '#1c1c1e', '#cd3131', '#00bc00', '#949800', '#0451a5', '#bc05bc', '#0598bc'],
		dark: ['#1e1e20', '#ececec', '#f14c4c', '#23d18b', '#f5f543', '#3b8eea', '#d670d6', '#29b8db'],
	};

	let error = $state('');

	onMount(() => {
		preferences.seen_terminal_settings = true;
		load_presets().catch((e) => (error = (e as Error).message));
		load_shell().catch((e) => (error = (e as Error).message));
	});

	// prompt styles and tools for the device's own shell (agent/shell.go)
	const PROMPTS: { id: Prompt; name: string; note?: MsgKey }[] = [
		{ id: '', name: '' },
		{ id: 'starship', name: 'Starship', note: 'settings.prompt_starship_note' },
		{ id: 'robbyrussell', name: 'robbyrussell', note: 'settings.prompt_omz_note' },
		{ id: 'agnoster', name: 'agnoster', note: 'settings.prompt_agnoster_note' },
		{ id: 'powerlevel10k', name: 'Powerlevel10k', note: 'settings.prompt_p10k_note' },
	];
	const TOOLS: { id: string; name?: string; label?: MsgKey; note: MsgKey }[] = [
		{ id: 'fzf', name: 'fzf', note: 'settings.tool_fzf_note' },
		{ id: 'zoxide', name: 'zoxide', note: 'settings.tool_zoxide_note' },
		{ id: 'zsh-plugins', label: 'settings.tool_zsh_plugins', note: 'settings.needs_zsh' },
	];
	const addon = (id: string) => presets.shell.find((p) => p.id === id);

	function pick_prompt(id: Prompt) {
		if (shell.busy || id === shell.state.prompt) return;
		set_shell({ ...shell.state, prompt: id }, id || 'default');
	}

	function toggle_tool(id: string) {
		if (shell.busy) return;
		const on = shell.state.tools.includes(id);
		set_shell({ ...shell.state, tools: on ? shell.state.tools.filter((x) => x !== id) : [...shell.state.tools, id] }, id);
	}

	function pick_shell(sh: 'bash' | 'zsh') {
		if (shell.busy || sh === shell.state.shell) return;
		// leaving zsh turns off what only works in zsh
		const zsh_only = (id: string) => !!addon(id)?.zsh;
		const next =
			sh === 'bash'
				? { shell: sh, prompt: zsh_only(PROMPT_ADDON[shell.state.prompt]) ? ('' as Prompt) : shell.state.prompt, tools: shell.state.tools.filter((x) => !zsh_only(x)) }
				: { ...shell.state, shell: sh };
		set_shell(next, 'shell');
	}

	// a scheme or font picked but not downloaded yet: shown, waiting for Download and Use
	let pending = $state<{ kind: 'theme' | 'font'; id: string } | null>(null);
	// the preview's own Light/Dark, starting from Appearance
	let preview_mode = $state<Mode>(preferences.theme.scheme);

	// the scheme the preview shows: the one waiting to be downloaded, or the one in use
	const shown_theme = $derived(pending?.kind === 'theme' ? pending.id : preferences.term_theme);
	const shown = $derived(presets.themes.find((p) => p.id === shown_theme));
	const both_modes = $derived(!shown || (!!shown.preview.light && !!shown.preview.dark));
	const colors = $derived((shown && shown.preview[variant_of(shown, preview_mode)]) || ZERODESK[preview_mode]);

	// the preview uses the same font the Terminal will
	let preview_family = $state(MONO);
	$effect(() => {
		const choice = preferences.term_font;
		const local = preferences.term_font_local.trim();
		const font = presets.fonts.find((f) => f.id === choice);
		let live = true;
		if (choice === 'local' && local) preview_family = `"${local.replaceAll('"', '')}", ${MONO}`;
		else if (font?.installed) font_family_of(font).then((f) => live && (preview_family = `"${f}", ${MONO}`), () => live && (preview_family = MONO));
		else preview_family = MONO;
		return () => (live = false);
	});

	const local_missing = $derived(
		preferences.term_font === 'local' && !!preferences.term_font_local.trim() && !local_font_available(preferences.term_font_local),
	);

	function pick_theme(id: string) {
		if (presets.busy[id]) return;
		const th = presets.themes.find((p) => p.id === id);
		if (th && !th.installed) {
			pending = { kind: 'theme', id };
			if (!th.preview[preview_mode]) preview_mode = preview_mode === 'dark' ? 'light' : 'dark';
			return;
		}
		pending = null;
		preferences.term_theme = id;
	}

	function pick_font(id: string) {
		if (presets.busy[id]) return;
		const f = presets.fonts.find((p) => p.id === id);
		if (f && !f.installed) {
			pending = { kind: 'font', id };
			return;
		}
		pending = null;
		preferences.term_font = id;
	}

	async function download_pending() {
		const p = pending;
		if (!p || presets.busy[p.id]) return;
		if (!(await get_preset(p.id))) return; // the failure shows on the item
		if (pending?.id === p.id) pending = null;
		if (p.kind === 'theme') preferences.term_theme = p.id;
		else preferences.term_font = p.id;
	}

	async function remove(kind: 'theme' | 'font', id: string) {
		// a removed scheme or font in use falls back to the built-in one
		if (kind === 'theme' && preferences.term_theme === id) preferences.term_theme = 'zerodesk';
		if (kind === 'font' && preferences.term_font === id) preferences.term_font = 'system';
		try {
			await remove_preset(id);
		} catch (e) {
			presets.failed[id] = (e as Error).message;
		}
	}

	const step_size = (d: number) => (preferences.term_font_size = Math.min(20, Math.max(10, preferences.term_font_size + d)));
</script>

{#snippet swatch(preview: Partial<Record<Mode, string[]>>)}
	{#each ['light', 'dark'] as const as mode (mode)}
		{@const c = preview[mode]}
		{#if c}
			<span class="half {mode}" class:whole={!preview.light || !preview.dark} style:background={c[0]}>
				<span class="bars">
					<i style:background={c[5]}></i><i style:background={c[3]}></i><i style:background={c[6]}></i>
					<i class="long" style:background={c[1]}></i>
				</span>
			</span>
		{/if}
	{/each}
{/snippet}

{#snippet cloud(id: string, installed: boolean)}
	{#if presets.busy[id]}
		<span class="spinner" aria-label="…"></span>
	{:else if !installed}
		<i class="f7-icons cloud" aria-hidden="true">cloud_download</i>
	{/if}
{/snippet}

<div class="preview-wrap">
<div class="preview" style:background={colors[0]} style:color={colors[1]} style:font-family={preview_family} style:font-size="{preferences.term_font_size}px">
	<div class="line">
		<span class="seg" style:background={colors[5]} style:color={colors[0]}>&nbsp;~/zerodesk&nbsp;</span><span style:color={colors[5]}
			>{''}</span
		><span style:color={colors[3]}>&nbsp;main</span>&nbsp;<span style:color={colors[1]}>❯</span>&nbsp;ls
	</div>
	<div class="line">
		<span style:color={colors[5]}>apps</span>&nbsp;&nbsp;<span style:color={colors[6]}>docs</span>&nbsp;&nbsp;<span style:color={colors[3]}
			>deploy.sh</span
		>&nbsp;&nbsp;<span style:color={colors[4]}>README.md</span>
	</div>
	<div class="line">
		<span style:color={colors[2]}>✗</span>&nbsp;<span style:color={colors[7]}>0.3s</span>&nbsp;<span style:color={colors[1]}>❯</span>&nbsp;<span
			class="cursor {preferences.term_cursor}"
			style:--c={colors[1]}>&nbsp;</span
		>
	</div>
</div>
{#if both_modes}
	<div class="mode {preview_mode}">
		<Segmented
			options={[
				{ value: 'light' as Mode, label: t('settings.light') },
				{ value: 'dark' as Mode, label: t('settings.dark') },
			]}
			value={preview_mode}
			onchange={(v) => (preview_mode = v)}
		/>
	</div>
{/if}
</div>

{#if pending?.kind === 'theme' && shown}
	<div class="confirm">
		<span class="grow"><b>{shown.name}</b><small>{format_bytes(shown.size)}</small></span>
		<button class="btn" onclick={() => (pending = null)} disabled={presets.busy[shown.id]}>{t('settings.cancel')}</button>
		<button class="btn primary" onclick={download_pending} disabled={presets.busy[shown.id]}>
			{#if presets.busy[shown.id]}<span class="spinner"></span>{/if}{t('settings.download_use')}
		</button>
	</div>
{:else if shown?.installed}
	<div class="confirm">
		<span class="grow"><b>{shown.name}</b><small>{t('settings.downloaded')} · {format_bytes(shown.size)}</small></span>
		<button class="btn" onclick={() => remove('theme', shown.id)}>{t('settings.remove')}</button>
	</div>
{/if}

<h2>{t('settings.term_colors')}</h2>
<div class="themes">
	<button class="theme" class:on={shown_theme === 'zerodesk'} onclick={() => pick_theme('zerodesk')}>
		<span class="swatch">{@render swatch(ZERODESK)}</span>
		<span class="cap"><b>ZeroDesk</b></span>
	</button>
	{#each presets.themes as th (th.id)}
		<button class="theme" class:on={shown_theme === th.id} class:trial={pending?.id === th.id} onclick={() => pick_theme(th.id)} title={presets.failed[th.id] ?? th.name}>
			<span class="swatch">
				{@render swatch(th.preview)}
				{@render cloud(th.id, th.installed)}
			</span>
			<span class="cap"
				><b>{th.name}</b>{#if presets.failed[th.id]}<small class="err">{t('settings.download_failed')}</small>{/if}</span
			>
		</button>
	{:else}
		{#if !presets.loaded}{#each [0, 1, 2, 3, 4, 5, 6] as i (i)}<span class="theme ghost"><span class="swatch"></span></span>{/each}{/if}
	{/each}
</div>

<h2>{t('settings.term_font')}</h2>
<div class="card">
	<button class="row pick" onclick={() => pick_font('system')}>
		<span class="grow"><span class="name">{t('settings.term_font_system')}</span></span>
		{#if preferences.term_font === 'system'}<i class="f7-icons check">checkmark_alt</i>{/if}
	</button>
	{#each presets.fonts as f (f.id)}
		<div class="row pick" role="button" tabindex="0" onclick={() => pick_font(f.id)} onkeydown={(e) => e.key === 'Enter' && pick_font(f.id)}>
			<span class="grow">
				<span class="name">{f.name}</span>
				{#if presets.failed[f.id]}<small class="err">{t('settings.download_failed')}</small>
				{:else if f.nerd}<small>{t('settings.term_nerd')}</small>{/if}
			</span>
			{#if f.installed}
				<button class="link" onclick={(e) => (e.stopPropagation(), remove('font', f.id))}>{t('settings.remove')}</button>
			{/if}
			{#if !f.installed && !presets.busy[f.id]}<span class="size">{format_bytes(f.size)}</span>{/if}
			{@render cloud(f.id, f.installed)}
			{#if preferences.term_font === f.id}<i class="f7-icons check">checkmark_alt</i>{/if}
		</div>
		{#if pending?.kind === 'font' && pending.id === f.id}
			<div class="row sub">
				<span class="grow"><small>{t('settings.font_preview_later')}</small></span>
				<button class="btn" onclick={() => (pending = null)} disabled={presets.busy[f.id]}>{t('settings.cancel')}</button>
				<button class="btn primary" onclick={download_pending} disabled={presets.busy[f.id]}>
					{#if presets.busy[f.id]}<span class="spinner"></span>{/if}{t('settings.download_use')}
				</button>
			</div>
		{/if}
	{/each}
	<div class="row pick local" role="button" tabindex="0" onclick={() => pick_font('local')} onkeydown={(e) => e.key === 'Enter' && pick_font('local')}>
		<span class="grow">
			<span class="name">{t('settings.term_font_local')}</span>
			<input
				bind:value={preferences.term_font_local}
				placeholder={t('settings.term_font_local_ph')}
				spellcheck="false"
				autocomplete="off"
				onfocus={() => (preferences.term_font = 'local')}
			/>
			{#if local_missing}<small>{t('settings.term_font_missing')}</small>{/if}
		</span>
		{#if preferences.term_font === 'local'}<i class="f7-icons check">checkmark_alt</i>{/if}
	</div>
</div>

<div class="card">
	<div class="row">
		<span class="grow">{t('settings.term_size')}</span>
		<div class="stepper">
			<button aria-label="-" onclick={() => step_size(-1)} disabled={preferences.term_font_size <= 10}>−</button>
			<span class="num">{preferences.term_font_size}</span>
			<button aria-label="+" onclick={() => step_size(1)} disabled={preferences.term_font_size >= 20}>+</button>
		</div>
	</div>
	<div class="row">
		<span class="grow">{t('settings.term_cursor')}</span>
		<Segmented
			options={[
				{ value: 'block' as CursorStyle, label: t('settings.cursor_block') },
				{ value: 'bar' as CursorStyle, label: t('settings.cursor_bar') },
				{ value: 'underline' as CursorStyle, label: t('settings.cursor_underline') },
			]}
			value={preferences.term_cursor}
			onchange={(v) => (preferences.term_cursor = v)}
		/>
	</div>
	<div class="row">
		<span class="grow">{t('settings.term_blink')}</span>
		<button
			class="switch"
			class:on={preferences.term_cursor_blink}
			role="switch"
			aria-checked={preferences.term_cursor_blink}
			aria-label={t('settings.term_blink')}
			onclick={() => (preferences.term_cursor_blink = !preferences.term_cursor_blink)}><span></span></button
		>
	</div>
</div>

<div class="card">
	<div class="row">
		<span class="grow">{t('settings.shell')}</span>
		{#if shell.busy === 'shell'}<span class="spinner"></span>{/if}
		<Segmented
			options={[
				{ value: 'bash' as const, label: 'bash' },
				{ value: 'zsh' as const, label: 'zsh' },
			]}
			value={shell.state.shell}
			onchange={pick_shell}
		/>
	</div>
</div>

<h2>{t('settings.shell_prompt')}</h2>
<div class="card">
	{#each PROMPTS as p (p.id)}
		{@const a = addon(PROMPT_ADDON[p.id])}
		<button class="row pick" onclick={() => pick_prompt(p.id)} disabled={!!shell.busy && shell.busy !== (p.id || 'default')}>
			<span class="grow">
				<span class="name">{p.name || t('settings.prompt_default')}</span>
				{#if p.note}<small>{t(p.note)}</small>{/if}
			</span>
			{#if a && !a.installed && shell.busy !== (p.id || 'default')}<span class="size">{format_bytes(a.size)}</span>{/if}
			{#if shell.busy === (p.id || 'default')}<span class="spinner"></span>
			{:else if a && !a.installed}<i class="f7-icons cloud" aria-hidden="true">cloud_download</i>{/if}
			{#if shell.state.prompt === p.id}<i class="f7-icons check">checkmark_alt</i>{/if}
		</button>
	{/each}
</div>

<h2>{t('settings.shell_tools')}</h2>
<div class="card">
	{#each TOOLS as tool (tool.id)}
		{@const a = addon(tool.id)}
		{@const on = shell.state.tools.includes(tool.id)}
		<div class="row">
			<span class="grow">
				<span class="name">{tool.name ?? t(tool.label!)}</span>
				<small>{t(tool.note)}</small>
			</span>
			{#if a && !a.installed && shell.busy !== tool.id}<span class="size">{format_bytes(a.size)}</span><i class="f7-icons cloud" aria-hidden="true">cloud_download</i>{/if}
			{#if shell.busy === tool.id}<span class="spinner"></span>{/if}
			<button
				class="switch"
				class:on
				role="switch"
				aria-checked={on}
				aria-label={tool.name ?? t(tool.label!)}
				disabled={!!shell.busy}
				onclick={() => toggle_tool(tool.id)}><span></span></button
			>
		</div>
	{/each}
</div>
{#if shell.error}<p class="foot err">{shell.error}</p>{/if}

<p class="foot">{t('settings.download_note')} {t('settings.shell_note')}</p>
{#if error}<p class="foot err">{error}</p>{/if}

<style>
	/* Settings' content column is a flex column that scrolls: keep every block at its own height */
	.preview-wrap,
	.confirm,
	.preview,
	h2,
	.themes,
	.card,
	.foot {
		flex: none;
	}

	.preview {
		display: flex;
		flex-direction: column;
		gap: 2px;
		padding: 14px 16px;
		border-radius: 12px;
		box-shadow: inset 0 0 0 0.5px var(--zd-hairline);
		line-height: 1.35;
		white-space: nowrap;
		overflow: hidden;
		transition:
			background-color 260ms ease,
			color 260ms ease;
	}

	.preview-wrap {
		position: relative;

		/* the preview's own Light/Dark, top right over the sample; it takes
		   the preview's light or dark colours, not Appearance's */
		.mode {
			position: absolute;
			top: 10px;
			right: 10px;

			&.light {
				--zd-hover: hsla(0, 0%, 0%, 0.06);
				--zd-hairline: hsla(0, 0%, 0%, 0.1);
				--zd-text: #1d1d1f;
				--zd-text-secondary: hsla(0, 0%, 0%, 0.55);
				--zd-control-bg: #fff;
				--zd-control-shadow: 0 0.5px 2px hsla(0, 0%, 0%, 0.18);
			}

			&.dark {
				--zd-hover: hsla(0, 0%, 100%, 0.08);
				--zd-hairline: hsla(0, 0%, 100%, 0.12);
				--zd-text: #f5f5f7;
				--zd-text-secondary: hsla(0, 0%, 100%, 0.6);
				--zd-control-bg: hsla(0, 0%, 100%, 0.2);
				--zd-control-shadow: none;
			}
		}
	}

	/* under the preview: what picking a scheme would download, or remove a downloaded one */
	.confirm {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 10px 12px 10px 16px;
		border-radius: 10px;
		background: var(--zd-hover);
		animation: confirm-in 220ms var(--zd-ease-out);

		.grow {
			display: flex;
			align-items: baseline;
			gap: 8px;
			min-width: 0;
		}

		small {
			color: var(--zd-text-secondary);
			font-size: 12px;
		}
	}

	/* the same buttons as the rest of Settings */
	.btn {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		flex: none;
		height: 24px;
		padding: 0 12px;
		border-radius: 7px;
		background: var(--zd-control-bg);
		box-shadow:
			0 0 0 0.5px var(--zd-hairline-strong),
			0 0.5px 1.5px hsla(0, 0%, 0%, 0.12);
		font-size: 13px;
		color: var(--zd-text);
		white-space: nowrap;

		&:disabled {
			opacity: 0.5;
		}

		&.primary {
			background: var(--system-color-primary);
			color: var(--system-color-light, #fff);
			box-shadow: none;
		}
	}

	:global(body.dark) .btn.primary {
		color: #1d1d1f;
	}

	/* under a font row: confirm the download */
	.row.sub {
		gap: 10px;
		animation: confirm-in 220ms var(--zd-ease-out);

		small {
			color: var(--zd-text-secondary);
			font-size: 12px;
		}
	}

	.theme.trial .swatch {
		box-shadow:
			0 0 0 2px var(--zd-window-bg),
			0 0 0 4px var(--zd-text-tertiary);
	}

	@keyframes confirm-in {
		from {
			opacity: 0;
			transform: translateY(-4px);
		}
	}

	.line {
		overflow: hidden;
		text-overflow: clip;
	}

	.seg {
		border-radius: 3px 0 0 3px;
	}

	.cursor {
		display: inline-block;
		width: 0.6em;

		&.block {
			background: var(--c);
		}
		&.bar {
			box-shadow: inset 2px 0 0 var(--c);
		}
		&.underline {
			box-shadow: inset 0 -2px 0 var(--c);
		}
	}

	h2 {
		margin: 6px 4px -4px;
		font-size: 13px;
		font-weight: 600;
	}

	.themes {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(104px, 1fr));
		gap: 14px 12px;
		padding: 4px 2px;
	}

	.theme {
		display: flex;
		flex-direction: column;
		/* buttons centre their content: keep swatches level when a name wraps */
		justify-content: flex-start;
		align-items: stretch;
		gap: 6px;
		min-width: 0;
		padding: 0;
		text-align: left;

		.swatch {
			position: relative;
			height: 58px;
			border-radius: 9px;
			overflow: hidden;
			box-shadow: inset 0 0 0 0.5px var(--zd-hairline-strong);
			transition: box-shadow 180ms ease;

			/* light variant on the left, dark on the right, split on a slant */
			.half {
				position: absolute;
				inset: 0;

				&.light:not(.whole) {
					clip-path: polygon(0 0, 64% 0, 40% 100%, 0 100%);
				}
				&.dark:not(.whole) {
					clip-path: polygon(64% 0, 100% 0, 100% 100%, 40% 100%);

					.bars {
						left: auto;
						right: 9px;
					}
				}
			}

			/* the hairline sits above the halves */
			&::after {
				content: '';
				position: absolute;
				inset: 0;
				border-radius: inherit;
				box-shadow: inset 0 0 0 0.5px var(--zd-hairline-strong);
				pointer-events: none;
			}
		}

		&.on .swatch {
			box-shadow:
				0 0 0 2px var(--zd-window-bg),
				0 0 0 4px var(--zd-text);
		}

		&.ghost .swatch {
			background: var(--zd-hover);
		}

		.bars {
			position: absolute;
			left: 10px;
			width: 46px;
			top: 14px;
			display: flex;
			flex-wrap: wrap;
			gap: 5px;

			i {
				height: 5px;
				width: 12px;
				border-radius: 3px;
			}

			.long {
				width: 44px;
				opacity: 0.85;
			}
		}

		.cap {
			display: flex;
			flex-direction: column;
			gap: 1px;
			padding: 0 2px;
			min-width: 0;

			/* one line: names are kept short enough to fit, never cut off */
			b {
				font-size: 12px;
				font-weight: 500;
				line-height: 1.3;
				white-space: nowrap;
			}

			small {
				font-size: 11px;
				color: var(--zd-text-tertiary);
			}
		}
	}

	/* the "not on the device yet" mark: present, quiet */
	.cloud {
		position: absolute;
		right: 7px;
		bottom: 6px;
		font-size: 13px;
		color: #fff;
		opacity: 0.7;
		mix-blend-mode: difference;
	}

	.row .cloud {
		position: static;
		mix-blend-mode: normal;
		color: var(--zd-text-tertiary);
		opacity: 1;
	}

	.spinner {
		position: absolute;
		right: 7px;
		bottom: 7px;
		width: 12px;
		height: 12px;
		border-radius: 50%;
		border: 1.5px solid hsla(0, 0%, 50%, 0.35);
		border-top-color: var(--zd-text);
		animation: spin 800ms linear infinite;

		.row & {
			position: static;
		}
	}

	@keyframes spin {
		to {
			transform: rotate(1turn);
		}
	}

	.card {
		border-radius: 12px;
		background: var(--zd-hover);
		box-shadow: inset 0 0 0 0.5px var(--zd-hairline);
		padding: 0 14px;
	}

	.row {
		display: flex;
		align-items: center;
		gap: 12px;
		width: 100%;
		min-height: 44px;
		padding: 6px 0;
		font-size: 13px;
		text-align: left;
		justify-content: flex-start;

		& + .row {
			box-shadow: 0 -0.5px 0 var(--zd-hairline);
		}

		&.pick {
			cursor: default;
		}

		&:disabled {
			opacity: 0.5;
		}
	}

	.grow {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;

		small {
			font-size: 11px;
			color: var(--zd-text-tertiary);
		}
	}

	.name {
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.local input {
		margin-top: 4px;
		width: min(100%, 280px);
		height: 26px;
		padding: 0 9px;
		/* no browser default inset border */
		border: 0;
		outline: 0;
		border-radius: 6px;
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);
		font: inherit;
		font-size: 12px;
		color: var(--zd-text);
		transition: box-shadow 160ms ease;

		&:focus {
			box-shadow:
				var(--zd-control-shadow),
				0 0 0 2px var(--zd-hairline-strong);
		}
	}

	.size {
		font-size: 11px;
		color: var(--zd-text-tertiary);
		font-variant-numeric: tabular-nums;
	}

	.check {
		font-size: 14px;
		font-weight: 600;
	}

	.link {
		font-size: 12px;
		color: var(--zd-text-secondary);
		padding: 2px 4px;
	}

	.stepper {
		display: flex;
		align-items: center;
		gap: 2px;
		border-radius: 7px;
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);

		button {
			width: 28px;
			height: 24px;
			font-size: 15px;

			&:disabled {
				opacity: 0.35;
			}
		}

		.num {
			min-width: 24px;
			text-align: center;
			font-size: 12px;
			font-variant-numeric: tabular-nums;
		}
	}

	.switch {
		flex: none;
		width: 38px;
		height: 22px;
		padding: 2px;
		justify-content: flex-start;
		border-radius: 11px;
		background: var(--zd-hairline-strong);
		transition: background-color 200ms ease;

		span {
			width: 18px;
			height: 18px;
			border-radius: 9px;
			background: #fff;
			box-shadow: 0 1px 3px hsla(0, 0%, 0%, 0.25);
			transition: transform 380ms var(--zd-spring);
		}

		&.on {
			background: var(--zd-green);

			span {
				transform: translateX(16px);
			}
		}
	}

	.foot {
		margin: -4px 4px 0;
		font-size: 11px;
		color: var(--zd-text-tertiary);
	}

	.err {
		color: var(--zd-red) !important;
	}
</style>
