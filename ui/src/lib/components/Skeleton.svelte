<script lang="ts">
	// Grey stand-ins for content that is loading, shaped like what will come:
	// lines (a total and its note), a card of them, or rows of a list (a
	// round badge, two lines and an amount). Screen readers hear "Učitavanje".
	let { variant = 'rows', count = 4 }: { variant?: 'lines' | 'card' | 'rows'; count?: number } = $props();
</script>

{#snippet lines()}
	<span class="block big" style:width="55%"></span>
	<span class="block" style:width="80%"></span>
{/snippet}

<div class="skeleton" role="status" aria-label="Učitavanje…">
	{#if variant === 'lines'}
		{@render lines()}
	{:else if variant === 'card'}
		<div class="card stack-sm">{@render lines()}</div>
		<div class="card rows">
			{#each { length: count } as _, i (i)}
				<span class="block" style:width="{90 - i * 12}%"></span>
			{/each}
		</div>
	{:else}
		<div class="card rows flush">
			{#each { length: count } as _, i (i)}
				<div class="row-item">
					<span class="block dot"></span>
					<span class="text">
						<span class="block" style:width="{70 - (i % 3) * 15}%"></span>
						<span class="block small" style:width="45%"></span>
					</span>
					<span class="block amount"></span>
				</div>
			{/each}
		</div>
	{/if}
</div>

<style>
	.skeleton {
		display: grid;
		gap: var(--space);
	}

	.stack-sm,
	.rows {
		display: grid;
		gap: 12px;
	}

	.flush {
		padding: 0;
		gap: 0;
	}

	.row-item {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 14px var(--space);
		border-top: 1px solid var(--border);
	}

	.row-item:first-child {
		border-top: 0;
	}

	.text {
		flex: 1;
		display: grid;
		gap: 8px;
	}

	.block {
		display: block;
		height: 0.9rem;
		border-radius: 6px;
		background: linear-gradient(90deg, var(--surface-2) 0%, color-mix(in srgb, var(--surface-2) 55%, var(--surface)) 50%, var(--surface-2) 100%);
		background-size: 200% 100%;
		animation: shimmer 1.6s ease-in-out infinite;
	}

	.block.big {
		height: 2rem;
	}

	.block.small {
		height: 0.7rem;
	}

	.block.dot {
		flex: none;
		width: 36px;
		height: 36px;
		border-radius: 50%;
	}

	.block.amount {
		flex: none;
		width: 72px;
	}

	@keyframes shimmer {
		from {
			background-position: 100% 0;
		}
		to {
			background-position: -100% 0;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.block {
			animation: none;
		}
	}
</style>
