<script lang="ts">
	// The shortcut map: every keyboard shortcut, by where it works, with
	// the keys as this computer names them (Ctrl, or ⌘ on a Mac). Opened
	// with ? or Ctrl+/ (see +layout.svelte), or from the user menu.
	import X from '@lucide/svelte/icons/x';
	import Sheet from '#lib/components/Sheet.svelte';
	import { session } from '#lib/session.svelte.ts';
	import { groups, isMac, keysOf } from '#lib/shortcuts.ts';

	let { open, onclose }: { open: boolean; onclose: () => void } = $props();

	let closeButton = $state<HTMLButtonElement>();

	// Administracija only for the server's administrators.
	const shown = $derived(groups.map((g) => ({ ...g, shortcuts: g.shortcuts.filter((s) => !s.admin || session.me?.is_admin) })));
</script>

<Sheet {open} {onclose} onopen={() => closeButton?.focus()} labelledby="shortcuts-title" describedby="shortcuts-note" width={1100} fit glow>
	<div class="head">
		<h2 id="shortcuts-title">Prečice na tastaturi</h2>
		<button bind:this={closeButton} type="button" class="btn ghost small close" onclick={onclose} aria-label="Zatvori">
			<X size={18} aria-hidden="true" />
		</button>
	</div>
	<p id="shortcuts-note" class="note">Rade kad ne kucate u polju. Slova prečica važe bez Shift-a.</p>

	<div class="groups sheet-scroll">
		{#each shown as g (g.id)}
			<section class={g.id}>
				<h3>{g.title}</h3>
				<dl>
					{#each g.shortcuts as s (s.id)}
						<div class="line" class:wide={s.wide}>
							<dt>{s.label}</dt>
							<dd>
								{#each s.combos as c, i (i)}
									{#if i}<span class="or">ili</span>{/if}
									<span class="combo">
										{#each keysOf(c, isMac) as k, j (j)}{#if j && c.after}<span class="then">pa</span>{/if}<kbd>{k}</kbd>{/each}
									</span>
								{/each}
							</dd>
						</div>
					{/each}
				</dl>
			</section>
		{/each}
	</div>
</Sheet>

<style>
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
	}

	h2 {
		margin: 0;
		font-size: 1.125rem;
		line-height: 1.35;
	}

	.close {
		margin: -6px -8px -6px 0;
		padding: 6px;
	}

	.note {
		margin: 0 0 6px;
		color: var(--muted);
		font-size: 0.9rem;
		line-height: 1.5;
	}

	/* Columns on a computer, so the whole map fits without scrolling:
	   three on a wide screen, two on a smaller one, one on a phone. */
	.groups {
		display: grid;
		gap: 22px 24px;
		align-content: start;
		align-items: start;
		padding-bottom: 4px;
	}

	.everywhere {
		grid-area: everywhere;
	}

	.go {
		grid-area: go;
	}

	.list {
		grid-area: list;
	}

	.expense {
		grid-area: expense;
	}

	@media (min-width: 761px) {
		.groups {
			grid-template-columns: 1fr 1fr;
			grid-template-areas:
				'everywhere list'
				'go expense';
		}
	}

	@media (min-width: 1100px) {
		.groups {
			grid-template-columns: repeat(3, 1fr);
			grid-template-areas:
				'everywhere go expense'
				'list go expense';
		}
	}

	@media (max-width: 760px) {
		.groups {
			grid-template-areas: 'everywhere' 'go' 'list' 'expense';
		}
	}

	h3 {
		margin: 0 0 8px;
		color: var(--muted);
		font-size: 0.75rem;
		font-weight: 600;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}

	dl {
		display: grid;
		margin: 0;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface-2);
		overflow: hidden;
	}

	.line {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 16px;
		padding: 10px 14px;
	}

	.line + .line {
		border-top: 1px solid var(--border);
	}

	dt {
		min-width: 0;
	}

	dd {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		align-items: center;
		gap: 6px;
		margin: 0;
	}

	.combo {
		display: inline-flex;
		align-items: center;
		gap: 4px;
	}

	.then {
		color: var(--muted);
		font-size: 0.75rem;
	}

	.or {
		color: var(--muted);
		font-size: 0.8rem;
	}

	kbd {
		min-width: 1.9em;
		padding: 2px 7px;
		border: 1px solid var(--border);
		border-bottom-width: 2px;
		border-radius: 6px;
		background: var(--surface);
		color: var(--text);
		font: inherit;
		font-size: 0.8rem;
		font-weight: 600;
		line-height: 1.5;
		text-align: center;
	}

	/* The menu's shortcut is for a computer's layout only. */
	@media (max-width: 720px) {
		.line.wide {
			display: none;
		}
	}
</style>
