<script lang="ts">
	import { del, get, post } from '#lib/api.ts';
	import { date } from '#lib/format.ts';
	import { inviteLink } from '#lib/invites.ts';
	import { message } from '#lib/messages.ts';
	import { loadProfile } from '#lib/profile.svelte.ts';
	import type { CreatedInvite, InviteList, RegistrationInvite } from '#lib/types.ts';

	let list = $state<InviteList | null>(null);
	let created = $state<string | null>(null);
	let copied = $state(false);
	let busy = $state<string | null>(null);
	let error = $state('');

	const canShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function';

	async function load() {
		try {
			list = (await get<InviteList>('/invites')).data;
		} catch (err) {
			error = message(err);
		}
	}

	load();

	async function create() {
		busy = 'create';
		error = '';
		copied = false;
		try {
			const { data } = await post<CreatedInvite>('/invites');
			created = inviteLink(data.path, location.origin);
			await load();
			loadProfile().catch(() => {});
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	async function copy() {
		if (!created) return;
		try {
			await navigator.clipboard.writeText(created);
			copied = true;
		} catch {
			copied = false;
		}
	}

	async function share() {
		if (!created) return;
		await navigator.share({ title: 'Pozivnica za Sitniš', text: 'Pozivam te da koristiš Sitniš:', url: created }).catch(() => {});
	}

	async function revoke(i: RegistrationInvite) {
		if (!confirm('Opozvati ovu pozivnicu? Link prestaje da važi, a pozivnica vam se vraća.')) return;
		busy = i.id;
		error = '';
		try {
			await del(`/invites/${i.id}`);
			await load();
			loadProfile().catch(() => {});
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	const status = (i: RegistrationInvite) =>
		i.status === 'used'
			? `Iskoristio/la ${i.used_by || 'bivši korisnik'} · ${date(i.used_at!)}`
			: i.status === 'revoked'
				? 'Opozvana'
				: 'Neiskorišćena';
</script>

<section class="card stack" id="pozivnice" aria-labelledby="pozivnice-title">
	<div class="spread">
		<h2 id="pozivnice-title">Pozivnice</h2>
		{#if list}<span class="small muted">Preostalo {list.left} od {list.limit}</span>{/if}
	</div>
	<p class="small muted">
		Nalog se otvara samo uz pozivnicu. Svaka pozivnica važi za jednu osobu; opozvana neiskorišćena pozivnica vam se vraća.
	</p>

	{#if error}<div class="alert" role="alert">{error}</div>{/if}

	{#if created}
		<div class="created stack">
			<div class="small">Link za pozivnicu (prikazuje se samo sada):</div>
			<input class="link" readonly value={created} onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
			<div class="row">
				<button class="btn small" onclick={copy}>{copied ? 'Kopirano ✓' : 'Kopiraj'}</button>
				{#if canShare}<button class="btn small" onclick={share}>Podeli</button>{/if}
				<button class="btn small ghost" onclick={() => (created = null)}>Zatvori</button>
			</div>
		</div>
	{/if}

	<div>
		<button class="btn primary" disabled={!list || list.left === 0 || busy === 'create'} onclick={create}>
			{#if busy === 'create'}<span class="spinner"></span>{/if}
			Napravi pozivnicu
		</button>
	</div>

	{#if list?.invites.length}
		<ul class="list invites">
			{#each list.invites as i (i.id)}
				<li class="invite" class:dim={i.status === 'revoked'}>
					<span class="what">
						<span>{status(i)}</span>
						<span class="small muted">napravljena {date(i.created_at)}</span>
					</span>
					{#if i.status === 'unused'}
						<button class="btn small ghost danger" disabled={busy === i.id} onclick={() => revoke(i)}>Opozovi</button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	h2 {
		margin: 0;
	}

	.created {
		padding: 12px;
		border-radius: var(--radius-sm);
		background: var(--accent-soft);
	}

	.created > * + * {
		margin-top: 8px;
	}

	.link {
		width: 100%;
		font-family: ui-monospace, monospace;
		font-size: 0.85rem;
	}

	.invites {
		margin: 0;
	}

	.invite {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 10px 0;
	}

	.invite.dim {
		opacity: 0.6;
	}

	.what {
		flex: 1;
		display: grid;
	}
</style>
