<script lang="ts">
	import { ask } from '#lib/dialog.svelte.ts';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { del, post, put } from '#lib/api.ts';
	import ExpensesHeader from '#lib/components/ExpensesHeader.svelte';
	import { categories, loadCategories } from '#lib/categories.svelte.ts';
	import { categoryColor, groupColor, OTHER_GROUP } from '#lib/colors.ts';
	import { count } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import type { Category, CategoryGroup } from '#lib/types.ts';

	const MAX = 60;

	let loading = $state(true);
	let name = $state('');
	let newGroup = $state('');
	let groupName = $state('');
	let editing = $state<string | null>(null);
	let editName = $state('');
	let busy = $state<string | null>(null);
	let error = $state('');
	let info = $state('');

	// Dragging a category into another group's box, where there is a mouse
	// (or pen); on touch screens the picker on each row does it.
	let canDrag = $state(false);
	let dragging = $state<string | null>(null);
	let over = $state<string | null>(null);

	$effect(() => {
		const mq = matchMedia('(pointer: fine)');
		canDrag = mq.matches;
		const on = () => (canDrag = mq.matches);
		mq.addEventListener('change', on);
		return () => mq.removeEventListener('change', on);
	});

	// Always fresh: the item counts change as items are categorized.
	$effect(() => {
		loadCategories(true)
			.catch((err) => (error = message(err)))
			.finally(() => (loading = false));
	});

	const other = $derived(categories.groups.find((g) => g.code === OTHER_GROUP));

	// Each group with its categories; one the groups don't know (an older
	// server) goes in Ostalo.
	const boxes = $derived.by(() => {
		const known = new Set(categories.groups.map((g) => g.id));
		return categories.groups.map((g) => ({
			group: g,
			list: categories.list.filter((c) => c.group_id === g.id || (g === other && !known.has(c.group_id ?? '')))
		}));
	});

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
			const { data } = await post<Category>('/categories', { name: name.trim(), group_id: groupName || undefined });
			name = '';
			return `Dodata je kategorija „${data.name}“.`;
		});
	};

	const addGroup = (e: SubmitEvent) => {
		e.preventDefault();
		return run('add-group', async () => {
			const { data } = await post<CategoryGroup>('/category-groups', { name: newGroup.trim() });
			newGroup = '';
			return `Dodata je grupa „${data.name}“. Premestite kategorije u nju.`;
		});
	};

	function startEdit(id: string, current: string) {
		editing = id;
		editName = current;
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

	const renameGroup = (e: SubmitEvent, g: CategoryGroup) => {
		e.preventDefault();
		const next = editName.trim();
		if (next === g.name) {
			editing = null;
			return;
		}

		return run(`rename:${g.id}`, async () => {
			await put(`/category-groups/${g.id}`, { name: next });
			editing = null;
			return `Grupa „${g.name}“ je sada „${next}“.`;
		});
	};

	const remove = async (c: Category) => {
		const n = c.items ?? 0;
		const ok = await ask({
			title: `Obrisati kategoriju „${c.name}“?`,
			message: n ? `${count(n, 'stavka ostaće', 'stavke ostaće', 'stavki ostaće')} bez kategorije.` : undefined,
			confirm: 'Obriši',
			danger: true
		});
		if (!ok) return;

		return run(`delete:${c.id}`, async () => {
			await del(`/categories/${c.id}`);
			if (editing === c.id) editing = null;
			return `Kategorija „${c.name}“ je obrisana.`;
		});
	};

	const removeGroup = async (g: CategoryGroup, n: number) => {
		const ok = await ask({
			title: `Obrisati grupu „${g.name}“?`,
			message: `${n ? `${count(n, 'kategorija prelazi', 'kategorije prelaze', 'kategorija prelazi')}, kao i računi bez stavki,` : 'Računi bez stavki iz nje prelaze'} u „${other?.name ?? 'Ostalo'}“.`,
			confirm: 'Obriši',
			danger: true
		});
		if (!ok) return;

		return run(`delete:${g.id}`, async () => {
			await del(`/category-groups/${g.id}`);
			if (editing === g.id) editing = null;
			return `Grupa „${g.name}“ je obrisana.`;
		});
	};

	function move(id: string, groupID: string) {
		const c = categories.list.find((c) => c.id === id);
		const g = categories.groups.find((g) => g.id === groupID);
		if (!c || !g || c.group_id === groupID) return;

		// At once on screen; the reload puts it back if the server refuses.
		const from = c.group_id;
		c.group_id = groupID;
		return run(`move:${id}`, async () => {
			try {
				await put(`/categories/${id}`, { group_id: groupID });
			} catch (err) {
				c.group_id = from;
				throw err;
			}
			return `„${c.name}“ je sada u grupi „${g.name}“.`;
		});
	}

	function drop(e: DragEvent, g: CategoryGroup) {
		e.preventDefault();
		const id = e.dataTransfer?.getData('text/plain') || dragging;
		over = dragging = null;
		if (id) move(id, g.id);
	}
</script>

<svelte:head><title>Kategorije · Troškovi · Sitniš</title></svelte:head>

<ExpensesHeader view="categories" />

<p class="muted">
	Kategorije dele svi članovi vašeg <a href="/household">domaćinstva</a>. Dodirnite kategoriju da vidite njene stavke.
	Podrazumevane možete preimenovati, a stavke se u njih i dalje razvrstavaju automatski; obrisati se mogu samo vaše.
	Grupe sabiraju kategorije u statistici{canDrag ? '; kategoriju premestite prevlačenjem u drugu grupu ili izborom grupe' : '; kategoriju premestite izborom grupe'}.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}
{#if info}<div class="notice" role="status">{info}</div>{/if}

<div class="stack">
	<div class="forms">
		<section class="card stack">
			<h2>Nova kategorija</h2>
			<form class="row wrap" onsubmit={add}>
				<input class="grow" bind:value={name} maxlength={MAX} required placeholder="npr. Kućni ljubimci" aria-label="Naziv nove kategorije" />
				<select class="pick" bind:value={groupName} aria-label="Grupa nove kategorije">
					<option value="">{other?.name ?? 'Ostalo'}</option>
					{#each categories.groups.filter((g) => g !== other) as g (g.id)}
						<option value={g.id}>{g.name}</option>
					{/each}
				</select>
				<button class="btn primary" disabled={busy === 'add' || !name.trim()}>
					{#if busy === 'add'}<span class="spinner"></span>{/if}
					Dodaj
				</button>
			</form>
		</section>

		<section class="card stack">
			<h2>Nova grupa</h2>
			<form class="row" onsubmit={addGroup}>
				<input class="grow" bind:value={newGroup} maxlength={MAX} required placeholder="npr. Automobil" aria-label="Naziv nove grupe" />
				<button class="btn primary" disabled={busy === 'add-group' || !newGroup.trim()}>
					{#if busy === 'add-group'}<span class="spinner"></span>{/if}
					Dodaj
				</button>
			</form>
		</section>
	</div>

	{#if loading && !categories.loaded}
		<Skeleton count={6} />
	{:else}
		{#each boxes as { group: g, list } (g.id)}
			<section
				class="group"
				class:over={over === g.id}
				style:--g={groupColor(g)}
				aria-label={`Grupa ${g.name}`}
				ondragover={(e) => {
					if (!dragging) return;
					e.preventDefault();
					if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
					over = g.id;
				}}
				ondragleave={(e) => {
					if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node)) over = over === g.id ? null : over;
				}}
				ondrop={(e) => drop(e, g)}
			>
				<header class="head">
					{#if editing === g.id}
						<form class="row grow" onsubmit={(e) => renameGroup(e, g)}>
							<!-- svelte-ignore a11y_autofocus -->
							<input class="grow" bind:value={editName} maxlength={MAX} required autofocus aria-label="Novi naziv za grupu {g.name}" />
							<button class="btn small primary" disabled={busy === `rename:${g.id}` || !editName.trim()}>Sačuvaj</button>
							<button type="button" class="btn small ghost" onclick={() => (editing = null)}>Otkaži</button>
						</form>
					{:else}
						<h2 class="grow">
							<span class="swatch" aria-hidden="true"></span>
							<span class="title">
								{g.name}
								<span class="small muted count">{count(list.length, 'kategorija', 'kategorije', 'kategorija')}</span>
							</span>
						</h2>
						<span class="actions">
							<button class="btn small ghost" onclick={() => startEdit(g.id, g.name)}>Preimenuj</button>
							{#if g.code !== OTHER_GROUP}
								<button class="btn small ghost danger" disabled={busy === `delete:${g.id}`} onclick={() => removeGroup(g, list.length)}>Obriši</button>
							{/if}
						</span>
					{/if}
				</header>

				{#if list.length}
					<ul class="list">
						{#each list as c (c.id)}
							<li
								class="category"
								class:dragging={dragging === c.id}
								draggable={canDrag && editing !== c.id}
								ondragstart={(e) => {
									dragging = c.id;
									e.dataTransfer?.setData('text/plain', c.id);
									if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
								}}
								ondragend={() => (over = dragging = null)}
							>
								{#if editing === c.id}
									<form class="row grow" onsubmit={(e) => rename(e, c)}>
										<!-- svelte-ignore a11y_autofocus -->
										<input class="grow" bind:value={editName} maxlength={MAX} required autofocus aria-label="Novi naziv za {c.name}" />
										<button class="btn small primary" disabled={busy === `rename:${c.id}` || !editName.trim()}>Sačuvaj</button>
										<button type="button" class="btn small ghost" onclick={() => (editing = null)}>Otkaži</button>
									</form>
								{:else}
									<a class="what" href={`/items?category=${c.id}`} title={`Stavke u kategoriji „${c.name}“`} draggable="false">
										{#if canDrag}<span class="grip" aria-hidden="true">⋮⋮</span>{/if}
										<span class="dot" aria-hidden="true" style:background={categoryColor(c, g)}></span>
										<span class="label">
											<strong>{c.name}</strong>
											{#if items(c)}<span class="small muted">{items(c)}</span>{/if}
										</span>
									</a>
									<span class="tools">
										<select
											class="pick small"
											aria-label={`Grupa za ${c.name}`}
											value={g.id}
											disabled={busy === `move:${c.id}`}
											onchange={(e) => move(c.id, (e.currentTarget as HTMLSelectElement).value)}
										>
											{#each categories.groups as o (o.id)}
												<option value={o.id}>{o.name}</option>
											{/each}
										</select>
										<span class="actions">
											<button class="btn small ghost" onclick={() => startEdit(c.id, c.name)}>Preimenuj</button>
											{#if !c.code}
												<button class="btn small ghost danger" disabled={busy === `delete:${c.id}`} onclick={() => remove(c)}>Obriši</button>
											{/if}
										</span>
									</span>
								{/if}
							</li>
						{/each}
					</ul>
				{:else}
					<p class="muted small empty">
						{canDrag ? 'Prevucite kategoriju ovde ili joj izaberite ovu grupu.' : 'Nema kategorija. Izaberite ovu grupu kod neke kategorije.'}
					</p>
				{/if}
			</section>
		{/each}
	{/if}
</div>

<style>
	h2 {
		margin: 0;
	}

	.forms {
		display: grid;
		grid-template-columns: 3fr 2fr;
		gap: var(--space);
	}

	@media (max-width: 900px) {
		.forms {
			grid-template-columns: 1fr;
		}
	}

	.forms .wrap .grow {
		flex: 2 1 180px;
	}

	.wrap {
		flex-wrap: wrap;
	}

	.forms .pick {
		flex: 1 1 150px;
		width: auto;
		min-width: 0;
	}

	/* A group: a box tinted in its colour. */
	.group {
		min-width: 0;
		--tint: color-mix(in srgb, var(--g) 7%, var(--surface));
		background: var(--tint);
		border: 1px solid color-mix(in srgb, var(--g) 30%, var(--border));
		border-left: 4px solid var(--g);
		border-radius: var(--radius);
		padding: 12px var(--space);
		transition:
			background 0.12s,
			box-shadow 0.12s;
	}

	.group.over {
		background: color-mix(in srgb, var(--g) 16%, var(--surface));
		box-shadow: 0 0 0 2px var(--g);
	}

	.head {
		display: flex;
		align-items: center;
		gap: 8px;
		min-height: 40px;
	}

	.head h2 {
		display: flex;
		align-items: center;
		gap: 10px;
		font-size: 1.05rem;
	}

	/* The name, with the count beside it or, when long, under it. */
	.title {
		min-width: 0;
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0 10px;
	}

	.swatch {
		flex: none;
		width: 12px;
		height: 12px;
		border-radius: 4px;
		background: var(--g);
	}

	.count {
		font-weight: 400;
	}

	.group .list {
		margin-top: 4px;
	}

	.empty {
		margin: 4px 0 0;
	}

	.category {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 4px 12px;
		min-height: 48px;
	}

	.category[draggable='true'] {
		cursor: grab;
	}

	.category.dragging {
		opacity: 0.45;
	}

	.grip {
		color: var(--muted);
		font-size: 0.8rem;
		letter-spacing: -2px;
		opacity: 0;
		transition: opacity 0.12s;
	}

	.category:hover .grip {
		opacity: 1;
	}

	.what {
		flex: 1 1 220px;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 10px;
		align-self: stretch;
		color: var(--text);
	}

	.label {
		min-width: 0;
		overflow-wrap: anywhere;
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

	.tools {
		display: flex;
		align-items: center;
		gap: 8px;
		margin-left: auto;
	}

	.pick.small {
		width: 190px;
		min-height: 32px;
		padding-top: 0;
		padding-bottom: 0;
		font-size: 0.875rem;
		background-color: var(--surface);
	}

	.actions {
		display: flex;
		gap: 4px;
		flex-shrink: 0;
	}

	/* Room for both buttons, so the pickers line up whether or not a row
	   has Obriši. */
	.tools .actions {
		min-width: 150px;
	}

	.grow {
		flex: 1;
		min-width: 0;
	}

	/* On phones the picker and buttons go under the name, indented by
	   padding rather than a margin so the row stays within the box. The
	   picker takes what the buttons leave: from a zero basis, since
	   Safari sizes a select to its longest choice and won't shrink it. */
	@media (max-width: 720px) {
		.tools {
			flex: 1 1 100%;
			min-width: 0;
			margin: 0 0 8px;
			padding-left: 20px;
		}

		.pick.small {
			flex: 1 1 0;
			width: 0;
			min-width: 0;
		}
	}
</style>
