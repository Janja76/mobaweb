package main

import (
	"embed"
	"net/http"
)

// The panel uses the same typefaces as the website; they ship inside the program.
//
//go:embed fonts/*.woff2
var fontFS embed.FS

func serveFonts(mux *http.ServeMux) {
	h := http.FileServer(http.FS(fontFS))
	mux.HandleFunc("/fonts/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		h.ServeHTTP(w, r)
	})
}

// panelI18N: the English version of the panel. The page is written in Serbian;
// when English is chosen this script rewrites what is shown — whole strings (EX),
// sentences with numbers and names in them (RX) and phrases inside longer texts (FR).
// Text typed by the owner or sent by visitors (tables, messages, the log, code
// samples) is left alone.
const panelI18N = `
const LANG=(()=>{try{return localStorage.getItem('moba_lang')}catch(e){return null}})()||'__LANG__';
document.documentElement.lang=LANG;
const EX={
'Početna':'Home','Sajt':'Site','Adresa i pristup':'Address and access','Ovaj računar':'This computer','Pomoć':'Help','Podrška':'Support','Podaci':'Data','Poruke i mejl':'Messages and email','Poruke':'Messages','Forme':'Forms','Rezervacije':'Bookings','Rezervacije termina':'Booking calendar','Mejl nalog i obaveštenja':'Email account and notifications','Forma napisana ručno':'A hand-written form','Ako formu pišeš sam u HTML-u (ili je već imaš na sajtu), dovoljno je da šalje na':'If you write the form yourself in HTML (or already have it on the site), it only has to send to','Tvoj mejl nalog za obaveštenja o novim porukama, potvrde i podsetnike za termine i mejlove kupcima o porudžbinama.':'Your email account for notices about new messages, booking confirmations and reminders, and emails to customers about orders.','Pomoć i podrška':'Help and support',
'Tvoj sajt':'Your site','Ime sajta':'Site name','Kapija':'Gateway','Komšije':'Neighbours','Dnevnik':'Log','Događaji':'Events','Rezervna kopija':'Backup',
'Izaberi…':'Browse…','Objavi':'Publish','Zauzmi':'Claim','Poveži':'Connect','Sačuvaj':'Save','Odustani':'Cancel','Zatvori':'Close','Kopiraj':'Copy','Uvezi':'Import','Vrati':'Restore','Obriši':'Delete','U redu':'OK','Potvrdi':'Confirm',
'Ukloni sajt sa mreže':'Take the site off the network','Ukloni sajt':'Take the site down',
'Briše kopije na kapiji i kod komšija. Fajlovi na tvom računaru ostaju.':'Deletes the copies on the gateway and on neighbours. The files on your computer stay.',
'Izaberi čitljivo ime umesto ID-ja. Ko prvi zauzme, njegovo je.':'Choose a readable name instead of the ID. Names go to whoever claims them first.',
'Putanja do foldera sa sajtom, npr. C:\\Sajtovi\\latica':'Path to the site folder, e.g. C:\\Sites\\my-shop','npr. latica':'e.g. my-shop',
'Dostupno u kućnoj mreži (telefon i drugi računari na istom WiFi-ju)':'Available in the home network (phone and other computers on the same WiFi)',
'Adresa računara:':'Computer address:','Napredno: druga kapija':'Advanced: another gateway','Vrati podrazumevanu kapiju':'Back to the default gateway',
'Ovo menjaj samo ako znaš šta radiš. Ime sajta važi na kapiji na kojoj je zauzeto.':'Change this only if you know what you are doing. A site name is valid on the gateway where it was claimed.',
'https://domen.rs ili http://192.168.1.10:8080':'https://domain.com or http://192.168.1.10:8080',
'Čuvaj kopije tuđih sajtova':'Keep copies of other people\'s sites','Prostor (MB)':'Space (MB)','sajtova čuvaš za druge':'sites you keep for others',
'Preuzmi rezervnu kopiju':'Download backup','Stanje sajta':'Site status','Moba na mreži: koliko je vremena tvoja Moba bila povezana sa kapijom u poslednjih 30 dana. Kad nije, sajt i dalje prikazuju komšije koje čuvaju kopiju ili kapija iz svoje kopije. Trake su dani: tamnoplava je ceo dan na mreži, svetla deo dana.':'Moba online: how much of the last 30 days your Moba was connected to the gateway. When it is not, the site is still shown by neighbours keeping a copy, or by the gateway from its own copy. The bars are days: dark blue is a whole day online, light part of a day.','Vrati sajt sa drugog računara':'Restore a site from another computer','Prelaziš na novi računar ili je stari propao? Sajt, ime, poruke i podešavanja vraćaš fajlom rezervne kopije ili ključem za oporavak, ako ga imaš odštampanog. Nalog na mobaweb.net se vraća sa sajtom, bez nove prijave.':'Moving to a new computer, or the old one failed? Bring back the site, its name, messages and settings with a backup file or with the recovery key, if you have it printed. The account on mobaweb.net comes back with the site, without a new login.','Imaš fajl rezervne kopije (.moba)':'You have a backup file (.moba)','Vrati iz fajla':'Restore from the file','Nemaš fajl? Vrati sa kapije ključem za oporavak':'No file? Restore from the gateway with the recovery key','Ključ u tri dela (D1, D2, D3): upiši bilo koja dva. Deo 3 je na mobaweb.net/nalog, posle prijave na nalog.':'A key in three parts (D1, D2, D3): enter any two. Part 3 is on mobaweb.net/nalog, after signing in to the account.','Vrati sa kapije':'Restore from the gateway','Ključ za oporavak':'Recovery key','Upiši ključ sa odštampanog lista (crtice i mala slova nisu bitni). Moba preuzima šifrovanu kopiju sa kapije, otvara je ključem i ponovo se pokreće; objavljeni sajt stiže sa kapije posle toga.':'Enter the key from the printed sheet (dashes and small letters do not matter). Moba fetches the encrypted copy from the gateway, opens it with the key and restarts; the published site comes from the gateway after that.','Vrati iz rezervne kopije':'Restore from backup','Lozinka kopije':'Backup password','Lozinka za kopiju (bar 8 znakova)':'Backup password (at least 8 characters)','Ponovi lozinku':'Repeat the password',
'Trenutni podaci na ovom računaru se ne brišu: ostaju sačuvani u folderu „node-pre-restore-…“. Moba se posle vraćanja sama ponovo pokreće.':'The current data on this computer is not deleted: it stays in the folder “node-pre-restore-…”. Moba restarts by itself after the restore.',
'Još nemaš rezervnu kopiju. Ako ovaj računar otkaže, gubiš ime sajta i podatke.':'You have no backup yet. If this computer fails, you lose the site name and the data.',
'Podaci (baza)':'Data (database)','Predlozi sa sajta':'Suggestions from your site','Pregledaj sajt ponovo':'Scan the site again','Nova kolekcija':'New collection','+ Nova kolekcija':'+ New collection',
'Iz šablona':'From a template','Uvoz':'Import','Ručno (napredno)':'By hand (advanced)','Ime kolekcije':'Collection name','Ime, npr. proizvodi':'Name, e.g. products',
'Polja, odvojena zarezom: naziv, cena, opis, slika':'Fields, separated by commas: name, price, description, picture','Polja…':'Fields…','Sačuvaj kolekciju':'Save collection',
'Javno: uređuješ ti, svi vide':'Public: you edit, everyone sees','Privatno: posetioci dodaju, vidiš samo ti':'Private: visitors add, only you see','Uz odobrenje: posetioci dodaju, objavljuje se kad odobriš':'Moderated: visitors add, published when you approve','Uz odobrenje':'Moderated',
'Uvoz iz fajla (Excel, CSV, JSON)':'Import from a file (Excel, CSV, JSON)','Obriši postojeće stavke pre uvoza':'Delete the existing items before importing',
'Excel (.xlsx, prvi list), CSV (Excel „Sačuvaj kao CSV“, Supabase, WooCommerce) ili JSON. Prvi red su nazivi kolona.':'Excel (.xlsx, first sheet), CSV (Excel “Save as CSV”, Supabase, WooCommerce) or JSON. The first row holds the column names.',
'Dodaj stavku':'Add item','HTML za sajt':'HTML for the site','Izvoz CSV':'Export CSV','Izvoz u Excel (CSV)':'Export to Excel (CSV)','Obriši kolekciju':'Delete collection','Odustani od izmene':'Cancel the edit','Sačuvaj izmenu':'Save the change',
'Nalepi ovaj blok na stranu gde želiš podatke, pa ga oblikuj po želji. Moba ga posle sama prepozna.':'Paste this block into the page where you want the data, then style it as you like. Moba recognises it afterwards.',
'Kako da koristim podatke na sajtu?':'How do I use the data on my site?','Kako da dodam formu na sajt?':'How do I add a form to my site?',
'Poruke sa sajta':'Messages from the site','Označi sve kao pročitano':'Mark all as read','Obaveštenje mejlom':'Email notification','Pošalji mi mejl kad stigne nova poruka':'Email me when a new message arrives',
'SMTP server, npr. smtp.gmail.com':'SMTP server, e.g. smtp.gmail.com','Korisnik (tvoj mejl)':'User (your email)','Lozinka aplikacije':'App password','Šalji na adresu':'Send to address','Pošalji probni mejl':'Send a test email',
'Za Gmail: smtp.gmail.com, port 587, a umesto obične lozinke napravi „App password“ u Google nalogu. Lozinka se čuva samo na ovom računaru.':'For Gmail: smtp.gmail.com, port 587, and create an “App password” in your Google account instead of your normal password. The password is kept only on this computer.',
'Lozinka je sačuvana (ostavi prazno)':'The password is saved (leave empty)',
'Još nisi objavio sajt.':'You have not published a site yet.','Sajt je uklonjen sa mreže.':'The site has been taken off the network.','Sajt je uklonjen sa mreže. Objavi ga ponovo kad želiš da se vrati.':'The site has been taken off the network. Publish it again whenever you want it back.',
'Adresa će se pojaviti kad se poveže sa kapijom':'The address appears once connected to the gateway','Moba ne odgovara':'Moba is not responding',
'Moba ne odgovara. Proveri crni prozor (da li je zatvoren ili ispisuje grešku).':'Moba is not responding. Check whether the program is still running.',
'Pakujem i potpisujem…':'Packing and signing…','Izaberi folder u prozoru koji se otvorio…':'Choose the folder in the window that has opened…','Čuvam…':'Saving…','Sačuvano.':'Saved.','Prebacujem…':'Switching…','Uvozim…':'Importing…','Čitam fajl…':'Reading the file…','Kopirano ✓':'Copied ✓',
'Povezujem se na novu kapiju…':'Connecting to the new gateway…','Vraćam podrazumevanu kapiju…':'Going back to the default gateway…','Kapija je sada vidljiva samo na ovom računaru.':'The gateway is now visible only on this computer.',
'Pravim i šifrujem kopiju…':'Creating and encrypting the backup…','Proveravam kopiju…':'Checking the backup…','Šaljem probni mejl…':'Sending a test email…','Probni mejl je poslat. Proveri sanduče.':'The test email has been sent. Check your inbox.',
'Još nema poruka.':'No messages yet.','Još nema stavki.':'No items yet.','Izmena sačuvana, objavljujem…':'Change saved, publishing…','Stavka dodata, objavljujem…':'Item added, publishing…','Fajl je veći od 8 MB.':'The file is larger than 8 MB.',
'Prvo izaberi folder sajta na početnoj strani.':'First choose the site folder on the Home tab.','Moba je pročitala tvoj sajt, a fajlovi su ostali netaknuti.':'Moba has read your site; your files were not touched.',
'Na sajtu nema formi ni koda koji koristi podatke. Kolekciju napravi iz šablona ili uvozom, pa uzmi gotov HTML.':'The site has no forms and no code that uses data. Create a collection from a template or by import, then take the ready-made HTML.',
'Posle pravljenja dobijaš gotov HTML koji nalepiš na sajt.':'After creating it you get ready-made HTML to paste into your site.','Poveži kao poruke':'Connect as messages','Poveži kao kolekciju':'Connect as a collection','✓ Kolekcija postoji':'✓ The collection exists','— preskoči —':'— skip —',
'Poruke: stižu u tab Poruke (kontakt, pitanja). Kolekcija: privatna tabela sa CSV izvozom (porudžbine, rezervacije). Tvoj HTML se ne menja, a Moba preusmeri formu tek u objavljenoj kopiji.':'Messages: they arrive in the Messages tab (contact, questions). Collection: a private table with CSV export (orders, bookings). Your HTML is not changed; Moba redirects the form only in the published copy.',
'Obrisati ovu stavku?':'Delete this item?','Napravi svejedno':'Create anyway','Nastavi':'Continue','Zameni stavke':'Replace items','Vrati iz kopije':'Restore from backup',
'Vratiti sajt iz ove kopije? Trenutni podaci ostaju sačuvani sa strane, a Moba se ponovo pokreće.':'Restore the site from this backup? The current data is kept aside and Moba restarts.',
'Nalog čeka odobrenje operatera kapije. Do tada sajt nije objavljen.':'The account is waiting for the gateway operator\'s approval. Until then the site is not published.',
'Period korišćenja je istekao i sajt je ugašen. Javi se operateru da ga produži.':'The usage period has expired and the site is switched off. Contact the operator to extend it.',
'Ova verzija Mobe je zastarela. ':'This version of Moba is out of date. ','Porudžbine':'Orders','Proizvodi':'Products','Galerija':'Gallery','Cenovnik':'Price list','Recenzije':'Reviews',
'Ukloniti sajt sa mreže?\n\nSajt više neće moći da se otvori, a kopije na kapiji i kod komšija se brišu. Fajlovi, podaci i ime ostaju kod tebe, i sajt možeš ponovo da objaviš kad god želiš.':'Take the site off the network?\n\nThe site will no longer open, and the copies on the gateway and on neighbours are deleted. Your files, data and name stay with you, and you can publish the site again whenever you like.',
'Javni podaci se objavljuju zajedno sa sajtom i rade i kad si offline, jer ih tada služe komšije. Svaka izmena se objavi sama za par sekundi. Privatne kolekcije se nikad ne objavljuju.':'Public data is published together with the site and works when you are offline too, because neighbours serve it then. Every change is published by itself within seconds. Private collections are never published.',
'ime je već zauzeto':'that name is already taken','to ime je rezervisano':'that name is reserved','kapija nije dostupna':'the gateway is not reachable','upiši putanju do foldera sa sajtom':'enter the path to the site folder',
'lozinka mora imati bar 8 znakova':'the password must have at least 8 characters','pogrešna lozinka ili oštećen fajl':'wrong password or damaged file','ovo nije Moba rezervna kopija':'this is not a Moba backup','fajl je prazan':'the file is empty','fajl je oštećen':'the file is damaged',
'ime: 3–32 znaka, samo mala slova a–z, cifre i crtica (ne na početku i kraju)':'name: 3–32 characters, only lowercase a–z, digits and hyphens (not at the start or end)','ime ne sme da liči na ID sajta':'the name must not look like a site ID',
'ime kolekcije: mala slova, cifre, - i _ (npr. proizvodi)':'collection name: lowercase letters, digits, - and _ (e.g. products)','nema te kolekcije':'no such collection','previše kolekcija':'too many collections','kolekcija je puna':'the collection is full',
'SMTP server ne odgovara':'the SMTP server is not responding','adresa primaoca nije ispravna':'the recipient address is not valid','upiši SMTP server i adresu primaoca':'enter the SMTP server and the recipient address',
'u folderu nema index.html':'the folder has no index.html','prozor za izbor foldera je već otvoren':'the folder window is already open','stari .xls format nije podržan: u Excelu sačuvaj kao .xlsx ili .csv':'the old .xls format is not supported: in Excel save as .xlsx or .csv',
'nalog čeka odobrenje operatera kapije.':'the account is waiting for the gateway operator\'s approval.','period korišćenja je istekao i sajt je ugašen. Javi se operateru da ga produži.':'the usage period has expired and the site is switched off. Contact the operator to extend it.',
'sa ove adrese je već otvoreno više probnih naloga. Javi se operateru kapije.':'several trial accounts have already been opened from this address. Contact the gateway operator.',
'sajt je uklonjen sa mreže. Objavi ga ponovo ako želiš da se vrati.':'the site has been taken off the network. Publish it again if you want it back.',
'ova kapija još ne podržava uklanjanje sajta (potrebna je novija verzija kapije)':'this gateway does not support taking a site down yet (a newer gateway version is needed)',
'Forme na sajtu':'Forms on the site',
'Najmanje kopija na mreži':'At least this many copies online',
'bez cilja':'no goal',
'Dok sajt ima manje kopija od cilja, kapija ga nudi komšijama prvog, a komšija bez slobodnog mesta mu ustupa mesto kopije sajta koji ima više kopija nego što mu treba.':'While the site has fewer copies than the goal, the gateway offers it to neighbours first, and a neighbour with no free space gives it the place of a copy of a site that has more copies than it needs.',
'privatan sajt se ne kopira kod komšija':'a private site is not copied to neighbours',
'ova kapija još ne prima cilj za broj kopija (potrebna je novija verzija kapije)':'this gateway does not take a copy goal yet (it needs a newer version)',
'Zakaži uklanjanje':'Schedule removal',
'Smanji velike slike pri objavi (do 2000 px; originali u folderu ostaju, a iz fotografija se brišu i GPS podaci)':'Make large images smaller when publishing (up to 2000 px; the originals in the folder stay, and GPS data is removed from photos)',
'Link za ulaz bez lozinke, važi':'Entry link without the password, valid for',
'1 dan':'1 day',
'7 dana':'7 days',
'30 dana':'30 days',
'90 dana':'90 days',
'Napravi link':'Make link',
'Poništi sve linkove':'Revoke all links',
'link za ulaz postoji samo za privatan sajt':'entry links exist only for a private site',
'ova kapija još ne pravi linkove za ulaz (potrebna je novija verzija kapije)':'this gateway does not make entry links yet (it needs a newer version)',
'ova kapija još ne uklanja sajtove u zadato vreme (potrebna je novija verzija kapije)':'this gateway cannot take sites down at a set time yet (it needs a newer version)',
'sajt nije objavljen':'the site is not published',
'vreme uklanjanja mora biti bar minut od sada, a najviše godinu dana unapred':'the removal time must be at least a minute from now and at most a year ahead',
'Sopstveni domen':'Own domain','Ime sajta (poddomen)':'Site name (subdomain)','Izbor imena za sajt (poddomen)':'Choosing a site name (subdomain)','Kupi domen':'Buy a domain',
'Sajt na tvom domenu (npr. www.mojafirma.rs), sa sertifikatom za https koji se pravi sam. Domen se kupuje kod registra; ovde ga samo povezuješ.':'Your site on your own domain (e.g. www.mycompany.com), with an https certificate made automatically. You buy the domain from a registrar; here you only connect it.',
'Adresu na kapiji preusmeri na moj domen (posetioci i Google vide samo domen)':'Redirect the gateway address to my domain (visitors and Google see only the domain)',
'ova kapija još ne povezuje sopstvene domene (potrebna je novija verzija kapije)':'this gateway does not connect custom domains yet (it needs a newer version)',
'prvo objavi sajt':'publish the site first',
'to je adresa same kapije; upiši svoj domen':'that is the gateway\'s own address; enter your domain',
'nalog ovog sajta trenutno nije aktivan':'this site\'s account is not active right now',
'Zakaži objavu':'Schedule publication',
'Pristup sajtu':'Site access',
'Privatan sajt: posetioci upisuju lozinku':'Private site: visitors enter a password',
'Nova lozinka (bar 6 znakova)':'New password (at least 6 characters)',
'Sačuvaj i objavi':'Save and publish',
'Kapija pita za lozinku i pamti posetioca 30 dana. Lozinka ostaje samo kod tebe (na kapiju ide samo njen otisak), a privatan sajt se ne kopira kod komšija. Nova lozinka odjavljuje sve.':'The gateway asks for the password and remembers the visitor for 30 days. The password stays with you (only its fingerprint goes to the gateway), and a private site is not copied to neighbours. A new password logs everybody out.',
'ova kapija još ne zakazuje objave (potrebna je novija verzija kapije)':'this gateway does not schedule publications yet (it needs a newer version)',
'vreme objave mora biti bar minut od sada':'the publishing time must be at least a minute from now',
'već je objavljena novija verzija od tog vremena':'a version newer than that time is already published',
'upiši folder sa sajtom i objavi ga ponovo':'enter the site folder and publish again',
'u međuvremenu je objavljena novija verzija':'a newer version was published in the meantime',
'Link za pregled':'Preview link',
'ova kapija još ne pravi linkove za pregled (potrebna je novija verzija kapije)':'this gateway does not make preview links yet (it needs a newer version)',
'Statistika':'Statistics',
'Google i pretraga (SEO)':'Google and search (SEO)',
'Telefon':'Phone',
'Pregled':'Overview','Objava':'Publishing','Google i pretraga':'Google and search','Porudžbine':'Orders','Posao':'Business','Moba':'Moba','Ime sajta (adresa na kapiji)':'Site name (address on the gateway)','Folder sa sajtom':'Site folder',
'Posete u poslednjih 30 dana':'Visits in the last 30 days',
'Osveži':'Refresh',
'Broje se prikazane stranice, bez robota pretraživača. Kapija ne pamti adrese, kolačiće ni bilo šta o posetiocu; od stranice sa koje je neko došao pamti se samo domen.':'Shown pages are counted, without search engine robots. The gateway keeps no addresses, cookies or anything about a visitor; of the page someone came from, only the domain is kept.',
'Najčitanije stranice':'Most read pages',
'Odakle dolaze':'Where visitors come from',
'Stranice koje ne postoje':'Pages that do not exist',
'Posetioci su tražili ove adrese i dobili grešku 404. Najčešće je to pokvaren link na tvom ili na tuđem sajtu.':'Visitors asked for these addresses and got a 404 error. Usually it is a broken link on your site or on someone else\'s.',
'Kopije kod komšija':'Copies at neighbours',
'ova kapija još ne daje statistiku (potrebna je novija verzija kapije)':'this gateway does not give statistics yet (it needs a newer version)',
'Automatski objavi':'Publish automatically',
'isključeno':'off',
'5 sekundi posle izmene':'5 seconds after a change',
'15 sekundi posle izmene':'15 seconds after a change',
'1 minut posle izmene':'1 minute after a change',
'Proveri sajt':'Check site',
'Pregledaj pre objave':'Preview before publishing',
'Linkovi, slike i ključevi u fajlovima se proveravaju na ovom računaru; ništa se ne šalje.':'Links, images and keys in files are checked on this computer; nothing is sent.',
'Istorija objava':'Publishing history','Uporedi':'Compare','Izvezi u folder':'Export to a folder','Engleska verzija sajta (/en/)':'English version of the site (/en/)','Pored svakog teksta se pojavi polje za engleski; prazno polje ostaje na srpskom.':'An English field appears next to each text; an empty one stays in Serbian.','Napomena uz radno vreme, engleski':'A note on the opening hours, English','Sačuvaj':'Save','Pregled sajta':'Preview the site','Glavna':'Main','Druga':'Second','Predloži':'Suggest','Resetuj na podrazumevane boje':'Reset to the default colours','Pravilo 60-30-10: najveći deo stranice je svetla podloga, druga boja boji trake, podnožje i detalje, a glavna je samo na dugmadima, da se ona vide.':'The 60-30-10 rule: most of the page is the light background, the second colour tints the bands, the footer and the details, and the main one is only on the buttons, so they stand out.','+ Novi deo':'+ New part','Isti podaci idu i Google-u (Google i pretraga). Radno vreme biraš dugmetom „Izaberi dane i sate…“, a mesto na mapi „Pronađi adresu na mapi“: čuva se odmah.':'The same details go to Google (Google and search). Choose the opening hours with “Choose days and hours…” and the place with “Find the address on the map”: it is saved at once.','Napravi sajt':'Build a site','Napravi sajt bez pisanja koda':'Build a site without writing code','Izaberi čime se baviš. Moba napravi celu stranicu sa primerom teksta i cena; ti zatim menjaš tekst, fotografije i delove. Cene i ponudu menjaš u Podacima, a sajt se sam osveži. Svaka stranica ima i ćirilicu.':'Choose what you do. Moba makes the whole page with example text and prices; then you change the text, photos and parts. You change prices and the offer in the Data, and the site updates itself. Every page also has a Cyrillic version.','Gotov sajt izvezeš u folder i objaviš ga kao i svaki drugi (Objava → folder sa sajtom). Ako već imaš sajt u folderu, on ostaje gde jeste. Treba ti pomoć?':'You export the finished site to a folder and publish it like any other (Publish → site folder). If you already have a site in a folder, it stays where it is. Need help?','Obrati se podršci':'Ask our support','Izgled':'Look','Slova':'Typefaces','Obriši ovaj sajt':'Delete this site','Stil':'Style','Paleta':'Palette','Resetuj stil':'Reset the style','Boja':'Colour','Boja stila':'Style colour','Bez logoa':'No logo','Logo…':'Logo…','Delovi stranice':'Parts of the page','Klik na deo otvara njegov tekst. Strelice menjaju redosled, prekidač ga sakriva.':'Click a part to open its text. The arrows change the order, the switch hides it.','Dodaj deo':'Add a part','Kontakt, radno vreme i mapa':'Contact, opening hours and map','Isti podaci idu i Google-u (Google i pretraga). Radno vreme upiši ovako:':'The same details go to Google (Google and search). Write the opening hours like this:','Telefon ima Viber':'The phone has Viber','Instagram (korisničko ime)':'Instagram (user name)','Facebook (adresa stranice)':'Facebook (page address)','Napomena uz radno vreme (npr. praznicima ne radimo)':'A note on the opening hours (e.g. closed on holidays)','Računar':'Computer','Objavi sajt':'Publish the site','Nemaš sajt?':'No site yet?','Napravi ga sam uz našu pomoć, ili se obrati podršci.':'Build it yourself with our help, or ask our support.','Brzo podešavanje':'Quick setup','Tvoj mejl, npr. ime@gmail.com':'Your e-mail, e.g. name@gmail.com','Lozinka mejl naloga':'Mailbox password','Podesi':'Set up','Moba prepozna tvog provajdera, popuni server i port i kaže koja lozinka treba. Zatim upiši lozinku i pošalji probni mejl.':'Moba recognises your provider, fills in the server and port and tells you which password it needs. Then type the password and send a test mail.','Lozinka se čuva samo na ovom računaru.':'The password is kept only on this computer.','Prikaži razlike':'Show the differences',
'Poslednjih 20 objava čuva se na ovom računaru. Staru verziju možeš da pogledaš ili da je ponovo objaviš.':'The last 20 publications are kept on this computer. You can view an older version or publish it again.',
'ta verzija više nije sačuvana':'that version is no longer kept',
'nije izabran folder sa sajtom':'no site folder is chosen',
'adresa kapije mora biti oblika https://domen.rs ili http://192.168.1.10:8080':'the gateway address must look like https://domain.com or http://192.168.1.10:8080',
'adresa kapije mora početi sa http:// ili https://':'the gateway address must start with http:// or https://',
'fajl je prevelik ili neispravan':'the file is too large or not valid',
'fajl je prevelik ili neispravan (najviše 8 MB)':'the file is too large or not valid (at most 8 MB)',
'fajl nije ispravan .xlsx':'the file is not a valid .xlsx',
'fajl nije stigao':'the file did not arrive',
'folder je prazan':'the folder is empty',
'greška pri čitanju':'error while reading',
'identity.key je oštećen':'identity.key is damaged',
'ime sajta ne odgovara ključu':'the site name does not match the key',
'ime: mala slova, cifre, - i _ (npr. kontakt)':'name: lowercase letters, digits, - and _ (e.g. contact)',
'ključ u kopiji nije ispravan':'the key in the backup is not valid',
'kopija nema ispravne podatke':'the backup has no valid data',
'list tabele nije ispravan':'the sheet is not valid',
'loš zahtev':'bad request',
'manifest nije ispravan':'the manifest is not valid',
'neispravan javni ključ':'invalid public key',
'nema manifest.json':'manifest.json is missing',
'nepoznata forma':'unknown form',
'nepoznata vrsta kolekcije':'unknown kind of collection',
'nijedna kolona nije povezana sa poljem':'no column is linked to a field',
'ovaj sajt je uklonjen sa kapije':'this site has been removed from the gateway',
'oštećen paket':'damaged package',
'paket je prevelik':'the package is too large',
'paket nije gzip':'the package is not gzip',
'posetioci ne mogu da pišu u ovu kolekciju':'visitors cannot write to this collection',
'potpis nije ispravan':'the signature is not valid',
'previše fajlova':'too many files',
'previše polja':'too many fields',
'sadržaj kopije je oštećen':'the content of the backup is damaged',
'sajt je prevelik':'the site is too large',
'stavka ne postoji':'the item does not exist',
'stavka nema nijedno popunjeno polje':'the item has no filled-in field',
'tabela je prevelika':'the table is too large',
'već postoji novija ili ista verzija':'a newer or the same version already exists',
'zabranjeno':'forbidden',
'zabranjeno (osveži stranicu panela)':'forbidden (reload the panel page)',
'zahtev je istekao, proveri sat na računaru':'the request has expired, check the clock on your computer',
'zahtev je zastareo (proveri sat na računaru)':'the request is too old (check the clock on your computer)',
'ime već koristi drugi sajt':'another site already uses that name',
'✓ Povezano':'✓ Connected',
'Grad za mapu mreže (nije obavezno)':'City for the network map (optional)','— ne prikazuj na mapi —':'— do not show on the map —','Po lokaciji':'Use my location','Na mapi se vidi samo grad, bez imena i adrese.':'The map shows only the city, with no name or address.','Sačuvano. Tvoj grad je na mapi mreže.':'Saved. Your city is on the network map.','Sačuvano. Nisi na mapi.':'Saved. You are not on the map.','Tražim lokaciju…':'Looking up your location…','Lokacija nije dostupna. Izaberi grad sa spiska.':'Location is not available. Choose a city from the list.','Nema grada sa spiska u tvojoj blizini. Izaberi najbliži ručno.':'No city on the list is near you. Choose the nearest one by hand.','Lokacija nije dozvoljena ili nije dostupna. Izaberi grad sa spiska.':'Location was not allowed or is not available. Choose a city from the list.','Podaci koje sajt koristi':'Data the site uses','Napravi kolekciju':'Create collection','javno':'public','privatno':'private','uz odobrenje':'moderated',
'Kopija sadrži ključ tvog sajta (vlasništvo nad imenom), podatke, poruke, podešavanja i poslednju objavljenu verziju. Bez ključa niko, pa ni ti, ne može ponovo da objavi sajt pod ovim imenom. Čuvaj kopiju i lozinku van ovog računara, jer se zaboravljena lozinka ne može vratiti.':'The backup holds your site key (ownership of the name), data, messages, settings and the last published version. Without the key nobody, not even you, can publish the site under this name again. Keep the backup and its password away from this computer, because a forgotten password cannot be recovered.'
};
const RX=[
[/^identitet (\S+) · v(.+)$/,'identity $1 · v$2'],
[/^Objavljeno (.+?) · (\d+) fajlova · (\d+) KB$/,'Published $1 · $2 files · $3 KB'],[/^Objavljeno: (\d+) fajlova\.$/,'Published: $1 files.'],
[/^Probni period: još (\d+) dana? \(do ([^)]+)\), za sajt do (\d+) MB\.(?: Za nastavak se javi operateru\.)?(.*)$/,'Trial: $1 day(s) left (until $2), for a site up to $3 MB.$4'],
[/^Nalog važi do (.+?)\.(?: Još (\d+) dana?\.)?(.*)$/,(m,a,b,c)=>'The account is valid until '+a+'.'+(b?' '+b+' day(s) left.':'')+c],
[/^Prvom objavom počinje probni period od (\d+) dana, za sajt do (\d+) MB\.$/,'Your first publication starts a trial of $1 days, for a site up to $2 MB.'],
[/^Besplatno do (.+), za sajt do (\d+) MB\.$/,'Free until $1, for a site up to $2 MB.'],[/^Objava je besplatna do (.+), za sajt do (\d+) MB\.$/,'Publishing is free until $1, for a site up to $2 MB.'],[/^Posle potvrde mejla, objava je besplatna do (.+), za sajt do (\d+) MB\.$/,'After the e-mail is confirmed, publishing is free until $1, for a site up to $2 MB.'],
[/^✓ Poslednja kopija: (.+)$/,'✓ Last backup: $1'],[/^Dostupna je Moba (.+)\. $/,'Moba $1 is available. '],[/^Na telefonu otvori (.+)$/,'On your phone open $1'],
[/^Povezano · (.+)$/,'Connected · $1'],[/^Nije povezano · (.+)$/,'Not connected · $1'],[/^Kapija nije prihvatila objavu: (.+)$/,'The gateway did not accept the publication: $1'],
[/^Pronađeno (\d+) redova\. Izaberi u koje polje ide svaka kolona:$/,'Found $1 rows. Choose the field for each column:'],[/^Uvezi (\d+) stavki$/,'Import $1 items'],[/^Uvezeno (\d+) stavki\. Objavljujem…$/,'Imported $1 items. Publishing…'],
[/^Ime „(.+)“ je slobodno$/,'The name “$1” is free'],[/^✓ „(.+)“ je slobodno$/,'✓ “$1” is free'],[/^✓ „(.+)“ je tvoje trenutno ime$/,'✓ “$1” is your current name'],[/^Obrisati kolekciju „(.+)“ sa svim stavkama\?$/,'Delete the collection “$1” with all its items?'],
[/^Obrisati sve postojeće stavke u „(.+)“ i zameniti ih fajlom\?$/,'Delete all existing items in “$1” and replace them with the file?'],
[/^Kolekcija „(.+)“ se ne koristi nigde na sajtu, pa je posetioci neće videti\. Napraviti je svejedno\?$/,'The collection “$1” is not used anywhere on the site, so visitors will not see it. Create it anyway?'],
[/^Kolekcija „(.+)“ se ne koristi na sajtu\. Posle uvoza uzmi „HTML za sajt“ da bi se videla\. Nastavi\?$/,'The collection “$1” is not used on the site. After importing, take “HTML for the site” to make it visible. Continue?'],
[/^Kolekcija „(.+)“ već postoji\. Ime nove kolekcije:$/,'The collection “$1” already exists. Name of the new collection:'],
[/^Kopija (.+) je vraćena\. Moba se ponovo pokreće…$/,'Backup $1 has been restored. Moba is restarting…'],
[/^sajt ima ([\d.,]+) MB, a tvoj nalog dozvoljava do (\d+) MB\.(.*)$/,'the site is $1 MB and your account allows up to $2 MB.$3'],[/^kapija: (.+)$/,'gateway: $1'],
[/^sa ove adrese \(([^)]+)\) je već otvoreno (\d+) probnih naloga u poslednjih 30 dana\. Javi se operateru kapije\.(.*)$/,'$2 trial accounts have already been opened from this address ($1) in the last 30 days. Contact the gateway operator.$3'],
[/^CSV nije ispravan: (.+)$/,'CSV is not valid: $1'],[/^kapija nije dostupna: (.+)$/,'the gateway is not reachable: $1'],[/^folder ne postoji: (.+)$/,'the folder does not exist: $1'],[/^sačuvana verzija je oštećena \(nedostaje fajl (.+)\)$/,'the saved version is damaged (file $1 is missing)'],[/^JSON nije ispravan: (.+)$/,'JSON is not valid: $1'],[/^JSON mora biti niz objekata.*$/,'JSON must be an array of objects, e.g. [{"name":"…"}]'],
[/^kolekcija bi imala više od (\d+) stavki$/,'the collection would have more than $1 items'],[/^previše redova \(najviše (\d+)\)$/,'too many rows (at most $1)'],
[/^polje „(.+)“ je predugačko$/,'the field “$1” is too long'],[/^neispravno ime polja „(.+)“$/,'invalid field name “$1”'],[/^polje „(.+)“: koristi slova, cifre, razmak, - i _ \(do 40 znakova\)$/,'field “$1”: use letters, digits, space, - and _ (up to 40 characters)'],
[/^sajt je veći od (\d+) MB$/,'the site is larger than $1 MB'],[/^kapija je odgovorila (.+)$/,'the gateway answered $1'],[/^kapija nije dostupna, pokušaj ponovo kad se veza vrati: (.+)$/,'the gateway is not reachable, try again when the connection is back: $1'],
[/^vraćanje kopije: (.+)$/,'restoring the backup: $1'],[/^u \.xlsx nedostaje (.+)$/,'$1 is missing in the .xlsx'],[/^nedostaje (.+)$/,'$1 is missing'],
[/^(\d+) poruka$/,'$1 messages'],[/^(\d+) stavki$/,'$1 items'],[/^— (javno|privatno|uz odobrenje) · (.*)$/,(m,a,b)=>'— '+({javno:'public',privatno:'private','uz odobrenje':'moderated'})[a]+' · '+trS(b,true)]
];
const FR=[['Javni podaci se objavljuju zajedno sa sajtom i rade i kad si offline, jer ih tada služe komšije. Svaka izmena se objavi sama za par sekundi. Privatne kolekcije se nikad ne objavljuju. Posetioci šalju stavke šifrovano, kao poruke sa forme, a JavaScript može da šalje i JSON (','Public data is published together with the site and works when you are offline too, because neighbours serve it then. Every change is published by itself within seconds. Private collections are never published. Visitors send items encrypted, like form messages, and JavaScript can also send JSON ('],['. Sačuvaj je van ovog računara (USB, oblak, mejl sebi).','. Keep it away from this computer (USB, cloud, email to yourself).'],[', a onda se gasi ako ga operater ne produži.',', then it is switched off unless the operator extends it.'],['. Sajt radi još do ','. The site keeps working until '],
['Period korišćenja je istekao ','The usage period expired '],[' (nikad se ne objavljuje)',' (never published)'],[' (prikazuje se tek kad odobriš)',' (shown only after you approve)'],[' (adresa je već u HTML-u)',' (the address is already in the HTML)'],
[' · polja nisu pronađena u kodu',' · no fields found in the code'],[' · polja: ',' · fields: '],[' — polja: ',' — fields: '],[' · forma „',' · form “'],[' · forma ',' · form '],['✓ Povezana: šalje u ','✓ Connected: sends to '],['“ (tab Poruke)','” (Messages tab)'],
['Javno: uređuješ ti, a svi vide na adresi ','Public: you edit, everyone sees it at '],['Privatno: posetioci dodaju preko ','Private: visitors add through '],['Uz odobrenje: posetioci dodaju preko ','Moderated: visitors add through '],['+ novo polje: ','+ new field: '],['Pažnja: ','Note: '],['Kapija je odbija dok je ne ažuriraš. ','The gateway refuses it until you update. '],['kolekciju „','collection “'],['poruke „','messages “'],['Uvoz u „','Import into “'],
['hvata botove,','catches robots,'],['je opciona strana posle slanja. Sa redom','is an optional page shown after sending. With the line'],['poruka se šifruje već u pregledaču posetioca, pa je ni kapija ne vidi; bez njega kapija poruku vidi samo dok je prima, odmah je šifruje tvojim ključem i čuva šifrovanu dok ti ne budeš online. Forma sa fajlovima i stari pregledači šalju na drugi način, a poruka stiže isto.','the message is encrypted already in the visitor’s browser, so not even the gateway sees it; without it the gateway sees a message only while receiving it, encrypts it with your key at once and keeps it encrypted until you are online. A form with files and old browsers send it the other way, and the message arrives the same.'],['Formu koju šalješ iz svog JavaScript-a šifruješ ovako:','A form you send from your own JavaScript is encrypted like this:'],['(posle učitavanja','(after loading'],['„kontakt“ je ime forme (može ih biti više).','“contact” is the form name (there can be several).']];
const SKIP='pre,code,textarea,script,style,.log,.tbl td:not(.act):not(.muted),.m dd,.url,#repList';
function trS(s,deep){const k=s.trim();if(!k)return s;if(Object.prototype.hasOwnProperty.call(EX,k))return s.replace(k,EX[k]);
 for(const r of RX){if(r[0].test(k))return s.replace(k,k.replace(r[0],r[1]))}
 if(!deep)return s;let o=s;for(const f of FR)if(o.indexOf(f[0])>=0)o=o.split(f[0]).join(f[1]);return o}
function trNode(n){if(n.nodeType===3){const p=n.parentElement;if(!p)return;const skip=p.closest(SKIP);const v=trS(n.nodeValue,!skip);if(v!==n.nodeValue)n.nodeValue=v;return}
 if(n.nodeType!==1||/^(SCRIPT|STYLE|TEXTAREA|PRE|CODE)$/.test(n.tagName))return;
 for(const a of ['placeholder','title','aria-label']){const v=n.getAttribute&&n.getAttribute(a);if(v){const t=trS(v,true);if(t!==v)n.setAttribute(a,t)}}
 for(const c of Array.from(n.childNodes))trNode(c)}
function setLang(l){try{localStorage.setItem('moba_lang',l)}catch(e){}
 fetch('/api/settings',{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Panel':'1'},body:JSON.stringify({lang:l})}).catch(()=>{}).then(()=>location.reload())}
const LOGRX=[
[/^identitet: (\S+), kapija: (.+)$/,'identity: $1, gateway: $2'],[/^povezan sa kapijom, javna adresa: (.+)$/,'connected to the gateway, public address: $1'],
[/^objavljena nova verzija: (\d+) fajlova, (\d+) KB$/,'new version published: $1 files, $2 KB'],[/^kapija nije primila verziju: (.+)$/,'the gateway did not accept the version: $1'],
[/^tunel prekinut: (.+)$/,'connection to the gateway lost: $1'],[/^slanje sajta kapiji: (.+)$/,'sending the site to the gateway: $1'],[/^ime "(.+)": (.+)$/,'name "$1": $2'],
[/^ime je tvoje: (.+)$/,'the name is yours: $1'],[/^ime sajta na kapiji: (.+)$/,'site name on the gateway: $1'],[/^nova kapija: (.+)$/,'new gateway: $1'],
[/^nova poruka sa forme „(.+)“$/,'new message from the form “$1”'],[/^poruka (\S+) se ne može dešifrovati: (.+)$/,'message $1 cannot be decrypted: $2'],[/^poruka nije sačuvana: (.+)$/,'message not saved: $1'],
[/^stavka za „(.+)“ odbijena: (.+)$/,'item for “$1” refused: $2'],[/^nova stavka čeka odobrenje u „(.+)“$/,'new item waiting for approval in “$1”'],[/^nova stavka u „(.+)“$/,'new item in “$1”'],
[/^replikacija: (.+)$/,'replication: $1'],[/^dodat je domen (\S+) koji vodi na sajt$/,'added the domain $1, which leads to the site'],[/^domen (\S+) više ne vodi na sajt$/,'the domain $1 no longer leads to the site'],[/^sopstveni domen (\S+) ponovo radi$/,'the custom domain $1 works again'],[/^sopstveni domen: (.+)$/,'custom domain: $1'],[/^cilj: najmanje (\d+) kopij[ae] kod komšija$/,'goal: at least $1 copies at neighbours'],[/^cilj za broj kopija je isključen$/,'the copy goal is off'],[/^kopija sajta (\S+) ustupa mesto sajtu (\S+), kome nedostaju kopije$/,'the copy of site $1 makes room for site $2, which is short of copies'],[/^broj kopija može biti od (\d+) do (\d+)$/,'the number of copies can be from $1 to $2'],[/^sajt će biti uklonjen sa mreže: (.+)$/,'the site will go off the network: $1'],[/^zakazano uklanjanje sajta je otkazano$/,'the scheduled removal was cancelled'],[/^sajt je uklonjen sa mreže u zadato vreme; fajlovi i podaci na ovom računaru su ostali$/,'the site went off the network at the set time; files and data on this computer remain'],[/^napravljen link za ulaz u privatan sajt \(važi do (.+)\)$/,'entry link to the private site made (valid until $1)'],[/^svi linkovi za ulaz su poništeni$/,'all entry links were revoked'],[/^sopstveni domen je povezan: (.+)$/,'own domain connected: $1'],[/^sopstveni domen je odvezan$/,'own domain disconnected'],[/^domen (\S+) je već povezan sa drugim sajtom$/,'the domain $1 is already connected to another site'],[/^u DNS-u još nema TXT zapisa (\S+) = (\S+)$/,'the DNS has no TXT record $1 = $2 yet'],[/^domen (\S+) još ne pokazuje na kapiju .*$/,'the domain $1 does not point to the gateway yet (check the CNAME or A record; DNS changes can take up to an hour)'],[/^zakazana objava: (.+)$/,'scheduled publication: $1'],[/^zakazana objava je otkazana$/,'the scheduled publication was cancelled'],[/^zakazana objava je objavljena$/,'the scheduled publication was published'],[/^zakazana objava nije uspela: (.+)$/,'the scheduled publication failed: $1'],[/^sajt je privatan: posetioci traže lozinku$/,'the site is private: visitors need the password'],[/^sajt više nije privatan$/,'the site is no longer private'],[/^lozinka mora imati bar (\d+) znakova$/,'the password must have at least $1 characters'],[/^napravljen link za pregled: (.+)$/,'preview link made: $1'],[/^link za pregled je uklonjen$/,'the preview link was removed'],[/^šaljem kapiji samo izmenjene fajlove: (\d+) od (\d+) \((\d+) KB\)$/,'sending the gateway only the changed files: $1 of $2 ($3 KB)'],[/^automatska objava preskočena: provera je našla greške \((\d+)\)$/,'automatic publication skipped: the check found errors ($1)'],[/^automatska objava nije uspela: (.+)$/,'automatic publication failed: $1'],[/^automatski objavljeno posle izmene u folderu$/,'published automatically after a change in the folder'],[/^istorija verzija: (.+)$/,'version history: $1'],[/^vraćena starija verzija sajta \(od (.+)\)$/,'an older version of the site was restored (from $1)'],[/^čuvanje tuđih sajtova isključeno, kopije obrisane$/,'keeping other sites switched off, copies deleted'],
[/^sajt (\S+) više nije na ovoj kapiji, kopija obrisana$/,'site $1 is no longer on this gateway, copy deleted'],[/^sajt (\S+) je uklonjen sa mreže, kopija obrisana$/,'site $1 was taken off the network, copy deleted'],
[/^odbijena kopija (\S+): (.+)$/,'copy of $1 refused: $2'],[/^čuvam kopiju sajta (\S+) \(verzija (\d+)\)$/,'keeping a copy of site $1 (version $2)'],
[/^sajt je uklonjen sa mreže; fajlovi i podaci na ovom računaru su ostali$/,'the site was taken off the network; the files and data on this computer remain'],
[/^podaci su sačuvani; sajt je uklonjen sa mreže, pa će se videti kad ga ponovo objaviš$/,'data saved; the site is off the network, so it will show once you publish again'],
[/^podaci su sačuvani, ali sajt još nije objavljen: objavi sajt da bi se videli$/,'data saved, but the site is not published yet: publish the site to show it'],
[/^podaci nisu objavljeni: (.+)$/,'data not published: $1'],[/^uvezeno (\d+) stavki u „(.+)“$/,'imported $1 items into “$2”'],[/^mejl obaveštenje nije poslato: (.+)$/,'email notice not sent: $1'],
[/^napravljena rezervna kopija$/,'backup created'],[/^rezervna kopija je spremna \((.+)\), Moba se ponovo pokreće$/,'backup ready ($1), Moba is restarting'],[/^vraćeno iz rezervne kopije: (.+)$/,'restored from backup: $1']];
function trLog(line){if(LANG!=='en')return line;const m=line.match(/^(\d\d:\d\d:\d\d\s+)(.*)$/);if(!m)return line;let t=m[2];
 for(const r of LOGRX){if(r[0].test(t)){t=t.replace(r[0],r[1]);break}}const rest=t.replace(/: (.+)$/,(x,y)=>': '+trS(y,true));return m[1]+rest}
const HELP_EN={helpData:"<!-- show a public collection -->\n<div id=\"products\"></div>\n<script>\nfetch('_data/products').then(r => r.json()).then(items => {\n  const box = document.getElementById('products');\n  items.forEach(p => {\n    const d = document.createElement('div');\n    d.textContent = p.name + ' — ' + p.price;\n    box.appendChild(d);\n  });\n});\n<\\/script>\n\n<!-- a visitor adds to a private collection (e.g. orders) -->\n<form action=\"_data/orders\" method=\"post\">\n  <input name=\"name\"> <input name=\"phone\"> <input name=\"item\">\n  <input name=\"_gotcha\" style=\"display:none\" tabindex=\"-1\" autocomplete=\"off\">\n  <input type=\"hidden\" name=\"_next\" value=\"/thanks.html\">\n  <button>Order</button>\n</form>",helpForm:"<form action=\"_forms/contact\" method=\"post\">\n  <input name=\"name\" required>\n  <input name=\"email\" type=\"email\">\n  <textarea name=\"message\"></textarea>\n  <input name=\"_gotcha\" style=\"display:none\" tabindex=\"-1\" autocomplete=\"off\">\n  <input type=\"hidden\" name=\"_next\" value=\"/thanks.html\">\n  <button>Send</button>\n</form>"};
document.addEventListener('DOMContentLoaded',()=>{document.querySelectorAll('#lang button').forEach(b=>{b.classList.toggle('on',b.dataset.l===LANG);b.onclick=()=>setLang(b.dataset.l)});
 if(LANG!=='en')return;document.title='Moba';for(const k in HELP_EN){const e=document.getElementById(k);if(e)e.textContent=HELP_EN[k].replace('<\\/script>','</'+'script>')}trNode(document.body);
 new MutationObserver(ms=>{for(const m of ms){if(m.type==='characterData')trNode(m.target);else if(m.type==='attributes')trNode(m.target);else m.addedNodes.forEach(trNode)}})
  .observe(document.body,{childList:true,subtree:true,characterData:true,attributes:true,attributeFilter:['placeholder','title']})});
`
