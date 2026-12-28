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
	import HandCoins from '@lucide/svelte/icons/hand-coins';
	import Wallet from '@lucide/svelte/icons/wallet';
	import OutsideMark from '#lib/components/OutsideMark.svelte';
	import SplitMark from '#lib/components/SplitMark.svelte';
	import { canMarkOutside, own, ownLine } from '#lib/outside.ts';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import Sheet from '#lib/components/Sheet.svelte';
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
	import { dateText, dateTime, money } from '#lib/format.ts';
	import { quantityText, splitName } from '#lib/itemName.ts';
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

	// Dividing the bill: what people outside the household had and paid
	// back (a bar tab with friends; only for a bill paid at once), then the
	// household's part among members. Refunds can't be divided.
	let splitting = $state(false);
	let splitStart = $state<'own' | 'split' | undefined>();
	const canSplit = $derived(!!expense && expense.total > 0 && (shared || canMarkOutside(expense)));
	const divided = $derived(!!expense && (!!expense.split || !!expense.outside));

	function openSplit(start?: 'own' | 'split') {
		splitStart = start;
		splitting = true;
	}
	const photoOf = (id: string) => session.household?.members.find((m) => m.user_id === id)?.photo_version;

	// Paying it in installments; refunds and bills others had part of have
	// no plan.
	let planning = $state(false);
	// The method a new plan starts with: the one the question suggested.
	let planMethod = $state<PlanMethod>('card');
	const canPlan = $derived(!!expense && expense.total > 0 && !expense.outside);
	// The phone's Više sheet: the rarer actions and the fiscal receipt's
	// details.
	let more = $state(false);
	const hasMore = $derived(!!expense && ((!expense.plan && canPlan) || isPortalLink(expense.url) || !!expense.invoice_number));
	// A shop's location without the tax portal's number before it
	// ("1057442-Prodavnica br. 0152").
	const place = (location: string) => location.replace(/^\d+-\s*/, '');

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
		else if (!divided && canSplit && matches(e, 'split')) run(() => openSplit());
		else if (!expense.plan && canPlan && matches(e, 'plan')) run(() => openPlan());
	}
</script>

<svelte:window onkeydown={shortcut} />

<svelte:head><title>{expense?.merchant || 'Trošak'} · Sitniš</title></svelte:head>

<p><a class="iconic" href="/expenses"><ArrowLeft size={16} aria-hidden="true" /> Troškovi</a></p>

