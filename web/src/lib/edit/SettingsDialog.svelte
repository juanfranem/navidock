<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';

	/** The "load icons from other sites" setting (M1e). */
	let {
		blockRemoteIcons,
		onapply,
		onclose
	}: {
		blockRemoteIcons: boolean;
		onapply: (blockRemoteIcons: boolean) => void;
		onclose: () => void;
	} = $props();

	// svelte-ignore state_referenced_locally
	let loadRemoteIcons = $state(!blockRemoteIcons);

	function apply(): boolean {
		onapply(!loadRemoteIcons);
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
