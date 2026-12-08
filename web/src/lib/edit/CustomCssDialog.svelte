<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';

	/** The user's own CSS, served as /api/custom.css (M2c, ADR 0011). */
	let {
		value,
		onapply,
		onclose
	}: {
		value: string;
		onapply: (css: string | undefined) => void;
		onclose: () => void;
	} = $props();

	/** Same limit as the server (config.MaxCustomCSS), in UTF-8 bytes. */
	const MAX_BYTES = 64 * 1024;

	// svelte-ignore state_referenced_locally
	let css = $state(value);
	let touched = $state(false);
	const problem = $derived(
		new TextEncoder().encode(css).length > MAX_BYTES ? 'too_long' : undefined
	);

	function apply(): boolean {
		touched = true;
		if (problem) return false;
		onapply(css.trim() ? css : undefined);
		return true;
	}
</script>

<FormDialog title={$t('edit.customCss')} onapply={apply} {onclose}>
	<label>
		{$t('form.css')}
		<textarea
			bind:value={css}
			rows="14"
			spellcheck="false"
			autocapitalize="off"
			aria-invalid={touched && !!problem}
			aria-describedby="css-hint err-css"></textarea>
	</label>
	{#if touched && problem}
		<span class="error" id="err-css">{$t(problemKey(problem))}</span>
	{/if}
	<span class="hint" id="css-hint">{$t('form.cssHint')}</span>
</FormDialog>

<style>
	textarea {
		width: 100%;
		padding: 0.375rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font-family: ui-monospace, monospace;
		font-size: 0.8125rem;
		resize: vertical;
	}
	textarea[aria-invalid='true'] {
		border-color: var(--danger);
	}
</style>
