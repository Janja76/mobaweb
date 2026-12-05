package main

import (
	"regexp"
	"strings"
	"unicode"
)

// The site builder (0.31.0): a one-page site made of parts (sections), filled
// from fields and from the Data collections, without writing HTML. The owner
// picks the kind of business; Moba starts from a ready set of parts with
// example text, and the owner turns parts on and off, moves them and fills
// them in. Moba makes ordinary files from it (graditelj_render.go): the page
// in Latin (/) and in Cyrillic (/cir/), made from the Latin text by itself.

// GSite: the whole site as the owner described it (graditelj.json).
type GSite struct {
	Kind      string `json:"kind"`              // frizer, restoran, radnja, majstor, skola, smestaj, proslave, oprema, prazno
	Style     string `json:"style"`             // klasika, moderno, gostoprimstvo, proslava
	Accent    string `json:"accent"`            // #rrggbb, empty: the style's own
	Accent2   string `json:"accent2,omitempty"` // 0.32.0: the second colour (details); empty: the first
	Logo      string `json:"logo,omitempty"`    // a picture in the site folder
	Viber     bool   `json:"viber,omitempty"`
	Instagram string `json:"instagram,omitempty"`
	Facebook  string `json:"facebook,omitempty"`
	HoursNote string `json:"hours_note,omitempty"`
	// 0.33.0: an English page (/en/) from the fields' _en versions
	English     bool   `json:"english,omitempty"`
	HoursNoteEn string `json:"hours_note_en,omitempty"`
	// 0.34.0: the typefaces (gFonts; empty: the style's), and the folder the site was exported to
	Font   string `json:"font,omitempty"`
	Folder string `json:"folder,omitempty"`
	// 0.39.0: what the builder made itself ("kolekcija:usluge", "forma:upit"); only
	// that is offered (ticked) for deleting. Tracked: a site made since 0.39.0
	Made    []string `json:"made,omitempty"`
	Tracked bool     `json:"tracked,omitempty"`
	// from "Business details for Google" (withBiz): one place for both, not kept here
	Name     string     `json:"-"`
	Phone    string     `json:"-"`
	Email    string     `json:"-"`
	Address  string     `json:"-"`
	City     string     `json:"-"`
	Postal   string     `json:"-"`
	Lat      string     `json:"-"`
	Lon      string     `json:"-"`
	BizType  string     `json:"-"`
	Hours    [7]string  `json:"-"` // Monday first; "" closed, else "09:00-20:00" or "09:00-13:00, 16:00-20:00"
	Sections []GSection `json:"sections"`
	// Cyr: Cyrillic written by hand for a Latin text (when the automatic one is wrong)
	Cyr map[string]string `json:"cyr,omitempty"`
}

// GSection: one part of the page. F holds its fields (by name).
type GSection struct {
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	On      bool              `json:"on"`
	Variant string            `json:"variant,omitempty"`
	F       map[string]string `json:"f"`
}

var gIDRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)

// the parts there are, in the order a new part is suggested
var gSectionTypes = []string{"hero", "onama", "usluge", "galerija", "radovi", "blog", "tim", "recenzije", "pitanja", "termini", "zauzetost", "upit", "kontakt"}

// 0.33.0: parts filled from a Data collection of their own (created when the part is added)
var gPartCollections = map[string][]string{
	"tim":       {"ime", "uloga", "opis", "slika", "uloga_en", "opis_en"},
	"recenzije": {"ime", "tekst", "ocena", "izvor"},
	"pitanja":   {"pitanje", "odgovor", "pitanje_en", "odgovor_en"},
	// 0.36.0: portfolio
	"blog":   {"naslov", "datum", "uvod", "tekst", "slika", "adresa", "naslov_en", "uvod_en", "tekst_en"}, // 0.37.0
	"radovi": {"naslov", "opis", "slika", "kategorija", "godina", "link", "naslov_en", "opis_en", "kategorija_en"},
}

// what each kind of business starts with
type gKind struct {
	ID, Name, Style, Accent, CTA string
	Sections                     []GSection
	Collection                   string              // the Data collection for "usluge"
	Records                      []map[string]string // example records for it
	Form                         *FormDef            // the form the "upit" part shows
}

func sec(t string, f map[string]string) GSection {
	if f == nil {
		f = map[string]string{}
	}
	return GSection{ID: t, Type: t, On: true, F: f}
}

func secV(t, variant string, f map[string]string) GSection {
	s := sec(t, f)
	s.Variant = variant
	return s
}

func fld(name, label, typ string, req bool) FormField {
	return FormField{Name: name, Label: label, Type: typ, Required: req}
}

