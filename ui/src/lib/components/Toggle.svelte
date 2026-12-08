<script lang="ts">
	// An on/off switch with no text of its own: the text beside it names it,
	// through labelledby (or label when there is none to point at).
	interface Props {
		checked: boolean;
		disabled?: boolean;
		/** Shows a spinner in the knob while the change is saved. */
		busy?: boolean;
		labelledby?: string;
		describedby?: string;
		label?: string;
		onchange: (checked: boolean) => void;
	}

	let { checked, disabled = false, busy = false, labelledby, describedby, label, onchange }: Props = $props();
</script>

<button
	type="button"
	class="toggle"
	role="switch"
	aria-checked={checked}
	aria-labelledby={labelledby}
	aria-describedby={describedby}
	aria-label={label}
	aria-busy={busy || undefined}
	disabled={disabled || busy}
	onclick={() => onchange(!checked)}
>
	<span class="knob">{#if busy}<span class="spin"></span>{/if}</span>
</button>

<style>
	.toggle {
		--w: 44px;
		--h: 26px;
		--pad: 3px;
		flex: none;
		position: relative;
		width: var(--w);
		height: var(--h);
		border: 0;
		border-radius: 999px;
		padding: 0;
		background: color-mix(in srgb, var(--muted) 40%, transparent);
		cursor: pointer;
		transition: background-color 0.15s ease;
	}

	.toggle[aria-checked='true'] {
		background: var(--accent);
	}

	.toggle:hover:not(:disabled) {
		background: color-mix(in srgb, var(--muted) 55%, transparent);
	}

	.toggle[aria-checked='true']:hover:not(:disabled) {
		background: var(--accent-strong);
	}

	.toggle:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}

	.toggle:disabled {
		cursor: default;
		opacity: 0.5;
	}

	.toggle[aria-busy='true'] {
		opacity: 1;
	}

	.knob {
		position: absolute;
		top: var(--pad);
		left: var(--pad);
		display: grid;
		place-items: center;
		width: calc(var(--h) - 2 * var(--pad));
		height: calc(var(--h) - 2 * var(--pad));
		border-radius: 50%;
		background: #fff;
		box-shadow: 0 1px 2px rgb(0 0 0 / 0.25);
		transition: transform 0.15s ease;
	}

	.toggle[aria-checked='true'] .knob {
		transform: translateX(calc(var(--w) - var(--h)));
	}

	.spin {
		width: 10px;
		height: 10px;
		border: 2px solid color-mix(in srgb, var(--muted) 50%, transparent);
		border-top-color: var(--accent);
		border-radius: 50%;
		animation: spin 0.7s linear infinite;
	}

	@keyframes spin {
		to {
			transform: rotate(1turn);
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.toggle,
		.knob {
			transition: none;
		}
	}
</style>
