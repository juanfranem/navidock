import type { Component } from 'svelte';
import BookmarksCard from './BookmarksCard.svelte';
import ClockCard from './ClockCard.svelte';
import CountdownCard from './CountdownCard.svelte';
import EmbedCard from './EmbedCard.svelte';
import LinkCard from './LinkCard.svelte';
import NoteCard from './NoteCard.svelte';
import SearchCard from './SearchCard.svelte';

/** Card type → component (the host card types, ADR 0058). Unknown types render a placeholder (Section.svelte). */
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- each card narrows its own options
export const cardComponents: Record<string, Component<{ id: string; options: any }>> = {
	link: LinkCard,
	clock: ClockCard,
	countdown: CountdownCard,
	embed: EmbedCard,
	note: NoteCard,
	bookmarks: BookmarksCard,
	search: SearchCard
};
