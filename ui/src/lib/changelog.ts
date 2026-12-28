// What changed in each release, for "Šta je novo" (/whats-new) and the
// note an updated app shows once. It ships with the app, so it works
// offline and on any server. Add the new release at the top when
// releasing; its version must match the tag (v1.1.0 → '1.1.0').

export interface Release {
	version: string;
	/** The release date, YYYY-MM-DD. */
	date: string;
	/** What users notice, a sentence each, the most important first. */
	highlights: string[];
	/** Something the user must do, e.g. add the app to the home screen again. */
	action?: string;
}

export const releases: Release[] = [
	{
		version: '1.12.0',
		date: '2026-12-28',
		highlights: [
			'Deo računa koji su platili drugi: u „Raspodeli račun“ označite koliko je od svake stavke bilo vaše, a ostatak ostaje na računu sa svojim kategorijama, ali se ne računa u potrošnju ni budžet.',
			'Podela po stavkama: svaka stavka je zajednička, jednog člana ili podeljena po komadima, pa je deo svakog člana tačno ono što je imao, i u Statistici po kategorijama.',
			'Na računu se vidi šta se računa u budžet, šta su platili drugi i čija je koja stavka; u Stavkama možete prikazati samo jedno ili drugo.',
			'Stavke pokazuju i cenu po komadu ili kilogramu, na svakom ekranu.'
		]
	},
	{
		version: '1.11.1',
		date: '2026-12-26',
		highlights: [
			'Za administratore servera: rezervna kopija pre nadogradnje čuva se samo u šifrovanom borg repozitorijumu, bez nešifrovane kopije baze na disku; sitnisctl rollback vraća bazu iz nje.'
		]
	},
	{
		version: '1.11.0',
		date: '2026-12-26',
		highlights: [
			'Koliko je nešto koštalo kroz vreme: dugme sa grafikonom na kraju reda stavke pokazuje poslednju, najnižu i najvišu cenu i svaku kupovinu tog proizvoda, u bilo kojoj prodavnici.',
			'Pretraga razume srpski: nalazi nazive i ćirilicom i latinicom, bez kvačica i u bilo kom obliku reči, pa „kafe mlev“ nalazi „Mlevena kafa“.',
			'Svi padajući meniji su novi i isti u svakom pregledaču: duži spiskovi, kao kategorije, imaju polje za pretragu, a na telefonu se otvaraju odozdo, sa velikim redovima.',
			'Stavke na računu i u Stavkama su poravnate: kategorija, odakle je došla, iznos i dugme za cenu stoje jedni ispod drugih; na telefonu kategorija je obojena pilula, a količina piše rečima.',
			'Kod iznosa preračunatog po kursu NBS dodirnite valutu da vidite originalni iznos.',
			'Račun na telefonu ima dugmad za najčešće radnje i više prostora, a kartice na Početnoj su poravnate i budžet prati izabranu valutu.'
		]
	},
	{
		version: '1.10.1',
		date: '2026-12-25',
		highlights: [
			'Za administratore servera: nova kartica Rezervne kopije u Administraciji pokazuje kada je napravljena poslednja kopija baze i fotografija, na serveru i van njega, koliko zauzimaju i koje kopije postoje; Pregled upozorava kada kopija ne uspe ili je nema duže od 36 sati.'
		]
	},
	{
		version: '1.10.0',
		date: '2026-12-25',
		highlights: [
			'Važne troškove obeležite zvezdicom (garanciju, račun za porez, veću kupovinu) i nađite ih kasnije dugmetom Obeleženi u Troškovima. Zvezdice su lične: svaki član domaćinstva ima svoje.',
			'Pored računa stoji logo prodavnice sa cenovnika (Lidl, Delhaize, Idea…), a pored plaćene pretplate njena ikonica; kategorija računa se vidi kao blaga boja njegovog reda.',
			'Prečice na tastaturi: J i K kroz spisak troškova, M ili Ctrl+D za zvezdicu, Enter otvara; na računu L deli, R raspodeljuje, N otvara plan otplate, Ctrl+P štampa i Ctrl+S čuva PDF; G pa slovo vodi na stranice menija. Sve su na spisku koji otvara ? ili Ctrl+/.',
			'Pretraga ima novi izgled, sa primerima kako se traži po nazivu i iznosu.'
		]
	},
	{
		version: '1.9.1',
		date: '2026-12-25',
		highlights: [
			'Trošak možete poslati nekome iz domaćinstva: dugme Podeli na računu šalje njegov link, koji se na Androidu otvara u instaliranoj aplikaciji, a drugde u pregledaču.',
			'Deljenje računa na članove sada se zove raspodela: „Raspodeli račun“.',
			'Štampanje fiskalnog računa radi i na iPhoneu i iPadu: otvara se meni za deljenje, a u njemu Štampaj.',
			'Iznos u stranoj valuti više ne izlazi preko ivice računa na telefonu, a raspodela i plan otplate imaju više prostora.'
		]
	},
	{
		version: '1.9.0',
		date: '2026-12-24',
		highlights: [
			'Za administratore servera: stranica Administracija, iznad Podešavanja, sa stanjem servera i memorijom uživo, nalozima, pozivnicama, poštom, poslovima, dnevnikom i revizijom. Administratora određuje operater na serveru, a troškove domaćinstava ni oni ne vide.',
			'Prijave, odjave, promene lozinke, adrese i prijave u dva koraka i izmene naloga i domaćinstva sada se beleže u reviziju; stranica Privatnost kaže šta administratori vide i koliko se dugo čuva.',
			'Glavna kartica Početne, Statistike, računa i Domaćinstva ima blagi prelaz u boji teme.'
		]
	},
	{
		version: '1.8.0',
		date: '2026-12-24',
		highlights: [
			'Nadogradnje servera su bezbednije: pre svake se pravi rezervna kopija, izmene baze se primenjuju same, a ako novo izdanje ne proradi, server se vraća na prethodno.',
			'Rezervne kopije baze i fotografija prave se svake noći, šifrovane, i čuvaju se 30 dana.'
		]
	},
	{
		version: '1.7.1',
		date: '2026-12-24',
		highlights: [
			'U budžetu po grupama naziv grupe otvara Troškove sa njenim računima i stavkama za mesec budžeta, svih članova domaćinstva.'
		]
	},
	{
		version: '1.7.0',
		date: '2026-12-24',
		highlights: [
			'Budžet domaćinstva, u Domaćinstvu → Budžet: iznos za mesec od izabranog dana (npr. 15., za platu), koliko je potrošeno i koliko ostaje, sa trakom koja se puni zeleno, žuto i crveno, a posle prekoračenja menja boju.',
			'Po grupama: budžet podelite po grupama kategorija klizačima u njihovim bojama; ostale grupe se srazmerno prilagođavaju, pa zbir ostaje isti. Katanac čuva iznos grupe dok pomerate ostale, svaka grupa pokazuje koliko joj ostaje, a „Podrazumevana raspodela“ vraća predlog po potrošnji.',
			'Na Početnoj je kartica sa onim što je ostalo od budžeta, odmah posle potrošnje ovog meseca.',
			'Domaćinstvo ima tri kartice: Upravljanje (članovi i poziv), Kategorije i grupe i Budžet.',
			'Statistika, Početna i budžet se brže učitavaju: rezultati se čuvaju dok se nešto u domaćinstvu ne promeni.'
		]
	},
	{
		version: '1.6.0',
		date: '2026-12-21',
		highlights: [
			'Na telefonu birate četiri stranice u donjoj traci, oko dugmeta Skeniraj, u Podešavanjima → Izgled; ostale su u meniju ⋮.',
			'Pretraga na telefonu: nova stranica Pretraga, podrazumevano u donjoj traci.',
			'Fiskalni račun možete da odštampate ili sačuvate kao PDF, sa QR kodom, npr. kao dokaz o kupovini za reklamaciju.',
			'Dugme Dodaj je meni: račun unet ručno ili pretplata.'
		]
	},
	{
		version: '1.5.5',
		date: '2026-12-21',
		highlights: [
			'Na telefonu su kartice „Računi ovog meseca“ i „Obaveze do kraja meseca“ jedna pored druge na Početnoj.',
			'Na telefonu se podaci o stubiću zatvaraju dodirom na isti stubić ili bilo gde drugde; prvi dodir na deo pite prikazuje njegov iznos, a drugi otvara troškove.'
		]
	},
	{
		version: '1.5.4',
		date: '2026-12-21',
		highlights: [
			'Nova Početna za ovaj mesec: koliko je potrošeno, koliko računa i koliko obaveza još treba platiti do kraja meseca (rate, čekovi i pretplate), sa spiskom onoga što dospeva, potrošnjom po danima, ko je koliko potrošio i na šta ide novac.',
			'Grafikoni: prelaskom preko stubića vidi se datum i iznos; potrošnja kroz vreme može da se prikaže i kao linija, a „Na šta ide novac“ kao pita. Izbor se pamti na uređaju.',
			'Pretraga se otvara u široku karticu sa uputstvom u dve kolone; na računaru dugme Dodaj ima natpis, a ispod logotipa piše verzija. Na širokim ekranima stranice su šire.'
		]
	},
	{
		version: '1.5.3',
		date: '2026-12-18',
		highlights: [
			'Pretplate za isti sajt (na primer dve Netflix pretplate) prikazuju se u Obavezama kao jedna grupa sa ukupnom mesečnom cenom; dodirom se otvara spisak. Poddomeni ostaju odvojeni: YouTube Music nije u grupi sa YouTube Premium.'
		]
	},
	{
		version: '1.5.2',
		date: '2026-12-18',
		highlights: [
			'Račun čiji QR kod ne može da se skenira (izbledeo, pocepan, zgužvan) sada ima vodič na strani Skeniraj: kako da ga pronađete na portalu Poreske uprave po četiri podatka sa računa i vratite ga u Sitniš snimkom ekrana.'
		]
	},
	{
		version: '1.5.1',
		date: '2026-12-18',
		highlights: [
			'Računi na kojima je kasa poništila stavku (ista stavka sa količinom −1) sada se učitavaju: poništena stavka se oduzima od iste, a ranije bi ceo račun ostao bez stavki.'
		]
	},
	{
		version: '1.5.0',
		date: '2026-12-16',
		highlights: [
			'Pretplate: u Obavezama dodajte Netflix, teretanu, osiguranje ili bilo šta što se plaća nedeljno, mesečno, na nekoliko meseci ili godišnje. Sitniš na dan naplate sam upisuje trošak sa stavkom „Pretplata 12/2026“ u novoj kategoriji Pretplate, sve dok pretplatu ne otkažete.',
			'Ako pretplati upišete sajt, Sitniš preuzima njenu ikonicu i prikazuje je u spisku.',
			'Obaveze sada imaju kartice: Rate na karticu, Čekovi, Pretplate i Drugo, svaka sa svojim zbirom za ovaj mesec.',
			'Trošak u stranoj valuti sada se preračunava po srednjem kursu NBS na dan kada je nastao, pa zadržava svoju vrednost u dinarima i kada se kurs promeni. Kad iznose gledate u evrima ili drugoj valuti, ta dinarska vrednost se prikazuje po današnjem kursu. Iznosi koji tek dospevaju i dalje idu po današnjem kursu.'
		]
	},
	{
		version: '1.4.0',
		date: '2026-12-15',
		highlights: [
			'Sitniš sada ima aplikaciju za računar, za Windows, macOS i Linux. Preuzmite je sa GitHuba, iz izdanja „Sitniš za računar“; pri prvom pokretanju upišete adresu svog Sitniša.',
			'U aplikaciji nova obaveštenja iz Sandučeta stižu kao obaveštenja na računaru, a kada zatvorite prozor Sitniš ostaje kao ikonica pored sata: odatle brzo skenirate račun, dodate trošak ili ga pokrenete pri prijavi.',
			'Ako koristite aplikaciju za računar, u pregledaču u meniju ispod vaše slike stoji „Otvori u aplikaciji“, a poziv u domaćinstvo možete otvoriti pravo u njoj.'
		]
	},
	{
		version: '1.3.1',
		date: '2026-12-15',
		highlights: [
			'Kada u pretragu ukucate ime prodavca i pritisnete Enter, otvaraju se njegovi računi, a ne pretraga stavki.'
		]
	},
	{
		version: '1.3.0',
		date: '2026-12-15',
		highlights: [
			'Izaberite temu u Podešavanjima → Izgled: Sitniš, Račun, Grafit, Ponoć ili Visok kontrast, svaku u svetlom i tamnom režimu. Boja naglaska se prilagođava izabranoj temi.',
			'Pretraga na vrhu stranice (Ctrl+K ili /) predlaže prodavce, stavke i kategorije dok kucate, a pronalazi i iznose: >3000, <3000, =3000, ~3000 ili 1000-3000, u valuti u kojoj gledate iznose.',
			'Meni sa strane sada ima sve stranice, a dugmetom na dnu ili prečicom Ctrl+B skuplja se samo na ikone. Na telefonu su ostale stranice pod „Još“ pored vaše slike.',
			'Stranice su centrirane na ekranu, a pretraga između logotipa i dugmića.'
		]
	},
	{
		version: '1.2.0',
		date: '2026-12-14',
		highlights: [
			'Troškove možete plaćati na rate: otvorite trošak i izaberite „Plaćeno na rate“. Podržani su kartica na rate, čekovi, odloženo plaćanje i drugi dogovori, uz naknadu ako je banka naplaćuje.',
			'Potrošnja se sada računa kada je plaćena: kupovina na 12 rata raspoređuje se na 12 meseci, po jedna rata u svakom. U Statistici možete prebaciti na „Kada je kupljeno“.',
			'Nova stranica Obaveze pokazuje šta još treba da platite i kada, a Početna koliko vam dospeva ovog meseca.',
			'Dan pre nego što se ček može unovčiti stiže vam podsetnik, ako ga uključite u Podešavanjima.',
			'Uz nove račune piše kako su plaćeni, a za veće račune plaćene karticom ili čekovima Sitniš pita da li ste ih platili na rate.'
		]
	},
	{
		version: '1.1.2',
		date: '2026-12-13',
		highlights: [
			'Pri deljenju računa sada možete obrisati ceo iznos ili procenat i upisati novi; polje se više ne vraća samo od sebe.'
		]
	},
	{
		version: '1.1.1',
		date: '2026-12-13',
		highlights: [
			'Lakše deljenje računa: kada promenite nečiji iznos ili procenat, on ostaje takav, a ostatak se sam jednako raspodeli ostalima.',
			'Katanac pokazuje čije ste delove uneli; dodirnite ga da deo ponovo prati ostale.'
		]
	},
	{
		version: '1.1.0',
		date: '2026-12-13',
		highlights: [
			'Račun možete raspodeliti na članove domaćinstva: jednako, po procentima ili po iznosima. Otvorite trošak i izaberite „Raspodeli račun“.',
			'Svakome se njegov deo računa u lične troškove, statistiku i mesečni izveštaj, a ukupno za domaćinstvo ostaje isto.',
			'Kada neko raspodeli račun i na vas, stiže vam obaveštenje, ako ste ga uključili u Podešavanjima.',
			'Sitniš se sada sam ažurira kada izađe nova verzija i jednom vam kaže šta je novo. Sve promene su na stranici Šta je novo.'
		]
	},
	{
		version: '1.0.0',
		date: '2026-12-08',
		highlights: [
			'Možete preuzeti kopiju svih svojih podataka i obrisati nalog.',
			'Stranica Privatnost kaže šta se čuva, zašto i koliko dugo.',
			'Izveštaji su sada Datoteke: mesečni izveštaji i kopije vaših podataka na jednom mestu.',
			'U Podešavanjima birate koja obaveštenja stižu u aplikaciju, na uređaj i e-poštom.'
		]
	}
];

/** A release's version number, or null for anything else ("dev-…"). */
export function parseVersion(v: string): [number, number, number] | null {
	const m = /^v?(\d+)\.(\d+)\.(\d+)$/.exec(v);
	return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null;
}

/** Negative when a is older than b, positive when newer, 0 when equal. */
export function compareVersions(a: [number, number, number], b: [number, number, number]): number {
	return a[0] - b[0] || a[1] - b[1] || a[2] - b[2];
}

/** The release of version, if the changelog has it. */
export const release = (version: string): Release | undefined => releases.find((r) => r.version === version);

/**
 * Whether to tell the user the app was updated: from the version this
 * device last ran (seen, null the first time) to current. Only between
 * releases and upwards; the first run and development builds say nothing.
 */
export function updatedSince(seen: string | null, current: string): boolean {
	const now = parseVersion(current);
	const before = seen === null ? null : parseVersion(seen);
	return !!now && !!before && compareVersions(before, now) < 0;
}