{#if error}<div class="alert" role="alert">{error}</div>{/if}

{#if expense}
	<div class="card glow stack summary">
		<div class="head" class:logo={expense.logo}>
			{#if expense.logo}<div class="tile"><ShopTile merchant={expense.merchant} logo={expense.logo} size={48} /></div>{/if}
			<div class="ident">
				<h1 class="merchant">{expense.merchant || 'Račun se učitava…'}</h1>
				<div class="muted small meta">
					{dateTime(expense.issued_at)}
					{#if expense.location}·
						<span class="wide-only">{expense.location}</span><span class="phone-only">{place(expense.location)}</span>{/if}
					{#if expense.invoice_type === INVOICE_ADVANCE}<span class="badge">Avansni račun</span>{/if}
					{#if expense.subscription_id}·
						<a class="from-sub" href={`/obligations/subscriptions/${expense.subscription_id}`}
							><Repeat size={14} aria-hidden="true" /> Naplata pretplate</a
						>{/if}
				</div>
			</div>
			<div class="total num">
				<Money amount={expense.total} currency={expense.currency} on={expense.issued_at} big />
				{#if expense.outside}
					<div class="counted" title="Deo računa su platili drugi; u potrošnju i budžet ulazi samo vaš deo.">
						<span class="pill"
							><Wallet size={15} aria-hidden="true" /> U potrošnju i budžet:
							<strong><Money amount={own(expense)} currency={expense.currency} on={expense.issued_at} /></strong></span
						>
						<span class="small muted">drugi su vratili {money(expense.outside, expense.currency)}</span>
					</div>
				{/if}
			</div>
			{#if shared}
				<div class="owner muted small">
					<span class="wide-only">Član:</span>
					<MemberSelect value={expense.owner_id} disabled={saving === expense.id} onchange={setOwner} label="Čiji je trošak" />
					{#if addedByNote(session.household, expense)}<span>· {addedByNote(session.household, expense)}</span>{/if}
				</div>
			{/if}
		</div>

		{#if divided}
			<div class="split stack">
				<div class="spread">
					<span class="summary-lines small muted">
						{#if expense.outside}<span class="iconic"
								><HandCoins size={16} aria-hidden="true" /> Deo su platili drugi: {money(expense.outside, expense.currency)}</span
							>{/if}
						{#if expense.split}<span class="iconic"
								><Split size={16} aria-hidden="true" /> {splitSummary(expense.split.mode, expense.split.parts.length)}</span
							>{/if}
					</span>
					{#if canSplit}<button class="btn small" onclick={() => openSplit(expense?.outside || !expense?.split ? 'own' : 'split')} aria-label="Izmeni raspodelu"
							><span class="wide-only">Izmeni raspodelu</span><span class="phone-only">Izmeni</span></button
						>{/if}
				</div>
				{#if expense.split}<ul class="parts">
					{#each expense.split.parts as p (p.user_id)}
						{@const name = memberName(session.household, p.user_id)}
						<li>
							<Avatar userID={p.user_id} version={photoOf(p.user_id)} {name} size={28} />
							<span class="who">{name}{p.user_id === session.userID ? ' (vi)' : ''}</span>
							<span class="num"><Money amount={p.amount} currency={expense.currency} on={expense.issued_at} /></span>
						</li>
					{/each}
				</ul>{/if}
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
			<!-- On a phone: the common actions as a row of icons, the rest
			     under Više. -->
			<div class="quick phone-only">
				<button type="button" class:marked={!!expense.bookmark} onclick={toggleBookmark} disabled={marking} aria-pressed={!!expense.bookmark}>
					<span class="ring"><Star size={18} fill={expense.bookmark ? 'currentColor' : 'none'} aria-hidden="true" /></span>
					{expense.bookmark ? 'Obeleženo' : 'Obeleži'}
				</button>
				<button type="button" onclick={sendLink}><span class="ring"><Share size={18} aria-hidden="true" /></span> Podeli</button>
				{#if !divided && canSplit}
					<button type="button" onclick={() => openSplit()}><span class="ring"><Split size={18} aria-hidden="true" /></span> Raspodeli</button>
				{/if}
				{#if isPortalLink(expense.url)}
					<button type="button" onclick={printReceipt} disabled={printing}
						><span class="ring"><Printer size={18} aria-hidden="true" /></span> {printing ? 'Pripremam…' : 'Štampaj'}</button
					>
				{/if}
				{#if hasMore}
					<button type="button" onclick={() => (more = true)} aria-haspopup="dialog"
						><span class="ring"><Ellipsis size={18} aria-hidden="true" /></span> Više</button
					>
				{/if}
			</div>
			<div class="row wide-only">
				{#if !divided && canSplit}
					<button class="btn small iconic" onclick={() => openSplit()} title={titled('Šta je od računa bilo vaše, i podela među članovima', 'split')}
						><Split size={16} aria-hidden="true" /> Raspodeli račun</button
					>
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
			<div class="small muted wide-only">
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
				<GroupSelect value={expense.category_group_id} subtitle={expense.merchant || undefined} disabled={saving === expense.id} onchange={setGroup} />
			</div>
		</div>
	{:else}
		<ul class="list card flush items">
			{#each expense.items as it (it.id)}
				{@const n = splitName(it.name)}
				<li class="item">
					<div class="what">
						<div class="name">{n.name}<span class="roomy-only">{n.code}</span></div>
						<div class="small muted num">{quantityText(it.quantity_milli, it.total, expense.currency, n.unit)}</div>
					</div>
					<CategorySelect
						listed
						subtitle={n.name}
						value={it.category_id}
						source={it.category_source}
						disabled={saving === it.id}
						onchange={(c) => setCategory(it.id, c)}
					/>
					<div class="num amount" class:theirs={!!it.outside_total && ownLine(it) === 0}>
						<span class="paper"><Money amount={it.total} currency={expense.currency} on={expense.issued_at} /></span>
						<OutsideMark item={it} currency={expense.currency} />
						{#if expense.split?.mode === 'items' && it.split?.length}
							<SplitMark parts={it.split} members={expense.split.parts.map((p) => p.user_id)} currency={expense.currency} />
						{/if}
					</div>
					<PriceButton name={it.name} disabled={it.total <= 0} onclick={() => (prices = { id: it.id, name: it.name })} />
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
		start={splitStart}
		onclose={() => (splitting = false)}
		onsaved={(e) => {
			expense = e;
			splitting = false;
		}}
		onstored={(e) => (expense = e)}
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

{#if expense}
	<Sheet open={more} onclose={() => (more = false)} labelledby="more-title">
		<h2 id="more-title">Više</h2>
		<div class="more">
			{#if !expense.plan && canPlan}
				<button
					class="btn iconic"
					onclick={() => {
						more = false;
						openPlan();
					}}><CalendarClock size={18} aria-hidden="true" /> Plaćeno na rate</button
				>
			{/if}
			{#if isPortalLink(expense.url)}
				<button class="btn iconic" onclick={saveReceiptPDF} disabled={savingPDF}
					><FileDown size={18} aria-hidden="true" /> {savingPDF ? 'Pripremam PDF…' : 'Sačuvaj PDF'}</button
				>
			{/if}
		</div>
		{#if expense.invoice_number}
			<dl class="fiscal small">
				<dt class="muted">Fiskalni račun</dt>
				<dd class="num">{expense.invoice_number}</dd>
				{#if expense.tax_id}<dt class="muted">PIB</dt>
					<dd class="num">{expense.tax_id}</dd>{/if}
				{#if paymentText(expense.payment_methods)}<dt class="muted">Plaćeno</dt>
					<dd>{paymentText(expense.payment_methods)}</dd>{/if}
				{#if expense.location}<dt class="muted">Prodajno mesto</dt>
					<dd>{expense.location}</dd>{/if}
			</dl>
			{#if expense.url}<a href={expense.url} target="_blank" rel="noopener noreferrer">Provera na portalu Poreske uprave</a>{/if}
		{/if}
		<button class="btn close-more" onclick={() => (more = false)}>Zatvori</button>
	</Sheet>
{/if}

<PriceHistoryDialog item={prices} onclose={() => (prices = null)} />

<style>
	/* The receipt's card: room around the shop, its details and the
	   actions. */
	.summary {
		padding: 28px 28px 24px;
	}

	/* The shop's logo in a column of its own, so its name, the details
	   and the member line up; the total beside them, centred on them. */
	.head {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		grid-template-areas:
			'ident total'
			'owner owner';
		column-gap: 24px;
		align-items: center;
	}

	.head.logo {
		grid-template-columns: auto minmax(0, 1fr) auto;
		grid-template-areas:
			'tile ident total'
			'. owner owner';
		column-gap: 16px;
	}

	.tile {
		grid-area: tile;
		display: flex;
	}

	.ident {
		grid-area: ident;
		min-width: 0;
	}

	/* A subscription's charge: its link among the details. */
	.from-sub {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		white-space: nowrap;
		vertical-align: bottom;
	}

	.head .total {
		grid-area: total;
		padding-left: 8px;
	}

	.owner {
		grid-area: owner;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px;
		margin-top: 16px;
	}

	h1 {
		margin: 0 0 6px;
		line-height: 1.2;
	}

	.tools {
		margin-top: 28px;
	}

	.summary > .small.muted:last-child {
		margin-top: 22px;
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

	/* Who else paid, and how the rest is split: a line each. */
	.summary-lines {
		display: grid;
		gap: 10px;
		min-width: 0;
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
		font-size: 1.75rem;
		font-weight: 700;
	}

	.whole {
		flex-wrap: wrap;
		gap: 8px;
	}

	/* When others had part of the bill: what of it counts, in the accent
	   colour under the paper's total, and what they paid back. */
	.counted {
		display: grid;
		justify-items: end;
		gap: 6px;
		margin-top: 10px;
		font-size: 1rem;
		font-weight: 400;
	}

	.pill {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 5px 12px;
		border-radius: 999px;
		background: var(--accent-soft, color-mix(in srgb, var(--accent) 14%, transparent));
		color: var(--accent);
		font-size: 0.875rem;
		white-space: nowrap;
	}

	.pill strong {
		color: var(--text);
		font-weight: 600;
	}

	/* An item line: the paper's amount, and under it what of it counts. */
	.amount {
		display: grid;
		justify-items: end;
		gap: 4px;
	}

	.amount.theirs .paper {
		color: var(--muted);
		font-weight: 400;
		text-decoration: line-through;
	}

	.items-title {
		margin: 24px 0 8px;
	}

	.flush {
		padding: 0;
	}

	/* One grid for the whole list, its rows on it (subgrid): name, the
	   category's dot, dropdown and badge, amount and the price history's
	   button line up from row to row. */
	.amount {
		text-align: right;
	}

	.items {
		container: rows / inline-size;
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto auto auto auto auto;
		column-gap: 12px;
	}

	.item {
		display: grid;
		grid-column: 1 / -1;
		grid-template-columns: subgrid;
		row-gap: 8px;
		align-items: center;
		padding: 10px var(--space);
	}

	.what {
		min-width: 0;
	}

	.name {
		font-weight: 500;
		overflow-wrap: anywhere;
	}

	.amount {
		font-weight: 600;
		text-align: right;
		min-width: 90px;
	}

	.actions {
		margin-top: 20px;
	}


	/* The phone's Više sheet. */
	.more {
		display: grid;
		gap: 8px;
		margin-top: 6px;
	}

	.more .btn {
		justify-content: flex-start;
		min-height: 46px;
	}

	.fiscal {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 6px 14px;
		margin: 14px 0 4px;
	}

	.fiscal dd {
		margin: 0;
		overflow-wrap: anywhere;
	}

	.close-more {
		min-height: 46px;
		margin-top: 10px;
	}

	@media (max-width: 720px) {
		.summary {
			padding: 22px 20px 20px;
		}

		/* The shop and its details on top, the total under them, then
		   whose it is. */
		.head,
		.head.logo {
			grid-template-columns: minmax(0, 1fr);
			grid-template-areas:
				'ident'
				'total'
				'owner';
			column-gap: 12px;
		}

		.head.logo {
			grid-template-columns: auto minmax(0, 1fr);
			grid-template-areas:
				'tile ident'
				'total total'
				'owner owner';
		}

		h1.merchant {
			font-size: 1.25rem;
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
		}

		.head .total {
			margin-top: 18px;
			padding-left: 0;
			text-align: left;
			font-size: 1.85rem;
		}

		.counted {
			justify-items: start;
		}

		.owner {
			margin-top: 8px;
		}

		/* The split's summary and its short "Izmeni" share a line. */
		.split > .spread {
			flex-wrap: nowrap;
			gap: 12px;
		}

		.split > .spread > span {
			min-width: 0;
		}

		/* The member's picker as quiet text. */
		.owner :global(.pk) {
			min-height: 0;
			padding: 2px 26px 2px 0;
			border-color: transparent;
			background-color: transparent;
			color: var(--muted);
			font-size: 0.875rem;
		}

		.tools {
			margin-top: 24px;
		}

		/* The actions as a row of round icons, each with its word. */
		.quick {
			display: flex;
			justify-content: space-around;
			gap: 4px;
		}

		.quick button {
			display: grid;
			justify-items: center;
			gap: 6px;
			min-width: 56px;
			padding: 0;
			border: 0;
			background: none;
			color: var(--muted);
			font: inherit;
			font-size: 0.75rem;
			cursor: pointer;
		}

		.quick .ring {
			display: grid;
			place-items: center;
			width: 46px;
			height: 46px;
			border: 1px solid var(--border);
			border-radius: 50%;
			background: color-mix(in srgb, var(--accent) 6%, var(--surface));
			color: var(--text);
		}

		.quick button:active .ring {
			background: color-mix(in srgb, var(--accent) 16%, var(--surface));
		}

		.quick button:focus-visible {
			outline: none;
		}

		.quick button:focus-visible .ring {
			outline: 2px solid var(--accent);
			outline-offset: 2px;
		}

		.quick button:disabled {
			opacity: 0.6;
		}

		.quick .marked,
		.quick .marked .ring {
			color: var(--star);
		}

		.quick .marked .ring {
			border-color: color-mix(in srgb, var(--star) 50%, transparent);
		}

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
	}

	/* When the list is narrow (a phone, or a narrow window beside the
	   menu) its rows rearrange; the list's own width decides, not the
	   window's. */
	@container rows (max-width: 760px) {
		/* Name and amount on top, the category's pill under them with the
		   price history's button at the end of its line. Each row sizes
		   its own columns, so one wide amount doesn't narrow every name. */
		.item {
			grid-template-columns: minmax(0, 1fr) auto;
			column-gap: 12px;
			row-gap: 10px;
			padding: 12px var(--space);
		}

		.what {
			grid-area: 1 / 1;
		}

		.amount {
			grid-area: 1 / 2;
			align-self: start;
			text-align: right;
		}


		/* The pill may run under the amount, up to the price button. */
		.item :global(.cat),
		.item :global(.group) {
			grid-row: 2;
			grid-column: 1 / -1;
			justify-self: start;
			max-width: calc(100% - 48px);
		}

		.item :global(.pricebtn) {
			grid-area: 2 / 2;
		}
	}
</style>
