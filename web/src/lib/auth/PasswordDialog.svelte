<script lang="ts">
	import { changePassword } from '#lib/api/auth.js';
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import { authMessage, fieldMessage, type Message } from './messages.js';

	/** Changes the signed-in user's own password (M3b2, AC6). */
	let { name, onchanged, onclose }: { name: string; onchanged: () => void; onclose: () => void } =
		$props();

	let current = $state('');
	let next = $state('');
	let repeat = $state('');
	let currentError = $state<MessageKey | null>(null);
	let nextError = $state<MessageKey | null>(null);
	let repeatError = $state<MessageKey | null>(null);
	let message = $state<Message | null>(null);

	async function apply(): Promise<boolean> {
		currentError = nextError = repeatError = null;
		message = null;
		if ([...next].length < 8) nextError = 'auth.passwordTooShort';
		else if (next !== repeat) repeatError = 'auth.mismatch';
		if (nextError || repeatError) return false;
		const res = await changePassword(name, current, next);
		current = next = repeat = '';
		if (res.ok) {
			onchanged();
			return true;
		}
		const e = res.error;
		if (e.kind === 'invalid_credentials') currentError = 'auth.wrongCurrent';
		else if (e.kind === 'invalid') nextError = fieldMessage(e.details[0]?.code ?? '');
		else message = authMessage(e);
		return false;
	}
</script>

<FormDialog title={$t('auth.changePassword')} onapply={apply} {onclose}>
	<input type="text" name="username" autocomplete="username" value={name} hidden readonly />
	<label>
		{$t('auth.currentPassword')}
		<input
			type="password"
			autocomplete="current-password"
			bind:value={current}
			aria-invalid={currentError ? 'true' : undefined}
			aria-describedby={currentError ? 'pw-current-error' : undefined}
		/>
	</label>
	{#if currentError}<span class="error" id="pw-current-error">{$t(currentError)}</span>{/if}
	<label>
		{$t('auth.newPassword')}
		<input
			type="password"
			autocomplete="new-password"
			bind:value={next}
			aria-invalid={nextError ? 'true' : undefined}
			aria-describedby={nextError ? 'pw-new-error' : undefined}
		/>
	</label>
	{#if nextError}<span class="error" id="pw-new-error">{$t(nextError)}</span>{/if}
	<label>
		{$t('auth.repeatPassword')}
		<input
			type="password"
			autocomplete="new-password"
			bind:value={repeat}
			aria-invalid={repeatError ? 'true' : undefined}
			aria-describedby={repeatError ? 'pw-repeat-error' : undefined}
		/>
	</label>
	{#if repeatError}<span class="error" id="pw-repeat-error">{$t(repeatError)}</span>{/if}
	{#if message}<p class="error" role="alert">{$t(message.key, message.params)}</p>{/if}
</FormDialog>
