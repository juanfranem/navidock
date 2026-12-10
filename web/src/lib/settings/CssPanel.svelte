<script lang="ts">
	import { setSetting } from '#lib/config/settings.js';
	import type { Editor } from '#lib/edit/editor.svelte.js';
	import { t } from '#lib/i18n/index.js';

	/**
	 * The user's own CSS, served as /api/custom.css (M2c, ADR 0011). It goes to
	 * the draft as typed; the server checks the size when saving.
	 */
	let { editor }: { editor: Editor } = $props();
</script>

<h1>{$t('settings.css')}</h1>

<label>
	{$t('form.css')}
	<textarea
		value={editor.draft.settings?.customCss ?? ''}
		oninput={(e) => {
			const css = e.currentTarget.value;
			editor.apply((d) => setSetting(d, 'customCss', css.trim() ? css : undefined));
		}}
		rows="16"
		spellcheck="false"
		autocapitalize="off"
		aria-describedby="css-hint"></textarea>
</label>
<p class="hint" id="css-hint">{$t('form.cssHint')}</p>

<style>
	h1 {
		margin: 0 0 1rem;
		font-size: 1.25rem;
	}
	label {
		display: grid;
		gap: 0.25rem;
		font-size: 0.875rem;
	}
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
	.hint {
		margin: 0.25rem 0 0;
		color: var(--muted);
		font-size: 0.8125rem;
	}
</style>
