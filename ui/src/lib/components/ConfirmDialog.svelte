<script lang="ts">
	// The confirmation dialog of lib/dialog.svelte.ts, shown once in the root
	// layout. A native modal <dialog>: the page behind is inert, focus stays
	// inside, Esc and a tap outside cancel. A card in the middle of the
	// screen; on a phone, a sheet at the bottom, within the thumb's reach.
	import { dialog } from '#lib/dialog.svelte.ts';

	let el = $state<HTMLDialogElement>();
	let cancelButton = $state<HTMLButtonElement>();
	let confirmButton = $state<HTMLButtonElement>();

	const a = $derived(dialog.current);

	$effect(() => {
		if (!el) return;
		if (a && !el.open) {
			el.showModal();
			// A destructive action isn't one Enter should confirm by accident.
			(a.danger ? cancelButton : confirmButton)?.focus();
		} else if (!a && el.open) {
			el.close();
		}
	});

	const answer = (ok: boolean) => a?.resolve(ok);
</script>

<dialog
	bind:this={el}
	class="modal"
	aria-labelledby="modal-title"
	aria-describedby={a?.message ? 'modal-message' : undefined}
	oncancel={(e) => {
		e.preventDefault();
		answer(false);
	}}
	onclick={(e) => {
		// The backdrop is the dialog itself, outside its card.
		if (e.target === el) answer(false);
	}}
>
	{#if a}
		<div class="card-body">
			<h2 id="modal-title">{a.title}</h2>
			{#if a.message}<p id="modal-message">{a.message}</p>{/if}
			<div class="actions">
				<button bind:this={cancelButton} type="button" class="btn" onclick={() => answer(false)}>{a.cancel ?? 'Otkaži'}</button>
				<button
					bind:this={confirmButton}
					type="button"
					class="btn"
					class:primary={!a.danger}
					class:destructive={a.danger}
					onclick={() => answer(true)}>{a.confirm}</button
				>
			</div>
		</div>
	{/if}
</dialog>

<style>
	.modal {
		width: min(440px, calc(100vw - 32px));
		max-width: none;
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

	.card-body {
		display: grid;
		gap: 10px;
		padding: 22px 22px 18px;
	}

	h2 {
		margin: 0;
		font-size: 1.125rem;
		line-height: 1.35;
	}

	p {
		margin: 0;
		color: var(--muted);
		line-height: 1.5;
	}

	.actions {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 10px;
	}

	/* A solid red button: the one place an action can't be undone. */
	.destructive {
		background: var(--danger);
		border-color: var(--danger);
		color: light-dark(#ffffff, #1a0d10);
	}

	.destructive:hover {
		background: color-mix(in srgb, var(--danger) 85%, black);
		border-color: color-mix(in srgb, var(--danger) 85%, black);
	}

	@media (max-width: 560px) {
		.modal {
			width: 100vw;
			margin: auto 0 0;
			border-width: 1px 0 0;
			border-radius: var(--radius) var(--radius) 0 0;
		}

		.modal[open] {
			animation-name: slide;
		}

		.card-body {
			padding: 22px 20px calc(16px + env(safe-area-inset-bottom));
		}

		/* The action on top, both full width. */
		.actions {
			flex-direction: column-reverse;
		}

		.actions .btn {
			min-height: 46px;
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
