<script lang="ts">
	import favicon from '#lib/assets/favicon.svg';
	import { detectLocale, locale, t } from '#lib/i18n/index.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	locale.set(detectLocale(navigator.languages));

	$effect(() => {
		document.documentElement.lang = $locale;
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
	<title>{$t('app.title')}</title>
</svelte:head>

{@render children()}
