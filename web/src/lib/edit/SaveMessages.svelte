<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import { t } from '#lib/i18n/index.js';
	import type { Editor } from './editor.svelte.js';
	import { locate } from './paths.js';
	import { secretFailedText } from './secretFailed.js';

	/**
	 * What a failed save says: validation problems and a key that was not stored.
	 * Rendered after the sticky toolbar, so a long list scrolls away instead of
	 * covering the page (ADR 0088).
	 */
	let {
		editor,
		onconnection
	}: {
		editor: Editor;
		/** Opens a connection's form; the "key not saved" message links to it. */
		onconnection?: (id: string) => void;
	} = $props();

	const untitled = $derived($t('edit.untitledSection'));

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
</script>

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
		{secretFailedText($t, editor, f)}
		{#if onconnection}
			<button type="button" onclick={() => onconnection(f.connection)}>
				{$t('connections.title')}
			</button>
		{/if}
	</p>
{/if}

<style>
	.problems {
		margin: 0 0 1rem;
		padding: 0.75rem 1rem;
		border: 1px solid var(--danger);
		border-radius: var(--radius-lg);
		color: var(--danger);
	}
	button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.problems p {
		margin: 0 0 0.25rem;
	}
</style>