var gKinds = []gKind{
	{ID: "frizer", Name: "Frizer / salon lepote", Style: "klasika", Accent: "#7a3b69", CTA: "Zakaži termin",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Frizura koju ćeš voleti i sutra", "tekst": "Šišanje, feniranje i bojenje u mirnom salonu u centru. Zakaži termin za minut, bez čekanja na telefonu.", "dugme": "Zakaži termin", "cilj": "termini"}),
			secV("usluge", "cenovnik", map[string]string{"naslov": "Usluge i cene", "tekst": "Cene su okvirne; tačnu cenu za duže kose dogovaramo na licu mesta."}),
			sec("termini", map[string]string{"naslov": "Zakaži termin", "tekst": "Izaberi slobodan termin. Potvrda stiže odmah, a termin možeš i da otkažeš kodom.", "kalendar": "termini"}),
			sec("onama", map[string]string{"naslov": "O salonu", "tekst": "Radimo od 2015. godine. Koristimo proverene preparate i uvek imamo vremena za savet kako da frizuru održiš kod kuće."}),
			sec("galerija", map[string]string{"naslov": "Naši radovi"}),
			sec("kontakt", map[string]string{"naslov": "Gde smo i kada radimo"}),
		},
		Collection: "usluge",
		Records: []map[string]string{
			{"naziv": "Žensko šišanje", "opis": "Pranje, šišanje i feniranje", "cena": "1.800 din", "kategorija": "Šišanje"},
			{"naziv": "Muško šišanje", "opis": "", "cena": "1.000 din", "kategorija": "Šišanje"},
			{"naziv": "Feniranje", "opis": "Kratka i srednja kosa", "cena": "900 din", "kategorija": "Feniranje"},
			{"naziv": "Bojenje", "opis": "Jedna boja, sa pranjem i feniranjem", "cena": "od 3.500 din", "kategorija": "Boja"},
			{"naziv": "Pramenovi", "opis": "Folije ili balayage", "cena": "od 5.000 din", "kategorija": "Boja"},
		}},
	{ID: "restoran", Name: "Restoran / kafić", Style: "gostoprimstvo", Accent: "#b8862b", CTA: "Rezerviši sto",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Domaća kuhinja, kao nekad", "tekst": "Jela sa roštilja, kuvana jela i domaći hleb iz naše peći. Svakog dana od podneva.", "dugme": "Rezerviši sto", "cilj": "upit"}),
			secV("usluge", "cenovnik", map[string]string{"naslov": "Jelovnik", "tekst": "Cene su sa PDV-om."}),
			sec("galerija", map[string]string{"naslov": "Iz naše kuhinje"}),
			sec("onama", map[string]string{"naslov": "O nama", "tekst": "Porodični restoran sa baštom za 40 gostiju. Za proslave i veća društva pripremamo poseban meni."}),
			sec("upit", map[string]string{"naslov": "Rezerviši sto", "tekst": "Pošalji nam datum, vreme i broj gostiju; potvrdićemo rezervaciju telefonom ili porukom.", "forma": "rezervacija"}),
			sec("kontakt", map[string]string{"naslov": "Kako da nas nađeš"}),
		},
		Collection: "jelovnik",
		Records: []map[string]string{
			{"naziv": "Teleća čorba", "opis": "", "cena": "390 din", "kategorija": "Predjela"},
			{"naziv": "Pljeskavica", "opis": "Sa prilogom i salatom", "cena": "890 din", "kategorija": "Sa roštilja"},
			{"naziv": "Ćevapi (10 kom)", "opis": "Sa lukom i lepinjom", "cena": "850 din", "kategorija": "Sa roštilja"},
			{"naziv": "Sarma", "opis": "Petkom i subotom", "cena": "780 din", "kategorija": "Kuvana jela"},
			{"naziv": "Palačinke sa orasima", "opis": "", "cena": "350 din", "kategorija": "Dezerti"},
		},
		Form: &FormDef{Name: "rezervacija", Button: "Pošalji rezervaciju", Fields: []FormField{fld("ime", "Ime", "text", true), fld("telefon", "Telefon", "tel", true), fld("datum", "Datum", "date", true), fld("vreme", "Vreme", "time", true), fld("gosti", "Broj gostiju", "number", true), fld("napomena", "Napomena", "textarea", false)}}},
	{ID: "radnja", Name: "Radnja / cvećara / torte po porudžbini", Style: "gostoprimstvo", Accent: "#2f6b4f", CTA: "Poruči",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Cveće za svaku priliku", "tekst": "Buketi, aranžmani i biljke. Poruči do 12 časova, a dostava stiže istog dana.", "dugme": "Poruči", "cilj": "upit"}),
			secV("usluge", "katalog", map[string]string{"naslov": "Iz ponude", "tekst": "Ponuda se menja sa sezonom; ako ne vidiš ono što tražiš, pitaj nas."}),
			sec("upit", map[string]string{"naslov": "Poruči", "tekst": "Napiši šta želiš i kada ti treba. Posle slanja dobijaš kod sa kojim pratiš porudžbinu.", "forma": "porudzbina"}),
			sec("onama", map[string]string{"naslov": "O nama", "tekst": "Mala porodična radnja. Svaki buket pravimo ručno, od cveća koje stiže svakog jutra."}),
			sec("kontakt", map[string]string{"naslov": "Gde smo i kada radimo"}),
		},
		Collection: "ponuda",
		Records: []map[string]string{
			{"naziv": "Buket ruža", "opis": "11 crvenih ruža sa zelenilom", "cena": "3.200 din", "kategorija": "Buketi"},
			{"naziv": "Prolećni buket", "opis": "Sezonsko cveće, pastelne boje", "cena": "2.400 din", "kategorija": "Buketi"},
			{"naziv": "Aranžman u kutiji", "opis": "Ruže i hortenzija u šeširskoj kutiji", "cena": "4.500 din", "kategorija": "Aranžmani"},
			{"naziv": "Orhideja u saksiji", "opis": "", "cena": "2.800 din", "kategorija": "Biljke"},
		},
		Form: &FormDef{Name: "porudzbina", Button: "Pošalji porudžbinu", Track: true, Fields: []FormField{fld("ime", "Ime i prezime", "text", true), fld("telefon", "Telefon", "tel", true), fld("email", "Mejl", "email", false), fld("sta", "Šta poručuješ", "textarea", true), fld("datum", "Za kada", "date", true), fld("dostava", "Adresa za dostavu (ako treba)", "text", false)}}},
	{ID: "majstor", Name: "Majstor / usluge", Style: "moderno", Accent: "#1f5bd8", CTA: "Zatraži ponudu",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Popravke i ugradnja, bez čekanja", "tekst": "Vodoinstalaterski radovi, kupatila i hitne intervencije u gradu i okolini. Izlazak na teren u roku od 24 sata.", "dugme": "Zatraži ponudu", "cilj": "upit"}),
			secV("usluge", "cenovnik", map[string]string{"naslov": "Šta radimo", "tekst": "Tačnu cenu dobijaš posle izlaska na teren; izlazak se ne naplaćuje ako radimo posao."}),
			sec("galerija", map[string]string{"naslov": "Urađeni poslovi"}),
			sec("onama", map[string]string{"naslov": "Ko smo", "tekst": "Majstor sa 20 godina iskustva i svojim alatom. Radimo uredno, čistimo za sobom i dajemo garanciju na rad."}),
			sec("upit", map[string]string{"naslov": "Zatraži ponudu", "tekst": "Opiši šta treba da se uradi i ostavi broj telefona; javljamo se istog dana.", "forma": "ponuda"}),
			sec("kontakt", map[string]string{"naslov": "Kontakt"}),
		},
		Collection: "usluge",
		Records: []map[string]string{
			{"naziv": "Zamena slavine", "opis": "", "cena": "od 2.000 din", "kategorija": "Popravke"},
			{"naziv": "Odgušenje odvoda", "opis": "", "cena": "od 3.000 din", "kategorija": "Popravke"},
			{"naziv": "Ugradnja bojlera", "opis": "Sa demontažom starog", "cena": "od 4.500 din", "kategorija": "Ugradnja"},
			{"naziv": "Kupatilo po ključ", "opis": "Rušenje, instalacije, pločice", "cena": "po dogovoru", "kategorija": "Ugradnja"},
		},
		Form: &FormDef{Name: "ponuda", Button: "Pošalji zahtev", Fields: []FormField{fld("ime", "Ime", "text", true), fld("telefon", "Telefon", "tel", true), fld("mesto", "Mesto / adresa", "text", false), fld("opis", "Šta treba da se uradi", "textarea", true)}}},
	{ID: "skola", Name: "Škola / kursevi", Style: "moderno", Accent: "#0f7a6b", CTA: "Prijavi se",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Nauči jezik kroz razgovor", "tekst": "Male grupe do šest polaznika i individualni časovi. Prvi čas je besplatan.", "dugme": "Prijavi se", "cilj": "upit"}),
			secV("usluge", "cenovnik", map[string]string{"naslov": "Programi", "tekst": "Cena je mesečna, za dva časa nedeljno."}),
			sec("onama", map[string]string{"naslov": "O školi", "tekst": "Predavači sa međunarodnim sertifikatima. Nastava je i uživo i preko interneta, kako ti odgovara."}),
			sec("upit", map[string]string{"naslov": "Prijava", "tekst": "Ostavi kontakt i program koji te zanima; javljamo se sa terminima.", "forma": "prijava"}),
			sec("kontakt", map[string]string{"naslov": "Kontakt"}),
		},
		Collection: "programi",
		Records: []map[string]string{
			{"naziv": "Engleski za početnike", "opis": "Nivo A1–A2", "cena": "6.000 din", "kategorija": "Grupe"},
			{"naziv": "Engleski za poslovne ljude", "opis": "Nivo B1–C1", "cena": "8.000 din", "kategorija": "Grupe"},
			{"naziv": "Individualni čas", "opis": "60 minuta", "cena": "2.000 din", "kategorija": "Pojedinačno"},
		},
		Form: &FormDef{Name: "prijava", Button: "Pošalji prijavu", Fields: []FormField{fld("ime", "Ime i prezime", "text", true), fld("email", "Mejl", "email", true), fld("telefon", "Telefon", "tel", false), fld("program", "Program", "text", false), fld("poruka", "Poruka", "textarea", false)}}},
	{ID: "smestaj", Name: "Smeštaj (stan na dan, vikendica)", Style: "klasika", Accent: "#2d5f8a", CTA: "Pošalji upit",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Stan na dan u centru grada", "tekst": "Svetao jednosoban stan za do četiri osobe, pet minuta peške od glavne ulice. Parking u dvorištu.", "dugme": "Proveri datume", "cilj": "zauzetost"}),
			sec("onama", map[string]string{"naslov": "O smeštaju", "tekst": "Spavaća soba sa bračnim krevetom, dnevna soba sa sofom na razvlačenje, opremljena kuhinja i kupatilo sa tušem.", "oprema": "Wi-Fi\nKlima\nParking\nKuhinja\nPeškiri i posteljina\nPrijava do 14 h, odjava do 11 h"}),
			sec("galerija", map[string]string{"naslov": "Fotografije"}),
			secV("usluge", "cenovnik", map[string]string{"naslov": "Cene", "tekst": "Za boravak duži od sedam noći javi se za popust."}),
			sec("zauzetost", map[string]string{"naslov": "Slobodni datumi", "tekst": "Precrtani dani su zauzeti. Za ostale pošalji upit."}),
			sec("upit", map[string]string{"naslov": "Pošalji upit", "tekst": "Javljamo se u toku dana sa potvrdom i uputstvom za dolazak.", "forma": "upit"}),
			sec("kontakt", map[string]string{"naslov": "Lokacija"}),
		},
		Collection: "cene",
		Records: []map[string]string{
			{"naziv": "Noćenje (do 2 osobe)", "opis": "", "cena": "4.500 din", "kategorija": ""},
			{"naziv": "Noćenje (3–4 osobe)", "opis": "", "cena": "5.500 din", "kategorija": ""},
			{"naziv": "Vikend (2 noći)", "opis": "Petak–nedelja", "cena": "8.500 din", "kategorija": ""},
		},
		Form: &FormDef{Name: "upit", Button: "Pošalji upit", Fields: []FormField{fld("ime", "Ime i prezime", "text", true), fld("telefon", "Telefon", "tel", true), fld("email", "Mejl", "email", false), fld("dolazak", "Dolazak", "date", true), fld("odlazak", "Odlazak", "date", true), fld("gosti", "Broj gostiju", "number", true), fld("poruka", "Poruka", "textarea", false)}}},
	{ID: "proslave", Name: "Prostor za proslave", Style: "proslava", Accent: "#e2457a", CTA: "Rezerviši datum",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Rođendani koje deca pamte", "tekst": "Igraonica sa animatorima, salom za roditelje i dvorištem. Do 30 dece, termin od tri sata.", "dugme": "Rezerviši termin", "cilj": "termini"}),
			secV("usluge", "katalog", map[string]string{"naslov": "Paketi", "tekst": "Svaki paket uključuje sok i vodu za decu i dekoraciju po izboru."}),
			sec("termini", map[string]string{"naslov": "Slobodni termini", "tekst": "Izaberi slobodan termin; javljamo se da dogovorimo detalje.", "kalendar": "proslave"}),
			sec("galerija", map[string]string{"naslov": "Kako izgleda kod nas"}),
			sec("onama", map[string]string{"naslov": "O prostoru", "tekst": "Igraonica od 120 m² sa trambolinom, bazenom sa lopticama i kutkom za mlađu decu.", "oprema": "Animatori\nOzvučenje\nKlima\nParking\nSala za roditelje"}),
			sec("kontakt", map[string]string{"naslov": "Gde smo"}),
		},
		Collection: "paketi",
		Records: []map[string]string{
			{"naziv": "Paket Mini", "opis": "Do 15 dece, 2 sata, 1 animator", "cena": "12.000 din", "kategorija": ""},
			{"naziv": "Paket Klasik", "opis": "Do 25 dece, 3 sata, 2 animatora, torta", "cena": "20.000 din", "kategorija": ""},
			{"naziv": "Paket Žurka", "opis": "Do 30 dece, 3 sata, maskota i peni-fotografije", "cena": "26.000 din", "kategorija": ""},
		}},
	{ID: "oprema", Name: "Iznajmljivanje opreme za proslave", Style: "proslava", Accent: "#6a4cd9", CTA: "Pošalji upit",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Sve za proslavu, na jednom mestu", "tekst": "Top za veštačku maglu, piramida za šampanjac, ozvučenje, šatori i dekoracija. Dovozimo, montiramo i odnosimo.", "dugme": "Pošalji upit", "cilj": "upit"}),
			secV("usluge", "katalog", map[string]string{"naslov": "Ponuda", "tekst": "Cene su po danu; za vikend i duži najam pitaj za popust."}),
			sec("upit", map[string]string{"naslov": "Upit za iznajmljivanje", "tekst": "Napiši šta ti treba i za koji datum; javljamo se sa ponudom i slobodnim terminom.", "forma": "najam"}),
			sec("galerija", map[string]string{"naslov": "Sa proslava"}),
			sec("onama", map[string]string{"naslov": "O nama", "tekst": "Opremu održavamo i proveravamo posle svakog najma. Montažu radimo sami, da bi sve radilo kako treba."}),
			sec("kontakt", map[string]string{"naslov": "Kontakt"}),
		},
		Collection: "oprema",
		Records: []map[string]string{
			{"naziv": "Top za veštačku maglu", "opis": "Sa daljinskim i tečnošću za veče", "cena": "3.000 din", "kategorija": "Efekti"},
			{"naziv": "Piramida za šampanjac", "opis": "Do 30 čaša, sa osvetljenjem", "cena": "4.000 din", "kategorija": "Dekoracija"},
			{"naziv": "Ozvučenje 2×500 W", "opis": "Sa mikrofonom i miksetom", "cena": "6.000 din", "kategorija": "Zvuk"},
			{"naziv": "Šator 6×4 m", "opis": "Sa postavljanjem", "cena": "10.000 din", "kategorija": "Šatori"},
		},
		Form: &FormDef{Name: "najam", Button: "Pošalji upit", Fields: []FormField{fld("ime", "Ime", "text", true), fld("telefon", "Telefon", "tel", true), fld("datum", "Datum proslave", "date", true), fld("mesto", "Mesto", "text", false), fld("sta", "Šta ti treba", "textarea", true)}}},
	{ID: "portfolio", Name: "Atelje (slikar, fotograf)", Style: "cisto", Accent: "#0071e3", CTA: "Pošalji upit",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Slike i fotografije koje pričaju priču", "tekst": "Slike po narudžbini, portreti i fotografisanje. Pogledaj izbor radova i javi se.", "dugme": "Pogledaj radove", "cilj": "radovi"}),
			sec("radovi", map[string]string{"naslov": "Izabrani radovi", "tekst": "Klikni na kategoriju da vidiš samo te radove.", "kolekcija": "radovi"}),
			secV("usluge", "cenovnik", map[string]string{"naslov": "Cene", "tekst": "Tačnu ponudu šaljem posle kratkog razgovora o tome šta ti treba."}),
			sec("onama", map[string]string{"naslov": "O meni", "tekst": "Slikam i fotografišem više od deset godina. Svaki rad nastaje u ateljeu, po dogovoru i bez žurbe."}),
			sec("upit", map[string]string{"naslov": "Hajde da radimo zajedno", "tekst": "Napiši šta ti treba i kad; odgovaram u roku od jednog dana.", "forma": "saradnja"}),
			sec("kontakt", map[string]string{"naslov": "Kontakt"}),
		},
		Collection: "usluge",
		Records: []map[string]string{
			{"naziv": "Slika po narudžbini", "opis": "Ulje ili akril na platnu, motiv po dogovoru", "cena": "od 25.000 din", "kategorija": "Slike"},
			{"naziv": "Portret po fotografiji", "opis": "Format 40 × 50 cm", "cena": "od 30.000 din", "kategorija": "Slike"},
			{"naziv": "Fotografisanje portreta", "opis": "Sat vremena, 15 obrađenih fotografija", "cena": "8.000 din", "kategorija": "Fotografija"},
			{"naziv": "Proslava ili venčanje", "opis": "Ceo dan, sve fotografije obrađene", "cena": "od 60.000 din", "kategorija": "Fotografija"},
		},
		Form: &FormDef{Name: "saradnja", Button: "Pošalji upit", Fields: []FormField{fld("ime", "Ime", "text", true), fld("email", "Email", "email", true), fld("telefon", "Telefon", "tel", false), fld("datum", "Datum (ako je poznat)", "date", false), fld("opis", "Šta ti treba", "textarea", true)}}},
	{ID: "blog", Name: "Blog / lični sajt", Style: "citko", Accent: "#8a3b12", CTA: "Piši mi",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Beleške o onome što volim da radim", "tekst": "Pišem o zanatu, putovanjima i stvarima koje sam naučio usput.", "dugme": "Čitaj blog", "cilj": "blog"}),
			sec("blog", map[string]string{"naslov": "Blog", "tekst": "Najnoviji tekstovi.", "kolekcija": "blog", "broj": "6"}),
			sec("onama", map[string]string{"naslov": "O meni", "tekst": "Napiši ovde par rečenica o sebi: čime se baviš i o čemu pišeš."}),
			sec("upit", map[string]string{"naslov": "Piši mi", "tekst": "Pitanje, predlog ili saradnja: odgovaram na svaku poruku.", "forma": "poruka"}),
		},
		Form: &FormDef{Name: "poruka", Button: "Pošalji poruku", Fields: []FormField{fld("ime", "Ime", "text", true), fld("email", "Email", "email", true), fld("poruka", "Poruka", "textarea", true)}}},
	{ID: "prazno", Name: "Prazan sajt", Style: "moderno", Accent: "#1f5bd8", CTA: "Kontakt",
		Sections: []GSection{
			sec("hero", map[string]string{"naslov": "Naslov tvog sajta", "tekst": "Jedna ili dve rečenice o tome šta radiš i za koga.", "dugme": "Kontakt", "cilj": "kontakt"}),
			sec("kontakt", map[string]string{"naslov": "Kontakt"}),
		}},
}

