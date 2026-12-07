<script lang="ts">
	import { resetPassword } from '#lib/api/auth.js';
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import { authMessage, fieldMessage, type Message } from './messages.js';

	/**
	 * Sets a new password for another user (M3c), without their current one;
	 * the server ends all of that user's sessions.
	 */
	let { name, ondone, onclose }: { name: string; ondone: () => void; onclose: () => void } =
		$props();

	let next = $state('');
	let repeat = $state('');
	let nextError = $state<MessageKey | null>(null);
	let repeatError = $state<MessageKey | null>(null);
	let message = $state<Message | null>(null);

	async function apply(): Promise<boolean> {
		nextError = repeatError = null;
		message = null;
		if ([...next].length < 8) nextError = 'auth.passwordTooShort';
		else if (next !== repeat) repeatError = 'auth.mismatch';
		if (nextError || repeatError) return false;
		const res = await resetPassword(name, next);
		next = repeat = '';
		if (res.ok) {
			ondone();
			return true;
		}
		const e = res.error;
		if (e.kind === 'invalid') nextError = fieldMessage(e.details[0]?.code ?? '');
		else message = authMessage(e);
		return false;
	}
</script>

<FormDialog title={$t('auth.resetPasswordFor', { name })} onapply={apply} {onclose}>
	<p class="hint">{$t('auth.resetHint')}</p>
	<label>
		{$t('auth.newPassword')}
		<input
			type="password"
			autocomplete="new-password"
			bind:value={next}
			aria-invalid={nextError ? 'true' : undefined}
			aria-describedby={nextError ? 'reset-new-error' : undefined}
		/>
	</label>
	{#if nextError}<span class="error" id="reset-new-error">{$t(nextError)}</span>{/if}
	<label>
		{$t('auth.repeatPassword')}
		<input
			type="password"
			autocomplete="new-password"
			bind:value={repeat}
			aria-invalid={repeatError ? 'true' : undefined}
			aria-describedby={repeatError ? 'reset-repeat-error' : undefined}
		/>
	</label>
	{#if repeatError}<span class="error" id="reset-repeat-error">{$t(repeatError)}</span>{/if}
	{#if message}<p class="error" role="alert">{$t(message.key, message.params)}</p>{/if}
</FormDialog>
