<script lang="ts">
	import type { SearchOptions } from '#lib/config/types.js';
	import { t } from '#lib/i18n/index.js';
	import { buildSearchUrl } from './search.js';

	let { options }: { options: SearchOptions } = $props();

	// The typed text lives only in this variable: it is not stored and never
	// sent to NaviDock's server; the browser opens the engine with it.
	let text = $state('');
	const label = $derived(options.placeholder || $t('search.label'));

	function submit(event: SubmitEvent) {
		event.preventDefault();
		const query = text.trim();
		if (query === '') return;
		const url = buildSearchUrl(options, query);
		if (url === null) return;
		text = '';
		// Not an HTML form action, so the page's form-action policy is not involved.
		if (options.newTab === false) window.location.assign(url);
		else window.open(url, '_blank', 'noopener,noreferrer');
	}
</script>

<form class="card card-face search" data-testid="search" onsubmit={submit}>
	<div class="row">
		<input
			class="input"
			type="search"
			name="q"
			bind:value={text}
			placeholder={label}
			aria-label={label}
			autocomplete="off"
			spellcheck="false"
			enterkeyhint="search"
			data-testid="search-input"
		/>
		<button type="submit" class="go" aria-label={$t('search.submit')} data-testid="search-submit">
			<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" focusable="false">
				<circle cx="10.5" cy="10.5" r="6.5" fill="none" stroke="currentColor" stroke-width="2" />
				<path d="M15.5 15.5 21 21" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
			</svg>
		</button>
	</div>
</form>

<style>
	.card {
		height: 100%;
		container-type: size;
		padding: 0.5rem 0.75rem;
		border-radius: var(--radius-lg);
		background: var(--card-surface);
		backdrop-filter: var(--card-backdrop);
		box-shadow: var(--card-shadow);
		overflow: hidden;
	}
	.row {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		height: 100%;
	}
	.input {
		flex: 1;
		min-width: 0;
		padding: 0.5rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--bg);
		color: var(--fg);
		font: inherit;
		font-size: 0.875rem;
		text-overflow: ellipsis;
	}
	.input::placeholder {
		color: var(--muted);
	}
	.go {
		flex: none;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 2.25rem;
		height: 2.25rem;
		padding: 0;
		border: 1px solid var(--btn-border);
		border-radius: var(--radius-md);
		background: var(--btn-bg);
		color: var(--btn-fg);
		box-shadow: var(--btn-ring);
		cursor: pointer;
	}
	/* A one-column card is only about five rem wide: the button goes under the box. */
	@container (max-width: 11rem) {
		.card {
			padding: 0.25rem;
		}
		.row {
			flex-direction: column;
			align-items: stretch;
			justify-content: center;
			gap: 0.25rem;
		}
		.input {
			flex: none;
			padding: 0.25rem 0.375rem;
			font-size: 0.8125rem;
		}
		.go {
			width: auto;
			height: 1.625rem;
		}
	}
</style>