func gKindByID(id string) *gKind {
	for i := range gKinds {
		if gKinds[i].ID == id {
			return &gKinds[i]
		}
	}
	return nil
}

// gStyles: the looks. Heading face, body face, colours, corners.
type gStyle struct {
	ID, Name, Head, Body, Paper, Ink, Muted, Line, Soft string
	Radius                                              int
	HeadWeight                                          int
	Tracking                                            string
	Accent                                              string
	Dark                                                bool // 0.35.0: light text on a dark page
}

var gStyles = []gStyle{
	{ID: "klasika", Name: "Klasika", Head: "Lora", Body: "Manrope", Paper: "#ffffff", Ink: "#1e2230", Muted: "#5d6273", Line: "#e6e3e8", Soft: "#f6f3f5", Radius: 10, HeadWeight: 560, Tracking: "-0.01em", Accent: "#7a3b69"},
	{ID: "moderno", Name: "Moderno", Head: "Manrope", Body: "Manrope", Paper: "#f6f7f5", Ink: "#101318", Muted: "#565c66", Line: "#dfe2e0", Soft: "#ebeeeb", Radius: 4, HeadWeight: 800, Tracking: "-0.03em", Accent: "#1f5bd8"},
	{ID: "gostoprimstvo", Name: "Gostoprimstvo", Head: "Playfair Display", Body: "Manrope", Paper: "#fffdf9", Ink: "#1d2a22", Muted: "#5b665e", Line: "#e8e2d6", Soft: "#f3efe6", Radius: 2, HeadWeight: 620, Tracking: "0", Accent: "#b8862b"},
	{ID: "proslava", Name: "Proslava", Head: "Unbounded", Body: "Manrope", Paper: "#fffaf6", Ink: "#22182e", Muted: "#625a6c", Line: "#ece6ee", Soft: "", Radius: 22, HeadWeight: 640, Tracking: "-0.02em", Accent: "#e2457a"},
	// 0.35.0: sixteen more, each with a few rules of its own (gStyleCSS)
	{ID: "cisto", Name: "Čisto", Head: "Manrope", Body: "Manrope", Paper: "#ffffff", Ink: "#111317", Muted: "#5f6570", Line: "#e7e8ea", Soft: "#f5f5f7", Radius: 18, HeadWeight: 700, Tracking: "-0.025em", Accent: "#0071e3"},
	{ID: "mirno", Name: "Mirno", Head: "Lora", Body: "Manrope", Paper: "#ffffff", Ink: "#2f3437", Muted: "#64696e", Line: "#ececeb", Soft: "#f7f6f3", Radius: 6, HeadWeight: 560, Tracking: "-0.01em", Accent: "#2e7d9a"},
	{ID: "casopis", Name: "Časopis", Head: "Playfair Display", Body: "Manrope", Paper: "#fbfaf7", Ink: "#151515", Muted: "#5e5a55", Line: "#e4e0d8", Soft: "#f1ede6", Radius: 0, HeadWeight: 600, Tracking: "-0.01em", Accent: "#b4442c"},
	{ID: "citko", Name: "Čitko", Head: "EB Garamond", Body: "EB Garamond", Paper: "#fffdf8", Ink: "#222222", Muted: "#5c5852", Line: "#e8e2d6", Soft: "#f6f1e7", Radius: 4, HeadWeight: 560, Tracking: "0", Accent: "#8a3b12"},
	{ID: "tipografija", Name: "Tipografija", Head: "Montserrat", Body: "Manrope", Paper: "#ffffff", Ink: "#0a0a0a", Muted: "#555555", Line: "#e2e2e2", Soft: "#f4f4f4", Radius: 0, HeadWeight: 800, Tracking: "-0.045em", Accent: "#0a0a0a"},
	{ID: "sirovo", Name: "Sirovo", Head: "Montserrat", Body: "Manrope", Paper: "#f4f1ea", Ink: "#111111", Muted: "#444444", Line: "#111111", Soft: "#e9e4d8", Radius: 0, HeadWeight: 800, Tracking: "-0.02em", Accent: "#ff4f1f"},
	{ID: "sport", Name: "Sport", Head: "Unbounded", Body: "Manrope", Paper: "#ffffff", Ink: "#0b0b0b", Muted: "#4f4f4f", Line: "#e5e5e5", Soft: "#f2f2f2", Radius: 0, HeadWeight: 700, Tracking: "-0.03em", Accent: "#ff3b00"},
	{ID: "svez", Name: "Sveže", Head: "Montserrat", Body: "Nunito", Paper: "#ffffff", Ink: "#14213d", Muted: "#56607a", Line: "#e3e8f2", Soft: "#eef4ff", Radius: 12, HeadWeight: 700, Tracking: "-0.02em", Accent: "#0061fe"},
	{ID: "pastel", Name: "Pastel", Head: "Nunito", Body: "Nunito", Paper: "#ffffff", Ink: "#1f2335", Muted: "#5c6178", Line: "#e6e8f2", Soft: "#f3f1fb", Radius: 16, HeadWeight: 800, Tracking: "-0.01em", Accent: "#6a5ae0"},
	{ID: "toplo", Name: "Toplo", Head: "Nunito", Body: "Nunito", Paper: "#fffbef", Ink: "#241f15", Muted: "#5e5644", Line: "#ece3c8", Soft: "#fff1c2", Radius: 14, HeadWeight: 800, Tracking: "-0.01em", Accent: "#2d6a4f"},
	{ID: "priroda", Name: "Priroda", Head: "Lora", Body: "Nunito", Paper: "#f6f3ec", Ink: "#1f2a1f", Muted: "#56624f", Line: "#dfd9cb", Soft: "#ebe6d8", Radius: 12, HeadWeight: 600, Tracking: "-0.01em", Accent: "#3f6b3a"},
	{ID: "butik", Name: "Butik", Head: "EB Garamond", Body: "Manrope", Paper: "#fbf4f1", Ink: "#2a1f1d", Muted: "#6a5b57", Line: "#eedfd9", Soft: "#f6e8e2", Radius: 24, HeadWeight: 560, Tracking: "0", Accent: "#b4505e"},
	{ID: "izlog", Name: "Izlog", Head: "Manrope", Body: "Manrope", Paper: "#f3f3f3", Ink: "#161616", Muted: "#575757", Line: "#dddddd", Soft: "#ffffff", Radius: 8, HeadWeight: 700, Tracking: "-0.02em", Accent: "#d6336c"},
	{ID: "noc", Name: "Noć", Head: "Nunito", Body: "Nunito", Paper: "#121212", Ink: "#f2f2f2", Muted: "#a9a9a9", Line: "#2c2c2c", Soft: "#1b1b1b", Radius: 22, HeadWeight: 800, Tracking: "-0.01em", Accent: "#1ed760", Dark: true},
	{ID: "ekran", Name: "Ekran", Head: "Manrope", Body: "Manrope", Paper: "#0d0f14", Ink: "#e8eaf0", Muted: "#9ba1ae", Line: "#252832", Soft: "#151821", Radius: 8, HeadWeight: 700, Tracking: "-0.03em", Accent: "#8b7cf6", Dark: true},
	{ID: "luksuz", Name: "Luksuz", Head: "EB Garamond", Body: "Manrope", Paper: "#14110f", Ink: "#f1ebe1", Muted: "#b3aa9c", Line: "#2e2822", Soft: "#1c1814", Radius: 2, HeadWeight: 520, Tracking: "0.01em", Accent: "#c9a24a", Dark: true},
}

