<script lang="ts">
	import { editMode } from '#lib/config/mode.svelte.js';
	import CardPreview from '#lib/edit/CardPreview.svelte';
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import type { IntegrationValue } from '#lib/edit/types.js';
	import { locale, t } from '#lib/i18n/index.js';
	import type { CardEntry } from './catalog.svelte.js';
	import { connectionProblems } from './connections.js';
	import { canonicalOptions, validateOptions } from './fields.js';
	import SchemaForm from './SchemaForm.svelte';
	import { integrationText } from './text.js';

	let {
		entry,
		value,
		id,
		isNew,
		inList = false,
		onapply,
		onclose,
		ondelete
	}: {
		entry: CardEntry;
		value: IntegrationValue;
		/** The card's id when it is already in the draft (it then has values of its own). */
		id?: string;
		isNew: boolean;
		/** The card is in a list section, where width and height have no effect. */
		inList?: boolean;
		onapply: (v: IntegrationValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	const fields = $derived(entry.spec.fields);

	// Editable copy; the draft changes only on "Apply". Lists are edited as rows.
	// svelte-ignore state_referenced_locally
	let values = $state<Record<string, unknown>>(
		Object.fromEntries(
			entry.spec.fields.map((f) => {
				const v = Object.hasOwn(value.options, f.key) ? value.options[f.key] : undefined;
				return [f.key, f.type === 'list' && !Array.isArray(v) ? [] : $state.snapshot(v)];
			})
		)
	);
	// svelte-ignore state_referenced_locally
	let w = $state(value.w);
	// svelte-ignore state_referenced_locally
	let h = $state(value.h);
	// svelte-ignore state_referenced_locally
	let variant = $state(value.variant === 'stat' && entry.spec.stat ? 'stat' : 'compact');
	let touched = $state(false);

	/** What would be saved: addresses trimmed, as the link form does. */
	const options = $derived.by(() => {
		const out: Record<string, unknown> = {};
		for (const f of fields) {
			let v = values[f.key];
			if (f.type === 'url' && typeof v === 'string') v = v.trim();
			if (f.type === 'list' && f.items === 'url' && Array.isArray(v))
				v = (v as unknown[]).map((s) => (typeof s === 'string' ? s.trim() : s));
			if (v !== undefined) out[f.key] = v;
		}
		return out;
	});
	// The server's connection checks (ADR 0023, ADR 0060), against the draft.
	const problems = $derived.by(() => {
		const found = validateOptions(fields, options, 'options');
		const conns = editMode.editor?.draft.connections ?? [];
		for (const p of connectionProblems(fields, options, conns, entry.manifest.id))
			if (!found.some((q) => q.path === p.path)) found.push(p);
		return found;
	});

	function apply(): boolean {
		touched = true;
		if (problems.length > 0) return false;
		onapply({
			type: entry.spec.type,
			options: canonicalOptions(fields, options),
			w,
			h,
			variant: variant === 'stat' ? 'stat' : 'compact'
		});
		return true;
	}

	const typeLabel = $derived(integrationText(entry.manifest, entry.spec.labelKey, $locale));
</script>

{#snippet preview()}
	<CardPreview
		type={entry.spec.type}
		{id}
		{w}
		{h}
		variant={variant === 'stat' ? 'stat' : 'compact'}
		{options}
		layout={inList ? 'list' : 'grid'}
	/>
{/snippet}

<FormDialog
	variant="panel"
	{preview}
	title={`${$t(isNew ? 'edit.newCard' : 'edit.editCard')}: ${typeLabel}`}
	onapply={apply}
	{onclose}
	{ondelete}
	deleteLabel={$t('edit.deleteCard')}
>
	{#if entry.spec.private}<p class="hint" data-testid="private-hint">{$t('form.private')}</p>{/if}
	<SchemaForm {fields} manifest={entry.manifest} bind:values {problems} {touched} />
	{#if entry.spec.stat}
		<label>
			{$t('form.variant')}
			<select bind:value={variant}>
				<option value="compact">{$t('form.variant.compact')}</option>
				<option value="stat">{$t('form.variant.stat')}</option>
			</select>
		</label>
	{/if}
	{#if !inList}
		<div class="row">
			<label>
				{$t('form.w')}
				<select bind:value={w}>
					{#each [1, 2, 3, 4] as n (n)}<option value={n}>{n}</option>{/each}
				</select>
			</label>
			<label>
				{$t('form.h')}
				<select bind:value={h}>
					{#each [1, 2, 3, 4] as n (n)}<option value={n}>{n}</option>{/each}
				</select>
			</label>
		</div>
	{/if}
</FormDialog>
