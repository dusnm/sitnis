<script lang="ts">
	import Ban from '@lucide/svelte/icons/ban';
	import CalendarDays from '@lucide/svelte/icons/calendar-days';
	import Server from '@lucide/svelte/icons/server';
	import Ticket from '@lucide/svelte/icons/ticket';
	import TicketCheck from '@lucide/svelte/icons/ticket-check';
	import User from '@lucide/svelte/icons/user';
	import UserCheck from '@lucide/svelte/icons/user-check';
	import { loadInvites, type AdminInvite } from '#lib/admin.ts';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { date } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';

	let invites = $state<AdminInvite[] | null>(null);
	let limit = $state(0);
	let error = $state('');

	loadInvites()
		.then((d) => {
			invites = d.invites;
			limit = d.limit;
		})
		.catch((err) => (error = message(err)));

	const counts = $derived({
		unused: invites?.filter((i) => i.status === 'unused').length ?? 0,
		used: invites?.filter((i) => i.status === 'used').length ?? 0,
		revoked: invites?.filter((i) => i.status === 'revoked').length ?? 0
	});

	const LOOK = {
		unused: { icon: Ticket, chip: '', badge: 'good', word: 'važi' },
		used: { icon: TicketCheck, chip: 'idle', badge: '', word: 'iskorišćena' },
		revoked: { icon: Ban, chip: 'bad', badge: 'bad', word: 'opozvana' }
	} as const;
</script>

<svelte:head><title>Pozivnice · Administracija · Sitniš</title></svelte:head>

<p class="muted intro">
	Sve pozivnice za registraciju. Pozivnice servera pravi <code>sitnis invite</code>; korisnici svoje prave u
	Podešavanjima.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if !invites}
	{#if !error}<Skeleton count={4} />{/if}
{:else}
	<div class="stack">
		<div class="stats">
			<div class="card stat">
				<span class="chip" aria-hidden="true"><Ticket size={20} /></span>
				<span class="label">Važe</span>
				<span class="value">{counts.unused}</span>
			</div>
			<div class="card stat">
				<span class="chip idle" aria-hidden="true"><TicketCheck size={20} /></span>
				<span class="label">Iskorišćene</span>
				<span class="value">{counts.used}</span>
			</div>
			<div class="card stat">
				<span class="chip idle" aria-hidden="true"><Ban size={20} /></span>
				<span class="label">Opozvane</span>
				<span class="value">{counts.revoked}</span>
			</div>
		</div>

		<section class="card stack" aria-labelledby="invites-title">
			<div class="cardhead">
				<h2 id="invites-title"><Ticket size={20} aria-hidden="true" /> Pozivnice</h2>
				<span class="count">{invites.length}{invites.length === limit ? '+' : ''}</span>
			</div>

			{#if !invites.length}
				<p class="empty-row"><Ticket size={18} aria-hidden="true" /> Još nema pozivnica.</p>
			{:else}
				<ul class="rows">
					{#each invites as i (i.id)}
						{@const look = LOOK[i.status]}
						<li>
							<span class="chip sm {look.chip}" aria-hidden="true"><look.icon size={16} /></span>
							<span class="body">
								<span class="title">
									{#if i.status === 'used'}
										{i.used_by || 'obrisan nalog'}
									{:else if i.status === 'revoked'}
										Opozvana {date(i.revoked_at!)}
									{:else}
										Čeka da je neko iskoristi
									{/if}
								</span>
								<span class="meta">
									<span>
										{#if i.created_by}<User aria-hidden="true" /> {i.created_by}{:else}<Server aria-hidden="true" /> server{/if}
									</span>
									<span><CalendarDays aria-hidden="true" /> napravljena {date(i.created_at)}</span>
									{#if i.used_at}<span><UserCheck aria-hidden="true" /> registrovan/a {date(i.used_at)}</span>{/if}
								</span>
							</span>
							<span class="end"><span class="badge {look.badge}">{look.word}</span></span>
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	</div>
{/if}
