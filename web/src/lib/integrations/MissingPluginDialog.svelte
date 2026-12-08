<script lang="ts">
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { t } from '#lib/i18n/index.js';

	/**
	 * The form of a card whose type is not in the catalog (a plugin that is
	 * not installed or failed to load, ADR 0021, or an unknown type): its type
	 * and options, read-only. It can still be deleted here, and moved on the
	 * board.
	 */
	let {
		type,
		options,
		onclose,
		ondelete
	}: {
		type: string;
		options: unknown;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	const json = $derived(JSON.stringify(options ?? {}, null, 2));

	/** Starts long options at the top, caret included, not at their end. */
	function atTop(el: HTMLTextAreaElement) {
		el.setSelectionRange(0, 0);
		el.scrollTop = 0;
	}
</script>

<FormDialog
	title={`${$t('edit.editCard')}: ${type}`}
	onapply={() => true}
	readonly
	{onclose}
	{ondelete}
	deleteLabel={$t('edit.deleteCard')}
>
	<p class="hint" data-testid="plugin-missing">
		{$t('edit.pluginMissing', { type })}
	</p>
	<label>
		{$t('edit.pluginOptions')}
		<textarea readonly rows="6" value={json} use:atTop data-testid="plugin-options"></textarea>
	</label>
</FormDialog>

<style>
	textarea {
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
		margin: 0 0 0.75rem;
	}
</style>
