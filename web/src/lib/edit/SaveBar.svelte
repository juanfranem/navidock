<script lang="ts">
	import type { ConnectionError } from '#lib/api/connections.js';
	import { problemKey } from '#lib/config/errors.js';
	import { configState } from '#lib/config/state.svelte.js';
	import { t } from '#lib/i18n/index.js';
	import type { Editor } from './editor.svelte.js';
	import { locate } from './paths.js';

	/**
	 * Save and Cancel, what a failed save says (validation problems, a key that
	 * was not stored) and the conflict dialog. Shared by the board editor and the
	 * settings page (ADR 0088).
	 */
	let {
		editor,
		onsaved,
		onleave,
		onconnection
	}: {
		editor: Editor;
		/** The draft (and its secrets) reached the server. */
		onsaved: () => void;
		/** The user cancelled, or reloaded after a conflict: leave the editor. */
		onleave: () => void;
		/** Opens a connection's form; the "key not saved" message links to it. */
		onconnection?: (id: string) => void;
	} = $props();

	const untitled = $derived($t('edit.untitledSection'));

	function cancel() {
		if (editor.dirty && !confirm($t('edit.discardConfirm'))) return;
		onleave();
	}

	async function save() {
		if (await editor.save()) onsaved();
	}

	async function reload() {
		await configState.load();
		onleave();
	}

	async function overwrite() {
		if (await editor.overwrite()) onsaved();
	}

	// --- 422 problems, mapped to what they point at ---
	const located = $derived(
		editor.failure?.kind === 'invalid'
			? editor.failure.problems.map((p) => ({
					...locate((editor.failure as { sent: typeof editor.draft }).sent, p.path, untitled),
					code: p.code
				}))
			: []
	);
	/** Translated name of the field a problem path ends in, if it is a form field. */
	const FIELDS = {
		label: 'form.label',
		url: 'form.url',
		icon: 'form.icon',
		title: 'form.title',
		slug: 'form.slug',
		span: 'form.span',
		w: 'form.w',
		h: 'form.h',
		customCss: 'form.css'
	} as const;
	function fieldName(field: string): string {
		const last = field.split('.').pop() ?? '';
		return Object.hasOwn(FIELDS, last) ? $t(FIELDS[last as keyof typeof FIELDS]) : '';
	}
	/** Why a connection's key was not saved, translated. */
	function secretReason(e: ConnectionError): string {
		switch (e.kind) {
			case 'unauthenticated':
				return $t('errors.unauthenticated');
			case 'unknown_connection':
				return $t('problem.unknown_connection');
			case 'invalid':
				return $t(problemKey(e.details[0]?.code ?? e.code));
			default:
				return $t('edit.saveFailed', { status: e.status });
		}
	}

	const showModal = (d: HTMLDialogElement) => d.showModal();
</script>

<button type="button" onclick={cancel}>{$t('edit.cancel')}</button>
<button type="button" class="primary" onclick={save} disabled={!editor.dirty || editor.saving}>
	{$t(editor.saving ? 'edit.saving' : 'edit.save')}
</button>

{#if editor.failure?.kind === 'invalid'}
	<div class="problems" role="alert" data-testid="save-problems">
		<p>{$t('edit.problems')}</p>
		<ul>
			{#each located as l, i (i)}
				<li>
					{[l.where.join(' › '), fieldName(l.field)].filter(Boolean).join(' · ')}{l.where.length ||
					fieldName(l.field)
						? ': '
						: ''}{$t(problemKey(l.code))}
				</li>
			{/each}
		</ul>
	</div>
{:else if editor.failure?.kind === 'unauthenticated'}
	<p class="problems" role="alert">{$t('errors.unauthenticated')}</p>
{:else if editor.failure?.kind === 'http'}
	<p class="problems" role="alert">{$t('edit.saveFailed', { status: editor.failure.status })}</p>
{:else if editor.failure?.kind === 'secret'}
	{@const f = editor.failure}
	<p class="problems" role="alert">
		{$t('connections.secretFailed', {
			name: editor.draft.connections?.find((c) => c.id === f.connection)?.name ?? f.connection,
			reason: secretReason(f.error)
		})}
		{#if onconnection}
			<button type="button" onclick={() => onconnection(f.connection)}>
				{$t('connections.title')}
			</button>
		{/if}
	</p>
{/if}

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
	.problems {
		flex: 0 0 100%;
		margin: 0;
		padding: 0.75rem 1rem;
		border: 1px solid var(--danger);
		border-radius: var(--radius-lg);
		color: var(--danger);
	}
	.problems p {
		margin: 0 0 0.25rem;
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
