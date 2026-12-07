<script lang="ts">
	import { getAuthSettings, putAuthSettings, type AuthSettings } from '#lib/api/auth.js';
	import { authMessage, fieldMessage, type Message } from '#lib/auth/messages.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import UsersPanel from '#lib/auth/UsersPanel.svelte';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';

	/**
	 * "Users & login" (M3b2, AC7). Saved straight to the server, not to the
	 * dashboard draft: credentials never travel with the config.
	 */
	let { onclose }: { onclose: () => void } = $props();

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
				message = authMessage(e);
			}
			return false;
		}
		await sessionState.load();
		return true;
	}

	// Removing your own user signed you out: the layout reacts to the new session.
	async function removedSelf() {
		onclose();
		await sessionState.load();
	}
</script>

<FormDialog title={$t('edit.usersLogin')} onapply={apply} {onclose}>
	{#if !loaded && !message}
		<p role="status">{$t('auth.loading')}</p>
	{:else if loaded}
		<label class="check">
			<input type="checkbox" bind:checked={enabled} aria-describedby="login-hint" />
			{$t('auth.requireLogin')}
		</label>
		<span class="hint" id="login-hint">{$t('auth.requireLoginHint')}</span>
		{#if enabled}
			<label class="check">
				<input type="checkbox" bind:checked={guestView} aria-describedby="guest-hint" />
				{$t('auth.guestView')}
			</label>
			<span class="hint" id="guest-hint">{$t('auth.guestViewHint')}</span>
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
</FormDialog>

<style>
	.hint {
		display: block;
		margin: -0.5rem 0 0.75rem;
	}
</style>