// gFont: 0.34.0: the typefaces the owner may choose instead of the style's (all
// with Latin, Latin Extended and Cyrillic, in graditelj/slova)
type gFont struct {
	ID, Name, Head, Body string
	HeadWeight           int
	Tracking             string
}

var gFonts = []gFont{
	{"lora-manrope", "Lora + Manrope", "Lora", "Manrope", 560, "-0.01em"},
	{"playfair-manrope", "Playfair Display + Manrope", "Playfair Display", "Manrope", 620, "0"},
	{"garamond-nunito", "EB Garamond + Nunito", "EB Garamond", "Nunito", 560, "0"},
	{"playfair-nunito", "Playfair Display + Nunito", "Playfair Display", "Nunito", 620, "0"},
	{"montserrat-lora", "Montserrat + Lora", "Montserrat", "Lora", 700, "-0.02em"},
	{"manrope", "Manrope", "Manrope", "Manrope", 800, "-0.03em"},
	{"montserrat", "Montserrat", "Montserrat", "Montserrat", 700, "-0.02em"},
	{"nunito", "Nunito", "Nunito", "Nunito", 800, "-0.01em"},
	{"unbounded-manrope", "Unbounded + Manrope", "Unbounded", "Manrope", 640, "-0.02em"},
}

var gSerif = map[string]bool{"Lora": true, "Playfair Display": true, "EB Garamond": true}

