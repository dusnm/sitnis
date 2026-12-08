<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import { ask } from '#lib/dialog.svelte.ts';
	import { del, post, put } from '#lib/api.ts';
	import Avatar from '#lib/components/Avatar.svelte';
	import { categories, loadCategories } from '#lib/categories.svelte.ts';
	import { count, date, dateTime } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { loadHousehold, session, setHousehold } from '#lib/session.svelte.ts';
	import type { Household, Invite } from '#lib/types.ts';

	const household = $derived(session.household);

	$effect(() => {
		loadCategories().catch(() => {});
	});

	const own = $derived(categories.list.filter((c) => !c.code).length);

	let name = $state('');
	let renaming = $state(false);
	let invite = $state<Invite | null>(null);
	let copied = $state(false);
	let code = $state('');
	let busy = $state<string | null>(null);
	let error = $state('');
	let info = $state('');

	async function run(what: string, fn: () => Promise<void>) {
		busy = what;
		error = '';
		info = '';
		try {
			await fn();
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	// Joining or leaving changes the household and with it the categories.
	async function moved(h: Household, note: string) {
		setHousehold(h);
		invite = null;
		info = note;
		await loadCategories(true);
	}

	function startRename() {
		name = household?.name ?? '';
		renaming = true;
	}

	const rename = (e: SubmitEvent) => {
		e.preventDefault();
		return run('rename', async () => {
			const { data } = await put<Household>('/household', { name: name.trim() });
			setHousehold(data);
			renaming = false;
		});
	};

	const createInvite = () =>
		run('invite', async () => {
			const { data } = await post<Invite>('/household/invites');
			invite = data;
			copied = false;
		});

	async function copy() {
		if (!invite) return;
		try {
			await navigator.clipboard.writeText(invite.code);
			copied = true;
		} catch {
			copied = false;
		}
	}

	const join = async (e: SubmitEvent) => {
		e.preventDefault();
		const c = code.trim().toUpperCase();
		if (
			household &&
			household.members.length > 1 &&
			!(await ask({
				title: 'Preći u drugo domaćinstvo?',
				message: 'Napuštate trenutno domaćinstvo; vaši troškovi prelaze u novo.',
				confirm: 'Pridruži se'
			}))
		)
			return;

		return run('join', async () => {
			const { data } = await post<Household>('/household/join', { code: c });
			code = '';
			await moved(data, `Pridružili ste se domaćinstvu „${data.name}“. Vaši troškovi su sada deo njega.`);
		});
	};

	const leave = async () => {
		const ok = await ask({
			title: 'Napustiti domaćinstvo?',
			message: 'Troškove koje ste vi dodali nosite sa sobom u novo, lično domaćinstvo.',
			confirm: 'Napusti',
			danger: true
		});
		if (!ok) return;
		return run('leave', async () => {
			const { data } = await post<Household>('/household/leave');
			await moved(data, 'Napustili ste domaćinstvo. Sada imate svoje, lično.');
		});
	};

	const remove = async (userID: string, who: string) => {
		const ok = await ask({
			title: `Ukloniti člana ${who}?`,
			message: 'Troškovi koje je dodao/la idu sa njim/njom u novo, lično domaćinstvo.',
			confirm: 'Ukloni',
			danger: true
		});
		if (!ok) return;
		return run(`remove:${userID}`, async () => {
			await del(`/household/members/${userID}`);
			await loadHousehold();
			info = `${who} više nije član domaćinstva.`;
		});
	};
</script>

<svelte:head><title>Domaćinstvo · Sitniš</title></svelte:head>

<h1>Domaćinstvo</h1>
<p class="muted">Članovi domaćinstva vide i uređuju troškove jedni drugih i dele kategorije.</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}
{#if info}<div class="notice" role="status">{info}</div>{/if}

{#if !household}
	<p class="muted"><span class="spinner"></span> Učitavanje…</p>
{:else}
	<div class="stack">
		<section class="card stack">
			{#if renaming}
				<form class="row" onsubmit={rename}>
					<input class="grow" bind:value={name} maxlength="100" required aria-label="Naziv domaćinstva" />
					<button class="btn primary" disabled={busy === 'rename'}>Sačuvaj</button>
					<button type="button" class="btn ghost" onclick={() => (renaming = false)}>Otkaži</button>
				</form>
			{:else}
				<div class="spread">
					<h2>{household.name}</h2>
					<button class="btn small ghost" onclick={startRename}>Preimenuj</button>
				</div>
			{/if}

			<ul class="list members">
				{#each household.members as m (m.user_id)}
					<li class="member">
						<Avatar userID={m.user_id} version={m.photo_version} name={m.display_name} size={36} />
						<span class="who">
							<strong>{m.display_name}</strong>
							{#if m.you}<span class="badge">vi</span>{/if}
							<span class="small muted">član od {date(m.joined_at)}</span>
						</span>
						{#if !m.you}
							<button
								class="btn small ghost danger"
								disabled={busy === `remove:${m.user_id}`}
								onclick={() => remove(m.user_id, m.display_name)}>Ukloni</button
							>
						{/if}
					</li>
				{/each}
			</ul>

			{#if household.members.length > 1}
				<div><button class="btn danger small" disabled={busy === 'leave'} onclick={leave}>Napusti domaćinstvo</button></div>
			{/if}
		</section>

		<section class="card stack">
			<div class="spread">
				<h2>Kategorije</h2>
				<a class="btn small" href="/categories">Uredi kategorije</a>
			</div>
			<p class="muted small">
				{#if categories.loaded}
					{count(categories.list.length, 'kategorija', 'kategorije', 'kategorija')}, od toga {count(own, 'vaša', 'vaše', 'vaših')}.
				{/if}
				Zajedničke su za celo domaćinstvo; nalaze se pod Troškovi → Kategorije.
			</p>
		</section>

		<section class="card stack">
			<h2>Pozovite člana</h2>
			<p class="muted small">
				Kod važi 7 dana i može se iskoristiti jednom. Ko se pridruži, donosi i svoje troškove.
			</p>
			{#if invite}
				<div class="invite">
					<code>{invite.code}</code>
					<button class="btn small" onclick={copy}>{#if copied}<Check size={16} aria-hidden="true" />{/if}{copied ? 'Kopirano' : 'Kopiraj'}</button>
				</div>
				<p class="small muted">Važi do {dateTime(invite.expires_at)}. Kod se prikazuje samo sada.</p>
			{/if}
			<div>
				<button class="btn primary" disabled={busy === 'invite'} onclick={createInvite}>
					{#if busy === 'invite'}<span class="spinner"></span>{/if}
					{invite ? 'Novi kod' : 'Napravi kod za poziv'}
				</button>
			</div>
		</section>

		<section class="card stack" id="join">
			<h2>Pridružite se domaćinstvu</h2>
			<form class="row" onsubmit={join}>
				<input
					class="grow code-input"
					bind:value={code}
					required
					minlength="8"
					maxlength="16"
					placeholder="Kod za poziv"
					autocomplete="off"
					autocapitalize="characters"
					spellcheck="false"
					aria-label="Kod za poziv"
				/>
				<button class="btn" disabled={busy === 'join'}>
					{#if busy === 'join'}<span class="spinner"></span>{/if}
					Pridruži se
				</button>
			</form>
		</section>
	</div>
{/if}

<style>
	h2 {
		margin: 0;
	}

	.members {
		margin: 0;
	}

	.member {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 10px 0;
	}

	.who {
		flex: 1;
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 4px 8px;
	}

	.grow {
		flex: 1;
		min-width: 0;
	}

	.invite {
		display: flex;
		align-items: center;
		gap: 12px;
	}

	code {
		font-size: 1.6rem;
		font-weight: 700;
		letter-spacing: 0.15em;
		padding: 6px 14px;
		border-radius: var(--radius-sm);
		background: var(--surface-2);
	}

	.code-input {
		text-transform: uppercase;
		letter-spacing: 0.1em;
	}

	.code-input::placeholder {
		text-transform: none;
		letter-spacing: normal;
	}
</style>
