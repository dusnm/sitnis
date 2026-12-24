<script lang="ts">
	// The privacy notice: who controls the data on this instance, what is
	// kept, why, where it goes, for how long, and the user's rights. Open to
	// everyone, signed in or not. The operator and the retention periods
	// come from the server (APP_OPERATOR_*, its constants).
	import { isEmail, loadPrivacy, type Privacy } from '#lib/privacy.ts';

	let info = $state<Privacy | null>(null);
	let failed = $state(false);

	loadPrivacy()
		.then((p) => (info = p))
		.catch(() => (failed = true));

	// This version's periods, until (or unless) the server says.
	const defaults = { session_days: 30, sent_mail_days: 30, export_days: 7 };
	const retention = $derived(info?.retention ?? defaults);
	const operator = $derived(info?.operator);

	/** "1 dan", "2 dana", "21 dan", "30 dana". */
	function days(n: number): string {
		return `${n} ${n % 10 === 1 && n % 100 !== 11 ? 'dan' : 'dana'}`;
	}
</script>

<svelte:head><title>Privatnost · Sitniš</title></svelte:head>

<div class="privacy stack">
	<header>
		<h1>Privatnost</h1>
		<p class="muted">
			Kako ova instanca Sitniša obrađuje vaše podatke o ličnosti, u skladu sa Zakonom o zaštiti podataka o ličnosti
			(ZZPL) i Opštom uredbom o zaštiti podataka (GDPR).
		</p>
	</header>

	<section class="card stack">
		<h2>Ko obrađuje vaše podatke</h2>
		{#if info === null && !failed}
			<p class="muted"><span class="spinner"></span> Učitavanje…</p>
		{:else if operator}
			<p>
				Rukovalac vašim podacima je onaj ko vodi ovu instancu{#if operator.name}: <strong>{operator.name}</strong
					>{/if}{#if operator.country}, {operator.country}{/if}.
			</p>
			{#if operator.contact}
				<p>
					Za pitanja i zahteve u vezi sa podacima:
					{#if isEmail(operator.contact)}
						<a href={`mailto:${operator.contact}`}>{operator.contact}</a>
					{:else}
						<span class="contact">{operator.contact}</span>
					{/if}
				</p>
			{/if}
		{:else}
			<p>Ovu instancu vodi njen administrator. On je rukovalac vašim podacima i njemu se obraćate sa zahtevima.</p>
		{/if}
		<p class="small muted">
			Sitniš je softver otvorenog koda koji svako može da pokrene na svom serveru. Autor softvera ne vodi ovu instancu i
			nema pristup vašim podacima.
		</p>
	</section>

	<section class="card stack">
		<h2>Koje podatke čuvamo i zašto</h2>
		<ul>
			<li>
				<strong>Nalog:</strong> ime, adresa e-pošte, lozinka (samo u obliku iz kog se ne može pročitati), podešavanja
				dvostepene prijave (šifrovana) i profilna fotografija ako je postavite — da biste se prijavili i da vas članovi
				domaćinstva prepoznaju.
			</li>
			<li>
				<strong>Troškovi:</strong> računi, iznosi, prodavci, stavke, kategorije i beleške koje unesete ili skenirate — to je
				sama usluga.
			</li>
			<li>
				<strong>Domaćinstvo:</strong> članstvo i zajednički troškovi, koje vide članovi vašeg domaćinstva.
			</li>
			<li><strong>Mesečni izveštaji:</strong> PDF sa pregledom troškova za prethodni mesec.</li>
			<li>
				<strong>Sesije:</strong> IP adresa, uređaj i pregledač i vreme poslednje upotrebe — da biste videli gde ste
				prijavljeni i odjavili druge uređaje, i radi bezbednosti naloga.
			</li>
			<li>
				<strong>Podešavanja i obaveštenja:</strong> izgled aplikacije po uređaju, obaveštenja u aplikaciji i, ako ih
				uključite, pretplate na obaveštenja na uređaju i e-poštom.
			</li>
			<li>
				<strong>Poslata e-pošta:</strong> poruke koje vam server šalje (potvrda adrese, promena lozinke, obaveštenja,
				izveštaji).
			</li>
			<li>
				<strong>Zapisi pristupa:</strong> IP adresa, korisnik, vreme i adresa svakog zahteva serveru — radi bezbednosti i
				otklanjanja grešaka.
			</li>
		</ul>
		<p class="small muted">
			Sitniš ne koristi analitiku, reklame ni kolačiće za praćenje. Jedini kolačić označava vaš uređaj, da bi on zadržao
			svoja podešavanja; prijava se čuva u pregledaču.
		</p>
	</section>

	<section class="card stack">
		<h2>Pravni osnov</h2>
		<p>
			Podatke obrađujemo zato što su neophodni za izvršenje usluge koju ste zatražili otvaranjem naloga, odnosno ugovora
			sa vama (čl. 12. st. 1. tač. 2) ZZPL, čl. 6. st. 1. tač. (b) GDPR). Zapise pristupa i podatke o sesijama čuvamo i
			radi bezbednosti usluge, na osnovu legitimnog interesa (čl. 12. st. 1. tač. 6) ZZPL, čl. 6. st. 1. tač. (f) GDPR).
		</p>
		<p>Obaveštenja na uređaju i e-poštom šaljemo samo dok ih ne isključite u Podešavanjima.</p>
	</section>

	<section class="card stack">
		<h2>Kome se podaci šalju</h2>
		<ul>
			<li>
				<strong>Provajderu e-pošte</strong> koga je izabrao operater (npr. Resend), ako server šalje e-poštu: vaša adresa i
				sadržaj poruka koje vam šalje.
			</li>
			<li>
				<strong>Servisu za obaveštenja vašeg pregledača</strong> (Google, Mozilla, Apple ili Microsoft), ako uključite
				obaveštenja na uređaju. Sadržaj obaveštenja je šifrovan i servis ne može da ga pročita.
			</li>
			<li>
				<strong>Poreskoj upravi</strong> (portal za proveru fiskalnih računa, suf.purs.gov.rs), kada skenirate račun: server
				sa portala preuzima račun po adresi iz QR koda, bez vaših podataka.
			</li>
			<li>
				<strong>Narodnoj banci Srbije</strong> ne šalje se ništa: server od nje samo preuzima kursnu listu.
			</li>
			<li><strong>Članovima vašeg domaćinstva:</strong> vaše ime, fotografija i zajednički troškovi.</li>
			<li>
				<strong>Administratorima instance</strong> (koje operater odredi na serveru): vaše ime, adresa e-pošte, da li je
				potvrđena i da li je uključena prijava u dva koraka, broj prijavljenih uređaja i vreme poslednje aktivnosti, i koliko
				troškova i pretplata vaše domaćinstvo ima, i reviziju: kada ste se prijavili, promenili lozinku, adresu ili prijavu
				u dva koraka, i sa koje IP adrese — nikada same troškove, iznose, prodavnice ni stavke.
			</li>
		</ul>
		<p class="small muted">
			Neki od ovih servisa nalaze se van Srbije i Evropske unije (npr. u SAD). Podatke ne prodajemo i ne delimo ni sa kim
			drugim.
		</p>
	</section>

	<section class="card stack">
		<h2>Koliko dugo se čuvaju</h2>
		<ul>
			<li>Nalog, troškovi, domaćinstvo i izveštaji: dok ih ne obrišete ili ne obrišete nalog.</li>
			<li>Sesije: ističu posle {days(retention.session_days)} bez upotrebe, a istekle se brišu.</li>
			<li>Poslata e-pošta: {days(retention.sent_mail_days)}.</li>
			<li>Kopija vaših podataka za preuzimanje: {days(retention.export_days)}.</li>
			<li>
				Zapisi pristupa i revizija (prijave i promene naloga): smenjuju se po veličini, a najstariji se brišu
				(podrazumevano pet datoteka do 10 MB, a dnevnik i revizija koje čita stranica za administratore i posle 14 dana);
				operater može da ih podesi drugačije.
			</li>
			<li>
				Rezervne kopije: koliko odredi operater. Obrisani podaci nestaju iz njih kada istekne najstarija kopija.
			</li>
		</ul>
	</section>

	<section class="card stack">
		<h2>Vaša prava</h2>
		<ul>
			<li>
				<strong>Pristup i prenosivost:</strong> preuzmite kopiju svih svojih podataka (ZIP arhiva) na
				stranici <a href="/files#podaci">Datoteke</a>.
			</li>
			<li>
				<strong>Ispravka:</strong> ime, adresu e-pošte i fotografiju menjate u <a href="/settings">Podešavanjima</a>, a
				troškove u samoj aplikaciji.
			</li>
			<li>
				<strong>Brisanje:</strong> obrišite nalog i sve svoje podatke u
				<a href="/settings#brisanje">Podešavanjima</a>.
			</li>
			<li>
				<strong>Ograničenje obrade i prigovor:</strong> obratite se operateru{#if operator?.contact}
					({operator.contact}){/if}. Odgovor ćete dobiti najkasnije u roku od 30 dana.
			</li>
		</ul>
		<p>
			Ako smatrate da se vašim podacima postupa protivno zakonu, imate pravo da podnesete pritužbu Povereniku za
			informacije od javnog značaja i zaštitu podataka o ličnosti
			(<a href="https://www.poverenik.rs" rel="noopener noreferrer" target="_blank">poverenik.rs</a>) ili nadzornom
			organu u svojoj zemlji Evropske unije.
		</p>
	</section>
</div>

<style>
	.privacy {
		max-width: 720px;
		margin: 0 auto;
	}

	header p {
		margin: 0;
	}

	h2 {
		margin: 0;
	}

	/* margin-bottom only: the cards' stacks space them from what's above. */
	p,
	ul {
		margin-bottom: 0;
	}

	ul {
		padding-left: 1.2em;
	}

	li + li {
		margin-top: 6px;
	}

	.contact {
		white-space: pre-line;
	}
</style>