func gFontByID(id string) *gFont {
	for i := range gFonts {
		if gFonts[i].ID == id {
			return &gFonts[i]
		}
	}
	return nil
}

// style: the site's style with the typefaces the owner chose
func (s GSite) style() gStyle {
	st := gStyleByID(s.Style)
	if f := gFontByID(s.Font); f != nil {
		st.Head, st.Body, st.HeadWeight, st.Tracking = f.Head, f.Body, f.HeadWeight, f.Tracking
	}
	return st
}

func gStyleByID(id string) gStyle {
	for _, s := range gStyles {
		if s.ID == id {
			return s
		}
	}
	return gStyles[0]
}

// newGSite: a site of this kind with its example text.
func newGSite(kind string) GSite {
	k := gKindByID(kind)
	if k == nil {
		k = gKindByID("prazno")
	}
	s := GSite{Kind: k.ID, Style: k.Style, Name: "Ime tvoje firme", Hours: [7]string{"09:00-20:00", "09:00-20:00", "09:00-20:00", "09:00-20:00", "09:00-20:00", "09:00-15:00", ""}}
	for _, x := range k.Sections {
		f := map[string]string{}
		for a, b := range x.F {
			f[a] = b
		}
		if x.Type == "usluge" && k.Collection != "" {
			f["kolekcija"] = k.Collection
		}
		s.Sections = append(s.Sections, GSection{ID: x.ID, Type: x.Type, On: true, Variant: x.Variant, F: f})
	}
	return s
}

