<script lang="ts">
	import {
		ago,
		loadHouseholds,
		loadUsers,
		signOutUser,
		type AdminHousehold,
		type AdminUser
	} from '#lib/admin.ts';
	import Activity from '@lucide/svelte/icons/activity';
	import Bell from '@lucide/svelte/icons/bell';
	import CalendarDays from '@lucide/svelte/icons/calendar-days';
	import House from '@lucide/svelte/icons/house';
	import LogOut from '@lucide/svelte/icons/log-out';
	import MailWarning from '@lucide/svelte/icons/mail-warning';
	import MonitorSmartphone from '@lucide/svelte/icons/monitor-smartphone';
	import Receipt from '@lucide/svelte/icons/receipt';
	import Repeat from '@lucide/svelte/icons/repeat';
	import Search from '@lucide/svelte/icons/search';
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import ShieldUser from '@lucide/svelte/icons/shield-user';
	import Users from '@lucide/svelte/icons/users';
	import Avatar from '#lib/components/Avatar.svelte';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { ask } from '#lib/dialog.svelte.ts';
	import { count, date } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';

	// The noun alone, in the form count() picks: "troška", "troškova".
	const plural = (n: number, one: string, few: string, many: string) => count(n, one, few, many).slice(String(n).length + 1);

	let users = $state<AdminUser[] | null>(null);
	let limit = $state(0);
	let households = $state<AdminHousehold[] | null>(null);
	let q = $state('');
	let busy = $state<string | null>(null);
	let error = $state('');
	let info = $state('');

	let timer: ReturnType<typeof setTimeout> | undefined;
	let seq = 0;

	async function load() {
		const mine = ++seq;
		try {
			const d = await loadUsers(q.trim());
			if (mine !== seq) return;
			users = d.users;
			limit = d.limit;
		} catch (err) {
			error = message(err);
		}
	}

	function search() {
		clearTimeout(timer);
		timer = setTimeout(load, 250);
	}

	load();
	loadHouseholds()
		.then((h) => (households = h))
		.catch((err) => (error = message(err)));

	async function signOut(u: AdminUser) {
		const self = u.id === session.userID;
		const ok = await ask({
			title: `Odjaviti ${u.display_name} sa svih uređaja?`,
			message: self
				? 'To ste vi: bićete odjavljeni i sa ovog uređaja.'
				: 'Biće odjavljen/a odmah, a obaveštenja na uređajima prestaju. Podaci ostaju; može ponovo da se prijavi.',
			confirm: 'Odjavi',
			danger: true
		});
		if (!ok) return;

		busy = u.id;
		error = '';
		info = '';
		try {
			const n = await signOutUser(u.id);
			info = `${u.display_name}: ${count(n, 'sesija je završena', 'sesije su završene', 'sesija je završeno')}.`;
			await load();
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}
</script>

<svelte:head><title>Korisnici · Administracija · Sitniš</title></svelte:head>

<p class="muted intro">
	Ko koristi ovaj server i koliko podataka ima, nikada sami troškovi. Administratore određuje
	<code>sitnis admin grant</code> na serveru.
</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}
{#if info}<div class="notice" role="status">{info}</div>{/if}

<div class="stack">
	<section class="card stack" aria-labelledby="users-title">
		<div class="cardhead">
			<h2 id="users-title"><Users size={20} aria-hidden="true" /> Korisnici</h2>
			{#if users}<span class="count">{users.length}{users.length === limit ? '+' : ''}</span>{/if}
		</div>
		<label class="search">
			<Search size={18} aria-hidden="true" />
			<input type="search" bind:value={q} oninput={search} placeholder="Ime ili adresa e-pošte" aria-label="Pretraga korisnika" />
		</label>

		{#if !users}
			<Skeleton count={4} />
		{:else if !users.length}
			<p class="empty-row"><Search size={18} aria-hidden="true" /> Nema korisnika{q.trim() ? ` za „${q.trim()}”` : ''}.</p>
		{:else}
			<ul class="rows">
				{#each users as u (u.id)}
					<li>
						<Avatar name={u.display_name} size={40} />
						<span class="body">
							<span class="title">
								{u.display_name}
								{#if u.id === session.userID}<span class="badge">vi</span>{/if}
								{#if u.admin}<span class="badge good tag"><ShieldUser size={12} aria-hidden="true" />administrator</span>{/if}
								{#if u.totp}<span class="badge tag"><ShieldCheck size={12} aria-hidden="true" />dva koraka</span>{/if}
								{#if !u.email_verified}<span class="badge warn tag"><MailWarning size={12} aria-hidden="true" />nepotvrđena adresa</span>{/if}
							</span>
							<span class="small email">{u.email}</span>
							<span class="meta">
								<span title="Nalog napravljen"><CalendarDays aria-hidden="true" /> od {date(u.created_at)}</span>
								<span><Activity aria-hidden="true" /> {u.last_active_at ? `aktivan/na ${ago(u.last_active_at)}` : 'nije prijavljen/a'}</span>
								<span><MonitorSmartphone aria-hidden="true" /> {count(u.sessions, 'uređaj', 'uređaja', 'uređaja')}</span>
								{#if u.push_devices}<span><Bell aria-hidden="true" /> {u.push_devices} sa obaveštenjima</span>{/if}
								<span><House aria-hidden="true" /> {u.household_members > 1 ? `domaćinstvo od ${u.household_members}` : 'samostalno'}</span>
							</span>
						</span>
						{#if u.sessions}
							<span class="end">
								<button
									class="btn small ghost danger"
									disabled={busy === u.id}
									aria-label={`Odjavi ${u.display_name} sa svih uređaja`}
									onclick={() => signOut(u)}
								>
									{#if busy === u.id}<span class="spinner"></span>{:else}<LogOut size={16} aria-hidden="true" />{/if}
									Odjavi svuda
								</button>
							</span>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</section>

	<section class="card stack" aria-labelledby="households-title">
		<div class="cardhead">
			<h2 id="households-title"><House size={20} aria-hidden="true" /> Domaćinstva</h2>
			{#if households}<span class="count">{households.length}</span>{/if}
		</div>
		{#if !households}
			<Skeleton count={3} />
		{:else if !households.length}
			<p class="empty-row"><House size={18} aria-hidden="true" /> Još nema domaćinstava.</p>
		{:else}
			<ul class="rows">
				{#each households as h (h.id)}
					<li>
						<span class="faces" aria-hidden="true">
							{#each h.members.slice(0, 3) as m, i (i)}<Avatar name={m} size={32} />{/each}
							{#if h.members.length > 3}<span class="avatar more">+{h.members.length - 3}</span>{/if}
							{#if !h.members.length}<span class="avatar more">?</span>{/if}
						</span>
						<span class="body">
							<span class="title">{h.members.join(', ') || 'bez članova'}</span>
							<span class="meta">
								<span><Users aria-hidden="true" /> {count(h.members.length, 'član', 'člana', 'članova')}</span>
								<span><CalendarDays aria-hidden="true" /> od {date(h.created_at)}</span>
							</span>
						</span>
						<span class="end figures">
							<span><Receipt size={14} aria-hidden="true" /><b class="num">{h.expenses}</b> {plural(h.expenses, 'trošak', 'troška', 'troškova')}</span>
							<span><Repeat size={14} aria-hidden="true" /><b class="num">{h.subscriptions}</b> {plural(h.subscriptions, 'pretplata', 'pretplate', 'pretplata')}</span>
						</span>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
</div>

<style>
	.search {
		position: relative;
		display: block;
	}

	.search > :global(.lucide-icon) {
		position: absolute;
		top: 50%;
		left: 12px;
		translate: 0 -50%;
		color: var(--muted);
		pointer-events: none;
	}

	.search input {
		width: 100%;
		padding-left: 40px;
		min-height: 44px;
	}

	.email {
		color: var(--muted);
	}

	.tag {
		display: inline-flex;
		align-items: center;
		gap: 4px;
	}

	.faces {
		display: flex;
		min-width: 54px;
	}

	.faces > :global(.avatar) {
		box-shadow: 0 0 0 2px var(--surface);
	}

	.faces > :global(.avatar + .avatar) {
		margin-left: -10px;
	}

	.avatar.more {
		width: 32px;
		height: 32px;
		background: var(--surface-2);
		color: var(--muted);
	}

	.figures {
		gap: 8px;
	}

	.figures > span {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 5px 12px;
		border-radius: 999px;
		background: var(--surface-2);
		color: var(--muted);
		font-size: 0.8125rem;
	}

	.figures b {
		color: var(--text);
		font-weight: 600;
	}
</style>
