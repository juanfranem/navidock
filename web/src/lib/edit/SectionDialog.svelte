<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import { validateSection } from '#lib/config/validate.js';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import Glyph from '#lib/icons/Glyph.svelte';
	import { GLYPH_IDS, glyphLabelKey, type GlyphId } from '#lib/icons/glyphs.js';
	import FormDialog from './FormDialog.svelte';
	import type { SectionValue } from './types.js';

	let {
		value,
		isNew,
		onapply,
		onclose,
		ondelete
	}: {
		value: SectionValue;
		isNew: boolean;
		onapply: (v: SectionValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// svelte-ignore state_referenced_locally
	let title = $state(value.title);
	// svelte-ignore state_referenced_locally
	let span = $state(value.span);
	// svelte-ignore state_referenced_locally
	let layout = $state(value.layout);
	// svelte-ignore state_referenced_locally
	let icon = $state<GlyphId | undefined>(value.icon);
	let touched = $state(false);
	const problems = $derived(validateSection({ title, icon }));

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length) return false;
		onapply({ title: title.trim(), span, layout, icon });
		return true;
	}
</script>

<FormDialog
	title={$t(isNew ? 'edit.newSection' : 'edit.editSectionTitle')}
	onapply={apply}
	{onclose}
	{ondelete}
	deleteLabel={$t('edit.deleteSection')}
>
	<label>
		{$t('form.title')}
		<input
			bind:value={title}
			maxlength="200"
			aria-invalid={touched && !!problems.title}
			aria-describedby="err-title"
		/>
	</label>
	{#if touched && problems.title}
		<span class="error" id="err-title">{$t(problemKey(problems.title))}</span>
	{/if}
	<label>
		{$t('form.span')}
		<select bind:value={span}>
			{#each [1, 2, 3, 4] as n (n)}<option value={n}>{n}</option>{/each}
		</select>
	</label>
	<label>
		{$t('form.layout')}
		<select bind:value={layout}>
			<option value="grid">{$t('form.layout.grid')}</option>
			<option value="list">{$t('form.layout.list')}</option>
		</select>
	</label>
	<fieldset class="icons">
		<legend>{$t('form.sectionIcon')}</legend>
		<div class="choices">
			<label class="choice none">
				<input
					type="radio"
					name="section-icon"
					checked={!icon}
					onchange={() => (icon = undefined)}
				/>
				<span>{$t('form.sectionIcon.none')}</span>
			</label>
			{#each GLYPH_IDS as id (id)}
				{@const name = $t(glyphLabelKey(id) as MessageKey)}
				<label class="choice" title={name}>
					<input
						type="radio"
						name="section-icon"
						aria-label={name}
						checked={icon === id}
						onchange={() => (icon = id)}
					/>
					<Glyph {id} size={20} />
				</label>
			{/each}
		</div>
	</fieldset>
</FormDialog>

<style>
	.icons {
		min-width: 0;
		margin: 0 0 0.75rem;
		padding: 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
	}
	legend {
		padding: 0 0.25rem;
		font-size: 0.875rem;
	}
	.choices {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem;
	}
	/* The radio stays in the page for the keyboard and screen readers; the label draws the choice. */
	.choice {
		position: relative;
		display: inline-flex !important;
		align-items: center;
		justify-content: center;
		min-width: 2.25rem;
		height: 2.25rem;
		margin: 0 !important;
		padding: 0 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		cursor: pointer;
	}
	.choice input {
		position: absolute;
		inset: 0;
		margin: 0;
		opacity: 0;
		cursor: pointer;
	}
	.choice:has(input:checked) {
		border-color: var(--accent);
		background: color-mix(in srgb, var(--accent) 18%, transparent);
	}
	.choice:has(input:focus-visible) {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
</style>
