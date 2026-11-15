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
'Početna':'Home','Podaci':'Data','Poruke i mejl':'Messages and email','Pomoć i podrška':'Help and support',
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
'Preuzmi rezervnu kopiju':'Download backup','Vrati iz rezervne kopije':'Restore from backup','Lozinka kopije':'Backup password','Lozinka za kopiju (bar 8 znakova)':'Backup password (at least 8 characters)','Ponovi lozinku':'Repeat the password',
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
'Forme na sajtu':'Forms on the site','Grad za mapu mreže (nije obavezno)':'City for the network map (optional)','— ne prikazuj na mapi —':'— do not show on the map —','Po lokaciji':'Use my location','Na mapi se vidi samo grad, bez imena i adrese.':'The map shows only the city, with no name or address.','Sačuvano. Tvoj grad je na mapi mreže.':'Saved. Your city is on the network map.','Sačuvano. Nisi na mapi.':'Saved. You are not on the map.','Tražim lokaciju…':'Looking up your location…','Lokacija nije dostupna. Izaberi grad sa spiska.':'Location is not available. Choose a city from the list.','Nema grada sa spiska u tvojoj blizini. Izaberi najbliži ručno.':'No city on the list is near you. Choose the nearest one by hand.','Lokacija nije dozvoljena ili nije dostupna. Izaberi grad sa spiska.':'Location was not allowed or is not available. Choose a city from the list.','Podaci koje sajt koristi':'Data the site uses','Napravi kolekciju':'Create collection','javno':'public','privatno':'private','uz odobrenje':'moderated',
'Kopija sadrži ključ tvog sajta (vlasništvo nad imenom), podatke, poruke, podešavanja i poslednju objavljenu verziju. Bez ključa niko, pa ni ti, ne može ponovo da objavi sajt pod ovim imenom. Čuvaj kopiju i lozinku van ovog računara, jer se zaboravljena lozinka ne može vratiti.':'The backup holds your site key (ownership of the name), data, messages, settings and the last published version. Without the key nobody, not even you, can publish the site under this name again. Keep the backup and its password away from this computer, because a forgotten password cannot be recovered.'
};
const RX=[
[/^identitet (\S+) · v(.+)$/,'identity $1 · v$2'],
[/^Objavljeno (.+?) · (\d+) fajlova · (\d+) KB$/,'Published $1 · $2 files · $3 KB'],[/^Objavljeno: (\d+) fajlova\.$/,'Published: $1 files.'],
[/^Probni period: još (\d+) dana? \(do ([^)]+)\), za sajt do (\d+) MB\.(?: Za nastavak se javi operateru\.)?(.*)$/,'Trial: $1 day(s) left (until $2), for a site up to $3 MB.$4'],
[/^Nalog važi do (.+?)\.(?: Još (\d+) dana?\.)?(.*)$/,(m,a,b,c)=>'The account is valid until '+a+'.'+(b?' '+b+' day(s) left.':'')+c],
[/^Prvom objavom počinje probni period od (\d+) dana, za sajt do (\d+) MB\.$/,'Your first publication starts a trial of $1 days, for a site up to $2 MB.'],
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
[/^(\d+) poruka$/,'$1 messages'],[/^(\d+) stavki$/,'$1 items'],[/^— (javno|privatno|uz odobrenje) · (.*)$/,(m,a,b)=>'— '+({javno:'public',privatno:'private','uz odobrenje':'moderated'})[a]+' · '+trS(b,true)]
];
const FR=[['Javni podaci se objavljuju zajedno sa sajtom i rade i kad si offline, jer ih tada služe komšije. Svaka izmena se objavi sama za par sekundi. Privatne kolekcije se nikad ne objavljuju. Posetioci šalju stavke šifrovano, kao poruke sa forme, a JavaScript može da šalje i JSON (','Public data is published together with the site and works when you are offline too, because neighbours serve it then. Every change is published by itself within seconds. Private collections are never published. Visitors send items encrypted, like form messages, and JavaScript can also send JSON ('],['. Sačuvaj je van ovog računara (USB, oblak, mejl sebi).','. Keep it away from this computer (USB, cloud, email to yourself).'],[', a onda se gasi ako ga operater ne produži.',', then it is switched off unless the operator extends it.'],['. Sajt radi još do ','. The site keeps working until '],
['Period korišćenja je istekao ','The usage period expired '],[' (nikad se ne objavljuje)',' (never published)'],[' (prikazuje se tek kad odobriš)',' (shown only after you approve)'],[' (adresa je već u HTML-u)',' (the address is already in the HTML)'],
[' · polja nisu pronađena u kodu',' · no fields found in the code'],[' · polja: ',' · fields: '],[' — polja: ',' — fields: '],[' · forma „',' · form “'],[' · forma ',' · form '],['✓ Povezana: šalje u ','✓ Connected: sends to '],['“ (tab Poruke)','” (Messages tab)'],
['Javno: uređuješ ti, a svi vide na adresi ','Public: you edit, everyone sees it at '],['Privatno: posetioci dodaju preko ','Private: visitors add through '],['Uz odobrenje: posetioci dodaju preko ','Moderated: visitors add through '],['+ novo polje: ','+ new field: '],['Pažnja: ','Note: '],['Kapija je odbija dok je ne ažuriraš. ','The gateway refuses it until you update. '],['kolekciju „','collection “'],['poruke „','messages “'],['Uvoz u „','Import into “'],
['hvata botove,','catches robots,'],['je opciona strana posle slanja. Poruke se šifruju tvojim ključem: kapija ne može da ih pročita, a čuva ih dok ti ne budeš online.','is an optional page shown after sending. Messages are encrypted with your key: the gateway cannot read them and holds them until you are online.'],['„kontakt“ je ime forme (može ih biti više).','“kontakt” is the form name (there can be several).']];
const SKIP='pre,code,textarea,script,style,.log,.tbl td:not(.act):not(.muted),.m dd,.url,#repList';
function trS(s,deep){const k=s.trim();if(!k)return s;if(Object.prototype.hasOwnProperty.call(EX,k))return s.replace(k,EX[k]);
 for(const r of RX){if(r[0].test(k))return s.replace(k,k.replace(r[0],r[1]))}
 if(!deep)return s;let o=s;for(const f of FR)if(o.indexOf(f[0])>=0)o=o.split(f[0]).join(f[1]);return o}
