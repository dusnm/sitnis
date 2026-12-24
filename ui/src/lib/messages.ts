// Serbian messages for the API's errors, which it writes in English.

import { ApiError } from './api';

const byCode: Record<string, string> = {
	push_disabled: 'Obaveštenja na uređaju nisu podešena na ovom serveru.',
	invalid_subscription: 'Pregledač je dao neispravnu pretplatu na obaveštenja.',
	invalid_credentials: 'Pogrešna adresa e-pošte, lozinka ili kod.',
	invalid_token: 'Sesija je istekla. Prijavite se ponovo.',
	totp_required: 'Unesite kod iz aplikacije za autentifikaciju.',
	rate_limited: 'Previše pokušaja. Sačekajte malo pa pokušajte ponovo.',
	validation_error: 'Proverite unete podatke.',
	not_a_purchase: 'Ovo nije račun za kupovinu (probni račun, predračun ili kopija).',
	receipt_read_only: 'Račun sa fiskalnog uređaja ne može da se menja; možete samo da menjate kategorije stavki.',
	invite_not_found: 'Kod ne postoji, već je iskorišćen ili je istekao.',
	already_member: 'Već ste član ovog domaćinstva.',
	last_member: 'Vi ste jedini član, pa ne možete da napustite domaćinstvo.',
	remove_self: 'Da biste izašli iz domaćinstva, izaberite „Napusti domaćinstvo“.',
	invalid_photo: 'Fotografija mora biti JPG, PNG, WebP ili HEIC slika.',
	photo_too_large: 'Fotografija je prevelika: najviše 15 MB i 40 megapiksela.',
	invalid_invite: 'Pozivnica nije važeća: ne postoji, već je iskorišćena ili je opozvana.',
	invites_exhausted: 'Iskoristili ste sve pozivnice.',
	invite_used: 'Pozivnica je već iskorišćena, pa ne može da se opozove.',
	invalid_totp_code: 'Kod nije ispravan. Proverite da je sat na telefonu tačan.',
	totp_already_enabled: 'Dvostepena prijava je već uključena.',
	totp_not_enabled: 'Dvostepena prijava nije uključena.',
	invalid_totp_setup: 'Podešavanje je isteklo ili nije ispravno. Počnite ponovo.',
	password_length: 'Lozinka mora imati od 8 do 1024 znaka.',
	email_taken: 'Nalog sa ovom adresom e-pošte već postoji.',
	session_not_found: 'Ta sesija više ne postoji.',
	invalid_household_name: 'Naziv domaćinstva mora imati od 1 do 100 znakova.',
	not_a_member: 'Ta osoba nije član vašeg domaćinstva.',
	duplicate_receipt: 'Ovaj račun je već unet.',
	id_taken: 'Trošak sa ovim ID-jem već postoji. Osvežite stranicu i pokušajte ponovo.',
	category_not_found: 'Ta kategorija ne postoji. Osvežite stranicu i pokušajte ponovo.',
	category_exists: 'Kategorija sa tim nazivom već postoji.',
	category_default: 'Podrazumevane kategorije mogu da se preimenuju, ali ne i da se obrišu.',
	invalid_category_name: 'Naziv kategorije mora imati od 1 do 60 znakova.',
	invalid_receipt_link: 'Ovo nije ispravan link fiskalnog računa.',
	portal_unavailable: 'Portal Poreske uprave trenutno ne radi. Pokušajte ponovo kasnije.',
	receipt_not_on_portal: 'Portal Poreske uprave još nema ovaj račun. Pokušajte ponovo za nekoliko minuta.',
	no_journal: 'Portal Poreske uprave nema tekst ovog računa, pa ne može da se odštampa.',
	invalid_portal_receipt: 'Račun na portalu Poreske uprave se ne poklapa sa QR kodom, pa ne može da se odštampa.',
	not_a_receipt: 'Ovaj trošak je unet ručno, pa nema fiskalni račun.',
	no_budget: 'Domaćinstvo nema budžet.',
	invalid_budget_shares: 'Raspodela budžeta se promenila u međuvremenu. Osvežite stranicu i pokušajte ponovo.',
	no_photo: 'Fotografija nije pronađena.',
	email_unverified: 'Prvo potvrdite adresu e-pošte.',
	invalid_link: 'Link nije važeći, istekao je ili je već iskorišćen.',
	disposable_email: 'Adrese za jednokratnu upotrebu (npr. mailinator.com) nisu dozvoljene. Unesite svoju stalnu adresu e-pošte.',
	email_disabled: 'Slanje pošte nije podešeno na serveru.',
	same_email: 'To je već vaša adresa.',
	owner_not_member: 'Ta osoba nije član vašeg domaćinstva.',
	plan_invalid: 'Unesite od 1 do 36 rata, sa iznosima koji zajedno daju ukupan iznos računa.',
	plan_not_allowed: 'Povraćaj novca ne može da se plati na rate.',
	confirmation_required: 'Da biste obrisali nalog, upišite tačno „obriši moj nalog“.',
	export_pending: 'Vaši podaci se još pripremaju. Nalog možete obrisati kada budu spremni.',
	export_too_soon: 'Kopiju podataka možete zatražiti jednom dnevno. Pokušajte ponovo sutra.',
	export_not_ready: 'Kopija podataka još nije spremna ili je istekla.',
	subscription_not_found: 'Ta pretplata više ne postoji.',
	past_date: 'Sledeća naplata može biti danas ili kasnije.',
	subscription_cancelled: 'Pretplata je otkazana. Obnovite je da biste je menjali.',
	subscription_active: 'Pretplata nije otkazana.',
	no_icon: 'Pretplata nema ikonicu.',
	admin_only: 'Ovo mogu samo administratori servera.',
	not_retryable: 'Ova poruka ne može ponovo da se pošalje: nije odbačena ili joj je link istekao.',
	job_running: 'Ovaj posao je upravo u toku.',
	job_not_runnable: 'Ovaj posao ne može da se pokrene ručno.'
};

