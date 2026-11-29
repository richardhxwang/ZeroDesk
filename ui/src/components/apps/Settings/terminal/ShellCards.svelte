<script lang="ts">
	import { format_bytes, t } from '🍎/state/i18n.svelte.ts';
	import type { MsgKey } from '🍎/state/i18n.svelte.ts';
	import { presets, PROMPT_ADDON, set_shell, shell, type Prompt } from '🍎/state/presets.svelte.ts';
	import Segmented from '../../common/Segmented.svelte';
	import Switch from './Switch.svelte';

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
	// add-ons this machine cannot run (e.g. arm64-only programs on a PC) are not in the
	// catalog; what needs an add-on shows once the catalog says it is there
	const listed = $derived(presets.shell.length > 0);
	// without zsh and no package manager to install it (agent/shell.go), what needs zsh is not offered
	const zsh_ok = $derived(shell.zsh || shell.zsh_installable || shell.state.shell === 'zsh');
	const usable = (id: string) => zsh_ok || !addon(id)?.zsh;
	// "bash" in the state is the Terminal's shell without zsh: the login shell (ash on Alpine)
	const login = $derived(shell.login === 'zsh' ? t('settings.shell_login') : shell.login);
	const shown_prompts = $derived(PROMPTS.filter((p) => !PROMPT_ADDON[p.id] || (listed && addon(PROMPT_ADDON[p.id]) && usable(PROMPT_ADDON[p.id]))));
	const shown_tools = $derived(TOOLS.filter((tool) => listed && addon(tool.id) && usable(tool.id)));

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
</script>

<div class="card">
	<div class="row">
		<span class="grow">{t('settings.shell')}</span>
		{#if shell.busy === 'shell'}<span class="spinner"></span>{/if}
		<Segmented
			options={zsh_ok
				? [
						{ value: 'bash' as const, label: login },
						{ value: 'zsh' as const, label: 'zsh' },
					]
				: [{ value: 'bash' as const, label: login }]}
			value={shell.state.shell}
			onchange={pick_shell}
		/>
	</div>
</div>

<h2>{t('settings.shell_prompt')}</h2>
<div class="card">
	{#each shown_prompts as p (p.id)}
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
	{#each shown_tools as tool (tool.id)}
		{@const a = addon(tool.id)}
		{@const on = shell.state.tools.includes(tool.id)}
		<div class="row">
			<span class="grow">
				<span class="name">{tool.name ?? t(tool.label!)}</span>
				<small>{t(tool.note)}</small>
			</span>
			{#if a && !a.installed && shell.busy !== tool.id}<span class="size">{format_bytes(a.size)}</span><i class="f7-icons cloud" aria-hidden="true">cloud_download</i>{/if}
			{#if shell.busy === tool.id}<span class="spinner"></span>{/if}
			<Switch {on} label={tool.name ?? t(tool.label!)} disabled={!!shell.busy} onclick={() => toggle_tool(tool.id)} />
		</div>
	{/each}
</div>
{#if shell.error}<p class="foot err">{shell.error}</p>{/if}

<style>
	/* Settings' content column is a flex column that scrolls: keep every block at its own height */
	h2,
	.card,
	.foot {
		flex: none;
	}

	h2 {
		margin: 6px 4px -4px;
		font-size: 13px;
		font-weight: 600;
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

	.size {
		font-size: 11px;
		color: var(--zd-text-tertiary);
		font-variant-numeric: tabular-nums;
	}

	.check {
		font-size: 14px;
		font-weight: 600;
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
