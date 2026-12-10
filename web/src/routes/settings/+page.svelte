<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';

	// "/settings" is the first section (ADR 0088).
	$effect(() => {
		void goto(resolve('/settings/[section]', { section: 'general' }), { replaceState: true });
	});
</script>