// ---------------------------------------------------------------- Latin → Cyrillic

var latCyr = map[string]string{
	"a": "а", "b": "б", "c": "ц", "č": "ч", "ć": "ћ", "d": "д", "đ": "ђ", "e": "е", "f": "ф", "g": "г", "h": "х", "i": "и",
	"j": "ј", "k": "к", "l": "л", "m": "м", "n": "н", "o": "о", "p": "п", "r": "р", "s": "с", "š": "ш", "t": "т", "u": "у",
	"v": "в", "z": "з", "ž": "ж", "lj": "љ", "nj": "њ", "dž": "џ",
}

// words where "nj" or "dž" are two letters (a prefix, a foreign word)
var latCyrKeep = []string{"injekc", "konjunk", "konjug", "tanjug", "vanjezič", "nadživ", "nadžnje", "odžali", "podžanr", "podžupan", "predživot"}

// toCyr: Serbian Latin text in Cyrillic. Words with letters Serbian does not
// have (q, w, x, y), addresses (@, www, http) and words in capitals with digits
// (names of things like Wi-Fi, A1) stay as they are.
func toCyr(s string) string {
	var out strings.Builder
	words := splitKeep(s)
	for _, w := range words {
		out.WriteString(cyrWord(w))
	}
	return out.String()
}

