<script lang="ts">
	import { configState } from '#lib/config/state.svelte.js';
	import { problemKey } from '#lib/config/errors.js';
	import type { ConfigDocument, Problem } from '#lib/config/types.js';
	import { t } from '#lib/i18n/index.js';

	/** Called after a file replaced the stored config; `disabled` turns both buttons off. */
	let { onimported, disabled = false }: { onimported?: () => void; disabled?: boolean } = $props();

	let fileInput: HTMLInputElement;
	let dialog: HTMLDialogElement;

	/** File waiting for the user's confirmation. */
	let pending = $state<{ name: string; doc: ConfigDocument } | null>(null);
	let message = $state<{
		key:
			| 'import.notJson'
			| 'import.stale'
			| 'import.failed'
			| 'import.done'
			| 'errors.unauthenticated';
		params?: Record<string, string | number>;
	} | null>(null);
	let problems = $state<{ code: string; details: Problem[] } | null>(null);
	let busy = $state(false);

	function exportConfig() {
		if (configState.redacted) return; // the guest copy is no backup (ADR 0049)
		const blob = new Blob([configState.raw], { type: 'application/json' });
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = `navidock-config-${new Date().toISOString().slice(0, 10)}.json`;
		a.click();
		URL.revokeObjectURL(url);
	}

	async function onFileChosen() {
		const file = fileInput.files?.[0];
		fileInput.value = '';
		if (!file) return;
		message = null;
		problems = null;
		let doc: ConfigDocument;
		try {
			doc = JSON.parse(await file.text()) as ConfigDocument;
		} catch {
			message = { key: 'import.notJson', params: { file: file.name } };
			return;
		}
		pending = { name: file.name, doc };
		dialog.showModal();
	}

	async function confirmImport() {
		if (!pending) return;
		busy = true;
		message = null;
		const error = await configState.replace(pending.doc);
		busy = false;
		if (!error) {
			pending = null;
			dialog.close();
			message = { key: 'import.done' };
			onimported?.();
			return;
		}
		if (error.kind === 'stale') {
			// Someone else saved meanwhile: reload and ask again.
			await configState.load();
			if (configState.status === 'error') {
				// Reload failed: the dashboard shows its own error with retry.
				pending = null;
				dialog.close();
				return;
			}
			message = { key: 'import.stale' };
			return;
		}
		pending = null;
		dialog.close();
		if (error.kind === 'invalid') problems = { code: error.code, details: error.details };
		else if (error.kind === 'unauthenticated') message = { key: 'errors.unauthenticated' };
		else message = { key: 'import.failed', params: { status: error.status } };
	}

	function cancelImport(e?: Event) {
		// Once the PUT is on its way it cannot be taken back.
		if (busy) {
			e?.preventDefault();
			return;
		}
		pending = null;
		message = null;
		dialog.close();
	}
</script>

<div class="actions" role="group" aria-label={$t('menu.label')}>
	<button
		type="button"
		onclick={exportConfig}
		disabled={disabled || configState.status !== 'ready' || configState.redacted}
	>
		{$t('menu.export')}
	</button>
	<button
		type="button"
		onclick={() => fileInput.click()}
		disabled={disabled || configState.status !== 'ready' || configState.redacted}
	>
		{$t('menu.import')}
	</button>
	<input
		bind:this={fileInput}
		type="file"
		accept="application/json,.json"
		hidden
		onchange={onFileChosen}
		data-testid="import-file"
	/>
</div>

<dialog bind:this={dialog} oncancel={cancelImport} aria-labelledby="import-title">
	<h2 id="import-title">{$t('import.confirmTitle')}</h2>
	<p>{$t('import.confirmBody', { file: pending?.name ?? '' })}</p>
	{#if message?.key === 'import.stale'}
		<p role="alert">{$t('import.stale')}</p>
	{/if}
	<div class="buttons">
		<button type="button" onclick={() => cancelImport()} disabled={busy}>
			{$t('import.cancel')}
		</button>
		<button type="button" class="danger" onclick={confirmImport} disabled={busy}>
			{$t('import.confirm')}
		</button>
	</div>
</dialog>

{#if (message && message.key !== 'import.stale') || problems}
	<div class="notice" role="status" data-testid="import-notice">
		{#if message}
			<p>{$t(message.key, message.params)}</p>
		{/if}
		{#if problems}
			<p>{$t('import.invalid')}</p>
			<ul>
				{#if problems.details.length === 0}
					<li>{$t(problemKey(problems.code))}</li>
				{/if}
				{#each problems.details as p, i (i)}
					<li><code>{p.path}</code>: {$t(problemKey(p.code))}</li>
				{/each}
			</ul>
		{/if}
		<button type="button" onclick={() => ((message = null), (problems = null))}>
			{$t('import.dismiss')}
		</button>
	</div>
{/if}

<style>
	.actions {
		display: flex;
		gap: 0.5rem;
	}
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
	.danger {
		background: var(--danger);
		border-color: var(--danger);
		color: #fff;
	}
	dialog {
		max-width: min(28rem, calc(100vw - 2rem));
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		color: inherit;
	}
	.buttons {
		display: flex;
		justify-content: flex-end;
		gap: 0.5rem;
	}
	.notice {
		position: fixed;
		right: 1rem;
		bottom: 1rem;
		max-width: 28rem;
		padding: 1rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		box-shadow: 0 0.5rem 2rem rgb(0 0 0 / 0.2);
	}
</style>
