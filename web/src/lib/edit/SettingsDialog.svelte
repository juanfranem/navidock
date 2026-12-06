<script lang="ts">
	import type { Settings } from '#lib/config/types.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';

	/** Settings for the whole dashboard (M1e). */
	let {
		value,
		onapply,
		onclose
	}: {
		value: Settings;
		onapply: (v: Settings) => void;
		onclose: () => void;
	} = $props();

	// svelte-ignore state_referenced_locally
	let loadRemoteIcons = $state(value.blockRemoteIcons !== true);

	function apply(): boolean {
		onapply(loadRemoteIcons ? {} : { blockRemoteIcons: true });
		return true;
	}
</script>

<FormDialog title={$t('edit.dashboardSettings')} onapply={apply} {onclose}>
	<label class="check">
		<input type="checkbox" bind:checked={loadRemoteIcons} aria-describedby="remote-icons-hint" />
		{$t('form.loadRemoteIcons')}
	</label>
	<span class="hint" id="remote-icons-hint">{$t('form.loadRemoteIconsHint')}</span>
</FormDialog>

<style>
	.hint {
		font-size: 0.85rem;
		opacity: 0.8;
	}
</style>
