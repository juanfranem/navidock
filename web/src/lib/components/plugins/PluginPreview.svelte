<script lang="ts">
	import { locale, t, type MessageKey } from '#lib/i18n/index.js';
	import type { Preview } from '#lib/plugins/api.js';
	import {
		cardSends,
		connectionSends,
		pluginText,
		problemMessage,
		secretWarnings
	} from '#lib/plugins/messages.js';
	import { sourceURL } from '#lib/plugins/sources.js';

	/**
	 * What a plugin version is and where it will connect, before installing or
	 * updating it (Q4 = A). Every plugin string is rendered as text (Q2 = A).
	 * `installedHosts`, when updating, marks the hosts this version adds (Q7).
	 * Secrets saved for this plugin and repository are warned about when this
	 * version sends them elsewhere, on install and update alike (#75).
	 */
	let { preview, installedHosts }: { preview: Preview; installedHosts?: string[] } = $props();

	const p = $derived(preview.plugin);
	const text = (key: string | undefined, fallback: string) =>
		pluginText(p.i18n, key, $locale, fallback);
	const name = $derived(text(p.nameKey, p.id));
	const description = $derived(text(p.descriptionKey, ''));
	const repo = $derived(preview.source.replace(/^github\.com\//, ''));
	const href = $derived(sourceURL(preview.source));
	const date = $derived.by(() => {
		const d = p.publishedAt ? new Date(p.publishedAt) : null;
		return d && !Number.isNaN(d.getTime())
			? d.toLocaleDateString($locale, { dateStyle: 'medium' })
			: '';
	});
	const moved = $derived(secretWarnings(p.savedSecrets, p.connection?.secret, $t));
	const refused = $derived(preview.versions.filter((v) => v.error));
	const isNew = (host: string) => !!installedHosts && !installedHosts.includes(host);
	const RISKS: Record<string, MessageKey> = {
		loopback: 'plugins.risk.loopback',
		private: 'plugins.risk.private',
		wide_wildcard: 'plugins.risk.wide_wildcard'
	};
	const riskOf = (host: string): MessageKey | undefined =>
		Object.hasOwn(p.hostRisks, host) && Object.hasOwn(RISKS, p.hostRisks[host])
			? RISKS[p.hostRisks[host]]
			: undefined;

	let digestFocused = $state(false);
	const digestShown = $derived(digestFocused ? p.sha256 : `${p.sha256.slice(0, 12)}…`);
</script>

<div class="preview" data-testid="plugin-preview">
	<p class="warning" data-testid="plugin-third-party">{$t('plugins.thirdParty')}</p>
	{#each moved as warning (warning)}
		<p class="warning" role="alert" data-testid="plugin-secret-moved">{warning}</p>
	{/each}
	<h3 data-testid="plugin-name">{name}</h3>
	{#if description}<p class="description" data-testid="plugin-description">{description}</p>{/if}
	<dl>
		<dt>{$t('plugins.repository')}</dt>
		<dd>
			{#if href}
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- the plugin's GitHub page, not an app route -->
				<a {href} target="_blank" rel="noopener noreferrer">{repo}</a>
			{:else}{repo}{/if}
		</dd>
		<dt>{$t('plugins.release')}</dt>
		<dd data-testid="plugin-version">
			{date ? $t('plugins.releasedOn', { version: p.version, date }) : p.version}
		</dd>
		<dt>{$t('plugins.cards')}</dt>
		<dd>
			<ul data-testid="plugin-cards">
				{#each p.cards as c (c.type)}
					<li>{text(c.labelKey, c.type)} <span class="muted">({c.type})</span></li>
				{/each}
			</ul>
		</dd>
		<dt>{$t('plugins.hosts')}</dt>
		<dd>
			{#if p.hosts.length === 0}
				<span data-testid="plugin-no-hosts">{$t('plugins.noHosts')}</span>
			{:else}
				<ul data-testid="plugin-hosts">
					{#each p.hosts as host (host)}
						{@const risk = riskOf(host)}
						<li
							data-risk={risk ? p.hostRisks[host] : undefined}
							data-new={isNew(host) || undefined}
						>
							<code>{host}</code>
							{#if risk}<span class="risk">⚠ {$t(risk)}</span>{/if}
							{#if isNew(host)}<mark>{$t('plugins.newHost')}</mark>{/if}
						</li>
					{/each}
				</ul>
				<p class="hint legend" data-testid="plugin-hosts-legend">{$t('plugins.hostsLegend')}</p>
			{/if}
		</dd>
		{#if p.connection}
			<dt>{$t('plugins.connection')}</dt>
			<dd data-testid="plugin-connection">{connectionSends(p.connection, $t, text)}</dd>
		{/if}
	</dl>
	<label>
		{$t('plugins.digest')}
		<input
			readonly
			value={digestShown}
			aria-describedby="plugin-digest-hint"
			onfocus={() => (digestFocused = true)}
			onblur={() => (digestFocused = false)}
			data-testid="plugin-digest"
		/>
	</label>
	<span class="hint" id="plugin-digest-hint">{$t('plugins.digestHint')}</span>

	<h4>{$t('plugins.sends')}</h4>
	<ul class="sends" data-testid="plugin-sends">
		{#each p.cards as c (c.type)}
			<li>
				<strong>{text(c.labelKey, c.type)}</strong>: {cardSends(c, $t, text, $locale, p.connection)}
			</li>
		{/each}
	</ul>
	<p class="warning" data-testid="plugin-plain-text">{$t('plugins.plainText')}</p>

	{#if refused.length}
		<h4>{$t('plugins.refused')}</h4>
		<ul data-testid="plugin-refused">
			{#each refused as v (v.version)}
				{@const m = problemMessage(v.error ?? '')}
				<li>{$t('plugins.versionRefused', { version: v.version, reason: $t(m.key, m.params) })}</li>
			{/each}
		</ul>
	{/if}
</div>

<style>
	.preview {
		max-height: 55vh;
		overflow-y: auto;
		/* Scroll shadows: a shade at the top or bottom edge while more content
		   is hidden there; the covers scroll with the content and hide the
		   shades at either end. */
		background:
			linear-gradient(var(--bg) 30%, transparent) center top,
			linear-gradient(transparent, var(--bg) 70%) center bottom,
			radial-gradient(farthest-side at 50% 0, rgb(0 0 0 / 0.25), transparent) center top,
			radial-gradient(farthest-side at 50% 100%, rgb(0 0 0 / 0.25), transparent) center bottom;
		background-repeat: no-repeat;
		background-size:
			100% 2.5rem,
			100% 2.5rem,
			100% 0.75rem,
			100% 0.75rem;
		background-attachment: local, local, scroll, scroll;
		margin-bottom: 0.75rem;
		overflow-wrap: anywhere;
	}
	h3 {
		margin: 0.5rem 0 0.25rem;
		font-size: 1rem;
	}
	h4 {
		margin: 0.75rem 0 0.25rem;
		font-size: 0.875rem;
	}
	.description {
		margin: 0 0 0.5rem;
		white-space: pre-line;
	}
	dl {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: 0.25rem 0.75rem;
		margin: 0 0 0.75rem;
		font-size: 0.875rem;
	}
	dt {
		color: var(--muted);
	}
	dd {
		margin: 0;
		min-width: 0;
	}
	ul {
		margin: 0;
		padding-left: 1.1rem;
		font-size: 0.875rem;
	}
	.muted {
		color: var(--muted);
	}
	.risk {
		color: var(--danger);
	}
	mark {
		padding: 0 0.25rem;
		border-radius: var(--radius-xs);
		background: var(--accent);
		color: var(--accent-fg);
	}
	.warning {
		margin: 0 0 0.5rem;
		padding: 0.5rem 0.625rem;
		border-left: 3px solid var(--danger);
		background: var(--card-bg);
		font-size: 0.8125rem;
	}
	/* Not .hint's negative margin, which pulled it over the host list. */
	.hint.legend {
		margin: 0.25rem 0 0;
		font-size: 0.75rem;
	}
	.hint {
		display: block;
		margin: -0.5rem 0 0.5rem;
	}
	input {
		font-family: ui-monospace, monospace;
	}
	@media (max-width: 30rem) {
		dl {
			grid-template-columns: 1fr;
		}
	}
</style>
