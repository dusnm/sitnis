<script lang="ts">
	import Bell from '@lucide/svelte/icons/bell';
	import BellOff from '@lucide/svelte/icons/bell-off';
	import CalendarClock from '@lucide/svelte/icons/calendar-clock';
	import Clock from '@lucide/svelte/icons/clock';
	import Inbox from '@lucide/svelte/icons/inbox';
	import Link2Off from '@lucide/svelte/icons/link-2-off';
	import Mail from '@lucide/svelte/icons/mail';
	import MailCheck from '@lucide/svelte/icons/mail-check';
	import MailX from '@lucide/svelte/icons/mail-x';
	import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
	import Send from '@lucide/svelte/icons/send';
	import { page } from '$app/state';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import { loadMail, loadPush, mailKind, pushService, retryAllMail, retryMail, type MailList, type Push } from '#lib/admin.ts';
	import { ask } from '#lib/dialog.svelte.ts';
	import { count, dateTime } from '#lib/format.ts';
	import { message } from '#lib/messages.ts';

	let status = $state<'queued' | 'failed'>(page.url.searchParams.get('status') === 'failed' ? 'failed' : 'queued');
	let list = $state<MailList | null>(null);
	let push = $state<Push | null>(null);
	let busy = $state<string | null>(null);
	let error = $state('');
	let info = $state('');

	async function load() {
		list = null;
		try {
			list = await loadMail(status);
		} catch (err) {
			error = message(err);
		}
	}

	$effect(() => {
		void status;
		load();
	});

	loadPush()
		.then((p) => (push = p))
		.catch((err) => (error = message(err)));

	async function retry(id: string) {
		busy = id;
		error = '';
		info = '';
		try {
			await retryMail(id);
			info = 'Poruka je ponovo na čekanju.';
			await load();
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	async function retryAll() {
		const ok = await ask({
			title: 'Ponovo poslati odbačenu poštu?',
			message: 'Sve odbačene poruke čiji linkovi još važe vraćaju se na čekanje i šalju se iznova.',
			confirm: 'Pošalji ponovo'
		});
		if (!ok) return;

		busy = 'all';
		error = '';
		info = '';
		try {
			const n = await retryAllMail();
			info = n ? `${count(n, 'poruka je', 'poruke su', 'poruka je')} ponovo na čekanju.` : 'Nijedna poruka ne može ponovo da se pošalje.';
			await load();
		} catch (err) {
			error = message(err);
		} finally {
			busy = null;
		}
	}

	const retryable = $derived(list?.mail.filter((m) => m.retryable).length ?? 0);
	const devices = $derived(push?.services.reduce((n, s) => n + s.count, 0) ?? 0);
</script>

<svelte:head><title>Pošta · Administracija · Sitniš</title></svelte:head>

<p class="muted intro">Pošta koju server šalje: kome i kakva, nikada njen sadržaj ni linkovi.</p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}
{#if info}<div class="notice" role="status">{info}</div>{/if}

<div class="stack">
	<section class="card stack" aria-labelledby="mail-title">
		<div class="cardhead">
			<h2 id="mail-title"><Mail size={20} aria-hidden="true" /> Pošta</h2>
			<div class="switch" role="group" aria-label="Koja pošta">
				<button class:on={status === 'queued'} aria-pressed={status === 'queued'} onclick={() => (status = 'queued')}>Na čekanju</button>
				<button class:on={status === 'failed'} aria-pressed={status === 'failed'} onclick={() => (status = 'failed')}>Odbačena</button>
			</div>
		</div>

		{#if list && !list.email}
			<div class="off">
				<span class="chip sm idle" aria-hidden="true"><MailX size={16} /></span>
				<span>
					Slanje pošte nije podešeno na serveru (<code>APP_SMTP_*</code>), pa se poruke ne šalju i adrese se ne
					potvrđuju.
				</span>
			</div>
		{/if}

		{#if status === 'failed' && retryable}
			<div class="bulk">
				<span class="small muted">
					{count(retryable, 'poruka može', 'poruke mogu', 'poruka može')} ponovo da se pošalje, recimo posle prekida SMTP-a.
				</span>
				<button class="btn primary small" disabled={busy === 'all'} onclick={retryAll}>
					{#if busy === 'all'}<span class="spinner"></span>{:else}<Send size={16} aria-hidden="true" />{/if}
					Pošalji ponovo sve
				</button>
			</div>
		{/if}

		{#if !list}
			<Skeleton count={3} />
		{:else if !list.mail.length}
			<p class="empty-row">
				{#if status === 'queued'}
					<MailCheck size={18} aria-hidden="true" /> Ništa ne čeka na slanje.
				{:else}
					<Inbox size={18} aria-hidden="true" /> Nema odbačene pošte. Čuva se 30 dana.
				{/if}
			</p>
		{:else}
			<ul class="rows">
				{#each list.mail as m (m.id)}
					<li>
						<span class="chip sm" class:bad={status === 'failed'} aria-hidden="true">
							{#if status === 'failed'}<MailX size={16} />{:else}<Mail size={16} />{/if}
						</span>
						<span class="body">
							<span class="title">{mailKind(m.kind)} <span class="to">{m.to}</span></span>
							<span class="meta">
								<span><CalendarClock aria-hidden="true" /> {dateTime(m.created_at)}</span>
								<span><RotateCcw aria-hidden="true" /> {count(m.attempts, 'pokušaj', 'pokušaja', 'pokušaja')}</span>
								{#if m.next_attempt_at && status === 'queued'}<span><Clock aria-hidden="true" /> sledeći {dateTime(m.next_attempt_at)}</span>{/if}
								{#if m.failed_at}<span><MailX aria-hidden="true" /> odbačena {dateTime(m.failed_at)}</span>{/if}
							</span>
							{#if m.last_error}<span class="errbox">{m.last_error}</span>{/if}
						</span>
						{#if status === 'failed'}
							<span class="end">
								{#if m.retryable}
									<button class="btn small" disabled={busy === m.id} onclick={() => retry(m.id)}>
										{#if busy === m.id}<span class="spinner"></span>{:else}<RotateCcw size={16} aria-hidden="true" />{/if}
										Pošalji ponovo
									</button>
								{:else}
									<span class="badge tag" title="Link u poruci je istekao ili iskorišćen"><Link2Off size={12} aria-hidden="true" />link istekao</span>
								{/if}
							</span>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</section>

	<section class="card stack" aria-labelledby="push-title">
		<div class="cardhead">
			<h2 id="push-title"><Bell size={20} aria-hidden="true" /> Obaveštenja na uređaju</h2>
			{#if push}<span class="count">{devices}</span>{/if}
		</div>
		{#if !push}
			<Skeleton count={2} />
		{:else}
			{#if !push.enabled}
				<div class="off">
					<span class="chip sm idle" aria-hidden="true"><BellOff size={16} /></span>
					<span>Obaveštenja na uređaju nisu podešena na serveru (<code>APP_VAPID_*</code>).</span>
				</div>
			{/if}
			{#if push.services.length}
				<ul class="rows">
					{#each push.services as s (s.host)}
						<li>
							<span class="chip sm" aria-hidden="true"><Bell size={16} /></span>
							<span class="body">
								<span class="title">{pushService(s.host)}</span>
								<span class="meter" aria-hidden="true"><span style:width="{(s.count / devices) * 100}%"></span></span>
								<span class="small muted">{s.host}</span>
							</span>
							<span class="end num share">{count(s.count, 'uređaj', 'uređaja', 'uređaja')}</span>
						</li>
					{/each}
				</ul>
			{:else if push.enabled}
				<p class="empty-row"><BellOff size={18} aria-hidden="true" /> Nijedan uređaj ne prima obaveštenja.</p>
			{/if}
		{/if}
	</section>
</div>

<style>
	.off {
		display: flex;
		align-items: center;
		gap: 14px;
		padding: 14px 16px;
		border: 1px dashed var(--border);
		border-radius: var(--radius-sm);
		color: var(--muted);
		font-size: 0.875rem;
	}

	.bulk {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 12px 16px;
		padding: 14px 16px;
		border-radius: var(--radius-sm);
		background: var(--accent-soft);
	}

	.to {
		color: var(--muted);
		font-weight: 400;
	}

	.tag {
		display: inline-flex;
		align-items: center;
		gap: 4px;
	}

	.body .meter {
		max-width: 320px;
		margin: 4px 0;
	}

	.share {
		font-weight: 600;
	}
</style>
