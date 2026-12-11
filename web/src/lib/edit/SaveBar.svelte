<script lang="ts">
	import { configState } from '#lib/config/state.svelte.js';
	import { t } from '#lib/i18n/index.js';
	import { toasts } from '#lib/toast/toasts.svelte.js';
	import type { Editor } from './editor.svelte.js';
	import { secretFailedText } from './secretFailed.js';

	/**
	 * Save and Cancel and the conflict dialog. What a failed save says lives in
	 * SaveMessages, outside the sticky toolbar. Shared by the board editor and
	 * the settings page (ADR 0088).
	 */
	let {
		editor,
		onsaved,
		onleave
	}: {
		editor: Editor;
		/** The draft (and its secrets) reached the server. */
		onsaved: () => void;
		/** The user cancelled, or reloaded after a conflict: leave the editor. */
		onleave: () => void;
	} = $props();

	function cancel() {
		if (editor.dirty && !confirm($t('edit.discardConfirm'))) return;
		onleave();
	}

	function saved() {
		toasts.push({ kind: 'ok', text: $t('toast.saved') });
		onsaved();
	}

	/**
	 * A failure with no place of its own on the page (unlike validation, the
	 * conflict dialog or a login prompt), an HTTP error or a key that was not
	 * stored, is also said in a toast. The inline text stays (SaveMessages).
	 */
	function failed() {
		const f = editor.failure;
		if (f?.kind === 'http') {
			toasts.push({
				kind: 'error',
				text: f.status === 0 ? $t('toast.unreachable') : $t('edit.saveFailed', { status: f.status })
			});
		} else if (f?.kind === 'secret') {
			toasts.push({ kind: 'error', text: secretFailedText($t, editor, f) });
		}
	}

	async function save() {
		if (await editor.save()) saved();
		else failed();
	}

	async function reload() {
		await configState.load();
		onleave();
	}

	async function overwrite() {
		if (await editor.overwrite()) saved();
		else failed();
	}

	const showModal = (d: HTMLDialogElement) => d.showModal();
</script>

<button type="button" onclick={cancel}>{$t('edit.cancel')}</button>
<button type="button" class="primary" onclick={save} disabled={!editor.dirty || editor.saving}>
	{$t(editor.saving ? 'edit.saving' : 'edit.save')}
</button>

{#if editor.failure?.kind === 'stale'}
	<dialog
		use:showModal
		oncancel={(e) => e.preventDefault()}
		class="conflict"
		role="alertdialog"
		aria-labelledby="conflict-title"
		aria-describedby="conflict-body"
	>
		<h2 id="conflict-title">{$t('edit.conflictTitle')}</h2>
		<p id="conflict-body">{$t('edit.conflictBody')}</p>
		<div class="buttons">
			<button type="button" onclick={reload}>{$t('edit.reload')}</button>
			<button type="button" class="primary" onclick={overwrite}>{$t('edit.overwrite')}</button>
		</div>
	</dialog>
{/if}

<style>
	button {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	button:disabled {
		opacity: 0.5;
		cursor: default;
	}
	.primary {
		background: var(--btn-bg);
		border-color: var(--btn-border);
		color: var(--btn-fg);
	}
	.conflict {
		width: min(28rem, calc(100vw - 2rem));
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		color: inherit;
		box-shadow: 0 0.5rem 2rem rgb(0 0 0 / 0.3);
	}
	.buttons {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.5rem;
	}
</style>
