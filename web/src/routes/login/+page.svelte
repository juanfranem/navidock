<script lang="ts">
	import { onMount } from 'svelte';
	import { goto, replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import { login, safeReturnPath, ssoLoginURL } from '#lib/api/auth.js';
	import { authMessage, ssoErrorMessage, type Message } from '#lib/auth/messages.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import { t } from '#lib/i18n/index.js';

	let username = $state('');
	let password = $state('');
	let busy = $state(false);
	let usernameInput: HTMLInputElement;
	let message = $state<Message | null>(null);
	onMount(() => {
		usernameInput.focus();
		// A failed single sign-on comes back here with a code (M3e): show it
		// once, then drop it from the address bar.
		const code = page.url.searchParams.get('sso_error');
		if (code !== null) {
			message = { key: ssoErrorMessage(code) };
			const url = new URL(page.url.href);
			url.searchParams.delete('sso_error');
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- the current page, minus one parameter
			void replaceState(url, page.state);
		}
	});

	const next = $derived(safeReturnPath(page.url.searchParams.get('next')));

	// Nothing to sign in to while login is off, or when already signed in.
	$effect(() => {
		const s = sessionState.current;
		if (sessionState.loaded && (!s.enabled || s.user))
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- next is a same-site path checked by safeReturnPath
			void goto(next, { replaceState: true });
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		busy = true;
		message = null;
		const res = await login(username, password);
		password = '';
		if (res.ok || res.error.kind === 'login_disabled') {
			// The session change redirects to `next` (effect above) and the
			// layout reloads the dashboard for the signed-in user.
			await sessionState.load();
			busy = false;
			return;
		}
		busy = false;
		message = authMessage(res.error);
	}
</script>

<form class="login" method="post" onsubmit={submit}>
	<h1>{$t('auth.loginTitle')}</h1>
	<label>
		{$t('auth.username')}
		<input
			name="username"
			bind:this={usernameInput}
			autocomplete="username"
			autocapitalize="none"
			spellcheck="false"
			required
			bind:value={username}
		/>
	</label>
	<label>
		{$t('auth.password')}
		<input
			name="password"
			type="password"
			autocomplete="current-password"
			required
			bind:value={password}
		/>
	</label>
	{#if message}
		<p class="error" role="alert">{$t(message.key, message.params)}</p>
	{/if}
	<button type="submit" disabled={busy}>{$t('auth.signIn')}</button>
	{#if sessionState.current.sso}
		<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- a server route, not a page -->
		<a class="sso" href={ssoLoginURL(next)} data-sveltekit-reload>
			{$t('auth.ssoSignIn', { name: sessionState.current.sso.name })}
		</a>
	{/if}
</form>

<style>
	.login {
		display: grid;
		gap: 0.75rem;
		width: min(22rem, calc(100vw - 2rem));
		margin: 15vh auto 0;
		padding: 1.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--card-bg);
	}
	h1 {
		margin: 0 0 0.5rem;
		font-size: 1.25rem;
	}
	label {
		display: grid;
		gap: 0.25rem;
		font-size: 0.875rem;
	}
	input {
		padding: 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--bg);
		color: inherit;
		font: inherit;
	}
	.error {
		margin: 0;
		color: var(--danger);
		font-size: 0.875rem;
	}
	button {
		padding: 0.5rem 0.75rem;
		border: 1px solid var(--btn-border);
		border-radius: var(--radius-md);
		background: var(--btn-bg);
		color: var(--btn-fg);
		font: inherit;
		cursor: pointer;
	}
	.sso {
		padding: 0.5rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		color: inherit;
		text-align: center;
		text-decoration: none;
	}
	.sso:hover {
		border-color: var(--accent);
	}
	button:disabled {
		opacity: 0.5;
		cursor: default;
	}
</style>
