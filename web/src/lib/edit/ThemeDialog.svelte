<script lang="ts">
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import { themePreview } from '#lib/theme/preview.svelte.js';
	import {
		DEFAULTS,
		SCHEMES,
		TOKENS,
		type Scheme,
		type Theme,
		type Token
	} from '#lib/theme/tokens.js';
	import FormDialog from './FormDialog.svelte';

	/** Colour scheme and colours (M2a, ADR 0009); undefined = all defaults. */
	let {
		value,
		onapply,
		onclose
	}: {
		value: Theme;
		onapply: (v: Theme | undefined) => void;
		onclose: () => void;
	} = $props();

	// svelte-ignore state_referenced_locally
	let theme = $state<Theme>($state.snapshot(value));

	// Live preview behind the dialog; the draft theme comes back on close.
	$effect(() => {
		themePreview.theme = $state.snapshot(theme);
		return () => (themePreview.theme = undefined);
	});

	function setColor(scheme: Scheme, token: Token, color: string | undefined) {
		const palette = { ...theme[scheme] };
		if (color === undefined) delete palette[token];
		else palette[token] = color;
		if (Object.keys(palette).length) theme[scheme] = palette;
		else delete theme[scheme];
	}

	function setMode(mode: string) {
		if (mode === 'light' || mode === 'dark') theme.mode = mode;
		else delete theme.mode;
	}

	function apply(): boolean {
		const v = $state.snapshot(theme);
		onapply(Object.keys(v).length ? v : undefined);
		return true;
	}
</script>

<FormDialog title={$t('edit.theme')} onapply={apply} {onclose}>
	<fieldset class="mode">
		<legend>{$t('theme.mode')}</legend>
		{#each ['auto', 'light', 'dark'] as m (m)}
			<label class="check">
				<input
					type="radio"
					name="theme-mode"
					value={m}
					checked={(theme.mode ?? 'auto') === m}
					onchange={() => setMode(m)}
				/>
				{$t(`theme.mode.${m}` as MessageKey)}
			</label>
		{/each}
	</fieldset>
	{#each SCHEMES as scheme (scheme)}
		<fieldset>
			<legend>{$t(`theme.colors.${scheme}` as MessageKey)}</legend>
			<div class="tokens">
				{#each TOKENS as token (token)}
					{@const name = $t(`theme.token.${token}` as MessageKey)}
					{@const set = theme[scheme]?.[token]}
					<div class="token">
						<label class="check">
							<input
								type="color"
								value={set ?? DEFAULTS[scheme][token]}
								oninput={(e) => setColor(scheme, token, e.currentTarget.value)}
							/>
							{name}
						</label>
						<button
							type="button"
							class="reset"
							disabled={!set}
							aria-label={$t('theme.reset', {
								name: `${name} (${$t(`theme.colors.${scheme}` as MessageKey)})`
							})}
							title={$t('theme.default')}
							onclick={(e) => {
								// The button disables itself, so keep keyboard focus on the colour.
								e.currentTarget.parentElement?.querySelector('input')?.focus();
								setColor(scheme, token, undefined);
							}}
						>
							↺
						</button>
					</div>
				{/each}
			</div>
		</fieldset>
	{/each}
</FormDialog>

<style>
	fieldset {
		margin: 0 0 0.75rem;
		border: 1px solid var(--border);
		border-radius: 0.5rem;
	}
	legend {
		font-size: 0.875rem;
		font-weight: 600;
	}
	.mode {
		display: flex;
		flex-wrap: wrap;
		gap: 0 1rem;
	}
	.mode :global(label.check),
	.token :global(label.check) {
		margin-bottom: 0;
	}
	.tokens {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr));
		gap: 0.375rem 0.75rem;
	}
	.token {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.25rem;
	}
	.token input[type='color'] {
		width: 2rem;
		height: 1.75rem;
		padding: 0;
		border: 1px solid var(--border);
		border-radius: 0.25rem;
		background: none;
	}
	.reset {
		padding: 0 0.375rem;
		border: 1px solid var(--border);
		border-radius: 0.375rem;
		background: var(--card-bg);
		color: inherit;
		cursor: pointer;
	}
	.reset:disabled {
		opacity: 0.4;
		cursor: default;
	}
</style>
