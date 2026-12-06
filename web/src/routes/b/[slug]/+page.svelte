<script lang="ts">
	import { page } from '$app/state';
	import Dashboard from '#lib/components/Dashboard.svelte';
</script>

<Dashboard slug={page.params.slug} />
