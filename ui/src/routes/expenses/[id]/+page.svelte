<script lang="ts">
	import ShopTile from '#lib/components/ShopTile.svelte';
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import Star from '@lucide/svelte/icons/star';
	import CalendarClock from '@lucide/svelte/icons/calendar-clock';
	import Printer from '@lucide/svelte/icons/printer';
	import FileDown from '@lucide/svelte/icons/file-down';
	import { canShareFiles, saveFile, shareFile } from '#lib/files.ts';
	import { install } from '#lib/install.svelte.ts';
	import Repeat from '@lucide/svelte/icons/repeat';
	import Share from '@lucide/svelte/icons/share';
	import { shareLink } from '#lib/share.ts';
	import Split from '@lucide/svelte/icons/split';
	import X from '@lucide/svelte/icons/x';
	import Avatar from '#lib/components/Avatar.svelte';
	import PlanDialog from '#lib/components/PlanDialog.svelte';
	import PriceHistoryDialog from '#lib/components/PriceHistoryDialog.svelte';
	import PriceButton from '#lib/components/PriceButton.svelte';
	import SplitDialog from '#lib/components/SplitDialog.svelte';
	import { ask } from '#lib/dialog.svelte.ts';
	import { matches, skip, titled } from '#lib/shortcuts.ts';
	import Skeleton from '#lib/components/Skeleton.svelte';
	import ReceiptPrint from '#lib/components/ReceiptPrint.svelte';
	import { isPortalLink } from '#lib/receiptPrint.ts';
	import QRCode from 'qrcode';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onDestroy, tick } from 'svelte';
	import { del, get, patch, put } from '#lib/api.ts';
	import CategorySelect from '#lib/components/CategorySelect.svelte';
	import GroupSelect from '#lib/components/GroupSelect.svelte';
	import MemberSelect from '#lib/components/MemberSelect.svelte';
	import Money from '#lib/components/Money.svelte';
	import { dateText, dateTime, money, quantity } from '#lib/format.ts';
	import { addedByNote, memberName } from '#lib/members.ts';
	import { dismissPrompt, INVOICE_ADVANCE, paymentText, planPrompt, promptDismissed } from '#lib/payments.ts';
	import { installmentWord, planSummary } from '#lib/plan.ts';
	import { splitSummary } from '#lib/split.ts';
	import { message } from '#lib/messages.ts';
	import { session } from '#lib/session.svelte.ts';
	import type { Bookmark, Expense, PlanMethod } from '#lib/types.ts';

	let expense = $state<Expense | null>(null);
	let error = $state('');
	let waiting = $state(false);
	let saving = $state<string | null>(null);
	let timer: ReturnType<typeof setTimeout> | undefined;
	let tries = 0;
	// Past the first minute: the portal hasn't published the items yet.
	let slow = $state(false);

	// A fresh receipt's items come from the portal: usually at once,
	// sometimes minutes later (the server keeps retrying). Checked every
	// 3 s for the first minute, then every 15 s for a quarter of an hour.
	const QUICK = 20;
	const TRIES = QUICK + 60;

	async function load() {
		try {
			const { data } = await get<Expense>(`/expenses/${page.params.id}`);
			expense = data;
			error = '';

			waiting = !!data.url && data.items.length === 0 && tries < TRIES;
			slow = tries >= QUICK;
			if (waiting) {
				tries++;
				timer = setTimeout(load, tries <= QUICK ? 3000 : 15000);
			}
		} catch (err) {
			error = message(err);
		}
	}

	$effect(() => {
		page.params.id;
		clearTimeout(timer);
		tries = 0;
		expense = null;
		load();

		// Stop checking once the page closes.
		return () => clearTimeout(timer);
	});

	onDestroy(() => clearTimeout(timer));

	// Printing the fiscal receipt (proof of purchase, e.g. for a warranty
	// claim): its text from the portal, its QR code drawn from the link.
	let printed = $state<{ journal: string; qr: string } | null>(null);
	let printing = $state(false);

	async function printReceipt() {
		if (!expense) return;
		printing = true;
		error = '';
		try {
			// iOS doesn't print from a home-screen app, and may drop a print
			// that follows a wait: there the receipt's PDF goes to the share
			// sheet, whose Print (Štampaj) prints it.
			if (install.ios && canShareFiles('application/pdf')) {
				const file = await receiptPDF();
				await shareFile(file, `Fiskalni račun: ${expense.merchant || 'Sitniš'}`);
				return;
			}

			const { data } = await get<{ journal: string; url: string }>(`/expenses/${expense.id}/journal`);
			// Low error correction: the fewest, largest modules for this
			// long link, as easy to scan as a printed code gets.
			const qr = await QRCode.toString(data.url, { type: 'svg', margin: 0, errorCorrectionLevel: 'L' });
			printed = { journal: data.journal, qr };
			await tick();
			// The receipt's Cyrillic letters, before the dialog draws the page.
			await document.fonts.load("400 12px 'IBM Plex Mono'", 'ФИСКАЛНИ РАЧУН');
			const html = document.documentElement;
			html.classList.add('printing-receipt');
			addEventListener('afterprint', () => html.classList.remove('printing-receipt'), { once: true });
			window.print();
		} catch (err) {
			error = message(err);
		} finally {
			printing = false;
		}
	}

	// The same copy as a PDF, laid out by the server, to keep or send.
	let savingPDF = $state(false);

	async function receiptPDF(): Promise<File> {
		const e = expense!;
		const { data } = await get<Blob>(`/expenses/${e.id}/journal.pdf`, { blob: true });
		return new File([data], `fiskalni-racun-${e.invoice_number || e.id}.pdf`, { type: 'application/pdf' });
	}

	async function saveReceiptPDF() {
		if (!expense) return;
		savingPDF = true;
		error = '';
		try {
			saveFile(await receiptPDF());
		} catch (err) {
			error = message(err);
		} finally {
			savingPDF = false;
		}
	}

	async function setCategory(itemID: string, categoryID: string) {
		saving = itemID;
		try {
			await put(`/items/${itemID}/category`, { category_id: categoryID || null });
			const it = expense?.items.find((i) => i.id === itemID);
			if (it) {
				it.category_id = categoryID || undefined;
				it.category_source = 'user';
			}
		} catch (err) {
			error = message(err);
		} finally {
			saving = null;
		}
	}

	// A receipt without items counts whole toward its group.
	async function setGroup(groupID: string) {
		if (!expense) return;
		saving = expense.id;
		try {
			await put(`/expenses/${expense.id}/group`, { category_group_id: groupID || null });
			expense.category_group_id = groupID || undefined;
		} catch (err) {
			error = message(err);
		} finally {
			saving = null;
		}
	}

	// Gives it to another member (receipts too); its items follow.
	async function setOwner(ownerID: string) {
		if (!expense || ownerID === expense.owner_id) return;
		const previous = expense.owner_id;
		expense.owner_id = ownerID;
		saving = expense.id;
		try {
			await put(`/expenses/${expense.id}/owner`, { owner_id: ownerID });
		} catch (err) {
			expense.owner_id = previous;
			error = message(err);
		} finally {
			saving = null;
		}
	}

	async function remove() {
		if (!expense) return;
		const ok = await ask({
			title: 'Obrisati ovaj trošak?',
			message: `${expense.merchant || 'Trošak'} se briše sa svim stavkama. Ovo se ne može poništiti.`,
			confirm: 'Obriši',
			danger: true
		});
		if (!ok) return;
		try {
			await del(`/expenses/${expense.id}`);
			await goto('/expenses');
		} catch (err) {
			error = message(err);
		}
	}

	const shared = $derived((session.household?.members.length ?? 0) > 1);
	// The item whose price history is open.
	let prices = $state<{ id: string; name: string } | null>(null);

	// The expense's own address, for someone in the household: the share
	// sheet on phones, else copied. It opens in the installed app where
	// Android has it claim the server's links, otherwise in the browser
	// (signing in first if needed).
	let linkNote = $state('');
	let linkFailed = $state('');
	let linkTimer: ReturnType<typeof setTimeout> | undefined;
	async function sendLink() {
		if (!expense) return;
		const url = `${location.origin}/expenses/${expense.id}`;
		const name = expense.merchant || 'Trošak';
		linkFailed = '';
		const how = await shareLink({ title: name, text: `${name}, ${dateTime(expense.issued_at)} · ${money(expense.total, expense.currency)}`, url });
		if (how === 'copied') {
			linkNote = 'Link je kopiran.';
			clearTimeout(linkTimer);
			linkTimer = setTimeout(() => (linkNote = ''), 4000);
		} else if (how === 'failed') linkFailed = url;
	}
	onDestroy(() => clearTimeout(linkTimer));

	// The member's own bookmark, to find this expense again (Troškovi →
	// Obeleženi). A change shows at once and goes back if the server
	// refuses it.
	let marking = $state(false);

	async function toggleBookmark() {
		if (!expense || marking) return;
		const e = expense;
		const before = e.bookmark;
		marking = true;
		error = '';
		try {
			if (before) {
				e.bookmark = undefined;
				await del(`/expenses/${e.id}/bookmark`);
			} else {
				e.bookmark = { created_at: new Date().toISOString() };
				const { data } = await put<Bookmark>(`/expenses/${e.id}/bookmark`);
				e.bookmark = data;
			}
		} catch (err) {
			e.bookmark = before;
			error = message(err);
		} finally {
			marking = false;
		}
	}

	// Splitting the bill among members; refunds can't be split.
	let splitting = $state(false);
	const canSplit = $derived(shared && !!expense && expense.total > 0);
	const photoOf = (id: string) => session.household?.members.find((m) => m.user_id === id)?.photo_version;

	// Paying it in installments; refunds have no plan.
	let planning = $state(false);
	// The method a new plan starts with: the one the question suggested.
	let planMethod = $state<PlanMethod>('card');
	const canPlan = $derived(!!expense && expense.total > 0);

	function openPlan(method: PlanMethod = 'card') {
		planMethod = method;
		planning = true;
	}

	// A large receipt paid by card or cheque: was it paid in installments?
	// Dismissing the question is remembered on this device.
	let dismissed = $state(false);
	$effect(() => {
		dismissed = promptDismissed(page.params.id ?? '');
	});
	const suggested = $derived(expense ? planPrompt(expense, dismissed) : null);

	function dismiss() {
		if (!expense) return;
		dismissPrompt(expense.id);
		dismissed = true;
	}

	// A cheque marked as not cashed yet stays open after its date.
	async function setUncashed(n: number, uncashed: boolean) {
		if (!expense) return;
		saving = `plan-${n}`;
		try {
			const { data } = await patch<Expense>(`/expenses/${expense.id}/plan/installments/${n}`, { uncashed });
			expense = data;
		} catch (err) {
			error = message(err);
		} finally {
			saving = null;
		}
	}

	// The action row's shortcuts (see #lib/shortcuts.ts): each does what
	// its button does, and only while the button is there.
	function shortcut(e: KeyboardEvent) {
		if (!expense || skip(e)) return;
		const run = (fn: () => unknown) => {
			e.preventDefault();
			fn();
		};

		const portal = isPortalLink(expense.url);
		if (matches(e, 'bookmark')) run(toggleBookmark);
		else if (matches(e, 'share')) run(sendLink);
		else if (portal && matches(e, 'print')) run(() => !printing && printReceipt());
		else if (portal && matches(e, 'pdf')) run(() => !savingPDF && saveReceiptPDF());
		else if (!expense.split && canSplit && matches(e, 'split')) run(() => (splitting = true));
		else if (!expense.plan && canPlan && matches(e, 'plan')) run(() => openPlan());
	}
