package dataexport

import (
	"fmt"
	"io"
	"time"
)

// readmeText says what each file holds, in Serbian and then English;
// %[1]s is the export's date and time.
const readmeText = `SITNIŠ — KOPIJA VAŠIH PODATAKA
Napravljeno: %[1]s

Ova arhiva sadrži lične podatke koje Sitniš čuva o vama (pravo na pristup
i prenosivost podataka, ZZPL i GDPR). Tekstualne datoteke su u UTF-8.
Iznosi su u najmanjim jedinicama valute (para, cent): 125050 RSD je
1.250,50 RSD. Vremena su u UTC-u (RFC 3339).

  profil.json        nalog: e-adresa, ime, valute, izveštaji, e-poruke koje
                     primate, domaćinstvo i kada ste mu se pridružili,
                     da li je uključena dvostepena prijava
  troskovi.json      troškovi koji su vaši (role "owner"), troškovi koje ste
                     dodali drugim članovima ("added_for"), računi drugih
                     članova raspodeljeni i na vas ("split") i tuđi troškovi
                     koje ste samo obeležili ("bookmarked"), sa stavkama,
                     vašim obeleživačem (bookmark), vašim delom
                     (your_part) i planom plaćanja na rate,
                     čekovima ili odloženo (payment_plan); za fiskalne
                     račune i vrsta računa (invoice_type, 4 je avansni) i
                     kako je plaćen (payment_methods); deo računa koji su
                     imali i vratili ljudi van domaćinstva (outside, a po
                     stavkama outside_quantity i outside_total) ne ulazi
                     u potrošnju; kod računa raspodeljenog po stavkama
                     (split mode "items") svaka stavka ima i deo svakog
                     člana (split)
  stavke.csv         iste stavke, jedna po redu (za tabele)
  kategorije.json    kategorije i grupe u kojima su ti troškovi i stavke
  sesije.json        trenutne prijave: uređaj (User-Agent), IP adresa, trajanje
  uredjaji.json      pregledači kojima šaljemo obaveštenja (samo adresa
                     servisa) i podešavanja prikaza po uređaju
  obavestenja.json   obaveštenja u vašem sandučetu
  pozivnice.json     pozivnice za registraciju koje ste napravili ili iskoristili
  pretplate.json     pretplate koje su vaše ili ste ih dodali drugim članovima:
                     iznos, koliko često se naplaćuju, sledeća naplata,
                     sajt i da li su otkazane
  izvestaji/         mesečni izveštaji (PDF), po mesecu
  fotografija.jpg    profilna fotografija, ako je imate

Lozinke, ključevi dvostepene prijave, tokeni i troškovi drugih članova
domaćinstva nisu uključeni.

----------------------------------------------------------------------

SITNIŠ — A COPY OF YOUR DATA
Made: %[1]s

This archive holds the personal data Sitniš keeps about you (rights of
access and data portability, GDPR and the Serbian ZZPL). Text files are
UTF-8. Amounts are in the currency's minor units (para, cent): 125050 RSD
is 1,250.50 RSD. Times are UTC (RFC 3339).

  profil.json        account: email, name, currencies, reports, the emails
                     you get, your household and when you joined it,
                     whether two-factor sign-in is on
  troskovi.json      expenses that are yours (role "owner"), those you added
                     for other members ("added_for"), other members' bills
                     split with you ("split") and others' expenses you only
                     bookmarked ("bookmarked"), with their items, your
                     bookmark (bookmark), your part (your_part) and
                     how they are paid in
                     installments, by cheques or later (payment_plan);
                     for fiscal receipts also the invoice type
                     (invoice_type, 4 is an advance) and how it was paid
                     (payment_methods); the part of a bill people outside
                     the household had and paid back (outside, and per
                     item outside_quantity and outside_total) isn't
                     counted as spending; in a bill split by items (split
                     mode "items") each item also has each member's part
                     (split)
  stavke.csv         the same items, one per row (for spreadsheets)
  kategorije.json    the categories and groups of those expenses and items
  sesije.json        current sign-ins: device (User-Agent), IP address, expiry
  uredjaji.json      browsers we send notifications to (the push service's
                     host only) and each device's display settings
  obavestenja.json   your inbox
  pozivnice.json     registration invites you made or used
  pretplate.json     subscriptions that are yours or that you added for other
                     members: amount, how often they are charged, the next
                     charge, website and whether they are cancelled
  izvestaji/         monthly reports (PDF), by month
  fotografija.jpg    your profile photo, if you have one

Passwords, two-factor keys, tokens and other household members' own
expenses are not included.
`

// readme writes README.txt for an export made at now (local time).
func readme(w io.Writer, now time.Time) error {
	_, err := fmt.Fprintf(w, readmeText, now.Format("2006-01-02 15:04 MST"))
	return err
}
