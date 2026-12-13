<script lang="ts">
	// The confirmation dialog of lib/dialog.svelte.ts, shown once in the root
	// layout, in a Sheet.
	import Sheet from '#lib/components/Sheet.svelte';
	import { dialog } from '#lib/dialog.svelte.ts';

	let cancelButton = $state<HTMLButtonElement>();
	let confirmButton = $state<HTMLButtonElement>();

	const a = $derived(dialog.current);

	const answer = (ok: boolean) => a?.resolve(ok);
</script>

<Sheet
	open={a !== null}
	onclose={() => answer(false)}
	onopen={() => {
		// A destructive action isn't one Enter should confirm by accident.
		(a?.danger ? cancelButton : confirmButton)?.focus();
	}}
	labelledby="modal-title"
	describedby={a?.message ? 'modal-message' : undefined}
>
	{#if a}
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
	{/if}
</Sheet>

<style>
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
		/* The action on top, both full width. */
		.actions {
			flex-direction: column-reverse;
		}

		.actions .btn {
			min-height: 46px;
		}
	}
</style>
