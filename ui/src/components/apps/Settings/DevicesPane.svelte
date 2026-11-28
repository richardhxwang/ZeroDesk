<script lang="ts">
	import { onMount } from 'svelte';
	import { open_peer_app } from '🍎/state/apps.svelte.ts';
	import { show_context_menu } from '🍎/state/contextmenu.svelte.ts';
	import { access_token, add_peer, devices, load_peers, remove_peer, rename_peer, type Peer } from '🍎/state/devices.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';
	import type { ApiError } from '🍎/lib/api.ts';

	// Settings › Devices: the other devices this desktop shows, and this
	// device's access token for connecting it from another desktop.

	let address = $state('');
	let token = $state('');
	let adding = $state(false);
	let error = $state('');

	let own = $state('');
	let own_shown = $state(false);
	let copied = $state(false);

	onMount(() => {
		load_peers();
	});

	async function connect(e: SubmitEvent) {
		e.preventDefault();
		if (adding || !address.trim() || !token.trim()) return;
		adding = true;
		error = '';
		try {
			await add_peer(address.trim(), token.trim());
			address = '';
			token = '';
		} catch (err) {
			error = add_error(err as ApiError);
		} finally {
			adding = false;
		}
	}

	const ADD_ERRORS: Record<string, MsgKey> = {
		unreachable: 'devices.err_unreachable',
		token: 'devices.err_token',
		old_version: 'devices.err_old_version',
		bad_answer: 'devices.err_bad_answer',
		bad_address: 'devices.err_bad_address',
		self: 'devices.err_self',
		too_many: 'devices.err_too_many',
	};

	// a sentence in the user's language; the agent's own message only for a reason this page does not know
	function add_error(err: ApiError): string {
		const key = ADD_ERRORS[err.code ?? ''];
		return key ? t(key, { host: address.trim() }) : err.message;
	}

	function menu(e: MouseEvent, p: Peer) {
		const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
		show_context_menu(new MouseEvent('contextmenu', { clientX: r.left, clientY: r.bottom + 4 }), [
			{
				label: t('devices.rename'),
				action: () => {
					const name = prompt(t('devices.rename_prompt'), p.name)?.trim();
					if (name && name !== p.name) rename_peer(p.id, name).catch((err: Error) => (error = err.message));
				},
			},
			{
				label: t('devices.remove'),
				action: () => {
					if (confirm(t('devices.remove_confirm', { name: p.name }))) remove_peer(p.id).catch((err: Error) => (error = err.message));
				},
			},
		]);
	}

	async function toggle_own() {
		if (own_shown) {
			own_shown = false;
			return;
		}
		try {
			own = await access_token();
			own_shown = true;
		} catch (err) {
			error = (err as Error).message;
		}
	}

	async function copy_own() {
		try {
			if (!own) own = await access_token();
			await navigator.clipboard.writeText(own);
			copied = true;
			setTimeout(() => (copied = false), 1600);
		} catch (err) {
			error = (err as Error).message;
		}
	}

	const platform = (p: Peer) => (p.platform === 'cp0' ? t('devices.platform_cp0') : t('devices.platform_generic'));
</script>

<h2>{t('devices.other')}</h2>
<div class="card">
	{#each devices.peers as p (p.id)}
		<div class="row">
			<button class="peer grow" disabled={!p.online} onclick={() => open_peer_app(p.id, 'finder')}>
				<span class="name">{p.name}</span>
				<small>
					<span class="dot" class:on={p.online}></span>
					{p.online ? t('devices.online') : t('devices.unreachable')} · {platform(p)} · {p.url.replace(/^https?:\/\//, '')}
				</small>
			</button>
			<button class="more" aria-label={t('devices.rename')} onclick={(e) => menu(e, p)}><i class="f7-icons">ellipsis_circle</i></button>
		</div>
	{:else}
		<div class="row"><span class="grow muted">{devices.loaded ? t('devices.none') : ''}</span></div>
	{/each}
</div>

<form class="card add" onsubmit={connect}>
	<label class="row">
		<span class="label">{t('devices.address')}</span>
		<input bind:value={address} placeholder={t('devices.address_ph')} autocomplete="off" spellcheck="false" />
	</label>
	<label class="row">
		<span class="label">{t('devices.token')}</span>
		<input bind:value={token} placeholder={t('devices.token_ph')} autocomplete="off" spellcheck="false" type="password" />
	</label>
	<div class="row end">
		{#if error}<span class="error grow">{error}</span>{/if}
		<button class="btn primary" type="submit" disabled={adding || !address.trim() || !token.trim()}>{adding ? t('devices.adding') : t('devices.add')}</button>
	</div>
</form>

<h2>{t('devices.this_token')}</h2>
<div class="card">
	<div class="row">
		<code class="grow token">{own_shown ? own : '••••••••••••••••••••••••'}</code>
		<button class="btn" onclick={toggle_own}>{own_shown ? t('devices.hide') : t('devices.show')}</button>
		<button class="btn" onclick={copy_own}>{copied ? t('devices.copied') : t('devices.copy')}</button>
	</div>
</div>

<style>
	h2,
	.card {
		flex: none;
	}

	h2 {
		margin: 6px 4px -4px;
		font-size: 13px;
		font-weight: 600;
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
		min-height: 44px;
		padding: 6px 0;
		font-size: 13px;

		& + .row {
			box-shadow: 0 -0.5px 0 var(--zd-hairline);
		}

		&.end {
			justify-content: flex-end;
		}
	}

	.grow {
		flex: 1;
		min-width: 0;
	}

	.peer {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 3px;
		padding: 0;
		text-align: left;

		.name {
			font-weight: 500;
		}

		small {
			color: var(--zd-text-secondary);
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
			max-width: 100%;
		}

		&:disabled {
			opacity: 0.7;
		}
	}

	.dot {
		display: inline-block;
		width: 7px;
		height: 7px;
		margin-right: 4px;
		border-radius: 50%;
		background: var(--zd-text-secondary);
		vertical-align: 1px;

		&.on {
			background: var(--zd-green, #34c759);
		}
	}

	.more {
		color: var(--zd-text-secondary);
		font-size: 18px;
	}

	.label {
		width: 96px;
		flex: none;
	}

	input {
		flex: 1;
		min-width: 0;
		height: 26px;
		padding: 0 9px;
		border: 0;
		outline: 0;
		border-radius: 6px;
		background: var(--zd-control-bg);
		box-shadow: inset 0 0 0 0.5px var(--zd-hairline-strong);
		font: inherit;
		color: var(--zd-text);

		&:focus-visible {
			box-shadow: 0 0 0 3px var(--zd-focus-ring, hsla(0, 0%, 50%, 0.35));
		}
	}

	.muted {
		color: var(--zd-text-secondary);
	}

	.error {
		color: var(--zd-red);
		font-size: 12px;
	}

	.token {
		font-size: 12px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.btn {
		height: 24px;
		padding: 0 12px;
		border-radius: 7px;
		background: var(--zd-control-bg);
		box-shadow:
			0 0 0 0.5px var(--zd-hairline-strong),
			0 0.5px 1.5px hsla(0, 0%, 0%, 0.12);
		font-size: 13px;
		color: var(--zd-text);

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
</style>
