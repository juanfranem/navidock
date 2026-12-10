<script lang="ts">
	import { deleteBackground, uploadBackground, type BackgroundError } from '#lib/api/background.js';
	import { configState } from '#lib/config/state.svelte.js';
	import { importTheme, type ImportError } from '#lib/api/theme.js';
	import { setSetting } from '#lib/config/settings.js';
	import type { Editor } from '#lib/edit/editor.svelte.js';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import {
		DEFAULTS,
		SCHEMES,
		STYLE_KEYS,
		STYLE_OPTIONS,
		TOKENS,
		type Scheme,
		type StyleOption,
		type Theme,
		type Token
	} from '#lib/theme/tokens.js';
	import { isStyleValue } from '#lib/theme/validate.js';

	/**
	 * Colour scheme, style and colours (M2a, ADR 0009). Every change goes to the
	 * draft at once; the layout paints the draft's theme, so it previews live.
	 */
	let { editor }: { editor: Editor } = $props();

	const theme = $derived<Theme>(editor.draft.settings?.theme ?? {});

	/** Replaces the draft's theme; an empty one leaves the file. */
	function update(change: (theme: Theme) => void) {
		const next = $state.snapshot(theme);
		change(next);
		editor.apply((d) => setSetting(d, 'theme', Object.keys(next).length ? next : undefined));
	}

	function setColor(scheme: Scheme, token: Token, color: string | undefined) {
		update((th) => {
			const palette = { ...th[scheme] };
			if (color === undefined) delete palette[token];
			else palette[token] = color;
			if (Object.keys(palette).length) th[scheme] = palette;
			else delete th[scheme];
		});
	}

	function setMode(mode: string) {
		update((th) => {
			if (mode === 'light' || mode === 'dark') th.mode = mode;
			else delete th.mode;
		});
	}

	// A style option (ADR 0057); its default is stored as nothing at all.
	function setStyle(option: StyleOption, value: string) {
		update((th) => {
			const style: Record<string, string> = { ...th.style };
			if (value === STYLE_OPTIONS[option][0] || !isStyleValue(option, value)) delete style[option];
			else style[option] = value;
			if (Object.keys(style).length) th.style = style;
			else delete th.style;
		});
	}

	// Import from a web address (M2d): the server fetches and validates it; the
	// result replaces the draft's theme so it previews like any other change.
	let importUrl = $state('');
	let importing = $state(false);
	let importError = $state<ImportError | undefined>();
	let imported = $state(false);

	async function importFromUrl() {
		const url = importUrl.trim();
		if (!url || importing) return;
		importing = true;
		importError = undefined;
		imported = false;
		const res = await importTheme(url);
		importing = false;
		if (res.ok) {
			update((th) => {
				for (const k of Object.keys(th)) delete th[k as keyof Theme];
				Object.assign(th, res.theme);
			});
			imported = true;
		} else {
			importError = res.error;
		}
	}

	// The background picture (ADR 0091) is stored at once by its own request,
	// not through the draft: it is not part of Save, Cancel or undo.
	let pictureBusy = $state(false);
	let pictureError = $state<BackgroundError | undefined>();
	let pictureDone = $state<'done' | 'removed' | undefined>();
	let fileInput = $state<HTMLInputElement>();

	async function pickPicture(e: Event & { currentTarget: HTMLInputElement }) {
		const input = e.currentTarget;
		const file = input.files?.[0];
		input.value = '';
		if (!file || pictureBusy) return;
		pictureBusy = true;
		pictureError = undefined;
		pictureDone = undefined;
		const res = await uploadBackground(file);
		pictureBusy = false;
		if (res.ok) {
			configState.background = res.version;
			pictureDone = 'done';
		} else pictureError = res.error;
	}

	async function removePicture() {
		if (pictureBusy) return;
		pictureBusy = true;
		pictureError = undefined;
		pictureDone = undefined;
		const res = await deleteBackground();
		pictureBusy = false;
		if (res.ok) {
			configState.background = undefined;
			pictureDone = 'removed';
		} else pictureError = res.error;
	}
</script>

<h1>{$t('settings.appearance')}</h1>