// splitKeep: words and what is between them, in order (joined they give s).
func splitKeep(s string) []string {
	var parts []string
	cur := strings.Builder{}
	inWord := false
	for _, r := range s {
		isW := unicode.IsLetter(r) || unicode.IsDigit(r) || r == '@' || r == '.' || r == '/' || r == ':' || r == '-' || r == '_'
		if isW != inWord && cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		}
		inWord = isW
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

func cyrWord(w string) string {
	lw := strings.ToLower(w)
	if strings.ContainsAny(lw, "qwxy@") || strings.Contains(lw, "http") || strings.HasPrefix(lw, "www") {
		return w
	}
	// a piece like "a1" or "2x" has no Cyrillic; one with only digits and signs stays as it is
	hasLetter := false
	for _, r := range lw {
		if unicode.IsLetter(r) {
			hasLetter = true
			if r > unicode.MaxASCII && !strings.ContainsRune("čćđšž", r) {
				return w // already Cyrillic or another script
			}
		}
	}
	if !hasLetter {
		return w
	}
	keep := false
	for _, k := range latCyrKeep {
		if strings.Contains(lw, k) {
			keep = true
		}
	}
	rs := []rune(w)
	var b strings.Builder
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		lr := unicode.ToLower(r)
		up := unicode.IsUpper(r)
		if i+1 < len(rs) && !keep {
			two := string([]rune{lr, unicode.ToLower(rs[i+1])})
			if c, ok := latCyr[two]; ok && (two == "lj" || two == "nj" || two == "dž") {
				if up {
					c = strings.ToUpper(c)
				}
				b.WriteString(c)
				i++
				continue
			}
		}
		if c, ok := latCyr[string(lr)]; ok {
			if up {
				c = strings.ToUpper(c)
			}
			b.WriteString(c)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
