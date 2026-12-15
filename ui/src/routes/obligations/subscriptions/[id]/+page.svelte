<script lang="ts">
	// A subscription: adding one (/obligations/subscriptions/new), or
	// editing, cancelling, renewing or deleting one. Edits apply from the
	// next charge; expenses already charged stay as they are.
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import ExternalLink from '@lucide/svelte/icons/external-link';
	import DateField from '#lib/components/DateField.svelte';
	import Field from '#lib/components/Field.svelte';
	import MemberSelect from '#lib/components/MemberSelect.svelte';
	import SubscriptionIcon from '#lib/components/SubscriptionIcon.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, del, get, patch, post } from '#lib/api.ts';
	import { ask } from '#lib/dialog.svelte.ts';
	import { currencyName, dateText, DISPLAY_CURRENCIES, money, parseMoney } from '#lib/format.ts';
	import { shared } from '#lib/members.ts';
	import { fieldMessage, message } from '#lib/messages.ts';
	import { belgradeToday } from '#lib/plan.ts';
	import { session } from '#lib/session.svelte.ts';
	import { MAX_MONTHS, MIN_MONTHS, monthlyEquivalent, periodLabel, periods, siteHost } from '#lib/subscriptions.ts';
	import type { Subscription, SubscriptionPeriod } from '#lib/types.ts';

	const id = page.params.id ?? 'new';
	const isNew = id === 'new';
	const today = belgradeToday();
	const back = '/obligations?tab=pretplate';
	const fmt = (minor: number) => (minor / 100).toFixed(2).replace('.', ',');

	let sub = $state<Subscription | null>(null);
	let loadError = $state('');

	let name = $state('');
	let amount = $state('');
	let currency = $state('RSD');
	let period = $state<SubscriptionPeriod>('monthly');
	let months = $state(3);
	let nextDueOn = $state(today);
	let website = $state('');
	let ownerID = $state('');

	let error = $state('');
	let fields = $state<Record<string, string>>({});
	let busy = $state(false);

	function fill(s: Subscription) {
		sub = s;
		name = s.name;
		amount = fmt(s.amount);
		currency = s.currency;
		period = s.period;
		months = s.months ?? 3;
		nextDueOn = s.next_due_on < today ? today : s.next_due_on;
		website = s.website ?? '';
		ownerID = s.owner_id;
	}

	if (!isNew) {
		get<Subscription>(`/subscriptions/${id}`)
			.then(({ data }) => fill(data))
			.catch((err) => (loadError = message(err)));
	}

	// While its icon is fetched, ask again every 2 s for up to 30 s; only
	// the icon changes, never what is being typed.
	let polled = 0;
	$effect(() => {
		if (!sub || sub.icon_status !== 'pending' || polled >= 15) return;
		const t = setTimeout(() => {
			polled++;
			get<Subscription>(`/subscriptions/${id}`)
				.then(({ data }) => sub && (sub = { ...sub, icon_status: data.icon_status, icon_version: data.icon_version }))
				.catch(() => {});
		}, 2000);

		return () => clearTimeout(t);
	});

	const currencies = $derived.by(() => {
		const list: string[] = [...DISPLAY_CURRENCIES];
		if (sub && !list.includes(sub.currency)) list.push(sub.currency);
		return list;
	});

	const cancelled = $derived(!!sub?.cancelled_at);
	const parsed = $derived(parseMoney(amount));
	const perMonth = $derived(
		parsed && parsed > 0 && period !== 'monthly' ? monthlyEquivalent(parsed, period, period === 'months' ? months : undefined) : 0
	);

	function body() {
		return {
			name: name.trim(),
			amount: parsed ?? 0,
			currency,
			period,
			months: period === 'months' ? months : undefined,
			next_due_on: nextDueOn,
			website: website.trim(),
			owner_id: ownerID || undefined
		};
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		fields = {};
		if (!parsed || parsed <= 0) {
			fields = { amount: 'positive' };
			return;
		}

		busy = true;
		try {
			if (isNew) {
				const b = body();
				await post<Subscription>('/subscriptions', { ...b, website: b.website || undefined });
			} else {
				await patch<Subscription>(`/subscriptions/${id}`, body());
			}

			await goto(back, { replace: true });
		} catch (err) {
			error = message(err);
			fields = err instanceof ApiError ? err.fields : {};
		} finally {
			busy = false;
		}
	}

	async function act(run: () => Promise<unknown>, then: 'stay' | 'leave') {
		error = '';
		busy = true;
		try {
			await run();
			if (then === 'leave') await goto(back, { replace: true });
			else fill((await get<Subscription>(`/subscriptions/${id}`)).data);
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	async function cancel() {
		const ok = await ask({
			title: 'Otkazati pretplatu?',
			message: `${name} se više neće upisivati kao trošak. Troškovi koji su već upisani ostaju. Pretplatu kasnije možete obnoviti.`,
			confirm: 'Otkaži pretplatu',
			cancel: 'Nazad',
			danger: true
		});
		if (ok) await act(() => post(`/subscriptions/${id}/cancel`), 'leave');
	}

	async function resume() {
		const ok = await ask({
			title: 'Obnoviti pretplatu?',
			message:
				nextDueOn === today
					? 'Sledeća naplata je danas, pa se trošak upisuje odmah.'
					: `Sledeća naplata biće ${dateText(nextDueOn)}`,
			confirm: 'Obnovi',
			cancel: 'Nazad'
		});
		if (ok) await act(() => post(`/subscriptions/${id}/resume`, { next_due_on: nextDueOn }), 'stay');
	}

	async function remove() {
		const ok = await ask({
			title: 'Obrisati pretplatu?',
			message: 'Pretplata se briše zauvek. Troškovi koje je upisala ostaju.',
			confirm: 'Obriši',
			cancel: 'Nazad',
			danger: true
		});
		if (ok) await act(() => del(`/subscriptions/${id}`), 'leave');
	}
</script>

<svelte:head><title>{isNew ? 'Nova pretplata' : 'Pretplata'} · Sitniš</title></svelte:head>

<p><a class="iconic" href={back}><ArrowLeft size={16} aria-hidden="true" /> Pretplate</a></p>

{#if isNew}
	<h1>Nova pretplata</h1>
{:else if sub}
	<div class="title">
		<SubscriptionIcon subscription={sub} size={40} />
		<div>
			<h1>{sub.name}</h1>
			{#if sub.website}
				<a class="small iconic" href={sub.website} target="_blank" rel="noopener noreferrer"
					>{siteHost(sub.website)} <ExternalLink size={14} aria-hidden="true" /></a
				>
			{/if}
		</div>
	</div>
	{#if cancelled}
		<div class="notice">
			Pretplata je otkazana{sub.cancelled_at ? ` ${dateText(belgradeToday(new Date(sub.cancelled_at)))}` : ''} i ne upisuje se kao trošak.
			Obnovite je da bi se ponovo naplaćivala.
		</div>
	{/if}
{/if}

{#if loadError}<div class="alert" role="alert">{loadError}</div>{/if}

{#if sub && cancelled}
	<div class="stack">
		{#if error}<div class="alert" role="alert">{error}</div>{/if}
		<div class="card stack">
			<p class="summary">
				<span class="num">{money(sub.amount, sub.currency)}</span>
				{periodLabel(sub.period, sub.months)}
			</p>
			<div class="field">
				<span>Sledeća naplata posle obnove</span>
				<DateField value={nextDueOn} min={today} label="Sledeća naplata" required onchange={(v) => (nextDueOn = v)} />
				<small class="muted">Danas ili kasnije. Ako je danas, trošak se upisuje odmah.</small>
			</div>
		</div>
		<div class="actions">
			<button type="button" class="btn primary" disabled={busy || !nextDueOn} onclick={resume}>Obnovi</button>
			<button type="button" class="btn danger" disabled={busy} onclick={remove}>Obriši</button>
		</div>
	</div>
{:else if isNew || sub}
	<form class="stack" onsubmit={save}>
		{#if error}<div class="alert" role="alert">{error}</div>{/if}

		<fieldset class="card stack" disabled={busy}>
			{#if shared(session.household)}
				<Field label="Čija je" error={fields.owner_id}>
					<MemberSelect value={ownerID} label="Čija je" onchange={(v) => (ownerID = v)} />
				</Field>
			{/if}
			<Field label="Naziv" error={fields.name}>
				<input bind:value={name} maxlength="100" required placeholder="npr. Netflix" />
			</Field>
			<div class="two">
				<Field label="Iznos" error={fields.amount}>
					<input bind:value={amount} inputmode="decimal" placeholder="npr. 1.199,00" required />
				</Field>
				<Field label="Valuta" error={fields.currency}>
					<select bind:value={currency}>
						{#each currencies as c (c)}
							<option value={c}>{c} – {currencyName(c)}</option>
						{/each}
					</select>
				</Field>
			</div>
			{#if !isNew}<p class="small muted note">Nova cena važi od sledeće naplate.</p>{/if}
			<div class="two">
				<Field label="Period" error={fields.period}>
					<select bind:value={period}>
						{#each periods as p (p.period)}
							<option value={p.period}>{p.label}</option>
						{/each}
					</select>
				</Field>
				{#if period === 'months'}
					<Field label="Broj meseci" error={fields.months}>
						<input type="number" bind:value={months} min={MIN_MONTHS} max={MAX_MONTHS} step="1" required />
					</Field>
				{/if}
			</div>
			{#if perMonth}
				<p class="small muted note">
					Mesečno to je oko <span class="num">{money(perMonth, currency)}</span>.
				</p>
			{/if}
			<div class="field">
				<span>Sledeća naplata</span>
				<DateField value={nextDueOn} min={today} label="Sledeća naplata" required onchange={(v) => (nextDueOn = v)} />
				{#if fields.next_due_on}<small class="error">{fieldMessage(fields.next_due_on)}</small>{/if}
				<small class="muted">Danas ili kasnije. Ako je danas, trošak se upisuje odmah.</small>
			</div>
			<Field label="Sajt (nije obavezno)" error={fields.website}>
				<input bind:value={website} inputmode="url" autocomplete="off" maxlength="2048" placeholder="npr. netflix.com" />
			</Field>
		</fieldset>

		<div class="actions">
			<button class="btn primary" disabled={busy}>{isNew ? 'Dodaj pretplatu' : 'Sačuvaj'}</button>
			{#if !isNew}
				<button type="button" class="btn danger" disabled={busy} onclick={cancel}>Otkaži pretplatu</button>
			{/if}
		</div>
	</form>
{:else if !loadError}
	<p class="muted"><span class="spinner"></span> Učitavanje…</p>
{/if}

<style>
	.title {
		display: flex;
		align-items: center;
		gap: 12px;
		margin-bottom: var(--space);
	}

	.title h1 {
		margin: 0;
	}

	fieldset {
		border: 0;
		margin: 0;
		min-width: 0;
	}

	.two {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
		gap: 12px;
	}

	.note {
		margin: -4px 0 0;
	}

	.summary {
		margin: 0;
		font-weight: 550;
	}

	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
</style>