<fieldset class="import">
	<legend>{$t('theme.import')}</legend>
	<div class="row">
		<label>
			<span class="visually-hidden">{$t('theme.import.url')}</span>
			<input
				type="url"
				inputmode="url"
				placeholder="https://"
				bind:value={importUrl}
				aria-invalid={importError ? 'true' : undefined}
				aria-describedby="theme-import-msg"
				onkeydown={(e) => {
					// Enter imports the theme.
					if (e.key === 'Enter') {
						e.preventDefault();
						void importFromUrl();
					}
				}}
			/>
		</label>
		<button
			type="button"
			class="secondary"
			disabled={importing || !importUrl.trim()}
			onclick={importFromUrl}
		>
			{$t(importing ? 'theme.import.busy' : 'theme.import.button')}
		</button>
	</div>
	<p id="theme-import-msg" class="msg" class:failed={importError} role="status">
		{#if importError}
			{$t(`theme.import.error.${importError}` as MessageKey)}
		{:else if imported}
			{$t('theme.import.done')}
		{:else}
			{$t('theme.import.hint')}
		{/if}
	</p>
</fieldset>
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
<fieldset>
	<legend>{$t('theme.style')}</legend>
	<div class="tokens">
		{#each STYLE_KEYS as option (option)}
			<label class="option">
				{$t(`theme.style.${option}` as MessageKey)}
				<select
					value={theme.style?.[option] ?? STYLE_OPTIONS[option][0]}
					onchange={(e) => setStyle(option, e.currentTarget.value)}
				>
					{#each STYLE_OPTIONS[option] as v (v)}
						<option value={v}>{$t(`theme.style.${option}.${v}` as MessageKey)}</option>
					{/each}
				</select>
				{#if option === 'background' && configState.background}
					<span class="msg" data-testid="background-hint">{$t('background.replaces')}</span>
				{/if}
			</label>
		{/each}
	</div>
</fieldset>
<fieldset class="picture">
	<legend>{$t('background.title')}</legend>
	{#if configState.background}
		<img
			class="preview"
			src={`/api/background?v=${configState.background}`}
			alt={$t('background.preview')}
		/>
	{/if}
	<div class="row">
		<input
			bind:this={fileInput}
			type="file"
			class="visually-hidden"
			tabindex="-1"
			aria-hidden="true"
			accept="image/png,image/jpeg,image/webp"
			data-testid="background-file"
			onchange={pickPicture}
		/>
		<button
			type="button"
			class="secondary"
			disabled={pictureBusy}
			onclick={() => fileInput?.click()}
		>
			{$t(
				pictureBusy
					? 'background.busy'
					: configState.background
						? 'background.replace'
						: 'background.upload'
			)}
		</button>
		{#if configState.background}
			<button type="button" class="secondary" disabled={pictureBusy} onclick={removePicture}>
				{$t('background.remove')}
			</button>
		{/if}
	</div>
	<p class="msg">{$t('background.saved')} {$t('background.limits')}</p>
	<p class="msg" class:failed={pictureError} role="status">
		{#if pictureError}
			{$t(pictureError)}
		{:else if pictureDone}
			{$t(`background.${pictureDone}` as MessageKey)}
		{/if}
	</p>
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

<style>
	h1 {
		margin: 0 0 1rem;
		font-size: 1.25rem;
	}
	.check {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	label {
		display: grid;
		gap: 0.25rem;
		font-size: 0.875rem;
	}
	label.check {
		display: flex;
	}
	input:not([type='checkbox']):not([type='radio']):not([type='color']),
	select {
		padding: 0.375rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
	}
	[aria-invalid='true'] {
		border-color: var(--danger);
	}
	fieldset {
		margin: 0 0 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		/* Readable over an uploaded background picture (ADR 0091). */
		background: var(--card-bg);
	}
	legend {
		font-size: 0.875rem;
		font-weight: 600;
		padding: 0 0.375rem;
		border-radius: var(--radius-sm);
		background: var(--card-bg);
	}
	.import .row,
	.picture .row {
		display: flex;
		gap: 0.5rem;
		align-items: center;
	}
	.import label {
		flex: 1;
		margin-bottom: 0;
	}
	.import input {
		width: 100%;
	}
	.import .secondary,
	.picture .secondary {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.import .secondary:disabled,
	.picture .secondary:disabled {
		opacity: 0.5;
		cursor: default;
	}
	.preview {
		display: block;
		max-width: 12rem;
		max-height: 7rem;
		margin-bottom: 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		object-fit: cover;
	}
	.msg {
		margin: 0.375rem 0 0;
		color: var(--muted);
		font-size: 0.8125rem;
	}
	.msg.failed {
		color: var(--danger);
	}
	.visually-hidden {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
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
	.option {
		margin-bottom: 0;
		font-size: 0.875rem;
	}
	.option select {
		display: block;
		width: 100%;
		margin-top: 0.25rem;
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
		border-radius: var(--radius-xs);
		background: none;
	}
	.reset {
		padding: 0 0.375rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		cursor: pointer;
	}
	.reset:disabled {
		opacity: 0.4;
		cursor: default;
	}
</style>
