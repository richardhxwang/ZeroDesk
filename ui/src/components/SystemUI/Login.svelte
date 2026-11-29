<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import AppIcon from '🍎/components/SVG/AppIcon.svelte';
	import { devpath } from '🍎/lib/base.ts';
	import { copy_text } from '🍎/lib/clipboard.ts';
	import { t } from '🍎/state/i18n.svelte.ts';
	import { LANGS, preferences, type Lang } from '🍎/state/preferences.svelte.ts';
	import { check_session, login, pair_cancel, pair_start, pair_status, session } from '🍎/state/session.svelte.ts';

	let mode = $state<'pair' | 'token'>('pair');
	/** false where pairing cannot be confirmed on the device (no screen of its own) */
	let can_pair = $state(true);
	/** which kind of machine this is (GET /api/hello); a CardputerZero until it says otherwise */
	let generic = $state(false);
	let code = $state('');
	let pair = $state<'starting' | 'waiting' | 'denied' | 'offline' | 'busy' | 'too_many' | 'cooldown'>('starting');
	let pair_id = '';
	let confirm = $state<'code' | 'ok'>('code');
	let poll: ReturnType<typeof setTimeout> | undefined;
	// under the code: 'drain' = time left on this code, 'fill' = time until
	// the next one, 'busy' = asking the device; restarted by bumping key
	let bar = $state<{ kind: 'drain' | 'fill' | 'busy' | 'none'; secs: number; key: number }>({ kind: 'busy', secs: 0, key: 0 });
	const set_bar = (kind: 'drain' | 'fill' | 'busy' | 'none', secs = 0) => (bar = { kind, secs, key: bar.key + 1 });
	let alive = true;

	let token = $state('');
	const TOKEN_CMD = 'cat ~/.config/zerodesk/token';
	let cmd_copied = $state(false);
	async function copy_cmd() {
		try {
			await copy_text(TOKEN_CMD);
			cmd_copied = true;
			setTimeout(() => (cmd_copied = false), 1600);
		} catch (err) {
			error = (err as Error).message;
		}
	}
	let busy = $state(false);
	let error = $state('');
	let shake = $state(false);
	let input_el = $state<HTMLInputElement>();

	// Signed in before 0.5: the device set a notice when it turned the old
	// sign-in away, so the page can say why connecting again is needed.
	const upgraded = /(?:^|;\s*)zd_notice=upgraded(?:;|$)/.test(document.cookie);
	const UPGRADE_NOTE = 'https://github.com/richardhxwang/ZeroDesk/blob/main/docs/notes/security-0.5.md';

	async function start_pairing() {
		clearTimeout(poll);
		if (pair === 'waiting' || pair === 'denied') code = ''; // the old code is spent
		set_bar('busy');
		const res = await pair_start(preferences.lang, pair_id);
		if (!alive || mode !== 'pair') return;
		if (!res) {
			pair = 'offline';
			set_bar('busy');
			poll = setTimeout(start_pairing, 3000);
			return;
		}
		if ('refused' in res && res.refused === 'unavailable') {
			can_pair = false;
			to_token();
			return;
		}
		if ('refused' in res) {
			// try again by itself once the device is free / the wait is over
			code = '';
			pair = res.refused;
			set_bar('fill', res.retryIn);
			poll = setTimeout(start_pairing, res.retryIn * 1000);
			return;
		}
		pair_id = res.id;
		code = res.code;
		confirm = res.confirm === 'ok' ? 'ok' : 'code';
		pair = 'waiting';
		set_bar('drain', res.expiresIn);
		const check = async () => {
			if (!alive || mode !== 'pair') return;
			const s = await pair_status(pair_id);
			if (s === 'approved') {
				pair_id = '';
				return; // session flips and this view unmounts
			}
			if (s === 'denied') {
				set_bar('none');
				return void (pair = 'denied');
			}
			if (s === 'unavailable') return void to_token();
			if (s === 'expired') {
				// signed in another way meanwhile (the device's QR code on this phone)
				await check_session();
				if (session.authed) return;
				return void start_pairing(); // quietly issue a new code
			}
			poll = setTimeout(check, s === 'offline' ? 2000 : 600);
		};
		check();
	}

	async function to_token() {
		mode = 'token';
		clearTimeout(poll);
		if (pair_id) pair_cancel(pair_id);
		pair_id = '';
		await tick();
		input_el?.focus();
	}

	function to_pair() {
		mode = 'pair';
		error = '';
		start_pairing();
	}

	onMount(() => {
		const m = location.hash.match(/token=([0-9a-f]+)/i);
		if (m) {
			token = m[1];
			history.replaceState(null, '', location.pathname);
			mode = 'token';
			submit();
			return;
		}
		hello().then((h) => {
			if (!alive) return;
			if (h && !h.pairing) {
				// a generic Linux machine has no screen to confirm a pairing code on
				generic = h.platform === 'generic';
				can_pair = false;
				return void to_token();
			}
			start_pairing();
		});
	});

	/** null from an agent before 0.5, which has no /api/hello: it pairs as before */
	async function hello(): Promise<{ platform: string; pairing: boolean } | null> {
		try {
			const res = await fetch(devpath('/api/hello'));
			return res.ok ? await res.json() : null;
		} catch {
			return null;
		}
	}

	onDestroy(() => {
		alive = false;
		clearTimeout(poll);
		if (pair_id) pair_cancel(pair_id);
	});

	async function submit(e?: Event) {
		e?.preventDefault();
		if (!token.trim() || busy) return;
		busy = true;
		error = '';
		const res = await login(token.trim());
		busy = false;
		if (res === 'ok') return;
		error = res === 'wrong' ? t('login.wrong') : res === 'too_many' ? t('login.too_many') : t('login.offline');
		shake = false;
		requestAnimationFrame(() => (shake = true));
		input_el?.select();
	}
