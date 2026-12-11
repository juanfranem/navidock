<script lang="ts">
	import { getAuthSettings, putAuthSettings, type AuthSettings } from '#lib/api/auth.js';
	import { authMessage, fieldMessage, type Message } from '#lib/auth/messages.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import UsersPanel from '#lib/auth/UsersPanel.svelte';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import { toasts } from '#lib/toast/toasts.svelte.js';

	/**
	 * "Users and login" (M3b2, AC7; a settings section since M22f). Saved straight
	 * to the server, not to the dashboard draft: credentials never travel with
	 * the config, so the page's Save button does not apply to them.
	 */

	let loaded = $state<AuthSettings | null>(null);
	let enabled = $state(false);
	let guestView = $state(false);
	let username = $state('');
	let password = $state('');
	let repeat = $state('');
	let fieldErrors = $state<{ username?: MessageKey; password?: MessageKey; repeat?: MessageKey }>(
		{}
	);
	let message = $state<Message | null>(null);
	let applied = $state(false);

	void getAuthSettings().then((res) => {
		if (!res.ok) {
			message = authMessage(res.error);
			return;
		}
		loaded = res.value;
		enabled = res.value.enabled;
		guestView = res.value.guestView;
	});

	// Turning login on asks for credentials: a new admin, or an existing user.
	const turningOn = $derived(loaded !== null && enabled && !loaded.enabled);

	async function apply(): Promise<boolean> {
		if (!loaded) return false;
		fieldErrors = {};
		message = null;
		applied = false;
		if (turningOn && !loaded.hasUsers) {
			if ([...password].length < 8) fieldErrors.password = 'auth.passwordTooShort';
			else if (password !== repeat) fieldErrors.repeat = 'auth.mismatch';
			if (fieldErrors.password || fieldErrors.repeat) return false;
		}
		const res = await putAuthSettings({
			enabled,
			guestView: enabled && guestView,
			...(turningOn ? { admin: { username, password } } : {})
		});
		password = repeat = '';
		if (!res.ok) {
			const e = res.error;
			if (e.kind === 'invalid') {
				for (const d of e.details) {
					const field = d.path === 'admin.username' ? 'username' : 'password';
					fieldErrors[field] = fieldMessage(d.code);
				}
			} else {
				const m = authMessage(e);
				message = m;
				toasts.push({ kind: 'error', text: $t(m.key, m.params) });
			}
			return false;
		}
		// The saved state is the new baseline: a user list appears once login is on.
		// Turning login on created the first administrator if there was none.
		loaded = {
			...loaded,
			enabled,
			guestView: enabled && guestView,
			hasUsers: loaded.hasUsers || turningOn
		};
		await sessionState.load();
		applied = true;
		toasts.push({ kind: 'ok', text: $t('settings.applied') });
		return true;
	}

	let busy = $state(false);
	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		busy = true;
		try {
			await apply();
		} finally {
			busy = false;
		}
	}

	// Removing your own user signed you out: the layout reacts to the new session.
	async function removedSelf() {
		await sessionState.load();
	}
</script>

<h1>{$t('settings.users')}</h1>
<p class="hint" data-testid="saved-at-once">{$t('settings.savedAtOnce')}</p>

<form onsubmit={submit} novalidate>
	{#if !loaded && !message}
		<p role="status">{$t('auth.loading')}</p>
	{:else if loaded}
		<label class="check">
			<input type="checkbox" bind:checked={enabled} aria-describedby="login-hint" />
			{$t('auth.requireLogin')}
		</label>
		<span class="hint tight" id="login-hint">{$t('auth.requireLoginHint')}</span>
		{#if enabled}
			<label class="check">
				<input type="checkbox" bind:checked={guestView} aria-describedby="guest-hint" />
				{$t('auth.guestView')}
			</label>
			<span class="hint tight" id="guest-hint">{$t('auth.guestViewHint')}</span>
		{/if}
		{#if loaded.enabled}
			<UsersPanel
				self={sessionState.current.user?.name.toLowerCase() ?? null}
				onremovedself={removedSelf}
			/>
		{/if}
		{#if turningOn}
			<p class="hint">{$t(loaded.hasUsers ? 'auth.existingUser' : 'auth.firstAdmin')}</p>
			<label>
				{$t('auth.username')}
				<input
					autocomplete="username"
					autocapitalize="none"
					spellcheck="false"
					bind:value={username}
					aria-invalid={fieldErrors.username ? 'true' : undefined}
					aria-describedby={fieldErrors.username ? 'login-username-error' : undefined}
				/>
			</label>
			{#if fieldErrors.username}<span class="error" id="login-username-error">
					{$t(fieldErrors.username)}
				</span>{/if}
			<label>
				{$t('auth.password')}
				<input
					type="password"
					autocomplete={loaded.hasUsers ? 'current-password' : 'new-password'}
					bind:value={password}
					aria-invalid={fieldErrors.password ? 'true' : undefined}
					aria-describedby={fieldErrors.password ? 'login-password-error' : undefined}
				/>
			</label>
			{#if fieldErrors.password}<span class="error" id="login-password-error">
					{$t(fieldErrors.password)}
				</span>{/if}
			{#if !loaded.hasUsers}
				<label>
					{$t('auth.repeatPassword')}
					<input
						type="password"
						autocomplete="new-password"
						bind:value={repeat}
						aria-invalid={fieldErrors.repeat ? 'true' : undefined}
						aria-describedby={fieldErrors.repeat ? 'login-repeat-error' : undefined}
					/>
				</label>
				{#if fieldErrors.repeat}<span class="error" id="login-repeat-error">
						{$t(fieldErrors.repeat)}
					</span>{/if}
			{/if}
		{/if}
	{/if}
	{#if message}<p class="error" role="alert">{$t(message.key, message.params)}</p>{/if}
	{#if loaded}
		<button type="submit" class="primary" disabled={busy}>{$t('form.apply')}</button>
	{/if}
	<p class="hint" aria-live="polite" data-testid="login-applied">
		{#if applied}{$t('settings.applied')}{/if}
	</p>
</form>

<style>
	h1 {
		margin: 0 0 0.5rem;
		font-size: 1.25rem;
	}
	.hint {
		display: block;
		margin: 0 0 0.75rem;
		color: var(--muted);
		font-size: 0.8125rem;
	}
	form :global(label) {
		display: grid;
		gap: 0.25rem;
		margin-bottom: 0.75rem;
		font-size: 0.875rem;
	}
	form :global(label.check) {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	.tight {
		margin-top: -0.5rem;
	}
	form :global(input:not([type='checkbox'])) {
		padding: 0.375rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
	}
	form :global([aria-invalid='true']) {
		border-color: var(--danger);
	}
	.error {
		margin: -0.5rem 0 0.75rem;
		color: var(--danger);
		font-size: 0.8125rem;
	}
	.primary {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--btn-border);
		border-radius: var(--radius-md);
		background: var(--btn-bg);
		color: var(--btn-fg);
		font: inherit;
		cursor: pointer;
	}
</style>