</script>

<svelte:window onkeydown={shortcut} />

<svelte:head><title>{expense?.merchant || 'Trošak'} · Sitniš</title></svelte:head>

<p><a class="iconic" href="/expenses"><ArrowLeft size={16} aria-hidden="true" /> Troškovi</a></p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if expense}
	<div class="card glow stack">
		<div class="spread top">
			<div>
				<h1 class="merchant">
					{#if expense.logo}<ShopTile merchant={expense.merchant} logo={expense.logo} size={40} />{/if}
					<span>{expense.merchant || 'Račun se učitava…'}</span>
				</h1>
				<div class="muted small">
					{dateTime(expense.issued_at)}
					{#if expense.location}· {expense.location}{/if}
					{#if expense.invoice_type === INVOICE_ADVANCE}<span class="badge">Avansni račun</span>{/if}
				</div>

				{#if shared}
					<div class="owner muted small">
						<span>Član:</span>
						<MemberSelect value={expense.owner_id} disabled={saving === expense.id} onchange={setOwner} label="Čiji je trošak" />
						{#if addedByNote(session.household, expense)}<span>· {addedByNote(session.household, expense)}</span>{/if}
					</div>
				{/if}
			</div>
			<div class="total num"><Money amount={expense.total} currency={expense.currency} on={expense.issued_at} big /></div>
		</div>

		{#if expense.subscription_id}
			<p class="small muted from-sub">
				<a class="iconic" href={`/obligations/subscriptions/${expense.subscription_id}`}
					><Repeat size={16} aria-hidden="true" /> Naplata pretplate</a
				>
			</p>
		{/if}

		{#if expense.split}
			<div class="split stack">
				<div class="spread">
					<span class="small muted iconic"><Split size={16} aria-hidden="true" /> {splitSummary(expense.split.mode, expense.split.parts.length)}</span>
					{#if canSplit}<button class="btn small" onclick={() => (splitting = true)}>Izmeni raspodelu</button>{/if}
				</div>
				<ul class="parts">
					{#each expense.split.parts as p (p.user_id)}
						{@const name = memberName(session.household, p.user_id)}
						<li>
							<Avatar userID={p.user_id} version={photoOf(p.user_id)} {name} size={28} />
							<span class="who">{name}{p.user_id === session.userID ? ' (vi)' : ''}</span>
							<span class="num"><Money amount={p.amount} currency={expense.currency} on={expense.issued_at} /></span>
						</li>
					{/each}
				</ul>
			</div>
		{/if}

		{#if expense.plan}
			{@const p = expense.plan}
			<div class="plan stack">
				<div class="spread">
					<span class="small muted iconic"><CalendarClock size={16} aria-hidden="true" /> {planSummary(p, expense.currency)}</span>
					<button class="btn small" onclick={() => openPlan()}>Izmeni plan</button>
				</div>
				{#if p.bank || p.fee}
					<div class="small muted">
						{#if p.bank}{p.bank}{/if}
						{#if p.bank && p.fee}·{/if}
						{#if p.fee}naknada {money(p.fee, expense.currency)}{/if}
					</div>
				{/if}
				<ol class="installments">
					{#each p.installments as i (i.n)}
						<li class:paid={i.paid}>
							<span class="n small muted">{i.n}.</span>
							<span class="when">
								{dateText(i.due_on)}
								{#if i.cheque_number}<span class="small muted">· {installmentWord(p.method)} br. {i.cheque_number}</span>{/if}
								{#if i.paid}<span class="small muted">· plaćeno</span>{/if}
							</span>
							{#if p.method === 'cheques'}
								<label class="uncashed small">
									<input
										type="checkbox"
										checked={i.uncashed}
										disabled={saving === `plan-${i.n}`}
										onchange={(e) => setUncashed(i.n, e.currentTarget.checked)}
									/>
									Nije unovčen
								</label>
							{/if}
							<span class="num"
								><Money amount={i.amount + i.fee} currency={expense.currency} on={i.due_on} />{#if i.fee}<span class="small muted fee"
										>sa naknadom {money(i.fee, expense.currency)}</span
									>{/if}</span
							>
						</li>
					{/each}
				</ol>
				{#if p.over_cheque_limit}
					<p class="small muted">Neki ček je veći od 5.000 RSD, koliko se obično piše na jednom čeku.</p>
				{/if}
			</div>
		{/if}

		<div class="tools">
			<div class="row">
				{#if !expense.split && canSplit}
					<button class="btn small iconic" onclick={() => (splitting = true)} title={titled('Raspodeli račun među članovima', 'split')}><Split size={16} aria-hidden="true" /> Raspodeli račun</button>
				{/if}
				{#if !expense.plan && canPlan}
					<button class="btn small iconic" onclick={() => openPlan()} title={titled('Plaćeno na rate, čekovima ili odloženo', 'plan')}
						><CalendarClock size={16} aria-hidden="true" /> Plaćeno na rate</button
					>
				{/if}
				<!-- A copy of the fiscal receipt, e.g. as proof of purchase for a warranty claim. -->
				{#if isPortalLink(expense.url)}
					<button class="btn small iconic" onclick={printReceipt} disabled={printing} title={titled('Štampaj fiskalni račun', 'print')}>
						<Printer size={16} aria-hidden="true" />
						{printing ? 'Pripremam račun…' : 'Štampaj račun'}
					</button>
					<button class="btn small iconic" onclick={saveReceiptPDF} disabled={savingPDF} title={titled('Sačuvaj fiskalni račun kao PDF', 'pdf')}>
						<FileDown size={16} aria-hidden="true" />
						{savingPDF ? 'Pripremam PDF…' : 'Sačuvaj PDF'}
					</button>
				{/if}
				<button
					class="btn small iconic"
					class:marked={!!expense.bookmark}
					onclick={toggleBookmark}
					disabled={marking}
					aria-pressed={!!expense.bookmark}
					title={titled(expense.bookmark ? 'Ukloni obeleživač' : 'Obeleži trošak da ga lako nađete u Troškovima', 'bookmark')}
				>
					{#if expense.bookmark}<Star size={16} fill="currentColor" aria-hidden="true" /> Obeleženo{:else}<Star size={16} aria-hidden="true" /> Obeleži{/if}
				</button>
				<button class="btn small iconic" onclick={sendLink} title={titled('Podeli link do ovog troška sa nekim iz domaćinstva', 'share')}
					><Share size={16} aria-hidden="true" /> Podeli</button
				>
			</div>
			{#if linkNote}<div class="link-note small" role="status">{linkNote}</div>{/if}
			{#if linkFailed}
				<div class="link-note small" role="status">Kopirajte link: <span class="url">{linkFailed}</span></div>
			{/if}
		</div>

		{#if expense.invoice_number}
			<div class="small muted">
				Fiskalni račun {expense.invoice_number}
				{#if expense.tax_id}· PIB {expense.tax_id}{/if}
				{#if paymentText(expense.payment_methods)}· {paymentText(expense.payment_methods)}{/if}
				{#if expense.url}· <a href={expense.url} target="_blank" rel="noopener noreferrer">provera na portalu</a>{/if}
			</div>
		{/if}
	</div>

	{#if suggested && canPlan}
		<div class="card prompt">
			<div class="stack">
				<strong>Plaćeno na rate?</strong>
				<p class="small muted">
					Račun je plaćen {suggested === 'cheques' ? 'čekovima' : 'karticom'}. Ako ste ga platili na rate, unesite ih, pa se
					trošak računa u mesecu u kom dospeva svaka rata.
				</p>
				<div class="row">
					<button class="btn small iconic" onclick={() => openPlan(suggested)}
						><CalendarClock size={16} aria-hidden="true" /> Unesi rate</button
					>
					<button class="btn small ghost" onclick={dismiss}>Nije na rate</button>
				</div>
			</div>
			<button class="close" aria-label="Zatvori" title="Zatvori" onclick={dismiss}><X size={18} /></button>
		</div>
	{/if}

	<h2 class="items-title">Stavke</h2>
	{#if waiting}
		<div class="notice">
			<span class="spinner"></span>
			{slow
				? 'Poreska uprava još nije objavila stavke ovog računa; obično stignu za nekoliko minuta. Sitniš ih preuzima sam.'
				: 'Stavke se učitavaju sa portala Poreske uprave…'}
		</div>
	{:else if !expense.items.length}
		<div class="card stack">
			<p class="muted">
				{expense.url
					? 'Poreska uprava još nije objavila stavke ovog računa. Sitniš će ih preuzeti sam čim budu dostupne.'
					: 'Stavke nedostaju: ovaj trošak je unet samo sa ukupnim iznosom.'}
			</p>
			<div class="spread whole">
				<span class="small muted">Ceo račun se računa u grupu</span>
				<GroupSelect value={expense.category_group_id} disabled={saving === expense.id} onchange={setGroup} />
			</div>
		</div>
	{:else}
		<ul class="list card flush">
			{#each expense.items as it (it.id)}
				<li class="item">
					<div class="what">
						<PriceButton name={it.name} disabled={it.total <= 0} onclick={() => (prices = { id: it.id, name: it.name })} />
						<div class="small muted num">{quantity(it.quantity_milli)} ×</div>
					</div>
					<CategorySelect
						value={it.category_id}
						source={it.category_source}
						disabled={saving === it.id}
						onchange={(c) => setCategory(it.id, c)}
					/>
					<div class="num amount"><Money amount={it.total} currency={expense.currency} on={expense.issued_at} /></div>
				</li>
			{/each}
		</ul>
	{/if}

	<div class="row actions">
		{#if !expense.invoice_number}<a class="btn" href={`/expenses/${expense.id}/edit`}>Izmeni</a>{/if}
		<button class="btn danger" onclick={remove}>Obriši</button>
	</div>
	{#if printed}<ReceiptPrint journal={printed.journal} qr={printed.qr} />{/if}
	<SplitDialog
		open={splitting}
		{expense}
		onclose={() => (splitting = false)}
		onsaved={(e) => {
			expense = e;
			splitting = false;
		}}
	/>
	<PlanDialog
		open={planning}
		{expense}
		method={planMethod}
		onclose={() => (planning = false)}
		onsaved={(e) => {
			expense = e;
			planning = false;
		}}
	/>
{:else if !error}
	<Skeleton variant="card" />
{/if}

<PriceHistoryDialog item={prices} onclose={() => (prices = null)} />

<style>
	.owner {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px;
		margin-top: 6px;
	}

	h1 {
		margin: 0 0 4px;
	}

	.tools {
		margin-top: 24px;
	}

	.tools .marked {
		color: var(--star);
		border-color: color-mix(in srgb, var(--star) 50%, transparent);
	}

	.link-note {
		margin-top: 10px;
		color: var(--accent);
	}

	.link-note .url {
		user-select: all;
		overflow-wrap: anywhere;
		color: var(--text);
	}

	/* A split bill's and a payment plan's sections: room above and below
	   the line, and between the summary, its button and the members. */
	.split,
	.plan {
		border-top: 1px solid var(--border);
		margin-top: 22px;
		padding-top: 20px;
	}

	.split > .spread,
	.plan > .spread {
		flex-wrap: wrap;
		row-gap: 12px;
	}

	.split > .spread .btn,
	.plan > .spread .btn {
		white-space: nowrap;
	}

	.parts {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		gap: 14px;
	}

	.split > .parts {
		margin-top: 18px;
	}

	.parts li {
		display: grid;
		grid-template-columns: auto 1fr auto;
		align-items: center;
		gap: 12px;
	}

	.parts .who {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.parts .num {
		font-weight: 600;
	}


	.installments {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		gap: 2px;
	}

	.installments li {
		display: grid;
		grid-template-columns: 2.2em 1fr auto auto;
		align-items: center;
		gap: 10px;
		min-height: 32px;
	}

	/* Paid installments fade, so what's left stands out. */
	.installments li.paid {
		opacity: 0.55;
	}

	.installments .n {
		text-align: right;
	}

	.installments .num {
		grid-column: 4;
		display: grid;
		justify-items: end;
		font-weight: 600;
	}

	.installments .fee {
		font-weight: 400;
	}

	.uncashed {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		cursor: pointer;
		white-space: nowrap;
	}

	.top {
		align-items: flex-start;
	}

	/* On a narrow card a converted total's currency chip goes under the
	   amount rather than past the card's edge. */
	.top > :first-child {
		min-width: 0;
	}

	.total :global(.converted) {
		flex-wrap: wrap;
		justify-content: flex-end;
		row-gap: 4px;
	}

	.muted .badge {
		margin-left: 4px;
	}

	.prompt {
		display: flex;
		align-items: flex-start;
		gap: 8px;
		margin-top: var(--space);
	}

	.prompt .stack {
		flex: 1;
		gap: 8px;
	}

	.prompt p {
		margin: 0;
	}

	.close {
		flex: none;
		display: grid;
		place-items: center;
		width: 32px;
		height: 32px;
		margin: -4px -6px -4px 0;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--muted);
		cursor: pointer;
	}

	.close:hover {
		background: color-mix(in srgb, currentColor 10%, transparent);
	}

	.total {
		text-align: right;
		font-size: 1.4rem;
		font-weight: 700;
	}

	.whole {
		flex-wrap: wrap;
		gap: 8px;
	}

	.items-title {
		margin: 24px 0 8px;
	}

	.flush {
		padding: 0;
	}

	.item {
		display: grid;
		grid-template-columns: 1fr auto auto;
		gap: 12px;
		align-items: center;
		padding: 10px var(--space);
	}

	.what {
		min-width: 0;
	}

	.amount {
		font-weight: 600;
		text-align: right;
		min-width: 90px;
	}

	.actions {
		margin-top: 20px;
	}

	@media (max-width: 720px) {
		/* A cheque's "Nije unovčen" goes under its date. */
		.installments {
			gap: 10px;
		}

		.installments li {
			grid-template-columns: 2.2em 1fr auto;
			row-gap: 6px;
		}

		.installments .num {
			grid-column: 3;
			grid-row: 1;
		}

		/* Under the date, at the start of the line. */
		.uncashed {
			grid-column: 2 / -1;
			justify-self: start;
		}

		.item {
			grid-template-columns: 1fr auto;
		}

		.item :global(.cat) {
			grid-column: 1 / -1;
			order: 3;
		}
	}

	/* The shop's logo beside its name, for a shop that has one. */
	h1.merchant {
		display: flex;
		align-items: center;
		gap: 14px;
	}
</style>
