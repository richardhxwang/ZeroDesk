<script lang="ts">
	import { install_step } from '🍎/lib/install_progress.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { close_installer } from '🍎/state/installer.svelte.ts';
	import FileGlyph from '../apps/Finder/FileGlyph.svelte';
	import type { InstallerFlow } from './installer_flow.svelte.ts';

	// Finder's progress and alert panels over the Installer window's content:
	// opening the package, installing it, replacing an installed one, an error.
	let { flow }: { flow: InstallerFlow } = $props();
</script>

{#if flow.phase === 'opening'}
	<div class="panel">
		<FileGlyph name={flow.file_name} dir={false} size={32} />
		<div class="col">
			<p>{t('installer.opening', { name: flow.file_name })}</p>
			<div class="bar" class:busy={flow.pct === null}><span style:width={flow.pct === null ? null : `${flow.pct * 100}%`}></span></div>
		</div>
	</div>
{:else if flow.phase === 'installing' || flow.phase === 'restarting'}
	<div class="panel">
		{#if flow.info?.has_icon}
			<img src={flow.icon_src} alt="" width="32" height="32" />
		{:else}
			<FileGlyph name={flow.file_name} dir={false} size={32} />
		{/if}
		<div class="col">
			<p>{flow.phase === 'restarting' ? t('installer.restarting') : t('installer.installing', { name: flow.title })}</p>
			<div class="bar" class:busy={flow.phase === 'restarting' || flow.progress === null}><span style:width="{(flow.progress ?? 0) * 100}%"></span></div>
			<small>{flow.phase === 'restarting' ? '' : install_step(flow.log) || flow.last_line || t(flow.accepted ? 'installer.preparing' : 'installer.verifying')}</small>
		</div>
	</div>
{:else if flow.phase === 'replace' && flow.info}
	<div class="panel alert">
		<div class="col">
			<p><b>{t('installer.replace_title', { name: flow.title, v: flow.info.installed ?? '' })}</b></p>
			<p class="muted">{t('installer.replace_body', { v: flow.info.version })}</p>
			<div class="buttons">
				<button class="zd-btn" onclick={() => (flow.phase = 'ready')}>{t('installer.stop')}</button>
				<button class="zd-btn primary" onclick={flow.install}>{t('installer.replace')}</button>
			</div>
		</div>
	</div>
{:else if flow.phase === 'error'}
	<div class="panel alert">
		<div class="col">
			<p><b>{t('installer.error_title')}</b></p>
			<p class="muted">{flow.error}</p>
			<div class="buttons">
				<button class="zd-btn primary" onclick={() => (flow.info ? (flow.phase = 'ready') : close_installer())}>{t('installer.ok')}</button>
			</div>
		</div>
	</div>
{/if}

<style>
	/* Finder's progress and alert panels sit over the window's content */
	.panel {
		position: absolute;
		left: 50%;
		top: 50%;
		translate: -50% -38%;
		display: flex;
		align-items: flex-start;
		gap: 14px;
		width: min(400px, calc(100% - 40px));
		padding: 18px 20px;
		border-radius: 20px;
		background: var(--zd-window-bg);
		box-shadow:
			0 0 0 0.5px var(--zd-hairline-strong),
			0 14px 44px hsla(0, 0%, 0%, 0.25);
		animation: open 220ms var(--zd-spring);

		img {
			border-radius: 7px;
		}

		&.alert {
			text-align: left;
		}
	}

	.col {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;

		p {
			margin: 0;
			font-size: 13px;
			line-height: 1.4;
		}

		.muted {
			font-size: 12px;
			color: var(--zd-text-secondary);
		}

		small {
			min-height: 14px;
			font-size: 11px;
			color: var(--zd-text-secondary);
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}

	.bar {
		height: 6px;
		border-radius: 3px;
		background: var(--zd-hover);
		overflow: hidden;

		span {
			display: block;
			height: 100%;
			border-radius: 3px;
			background: var(--system-color-primary);
			transition: width 300ms ease;
		}

		&.busy span {
			width: 35%;
			animation: indeterminate 1.1s ease-in-out infinite;
		}
	}

	.buttons {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 6px;
	}

	.zd-btn {
		height: 28px;
		min-width: 76px;
		padding: 0 14px;
		border-radius: 14px;
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);
		font-size: 13px;
		font-weight: 500;
		color: var(--zd-text);
		white-space: nowrap;

		&.primary {
			background: var(--system-color-primary);
			color: var(--system-color-primary-contrast);
		}
	}

	@keyframes indeterminate {
		from {
			transform: translateX(-100%);
		}
		to {
			transform: translateX(290%);
		}
	}

	/* same as the window's opening animation in Installer.svelte */
	@keyframes open {
		from {
			opacity: 0;
			scale: 0.96;
		}
	}
</style>
