<script lang="ts">
	// A native modal <dialog>: the page behind is inert, focus stays inside,
	// Esc and a tap outside close it. A card in the middle of the screen; on
	// a phone, a sheet at the bottom, within the thumb's reach. The content
	// is the caller's; it should start with a heading whose id is
	// labelledby.
	import type { Snippet } from 'svelte';

	interface Props {
		open: boolean;
		/** Called when Esc or a tap outside asks to close it. */
		onclose: () => void;
		/** Called right after it opens, e.g. to move the focus. */
		onopen?: () => void;
		labelledby: string;
		describedby?: string;
		/** The widest it gets on larger screens, in px. */
		width?: number;
		children: Snippet;
	}

	let { open, onclose, onopen, labelledby, describedby, width = 440, children }: Props = $props();

	let el = $state<HTMLDialogElement>();

	$effect(() => {
		if (!el) return;
		if (open && !el.open) {
			el.showModal();
			onopen?.();
		} else if (!open && el.open) {
			el.close();
		}
	});
</script>

<dialog
	bind:this={el}
	class="modal"
	style:--sheet-width={`${width}px`}
	aria-labelledby={labelledby}
	aria-describedby={describedby}
	oncancel={(e) => {
		e.preventDefault();
		onclose();
	}}
	onclick={(e) => {
		// The backdrop is the dialog itself, outside its card.
		if (e.target === el) onclose();
	}}
>
	{#if open}
		<div class="body">
			{@render children()}
		</div>
	{/if}
</dialog>

<style>
	.modal {
		width: min(var(--sheet-width), calc(100vw - 32px));
		max-width: none;
		max-height: calc(100dvh - 32px);
		padding: 0;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
		color: var(--text);
		box-shadow:
			0 20px 48px rgb(0 0 0 / 22%),
			0 2px 8px rgb(0 0 0 / 10%);
	}

	.modal::backdrop {
		background: rgb(0 0 0 / 45%);
		backdrop-filter: blur(2px);
	}

	.modal[open] {
		animation: rise 0.18s ease-out;
	}

	.modal[open]::backdrop {
		animation: fade 0.18s ease-out;
	}

	.body {
		display: grid;
		gap: 10px;
		padding: 22px 22px 18px;
	}

	@media (max-width: 560px) {
		.modal {
			width: 100vw;
			max-height: calc(100dvh - 24px);
			margin: auto 0 0;
			border-width: 1px 0 0;
			border-radius: var(--radius) var(--radius) 0 0;
		}

		.modal[open] {
			animation-name: slide;
		}

		.body {
			padding: 22px 20px calc(16px + env(safe-area-inset-bottom));
		}
	}

	@keyframes rise {
		from {
			opacity: 0;
			transform: translateY(8px) scale(0.98);
		}
	}

	@keyframes slide {
		from {
			transform: translateY(100%);
		}
	}

	@keyframes fade {
		from {
			opacity: 0;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.modal[open],
		.modal[open]::backdrop {
			animation: none;
		}
	}
</style>
