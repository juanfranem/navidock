<script lang="ts">
	import { testConnection, type SecretStatus } from '#lib/api/connections.js';
	import type { Manifest } from '#lib/api/integrations.js';
	import { problemKey } from '#lib/config/errors.js';
	import type { Connection } from '#lib/config/types.js';
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import type { Editor, SecretChange } from '#lib/edit/editor.svelte.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import { locale, t, type MessageKey } from '#lib/i18n/index.js';
	import { canonicalOptions, defaultOptions } from './fields.js';
	import SchemaForm from './SchemaForm.svelte';
	import SecretField from './SecretField.svelte';
	import {
		addressIsPlainHttp,
		addressProblem,
		bindingOf,
		keyState,
		plainHttp,
		sameBinding,
		validateConnection
	} from './connections.js';
	import { integrationText } from './text.js';
	import { errorMessageKey, permissionName } from './views.js';

	/**
	 * Adds or edits one connection. Apply changes the draft and the editor's
	 * pending secret; nothing reaches the server until the editor saves.
	 * `secret` is undefined to leave the pending change as it is.
	 */
	let {
		manifests,
		id,
		value,
		editor,
		savedConn,
		status,
		usedBy,
		onapply,
		onclose,
		ondelete
	}: {
		/** Integrations with a connection (at least one). */
		manifests: Manifest[];
		id: string;
		/** The connection to edit; absent for a new one. */
		value?: Connection;
		editor: Editor;
		/** The connection as last saved, if it was. */
		savedConn?: Connection;
		/** Its saved key as the server reports it. */
		status: SecretStatus | null | undefined;
		usedBy: number;
		onapply: (c: Connection, secret: SecretChange | null | undefined) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// svelte-ignore state_referenced_locally
	let integration = $state(value?.integration ?? manifests[0].id);
	const manifest = $derived(manifests.find((m) => m.id === integration) ?? manifests[0]);
	const spec = $derived(manifest.connection!);
	const text = (key: string) => integrationText(manifest, key, $locale);

	function initialValues(m: Manifest, opts?: Record<string, unknown>): Record<string, unknown> {
		const fields = m.connection!.fields;
		if (!opts) return defaultOptions(fields);
		return Object.fromEntries(
			fields.map((f) => {
				const v = Object.hasOwn(opts, f.key) ? opts[f.key] : undefined;
				return [f.key, f.type === 'list' && !Array.isArray(v) ? [] : $state.snapshot(v)];
			})
		);
	}

	// svelte-ignore state_referenced_locally
	let name = $state(value?.name ?? '');
	// svelte-ignore state_referenced_locally
	let values = $state(initialValues(manifest, value?.options));
	// svelte-ignore state_referenced_locally
	let insecureTls = $state(value?.insecureTls === true);
	// svelte-ignore state_referenced_locally
	let allowActions = $state(value?.allowActions === true);
	let touched = $state(false);

	// svelte-ignore state_referenced_locally
	const pending = editor.pendingSecret(id);
	let mode = $state<'keep' | 'replace' | 'remove'>(pending?.kind === 'remove' ? 'remove' : 'keep');
	let secret = $state('');

	function pickIntegration(next: string) {
		integration = next;
		const m = manifests.find((x) => x.id === next);
		if (m) values = initialValues(m);
		insecureTls = false;
		allowActions = false;
		result = null;
	}

	/** What would be saved: addresses trimmed, as the card form does. */
	const options = $derived.by(() => {
		const out: Record<string, unknown> = {};
		for (const f of spec.fields) {
			let v = values[f.key];
			if (f.type === 'url' && typeof v === 'string') v = v.trim();
			if (f.type === 'list' && f.items === 'url' && Array.isArray(v))
				v = (v as unknown[]).map((s) => (typeof s === 'string' ? s.trim() : s));
			if (v !== undefined) out[f.key] = v;
		}
		return out;
	});
	const problems = $derived(validateConnection(spec, name, options));
	const nameCode = $derived(touched ? problems.find((p) => p.path === 'name')?.code : undefined);
	const optionProblems = $derived(problems.filter((p) => p.path.startsWith('options')));

	const insecure = $derived(spec.insecureTls && insecureTls);
	const live = $derived<Connection>({ id, integration, name, insecureTls: insecure, options });
	const key = $derived(keyState(spec, live, savedConn, pending, status));
	/** A key that will be used: saved for this address, or waiting for Save. */
	const saved = $derived(key === 'pending' || key === 'saved');
	/** The secret is a whole address (ADR 0063): the connection has no url of its own. */
	const address = $derived(spec.secret?.in === 'address');
	/** What is typed; a pasted address loses its surrounding spaces and line break. */
	const typed = $derived(address ? secret.trim() : secret);
	const typing = $derived(!!spec.secret && typed !== '');
	const keySent = $derived(!!spec.secret && mode !== 'remove' && (saved || typing));
	/** Whether what would be sent goes over plain http. */
	const plain = $derived.by(() => {
		if (!address) return plainHttp(spec, options);
		if (typing) return addressIsPlainHttp(typed);
		if (key === 'pending') return pending?.kind === 'set' && addressIsPlainHttp(pending.value);
		return key === 'saved' && status?.set === true && status.plainHttp === true;
	});

	function draft(): Connection {
		return {
			id,
			integration,
			name: name.trim(),
			...(insecure ? { insecureTls: true } : {}),
			...(spec.actionSwitch && allowActions ? { allowActions: true } : {}),
			options: canonicalOptions(spec.fields, options)
		};
	}

	function secretChange(): SecretChange | null | undefined {
		if (!spec.secret) return pending ? null : undefined;
		// A key for another address no longer applies: drop one waiting for
		// Save, remove the saved one.
		if (key === 'other' && mode === 'keep' && typed === '') {
			// Drop a key waiting for Save; remove the saved one unless it is still valid here.
			const serverKeyFits =
				status?.set === true && status.matches && !!savedConn && sameBinding(spec, live, savedConn);
			return pending?.kind === 'set' && (serverKeyFits || status?.set !== true)
				? null
				: { kind: 'remove' };
		}
		if (mode === 'remove') return { kind: 'remove' };
		if (typed !== '') return { kind: 'set', value: typed, bound: bindingOf(spec, live) };
		if (pending?.kind === 'remove') return null; // "Undo" a removal
		return undefined;
	}

	function apply(): boolean {
		touched = true;
		if (problems.length > 0 || secretCode) return false;
		onapply(draft(), secretChange());
		return true;
	}

	// --- test ---
	let testing = $state(false);
	let result = $state<{
		ok: boolean;
		key: MessageKey;
		params?: Record<string, string | number>;
	} | null>(null);

	/** The secret is a password the host signs in with, not a key it sends. */
	const password = $derived(
		spec.secret?.in === 'session' ||
			spec.secret?.in === 'basic' ||
			spec.secret?.in === 'subsonic' ||
			spec.secret?.in === 'wslogin'
	);
	const noKeyKey = $derived<MessageKey>(
		address ? 'connections.test.noAddress' : 'connections.test.noKey'
	);
	const TEST_KEYS = $derived<Record<string, MessageKey>>({
		upstream_unauthorized: password
			? 'connections.test.unauthorizedPassword'
			: 'connections.test.unauthorized',
		missing_secret: noKeyKey,
		...(password ? { upstream_rate_limited: 'connections.test.rateLimitedPassword' as const } : {})
	});

	async function test() {
		touched = true;
		if (problems.length > 0 || secretCode) return;
		// After "Remove" (or with no key for this address) there is nothing to test with.
		// An optional key: test without one.
		if (
			spec.secret &&
			!spec.secret.optional &&
			typed === '' &&
			(mode === 'remove' || key === 'other' || key === 'none')
		) {
			result = { ok: false, key: noKeyKey };
			return;
		}
		testing = true;
		result = null;
		// The typed key, else the one waiting for Save, else the saved one (server side).
		const toSend =
			typed !== ''
				? typed
				: pending?.kind === 'set' && key === 'pending' && mode === 'keep'
					? pending.value
					: undefined;
		const r = await testConnection(draft(), spec.secret ? toSend : undefined);
		testing = false;
		if (r.ok) {
			const v = r.value;
			result = v.ok
				? { ok: true, key: 'connections.test.ok' }
				: {
						ok: false,
						key: TEST_KEYS[v.code] ?? errorMessageKey({ ...v, at: '' }),
						params: {
							status: v.status ?? '',
							id: integration,
							permission: permissionName({ ...v, at: '' })
						}
					};
			return;
		}
		const e = r.error;
		result =
			e.kind === 'unauthenticated'
				? { ok: false, key: 'errors.unauthenticated' }
				: e.kind === 'invalid'
					? {
							ok: false,
							key:
								e.code === 'invalid_secret'
									? problemKey(e.details[0]?.code ?? '')
									: 'connections.test.invalid'
						}
					: {
							ok: false,
							key: 'connections.test.failed',
							params: { status: e.kind === 'http' ? e.status : 0 }
						};
	}

	// The server's limit (internal/server/connections.go).
	const secretTooLong = $derived(new TextEncoder().encode(secret).length > 4096);
	/** The problem code of what is typed: an address has the server's rules, a key a length. */
	const secretCode = $derived(
		address ? (typed === '' ? '' : addressProblem(typed)) : secretTooLong ? 'too_long' : ''
	);
	const secretError = $derived(touched && secretCode ? $t(problemKey(secretCode)) : undefined);
</script>

<FormDialog
	title={$t(value ? 'connections.editTitle' : 'connections.newTitle')}
	onapply={apply}
	{onclose}
	ondelete={usedBy === 0 ? ondelete : undefined}
	deleteLabel={$t('connections.delete')}
>
	{#if !value && manifests.length > 1}
		<label>
			{$t('connections.integration')}
			<select value={integration} onchange={(e) => pickIntegration(e.currentTarget.value)}>
				{#each manifests as m (m.id)}
					<option value={m.id}>{integrationText(m, m.connection!.labelKey, $locale)}</option>
				{/each}
			</select>
		</label>
	{:else}
		<p class="kind">{text(spec.labelKey)}</p>
	{/if}

	<label>
		{$t('connections.name')}
		<input
			bind:value={name}
			maxlength="100"
			aria-invalid={!!nameCode}
			aria-describedby="conn-name-err"
		/>
	</label>
	{#if nameCode}<span class="error" id="conn-name-err">{$t(problemKey(nameCode))}</span>{/if}

	{#key integration}
		<SchemaForm fields={spec.fields} {manifest} bind:values problems={optionProblems} {touched} />
	{/key}

	{#if spec.insecureTls}
		<label class="check">
			<input type="checkbox" bind:checked={insecureTls} aria-describedby="conn-tls-warning" />
			{$t('form.insecureTls')}
		</label>
		{#if insecureTls}
			<p class="hint warning" id="conn-tls-warning">{$t('form.insecureTlsWarning')}</p>
		{/if}
	{/if}

	{#if spec.actionSwitch}
		<label class="check">
			<input type="checkbox" bind:checked={allowActions} aria-describedby="conn-actions-help" />
			{$t('form.allowActions')}
		</label>
		<p class="hint" id="conn-actions-help">{$t('form.allowActionsHelp')}</p>
		{#if allowActions && !sessionState.current.enabled}
			<p class="hint warning" role="note">{$t('form.allowActionsNeedsLogin')}</p>
		{/if}
	{/if}

	{#if spec.secret}
		<SecretField
			label={text(spec.secret.labelKey)}
			help={spec.secret.helpKey ? text(spec.secret.helpKey) : undefined}
			{saved}
			pending={key === 'pending'}
			{address}
			bind:mode
			bind:value={secret}
			error={secretError}
		/>
		{#if key === 'other' && mode === 'keep'}
			<p class="hint warning" role="note">
				{$t(address ? 'connections.secret.otherAddress' : 'connections.secret.other')}
			</p>
		{/if}
		{#if keySent && plain}
			<p class="hint warning" role="note">
				{$t(
					address
						? 'connections.plainHttpAddress'
						: password
							? 'connections.plainHttpPassword'
							: 'connections.plainHttp'
				)}
			</p>
		{/if}
	{/if}

	{#if spec.testable}
		<div class="test">
			<button type="button" onclick={test} disabled={testing} aria-describedby="conn-test-result">
				{$t('connections.test')}
			</button>
			<p id="conn-test-result" class="result" class:fail={result && !result.ok} role="status">
				{#if testing}
					<span class="spinner" aria-hidden="true"></span>{$t('connections.test.running')}
				{:else if result}
					{$t(result.key, result.params)}
				{/if}
			</p>
		</div>
	{/if}

	{#if ondelete && usedBy > 0}
		<p class="hint">{$t('connections.usedBy', { n: usedBy })}</p>
	{/if}
</FormDialog>

<style>
	.kind {
		margin: -0.5rem 0 0.75rem;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.hint.warning {
		margin: -0.25rem 0 0.75rem;
		color: var(--danger);
	}
	.test {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin-bottom: 0.75rem;
	}
	.test button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.result {
		display: flex;
		align-items: center;
		gap: 0.375rem;
		margin: 0;
		font-size: 0.875rem;
	}
	.result.fail {
		color: var(--danger);
	}
	.spinner {
		width: 0.875rem;
		height: 0.875rem;
		border: 2px solid var(--border);
		border-top-color: var(--accent);
		border-radius: 50%;
		animation: spin 0.8s linear infinite;
	}
	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.spinner {
			animation: none;
		}
	}
</style>
