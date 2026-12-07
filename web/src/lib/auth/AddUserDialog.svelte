<script lang="ts">
	import { addUser } from '#lib/api/auth.js';
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import { authMessage, fieldMessage, type Message } from './messages.js';

	/** Adds a user (M3c): same name and password rules as the first admin. */
	let { onadded, onclose }: { onadded: (name: string) => void; onclose: () => void } = $props();

	let username = $state('');
	let password = $state('');
	let repeat = $state('');
	let errors = $state<{ username?: MessageKey; password?: MessageKey; repeat?: MessageKey }>({});
	let message = $state<Message | null>(null);

	async function apply(): Promise<boolean> {
		errors = {};
		message = null;
		if ([...password].length < 8) errors.password = 'auth.passwordTooShort';
		else if (password !== repeat) errors.repeat = 'auth.mismatch';
		if (errors.password || errors.repeat) return false;
		const res = await addUser(username, password);
		if (res.ok) {
			onadded(res.value);
			return true;
		}
		const e = res.error;
		// A taken or invalid name alone keeps the typed passwords.
		if (e.kind !== 'invalid' || e.details.some((d) => d.path !== 'username')) {
			password = repeat = '';
		}
		if (e.kind === 'invalid') {
			for (const d of e.details) {
				errors[d.path === 'username' ? 'username' : 'password'] = fieldMessage(d.code);
			}
		} else {
			message = authMessage(e);
		}
		return false;
	}
</script>

<FormDialog title={$t('auth.addUser')} onapply={apply} {onclose}>
	<label>
		{$t('auth.username')}
		<input
			autocomplete="off"
			autocapitalize="none"
			spellcheck="false"
			bind:value={username}
			aria-invalid={errors.username ? 'true' : undefined}
			aria-describedby={errors.username ? 'add-username-error' : undefined}
		/>
	</label>
	{#if errors.username}<span class="error" id="add-username-error">{$t(errors.username)}</span>{/if}
	<label>
		{$t('auth.password')}
		<input
			type="password"
			autocomplete="new-password"
			bind:value={password}
			aria-invalid={errors.password ? 'true' : undefined}
			aria-describedby={errors.password ? 'add-password-error' : undefined}
		/>
	</label>
	{#if errors.password}<span class="error" id="add-password-error">{$t(errors.password)}</span>{/if}
	<label>
		{$t('auth.repeatPassword')}
		<input
			type="password"
			autocomplete="new-password"
			bind:value={repeat}
			aria-invalid={errors.repeat ? 'true' : undefined}
			aria-describedby={errors.repeat ? 'add-repeat-error' : undefined}
		/>
	</label>
	{#if errors.repeat}<span class="error" id="add-repeat-error">{$t(errors.repeat)}</span>{/if}
	{#if message}<p class="error" role="alert">{$t(message.key, message.params)}</p>{/if}
</FormDialog>
