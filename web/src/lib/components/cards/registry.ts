import type { Component } from 'svelte';
import LinkCard from './LinkCard.svelte';

/** Card type → component. Unknown types render a placeholder (Section.svelte). */
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- each card narrows its own options
export const cardComponents: Record<string, Component<{ id: string; options: any }>> = {
	link: LinkCard
};
