<script lang="ts">
	import { onMount } from 'svelte';
	import { EMBED } from '🍎/lib/base.ts';
	import { open_app, open_peer_app } from '🍎/state/apps.svelte.ts';
	import { show_context_menu } from '🍎/state/contextmenu.svelte.ts';
	import { access_token, add_peer, devices, here, load_peers, remove_peer, rename_peer, type Peer } from '🍎/state/devices.svelte.ts';
	import { t, type MsgKey } from '🍎/state/i18n.svelte.ts';
	import type { ApiError } from '🍎/lib/api.ts';

	// Settings › Devices: every device on this desktop, alike — the one that
	// served this page is simply listed first — and that device's access token,
	// for connecting it from another desktop.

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

	// navigator.clipboard exists only on secure pages; ZeroDesk on a local network is plain HTTP
	async function copy_text(text: string) {
		if (navigator.clipboard?.writeText) {
			try {
				return await navigator.clipboard.writeText(text);
			} catch {
				/* fall back below */
			}
		}
		const area = document.createElement('textarea');
		area.value = text;
		area.setAttribute('readonly', '');
		area.style.cssText = 'position:fixed;left:-9999px;top:0';
		document.body.append(area);
		area.select();
		const ok = document.execCommand('copy');
		area.remove();
		if (!ok) throw new Error(t('devices.copy_failed'));
	}

	async function copy_own() {
		try {
			if (!own) own = await access_token();
			await copy_text(own);
			copied = true;
			setTimeout(() => (copied = false), 1600);
		} catch (err) {
			error = (err as Error).message;
		}
	}

	const platform = (p: Peer) => (p.platform === 'cp0' ? t('devices.platform_cp0') : t('devices.platform_generic'));
</script>

<div class="pane">
	<div class="card">
		<div class="row">
			<button class="peer grow" onclick={() => open_app('finder')}>
				<span class="name">{here().name}</span>
				<small>
					<span class="dot on"></span>
					{t('devices.online')} · {here().platform === 'cp0' ? t('devices.platform_cp0') : t('devices.platform_generic')} · {location.host}
				</small>
			</button>
		</div>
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
		{/each}
	</div>

	<form class="card add" onsubmit={connect}>
		<label class="row">
			<span class="label">{t('devices.address')}</span>
			<input class="field" bind:value={address} placeholder={t('devices.address_ph')} autocomplete="off" spellcheck="false" />
		</label>
		<label class="row">
			<span class="label">{t('devices.token')}</span>
			<input class="field" bind:value={token} placeholder={t('devices.token_ph')} autocomplete="off" spellcheck="false" type="password" />
		</label>
		<div class="row end">
			{#if error}<span class="err grow">{error}</span>{/if}
			<button class="btn primary" type="submit" disabled={adding || !address.trim() || !token.trim()}>{adding ? t('devices.adding') : t('devices.add')}</button>
		</div>
	</form>

	<!-- the token is handed only to a browser signed in to this device itself, not to a window shown on another desktop -->
	{#if !EMBED}
		<h2>{t('devices.this_token', { name: here().name })}</h2>
		<div class="card">
			<div class="row">
				<!-- a read-only field, so the token can also be selected and copied by hand -->
				<input class="field token" readonly value={own_shown ? own : '••••••••••••••••••••••••'} aria-label={t('devices.token')} onfocus={(e) => own_shown && e.currentTarget.select()} />
				<button class="btn" onclick={toggle_own}>{own_shown ? t('devices.hide') : t('devices.show')}</button>
				<button class="btn" onclick={copy_own}>{copied ? t('devices.copied') : t('devices.copy')}</button>
			</div>
		</div>
	{/if}
</div>

<style>
	/* cards, rows, buttons and fields come from settings.css */
	.row.end {
		justify-content: flex-end;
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

	.field {
		flex: 1;
		min-width: 0;
	}

	.token {
		font-size: 12px;
		user-select: text;
		-webkit-user-select: text;
	}
</style>