</script>

<div class="screen">
	<label class="lang">
		<select value={preferences.lang} aria-label="Language" onchange={(e) => (preferences.lang = e.currentTarget.value as Lang)}>
			{#each LANGS as l (l.value)}<option value={l.value}>{l.label}</option>{/each}
		</select>
		<svg viewBox="0 0 10 14" width="7" height="10" aria-hidden="true"
			><path d="M2 5l3-3 3 3M2 9l3 3 3-3" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" /></svg
		>
	</label>

	<div class="card" class:shake onanimationend={() => (shake = false)}>
		<AppIcon id={generic ? 'about' : 'device'} size={84} />
		<h1>{t(generic ? 'login.title_linux' : 'login.title')}</h1>
		{#if upgraded}
			<p class="notice">
				<b>{t('login.upgraded_title')}</b><span>{t('login.upgraded')}</span>
				<a href={UPGRADE_NOTE} target="_blank" rel="noopener noreferrer">{t('login.upgraded_more')}</a>
			</p>
		{/if}

		{#if mode === 'pair'}
			<div class="code" class:muted={pair !== 'waiting'} aria-live="polite">
				{#if code}
					{#key code}
						<span class="digits">{code}</span>
					{/key}
				{:else}
					<span class="digits dots" class:pulse={pair !== 'denied'} aria-label="····">
						{#each [0, 1, 2, 3] as i (i)}<i style:animation-delay="{i * 140}ms">·</i>{/each}
					</span>
				{/if}
			</div>
			<div class="bar" class:hidden={bar.kind === 'none'} aria-hidden="true">
				{#key bar.key}
					<span class={bar.kind} style:animation-duration={bar.kind === 'busy' ? null : `${bar.secs}s`}></span>
				{/key}
			</div>
			<p class="instruction">
				{#if pair === 'denied'}
					{t('login.denied')}
				{:else if pair === 'offline'}
					{t('login.offline')}
				{:else if pair === 'busy'}
					{t('login.busy')}
				{:else if pair === 'too_many'}
					{t('login.too_many')}
				{:else if pair === 'cooldown'}
					{t('login.cooldown')}
				{:else if confirm === 'ok'}
					{t('login.check_ok')}
				{:else}
					{t('login.press_ok')}
				{/if}
			</p>
			<div class="links">
				{#if pair === 'denied'}
					<button class="link strong" onclick={start_pairing}>{t('login.again')}</button>
				{/if}
				<button class="link" onclick={to_token}>{t('login.use_token')}</button>
			</div>
		{:else}
			<!-- a sign-in form password managers recognise: the device's name as the
			     user name (hidden), the token as the password, so the 1Password
			     extension can save and fill it (and the item ZeroDesk saves itself) -->
			<form class="field" onsubmit={submit} method="post" autocomplete="on">
				<input type="text" name="username" autocomplete="username" value={location.hostname} readonly hidden />
				<input
					bind:this={input_el}
					bind:value={token}
					type="password"
					name="password"
					id="zerodesk-access-token"
					autocomplete="current-password"
					spellcheck="false"
					placeholder={t('login.placeholder')}
					aria-label={t('login.placeholder')}
				/>
				<button type="submit" class="go" disabled={!token.trim() || busy} aria-label={t('login.submit')}>
					<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
						<path d="M3 8h9M8.5 4.5L12 8l-3.5 3.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
					</svg>
				</button>
			</form>
			<p class="error" class:visible={!!error}>{error || ' '}</p>
			<div class="links">
				{#if can_pair}
					<button class="link" onclick={to_pair}>{t('login.use_pair')}</button>
				{:else if generic}
					<p class="hint">{t('login.token_where_linux')}</p>
					<div class="cmd">
						<code>{TOKEN_CMD}</code>
						<button type="button" class="copy" onclick={copy_cmd}>{cmd_copied ? t('login.copied') : t('login.copy')}</button>
					</div>
				{/if}
			</div>
		{/if}
	</div>
</div>

<style>
	.hint {
		max-width: 280px;
		font-size: 12px;
		line-height: 1.45;
		text-align: center;
		text-wrap: balance;
		color: var(--zd-text-secondary);
	}

	/* the command on its own line: selectable (the desktop turns selection
	   off) and with its own copy button */
	.cmd {
		display: flex;
		align-items: center;
		gap: 12px;
		max-width: 100%;
		margin-top: 10px;
		padding: 6px 6px 6px 14px;
		border-radius: 10px;
		background: var(--zd-hover);

		code {
			min-width: 0;
			font: inherit;
			font-size: 12px;
			color: var(--zd-text);
			overflow-wrap: anywhere;
			user-select: all;
			-webkit-user-select: all;
		}

		.copy {
			flex: none;
			height: 26px;
			padding: 0 12px;
			border: 0;
			border-radius: 8px;
			background: var(--zd-window-bg);
			font: inherit;
			font-size: 12px;
			font-weight: 500;
			color: var(--zd-text);
		}
	}

	.screen {
		position: fixed;
		inset: 0;
		display: grid;
		place-items: center;
		background: var(--zd-window-bg);
		animation: fade 400ms var(--zd-ease-out);
	}

	/* iOS 26 home-screen apps size the viewport a top inset short of the screen and clip
	   position: fixed boxes there, leaving a bar along the bottom; 100lvh is the full screen */
	@media (display-mode: standalone) {
		.screen {
			position: absolute;
			bottom: auto;
			height: 100lvh;
		}
	}

	/* a pop-up button like the one in Settings: the native list, our own look */
	.lang {
		position: absolute;
		top: 16px;
		right: 18px;
		display: inline-flex;
		align-items: center;

		select {
			appearance: none;
			height: 26px;
			padding: 0 26px 0 12px;
			border: 0;
			outline: 0;
			border-radius: 13px;
			background: var(--zd-hover);
			font: inherit;
			font-size: 12px;
			font-weight: 500;
			color: var(--zd-text);
			cursor: default;

			&:focus-visible {
				box-shadow: 0 0 0 2px var(--zd-hairline-strong);
			}
		}

		svg {
			position: absolute;
			right: 11px;
			color: var(--zd-text-secondary);
			pointer-events: none;
		}
	}

	.card {
		display: flex;
		flex-direction: column;
		align-items: center;
		width: 360px;
		margin-top: -40px;
		color: var(--zd-text);
		text-align: center;

		&.shake {
			animation: shake 420ms cubic-bezier(0.36, 0.07, 0.19, 0.97);
		}
	}

	h1 {
		margin-top: 22px;
		font-size: 22px;
		font-weight: 600;
		letter-spacing: -0.015em;
	}

	.notice {
		max-width: 400px;
		text-wrap: balance;
		white-space: pre-line;
		margin-top: 10px;
		font-size: 13px;
		line-height: 1.5;
		text-align: center;
		color: var(--zd-text-secondary);

		b {
			display: block;
			margin-bottom: 2px;
			font-weight: 600;
			color: var(--zd-text);
		}

		a {
			display: table;
			margin: 6px auto 0;
			color: var(--zd-text);
			text-decoration: underline;
			text-underline-offset: 2px;
		}
	}

	.code {
		margin-top: 30px;
		height: 56px;
		display: grid;
		place-items: center;
		transition: opacity 300ms ease;

		&.muted {
			opacity: 0.3;
		}
	}

	.digits {
		font-size: 46px;
		font-weight: 300;
		letter-spacing: 0.32em;
		margin-right: -0.32em; /* keep the spaced digits optically centred */
		font-variant-numeric: tabular-nums;
		line-height: 1;
		animation: digits-in 420ms var(--zd-ease-out);
	}

	.dots i {
		display: inline-block;
		font-style: normal;
	}

	.dots.pulse i {
		animation: dot-pulse 1.1s ease-in-out infinite;
	}

	/* a hairline under the code: how long it is good for, or how long until the next */
	.bar {
		margin: 16px auto 0;
		width: 132px;
		height: 3px;
		border-radius: 2px;
		overflow: hidden;
		background: color-mix(in srgb, var(--zd-text) 12%, transparent);
		transition: opacity 240ms ease;

		&.hidden {
			opacity: 0;
		}

		span {
			display: block;
			height: 100%;
			border-radius: inherit;
			background: color-mix(in srgb, var(--zd-text) 55%, transparent);
			transform-origin: left center;
			animation-timing-function: linear;
			animation-fill-mode: both;
		}

		.drain {
			animation-name: bar-drain;
		}

		.fill {
			animation-name: bar-fill;
		}

		.busy {
			width: 36%;
			animation: bar-busy 1.2s ease-in-out infinite;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.dots.pulse i,
		.bar .busy {
			animation: none;
		}
	}

	@keyframes dot-pulse {
		0%,
		60%,
		100% {
			opacity: 0.35;
			transform: translateY(0);
		}
		30% {
			opacity: 1;
			transform: translateY(-5px);
		}
	}

	@keyframes bar-drain {
		from {
			transform: scaleX(1);
		}
		to {
			transform: scaleX(0);
		}
	}

	@keyframes bar-fill {
		from {
			transform: scaleX(0);
		}
		to {
			transform: scaleX(1);
		}
	}

	@keyframes bar-busy {
		from {
			transform: translateX(-100%);
		}
		to {
			transform: translateX(280%);
		}
	}

	.instruction {
		margin-top: 18px;
		font-size: 14px;
		color: var(--zd-text-secondary);
	}

	.links {
		margin-top: 36px;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
	}

	.link {
		padding: 5px 10px;
		border-radius: 7px;
		font-size: 12px;
		color: var(--zd-text-tertiary);
		transition:
			color 120ms ease,
			background-color 120ms ease;

		&:hover {
			color: var(--zd-text);
			background: var(--zd-hover);
		}

		&.strong {
			font-size: 13px;
			font-weight: 500;
			color: var(--zd-text);
		}
	}

	.field {
		margin-top: 32px;
		width: 260px;
		height: 36px;
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 0 6px 0 16px;
		border-radius: 18px;
		background: var(--zd-control-bg);
		box-shadow: var(--zd-control-shadow);
		transition: box-shadow 160ms ease;

		&:focus-within {
			box-shadow:
				var(--zd-control-shadow),
				0 0 0 3.5px hsla(var(--system-color-primary-hsl), 0.12);
		}

		input {
			flex: 1;
			min-width: 0;
			height: 100%;
			border: 0;
			outline: 0;
			background: none;
			font-size: 13px;
			letter-spacing: 0.04em;

			&::placeholder {
				color: var(--zd-text-tertiary);
				letter-spacing: 0;
			}
		}
	}

	.go {
		flex: none;
		width: 26px;
		height: 26px;
		border-radius: 13px;
		background: var(--system-color-primary);
		color: var(--system-color-primary-contrast);
		transition:
			opacity 160ms ease,
			transform 220ms var(--zd-spring);

		&:disabled {
			opacity: 0.15;
			transform: scale(0.9);
		}
	}

	.error {
		margin-top: 10px;
		min-height: 16px;
		font-size: 12px;
		color: var(--zd-red);
		opacity: 0;
		transition: opacity 160ms ease;

		&.visible {
			opacity: 1;
		}
	}

	@keyframes digits-in {
		from {
			opacity: 0;
			filter: blur(6px);
			transform: translateY(4px);
		}
	}

	@keyframes fade {
		from {
			opacity: 0;
		}
	}

	@keyframes shake {
		10%,
		90% {
			transform: translateX(-1px);
		}
		20%,
		80% {
			transform: translateX(3px);
		}
		30%,
		50%,
		70% {
			transform: translateX(-6px);
		}
		40%,
		60% {
			transform: translateX(6px);
		}
	}
</style>