/** A Serbian message for an error; `context` picks messages that depend on the screen. */
export function message(err: unknown, context?: 'receipt' | 'register' | 'photo' | 'delete'): string {
	if (!(err instanceof ApiError)) return 'Veza sa serverom nije uspela. Proverite internet i pokušajte ponovo.';
	if (context === 'delete') {
		if (err.code === 'invalid_credentials' || err.status === 401) return 'Pogrešna lozinka ili kod.';
		if (err.code === 'owner_not_member') return 'Troškove možete predati samo drugom članu domaćinstva.';
	}

	if (err.code && byCode[err.code]) return byCode[err.code]!;

	if (context === 'receipt') {
		if (err.status === 409) return 'Ovaj račun je već unet.';
		if (err.status === 422) return 'Ovo nije ispravan link fiskalnog računa.';
	}

	if (context === 'register' && err.status === 409) return 'Nalog sa ovom adresom e-pošte već postoji.';
	if (context === 'photo' && err.status === 413) return byCode.photo_too_large!;
	if (err.status === 404) return 'Nije pronađeno.';
	if (err.status === 401) return 'Prijavite se ponovo.';
	if (err.status === 429) return byCode.rate_limited!;
	if (err.status === 413) return 'Poslati podaci su preveliki.';
	if (err.status >= 500) return 'Server trenutno ne odgovara. Pokušajte ponovo.';

	// The API writes its messages in English; never show those.
	return 'Zahtev nije uspeo. Proverite podatke i pokušajte ponovo.';
}

/** A Serbian message for a field error. */
export function fieldMessage(detail: string | undefined): string | undefined {
	if (!detail) return undefined;
	if (/required/.test(detail)) return 'Obavezno polje.';
	if (/disposable/i.test(detail)) return byCode.disposable_email;
	if (/8 to 1024/.test(detail)) return 'Lozinka mora imati najmanje 8 znakova.';
	if (/at most 100 characters/.test(detail)) return 'Najviše 100 znakova.';
	if (/email/i.test(detail)) return 'Unesite ispravnu adresu e-pošte.';
	if (/UUID/.test(detail)) return 'Neispravna vrednost.';
	if (/add up/.test(detail)) return 'Zbir stavki mora biti jednak ukupnom iznosu.';
	if (/positive/.test(detail)) return 'Mora biti veće od nule.';
	if (/RFC 3339/.test(detail)) return 'Neispravan datum.';
	if (/1 to 100 characters/.test(detail)) return 'Mora imati od 1 do 100 znakova.';
	if (/at least one item/.test(detail)) return 'Dodajte bar jednu stavku.';
	if (/at most \d+ items/.test(detail)) return 'Previše stavki.';
	if (/ISO 4217/.test(detail)) return 'Neispravna valuta.';
	if (/after from/.test(detail)) return 'Krajnji datum mora biti posle početnog.';
	if (/verification link|vl parameter/.test(detail)) return 'Ovo nije ispravan link fiskalnog računa.';
	if (/web address/.test(detail)) return 'Unesite adresu sajta, npr. netflix.com.';
	if (/months \d+ to \d+/.test(detail)) return 'Broj meseci mora biti od 2 do 24.';
	if (/YYYY-MM-DD/.test(detail)) return 'Neispravan datum.';
	if (/between 12 and 22/.test(detail)) return 'Veličina slova mora biti od 12 do 22.';

	// The API writes field messages in English; never show those.
	return 'Neispravna vrednost.';
}
