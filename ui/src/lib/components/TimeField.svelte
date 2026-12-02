<script lang="ts">
	// A 24-hour time ("09:05"), typed; the value is "HH:mm" like
	// <input type="time">'s, whose display follows the browser's locale.
	// One-way, like DateField: pass value, take changes from onchange.
	import { untrack } from 'svelte';
	import { parseTimeText } from '#lib/format.ts';

	let {
		value = '',
		label,
		required = false,
		onchange
	}: { value?: string; label: string; required?: boolean; onchange: (value: string) => void } = $props();

	let text = $state(untrack(() => value));
	let invalid = $state(false);
	let input = $state<HTMLInputElement>();

	$effect(() => {
		const v = value;
		untrack(() => {
			if (parseTimeText(text) !== v) text = v;
		});
	});

	function commit() {
		const t = parseTimeText(text);
		if (!t) {
			invalid = text.trim() !== '' || required;
			input?.setCustomValidity(invalid ? 'Unesite vreme kao 09:05' : '');
			return;
		}

		invalid = false;
		input?.setCustomValidity('');
		text = t;
		if (t !== value) onchange(t);
	}
</script>

<input
	bind:this={input}
	bind:value={text}
	type="text"
	inputmode="numeric"
	autocomplete="off"
	placeholder="00:00"
	maxlength="5"
	aria-label={label}
	aria-invalid={invalid}
	{required}
	onblur={commit}
	onkeydown={(e) => e.key === 'Enter' && commit()}
	oninput={() => (invalid = false)}
/>

<style>
	input {
		width: 100%;
	}

	input[aria-invalid='true'] {
		border-color: var(--danger);
	}
</style>