function trNode(n){if(n.nodeType===3){const p=n.parentElement;if(!p)return;const skip=p.closest(SKIP);const v=trS(n.nodeValue,!skip);if(v!==n.nodeValue)n.nodeValue=v;return}
 if(n.nodeType!==1||/^(SCRIPT|STYLE|TEXTAREA|PRE|CODE)$/.test(n.tagName))return;
 for(const a of ['placeholder','title','aria-label']){const v=n.getAttribute&&n.getAttribute(a);if(v){const t=trS(v,true);if(t!==v)n.setAttribute(a,t)}}
 for(const c of Array.from(n.childNodes))trNode(c)}
function setLang(l){try{localStorage.setItem('moba_lang',l)}catch(e){}location.reload()}
document.addEventListener('DOMContentLoaded',()=>{document.querySelectorAll('#lang button').forEach(b=>{b.classList.toggle('on',b.dataset.l===LANG);b.onclick=()=>setLang(b.dataset.l)});
 if(LANG!=='en')return;document.title='Moba';trNode(document.body);
 new MutationObserver(ms=>{for(const m of ms){if(m.type==='characterData')trNode(m.target);else if(m.type==='attributes')trNode(m.target);else m.addedNodes.forEach(trNode)}})
  .observe(document.body,{childList:true,subtree:true,characterData:true,attributes:true,attributeFilter:['placeholder','title']})});
`
