<!--
	The greeting's picture in full color, like the emoji it replaces: coffee
	in the morning, the sun by day, the moon in the evening. Sized in em to
	sit in a line of text, its middle on the middle of the capitals.
-->
<script lang="ts">
	import type { TimeOfDay } from '#lib/greeting.ts';

	let { time }: { time: TimeOfDay } = $props();
</script>

<svg class="time" viewBox="0 0 32 32" aria-hidden="true" focusable="false">
	{#if time === 'morning'}
		<!-- Steam, the saucer, the cup with its handle, the coffee. -->
		<g fill="none" stroke="#a9b4bf" stroke-width="1.6" stroke-linecap="round">
			<path d="M11.5 3.5c-1.6 1.6 1.6 3 0 4.8" />
			<path d="M16 2.5c-1.6 1.6 1.6 3 0 4.8" />
			<path d="M20.5 3.5c-1.6 1.6 1.6 3 0 4.8" />
		</g>
		<ellipse cx="16" cy="27.5" rx="13" ry="2.5" fill="#b9aa98" />
		<path d="M25 14.5h1.2a3.6 3.6 0 0 1 0 7.2H24" fill="none" stroke="#f1e6d6" stroke-width="2.4" />
		<path d="M5.5 11.5h21v6.5a8.5 8.5 0 0 1-8.5 8.5h-4a8.5 8.5 0 0 1-8.5-8.5z" fill="#f1e6d6" stroke="#d6c2a8" stroke-width="0.8" />
		<path d="M5.5 11.5h21v2a8 8 0 0 1-21 0z" fill="#e2d2bc" opacity="0.6" />
		<ellipse cx="16" cy="11.5" rx="10.5" ry="2.3" fill="#7b4a2c" />
	{:else if time === 'day'}
		<g stroke="#f7a823" stroke-width="2.6" stroke-linecap="round">
			<path d="M16 2v3.5M16 26.5V30M2 16h3.5M26.5 16H30M6.1 6.1l2.5 2.5M23.4 23.4l2.5 2.5M6.1 25.9l2.5-2.5M23.4 8.6l2.5-2.5" />
		</g>
		<circle cx="16" cy="16" r="7.5" fill="#ffc83d" />
		<circle cx="16" cy="16" r="7.5" fill="none" stroke="#f7a823" stroke-width="1.2" />
	{:else}
		<path d="M20 3A13 13 0 1 0 29 22A11 11 0 0 1 20 3Z" fill="#ffd45c" />
		<circle cx="11" cy="15" r="1.6" fill="#f2b83a" />
		<circle cx="15.5" cy="22.5" r="2.2" fill="#f2b83a" />
		<circle cx="9.5" cy="21.5" r="1" fill="#f2b83a" />
	{/if}
</svg>

<style>
	.time {
		display: inline-block;
		width: 1.15em;
		height: 1.15em;
		/* Centred on the capitals (about 0.36em above the baseline). */
		vertical-align: -0.215em;
	}
</style>
