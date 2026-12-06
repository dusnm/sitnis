<script lang="ts">
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { del, post, put } from '#lib/api.ts';
	import ExpensesHeader from '#lib/components/ExpensesHeader.svelte';
	import { categories, loadCategories } from '#lib/categories.svelte.ts';
	import { categoryColor } from '#lib/colors.ts';
	import { count } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import type { Category } from '#lib/types.ts';

	const MAX = 60;

	let loading = $state(true);
	let name = $state('');
	let editing = $state<string | null>(null);
	let editName = $state('');
	let busy = $state<string | null>(null);
	let error = $state('');
	let info = $state('');

	// Always fresh: the item counts change as items are categorized.
	$effect(() => {
		loadCategories(true)
			.catch((err) => (error = message(err)))
			.finally(() => (loading = false));
	});

	const own = $derived(categories.list.filter((c) => !c.code));
	const defaults = $derived(categories.list.filter((c) => c.code));

	// No count from the server (an older one) is shown as nothing, not 0.
	const items = (c: Category) => (c.items === undefined ? '' : count(c.items, 'stavka', 'stavke', 'stavki'));

	async function run(what: string, fn: () => Promise<string>) {
		busy = what;
		error = '';
		info = '';
		try {
			info = await fn();
			await loadCategories(true);
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	const add = (e: SubmitEvent) => {
		e.preventDefault();
		return run('add', async () => {
			const { data } = await post<Category>('/categories', { name: name.trim() });
			name = '';
			return `Dodata je kategorija „${data.name}“.`;
		});
	};

	function startEdit(c: Category) {
		editing = c.id;
		editName = c.name;
		error = '';
	}

	const rename = (e: SubmitEvent, c: Category) => {
		e.preventDefault();
		const next = editName.trim();
		if (next === c.name) {
			editing = null;
			return;
		}

		return run(`rename:${c.id}`, async () => {
			await put(`/categories/${c.id}`, { name: next });
			editing = null;
			return `„${c.name}“ je sada „${next}“.`;
		});
	};

	const remove = (c: Category) => {
		const n = c.items ?? 0;
		const note = n ? ` ${count(n, 'stavka ostaće', 'stavke ostaće', 'stavki ostaće')} bez kategorije.` : '';
		if (!confirm(`Obrisati kategoriju „${c.name}“?${note}`)) return;

		return run(`delete:${c.id}`, async () => {
			await del(`/categories/${c.id}`);
			if (editing === c.id) editing = null;
			return `Kategorija „${c.name}“ je obrisana.`;
		});
	};
</script>

<svelte:head><title>Kategorije · Troškovi · Sitniš</title></svelte:head>

<ExpensesHeader view="categories" />

<p class="muted">
	Kategorije dele svi članovi vašeg <a href="/household">domaćinstva</a>. Dodirnite kategoriju da vidite njene stavke.
	Podrazumevane možete preimenovati, a stavke se u njih i dalje razvrstavaju automatski; obrisati se mogu samo vaše.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}
{#if info}<div class="notice" role="status">{info}</div>{/if}

<div class="stack">
	<section class="card stack">
		<h2>Nova kategorija</h2>
		<form class="row" onsubmit={add}>
			<input class="grow" bind:value={name} maxlength={MAX} required placeholder="npr. Kućni ljubimci" aria-label="Naziv nove kategorije" />
			<button class="btn primary" disabled={busy === 'add' || !name.trim()}>
				{#if busy === 'add'}<span class="spinner"></span>{/if}
				Dodaj
			</button>
		</form>
	</section>

	{#if loading && !categories.loaded}
		<Skeleton count={6} />
	{:else}
		{#snippet row(c: Category)}
			<li class="category">
				{#if editing === c.id}
					<form class="row grow" onsubmit={(e) => rename(e, c)}>
						<!-- svelte-ignore a11y_autofocus -->
						<input class="grow" bind:value={editName} maxlength={MAX} required autofocus aria-label="Novi naziv za {c.name}" />
						<button class="btn small primary" disabled={busy === `rename:${c.id}` || !editName.trim()}>Sačuvaj</button>
						<button type="button" class="btn small ghost" onclick={() => (editing = null)}>Otkaži</button>
					</form>
				{:else}
					<a class="what" href={`/items?category=${c.id}`} title={`Stavke u kategoriji „${c.name}“`}>
						<span class="dot" aria-hidden="true" style:background={categoryColor(c)}></span>
						<span class="label">
							<strong>{c.name}</strong>
							{#if items(c)}<span class="small muted">{items(c)}</span>{/if}
						</span>
					</a>
					<span class="actions">
						<button class="btn small ghost" onclick={() => startEdit(c)}>Preimenuj</button>
						{#if !c.code}
							<button class="btn small ghost danger" disabled={busy === `delete:${c.id}`} onclick={() => remove(c)}>Obriši</button>
						{/if}
					</span>
				{/if}
			</li>
		{/snippet}

		<section class="card stack">
			<h2>Vaše kategorije</h2>
			{#if own.length}
				<ul class="list">
					{#each own as c (c.id)}{@render row(c)}{/each}
				</ul>
			{:else}
				<p class="muted small">Još nemate svojih kategorija.</p>
			{/if}
		</section>

		<section class="card stack">
			<h2>Podrazumevane</h2>
			<p class="muted small">Ovde se stavke razvrstavaju automatski, prema cenovnicima trgovinskih lanaca i delatnosti prodavca.</p>
			<ul class="list">
				{#each defaults as c (c.id)}{@render row(c)}{/each}
			</ul>
		</section>
	{/if}
</div>

<style>
	h2 {
		margin: 0;
	}

	.category {
		display: flex;
		align-items: center;
		gap: 12px;
		min-height: 48px;
	}

	.what {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 10px;
		align-self: stretch;
		color: var(--text);
	}

	.label {
		min-width: 0;
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 2px 10px;
	}

	.dot {
		flex: none;
		width: 10px;
		height: 10px;
		border-radius: 50%;
	}

	.what:hover strong {
		color: var(--accent);
	}

	.what:hover {
		text-decoration: none;
	}

	.actions {
		display: flex;
		gap: 4px;
		flex-shrink: 0;
	}

	.grow {
		flex: 1;
		min-width: 0;
	}
</style>
