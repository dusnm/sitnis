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
		/**
		 * Keeps it within the screen: only the content's element with the
		 * class sheet-scroll (a long list) shrinks and scrolls, so what's
		 * above and below it, the buttons included, stays in view. On a
		 * phone the whole sheet scrolls as usual.
		 */
		fit?: boolean;
		/** The headline cards' soft glow of the accent from its corner. */
		glow?: boolean;
		/** More room around and between what's in it, on a wide screen: for a large dialog. */
		roomy?: boolean;
		children: Snippet;
	}

	let { open, onclose, onopen, labelledby, describedby, width = 440, fit = false, glow = false, roomy = false, children }: Props = $props();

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
	class:glow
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
		<div class="body" class:fit class:roomy>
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

	.modal.glow {
		background:
			radial-gradient(
				circle at 0 0,
				light-dark(color-mix(in srgb, var(--accent) 9%, transparent), color-mix(in srgb, var(--accent) 12%, transparent)),
				transparent 60%
			),
			var(--surface);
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

	.body.roomy {
		gap: 14px;
		padding: 30px 36px 28px;
	}

	.body.fit {
		display: flex;
		flex-direction: column;
		max-height: calc(100dvh - 34px);
	}

	.body.fit > :global(*) {
		flex: none;
	}

	.body.fit > :global(.sheet-scroll) {
		flex: 0 1 auto;
		min-height: 120px;
		overflow-y: auto;
		overscroll-behavior: contain;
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

		.body,
		.body.roomy {
			gap: 10px;
			padding: 22px 20px calc(16px + env(safe-area-inset-bottom));
		}

		/* A phone stacks the fields, which leaves too little room for the
		   list: the whole sheet scrolls instead, the list at full height. */
		.body.fit {
			display: grid;
			max-height: none;
		}

		.body.fit > :global(.sheet-scroll) {
			min-height: 0;
			overflow-y: visible;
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
