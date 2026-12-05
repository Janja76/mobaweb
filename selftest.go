package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// moba selftest: checks every function of the gateway and of Moba end to end,
// on the machine it runs on, without touching the real gateway. It starts a
// temporary gateway on 127.0.0.1 with its own empty data folder, plus
// temporary owner and neighbour computers, and goes through publishing,
// names, forms, data, copies at neighbours, integrity checks, statistics,
// history, administration, limits, removal and backups. Everything is deleted
// at the end (-keep leaves it for inspection).

type selfTest struct {
	root      string
	panelAddr string
	gwURL     string
	domain    string
	g         *Gateway
	owner     *Node
	neigh     *Node
	pass      int
	fail      int
	verbose   bool
	admin     *http.Client
	stopped   bool
	firstVer  int64
	quick     bool // -brzo: only the core functions (after an upgrade, on the server)
}

func cliSelfTest(args []string) {
	fs := flag.NewFlagSet("selftest", flag.ExitOnError)
	keep := fs.Bool("keep", false, "ne briši privremene fajlove (za pregled)")
	verbose := fs.Bool("v", false, "prikaži i dnevnik kapije i Mobe")
	quick := fs.Bool("brzo", false, "samo osnovne funkcije: objava, prikaz, istorija, forma, rezervacija, nalog (posle nadogradnje servera)")
	fs.Parse(args)
	os.Exit(runSelfTest(*keep, *verbose, *quick))
}

// quickSteps: what `selftest -brzo` checks after an upgrade, next to the live
// gateway: what a visitor and an owner do every day (by the start of the step name).
var quickSteps = []string{"kapija se pokreće", "Moba vlasnika se povezuje", "objava sajta", "sajt se prikazuje na svom",
	"nepostojeća stranica", "nepostojeći sajt", "nalog na sajtu kapije:", "forma: poruka", "istorija objava", "rezervacije: bez duplih"}

func runSelfTest(keep, verbose bool, quick ...bool) int {
	t := &selfTest{verbose: verbose, domain: "moba.test", quick: len(quick) > 0 && quick[0]}
	scheduleMinAhead, scheduleTick = 2, 300*time.Millisecond
	if !verbose {
		log.SetOutput(io.Discard)
	}
	root, err := os.MkdirTemp("", "moba-selftest-")
	if err != nil {
		fmt.Println("✗ privremeni folder:", err)
		return 1
	}
	t.root = root
	defer func() {
		if keep {
			fmt.Println("privremeni fajlovi:", root)
		} else {
			os.RemoveAll(root)
		}
	}()
	fmt.Printf("Moba %s — provera svih funkcija (privremena kapija, ne dira pravu)\n\n", version)
	start := time.Now()

	if !t.step("kapija se pokreće sa praznim folderom", t.startGateway) ||
		!t.step("Moba vlasnika se povezuje sa kapijom", t.startOwner) ||
		!t.step("objava sajta (potpisan paket)", t.publishFirst) {
		return t.summary(start)
	}
	t.step("sajt se prikazuje na svom poddomenu (i keš se uvek proverava)", t.serveSite)
	t.step("nepostojeća stranica daje 404 sa stranicom sajta", t.notFound)
	t.step("nepostojeći sajt daje stranicu kapije", t.noSuchSite)
	t.step("veliki fajl (preko 1 MB) stiže ceo i ispravan", t.bigFile)
	t.step("nalog na sajtu kapije: otvaranje iz Mobe, potvrda mejla, prijava, pregled, lozinke, odjava", t.userAccounts)
	t.step("nagli prekid (kill -9) usred upisa: potvrđene rezervacije i poruke ostaju, ništa nedovršeno", t.crashes)
	t.step("dva domena: kapija na svom domenu, sajtovi na drugom, stare Mobe rade i dalje", t.twoDomains)
	t.step("opterećenje: 10/50/100 posetilaca, memorija ne raste sa veličinom fajla, zagušen sajt ne koči druge, ograničene objave i rokovi", t.loadLimits)
	t.step("moba loadtest: proba opterećenja sajta preko mreže, sa izveštajem", t.loadCommand)
	t.step("izmenjen fajl na računaru vlasnika ne stiže do posetilaca", t.ownerTamper)
	t.step("ime sajta: zauzimanje i prikaz na imenu", t.claimName)
	t.step("rezervisana i zauzeta imena se odbijaju", t.badNames)
	t.step("forma: poruka stiže šifrovana do vlasnika", t.formMessage)
	t.step("forma: šifrovana već u pregledaču posetioca (_forma.js)", t.formSealedInBrowser)
	t.step("javna kolekcija se objavljuje (_data)", t.publicData)
	t.step("posetilac upisuje u privatnu kolekciju", t.visitorData)
	t.step("komšija preuzima kopiju sajta", t.neighbourCopy)
	t.step("vlasnik je van mreže: sajt daje komšija", t.servedByNeighbour)
	t.step("izmenjena kopija kod komšije se ne prikazuje", t.neighbourTamper)
	t.step("vlasnik je opet na mreži", t.ownerBack)
	t.step("vlasnikov računar ne odgovara: kapija posle najviše 5 s daje svoju proverenu kopiju i 30 s ga preskače; odgovor to briše", t.slowOwner)
	t.step("statistika za vlasnika (potpisan zahtev)", t.ownerStats)
	t.step("tuđi potpis za statistiku se odbija", t.ownerStatsForged)
	t.step("nova objava šalje samo izmenjene fajlove", t.deltaPublish)
	t.step("komšija dobija ceo sajt i posle delimične objave", t.deltaNeighbour)
	t.step("delimična objava sa fajlom koji kapija nema se odbija", t.deltaForged)
	t.step("istorija objava, razlike između dve objave i vraćanje starije verzije", t.history)
	t.step("link za pregled pokazuje neobjavljenu verziju", t.previewLink)
	t.step("u pregledu se forme ne šalju", t.previewForm)
	t.step("uklonjen ili pogrešan link za pregled ne važi", t.previewStop)
	t.step("provera sajta pre objave nalazi pokvaren link", t.siteCheck)
	t.step("zakazana objava se objavljuje u zadato vreme, i kad je vlasnik ugašen", t.scheduled)
	t.step("otkazana zakazana objava se ne objavljuje", t.scheduleCancel)
	t.step("privatan sajt traži lozinku (stranice, podaci, forme)", t.privateOn)
	t.step("privatan sajt: tačna lozinka otvara, kopije kod komšija se brišu", t.privateLogin)
	t.step("privatan sajt: posle 10 pogrešnih lozinki čeka se", t.privateLimit)
	t.step("sajt ponovo javan, komšija opet čuva kopiju", t.privateOff)
	t.step("sopstveni domen: bez TXT zapisa se ne povezuje", t.domainNoTXT)
	t.step("sopstveni domen: Moba kaže šta tačno ne valja u DNS-u (ime zapisa, CNAME, Cloudflare)", t.domainDiagnose)
	t.step("sopstveni domen: povezan, druga varijanta preusmerava, Caddy dobija dozvolu", t.domainOK)
	t.step("sopstveni domen: kapija prati sertifikat i DNS, Moba javi problem jednom i kad prođe", t.domainHealth)
	t.step("sitemap.xml i robots.txt: kapija ih pravi za sajt koji ih nema, sa adresama na domenu", t.autoSitemap)
	t.step("drugi domeni za isti sajt: TXT, preusmerenje na glavni domen, uklanjanje", t.domainExtra)
	t.step("sopstveni domen: tuđi sajt ga ne može preuzeti, izmenjen zahtev se odbija", t.domainForeign)
	t.step("sopstveni domen: adresa na kapiji preusmerava na domen", t.domainRedirect)
	t.step("sopstveni domen: bez TXT zapisa 3 dana se isključuje", t.domainLost)
	t.step("slike se smanjuju pri objavi, okrenute kako treba, original netaknut", t.imageOpt)
	t.step("velike slike dobijaju manje kopije i srcset za telefone", t.responsiveImg)
	t.step("ključ za oporavak se čita i kad je nemarno prepisan, a greška u prepisu se primećuje", t.recoveryKey)
	t.step("kopija za oporavak: kapija je čuva, a ne može da je pročita; novi računar je vraća samo ključem", t.recoveryCopy)
	t.step("ključ za oporavak u tri dela: bilo koja dva vraćaju sajt, jedan ne; deo 3 samo posle prijave na nalog, uz mejl", t.recoveryShares)
	t.step("prelazak na novi server: dnevna kopija, pa sajtovi odobrenih naloga iz nedeljne, bez uklonjenih", t.serverMove)
	t.step("posete pod opterećenjem: ograničenje po adresi i po sajtu, kapija i API rade; pun disk odbija objave", t.visitsUnderLoad)
	t.step("stranica sa rokom važenja nestaje u zadato vreme", t.pageExpiry)
	t.step("privatan sajt: link za ulaz bez lozinke, poništavanje ga gasi", t.accessLinks)
	t.step("rezervacije: bez duplih termina, i kad je vlasnik ugašen; ime i kontakt samo vlasniku", t.bookings)
	t.step("rezervacije: pauza, termin koji upiše vlasnik, potvrda mejlom, stranica zakazi.html", t.bookingsMore)
	t.step("poslovno: porudžbina sa kodom i statusom, neželjene poruke, dnevno ograničenje, podsetnik", t.business)
	t.step("uređivač formi: polja, provera, HTML bez ubacivanja koda, stranica i slanje", t.formEditor)
	t.step("trajni upis: kad disk ne radi, rezervacija i porudžbina se ne potvrđuju i ništa se ne menja; izmena kalendara usred rezervacije važi odmah", t.durableWrites)
	t.step("cilj za broj kopija: pun komšija pravi mesto sajtu kome fale kopije", t.copyGoal)
	t.step("sajt se sam uklanja sa mreže u zadato vreme", t.siteExpiry)
	t.step("znak pri pokretanju Mobe: crta se i pomera, bledi do kraja", t.splashFrames)
	t.step("panel: kartice, vodič za prvu objavu i pomoć za svaku karticu", t.panelTabs)
	t.step("prijava na panel: lozinka, kod iz aplikacije, zaključavanje, oporavak, zaštita od pogađanja", t.panelLogin)
	t.step("nova verzija Mobe zatvara staru koja radi; ista ili starija samo otvara panel", t.replaceOld)
	t.step("upravljanje: pogrešan ključ se odbija", t.adminWrongKey)
	t.step("upravljanje: prijava ključem i pregled", t.adminLogin)
	t.step("upravljanje: zahtev bez zaštitnog zaglavlja se odbija", t.adminCSRF)
	t.step("upravljanje: blokiran sajt se ne prikazuje, odblokiran opet radi", t.adminBlock)
	t.step("upravljanje: operater dodeljuje ime", t.adminName)
	t.step("najviše 3 probna naloga sa jedne adrese, izuzetak radi", t.ipLimit)
	t.step("nalog obavezan: objava i ime tek posle potvrde mejla, jedan probni sajt po mejlu, rok za stare sajtove, brisanje naloga sa svim sajtovima", t.userGate)
	t.step("nalozi i oporavak: izmena čiji upis nije uspeo ne ostaje u memoriji, kopija i indeks idu zajedno", t.rollbackOnFailedSave)
	t.step("spisak obrisanih: obnova iz starije kopije ne vraća obrisane naloge i sajtove, a ponovo otvoreni ostaju", t.deletionLedger)
	t.step("sajtova po nalogu: najviše po pravilu (podrazumevano 5), i preko Google-a; sajt koji je već na nalogu uvek može ponovo", t.sitesPerAccount)
	t.step("besplatno do datuma: novi i postojeći probni nalozi do tog dana, broj probnih sajtova po nalogu po pravilu", t.trialFreeUntil)
	t.step("više sajtova u jednoj Mobi: do 5, svaki svoj ključ i folder, panel pokazuje izabrani, prijava na panel važi za sve, samo prvi nudi prostor komšijama", t.moreSitesInOneMoba)
	t.step("nov sajt u istoj Mobi sam ulazi u nalog prvog sajta (potpis oba ključa), tek posle potvrde mejla i u granici naloga", t.siblingAccount)
	t.step("jedan ključ za oporavak za celu Mobu: ostali sajtovi ga preuzimaju (svaki svoja adresa), novi ključ i isključivanje važe za sve, oporavak vraća sve sajtove na svoja mesta", t.recoveryWholeMoba)
	t.step("uklanjanje sajta iz Mobe: kapija ga zaboravlja (ime slobodno, van naloga), podaci se pri pokretanju sklanjaju, nov sajt na tom mestu je nov; prvi sajt i tuđ ključ ne", t.siteRemove)
	t.step("demo na kapiji: sajt cvećare Latica i pravi panel ove verzije, sa skriptom koji sve drži u pregledaču; kapija ništa ne upisuje", t.demoPages)
	t.step("poruke i rezervacije se broje odvojeno; otvorena poruka i otvorene Rezervacije postaju pročitane", t.messagesApart)
	t.step("odgovor na poruku iz panela: ide sa vlasnikovog mejla na mejl posetioca, čuva se uz poruku", t.replyFromPanel)
	t.step("SEO: naslov, opis, H1, telefon, jezik, slike, skrivene, nepovezane i teške stranice, ocena po stranici; pri objavi Open Graph i podaci o firmi, samo gde ih nema", t.seoCheck)
	t.step("statistika: / i /index.html su ista stranica, vlasnikov računar i kućna mreža nisu izvor poseta, direktne posete", t.statsHonest)
	t.step("mapa za podatke o firmi: pločice i pretraga adrese preko Mobe (njeno ime, čuvanje, jednom u sekundi), izabrana tačka ide Google-u kao koordinate", t.osmMapCheck)
	t.step("SEO, brzina i linkovi: opšti tekst linka, javascript: linkovi, skripte u <head>, mnogo CSS/JS, fontovi sa drugog sajta, slike bez mera; predlog naslova i opisa iz teksta; odloženo učitavanje slika pri objavi", t.seoSpeedCheck)
	t.step("statistika iz pretrage: stranice na koje ljudi dolaze iz pretraživača i adrese iz pretrage koje ne postoje", t.searchStats)
	t.step("telefon vlasnika: kod iz panela, uparivanje, poruka sa sajta stiže na telefon šifrovana (Web Push, VAPID), odvezivanje, nestali telefon, probno obaveštenje", t.phoneFlow)
	t.step("telefon: neobjavljen sajt iste Mobe ne smeta ostalima, šifrovanje u oba smera, duga poruka skraćena, uklonjen sajt, samo poznate usluge za obaveštenja, ključ kapije ostaje", t.phoneParts)
	t.step("trajnost: pun disk ne gubi stavku ni poruku (kapija ih čuva i šalje ponovo, sačuvane jednom), neuspela izmena ne ostaje u memoriji, oštećen fajl se čuva i ne prepisuje, kopija za oporavak se menja tek kad je nova cela", t.durability)
	t.step("slike za podatke: dodavanje u slike/ pod bezbednim imenom, spisak i pregled, ne-slika i putanja van foldera odbijeni", t.dataPhotos)
	t.step("telefon, faza 2: ključevi telefona, poslednje poruke za nov telefon, propuštene poruke zapečaćene na kapiji, stanje porudžbine i odgovor sa telefona (potpisano), lažan, ponovljen, star i tuđ nalog odbijeni, Moba proverava zakucan ključ", t.phoneOrders)
	t.step("na mreži za vlasnika: vreme povezane Mobe po danima (i preko ponoći), veza koja traje se broji, prozor od početka brojanja", t.ownerOnline)
	t.step("MobaSetup.exe: instalacija za korisnika (prečice, pokretanje sa Windowsom po difoltu, upis za uklanjanje), nadogradnja preko sebe, zaštićena stranica, uklanjanje čuva podatke", t.setupWindows)
	t.step("provera posle nadogradnje: ugašen veb server i sajt koji se ne prikazuje se primećuju; održavanje ne smeta", t.smokeAfterUpgrade)
	t.step("zdravlje servera u upravljanju: dnevna provera, kopija, proba oporavka, DNS, sertifikati, disk i verzija na jednom mestu; najgora stavka daje boju", t.healthCard)
	t.step("vraćanje kopije čeka novu Mobu: zauzet folder se pokušava ponovo, neuspeh vraća stare podatke, panel prepoznaje novu Mobu i nudi ponovno pokretanje", t.restoreRestart)
	t.step("održavanje servera: svi sajtovi pokazuju stranicu održavanja (503) sa očekivanim povratkom, kapija radi, Moba vlasnika zna", t.maintenanceMode)
	t.step("prijava preko Google-a i GitHub-a: povezivanje iz Mobe bez mejla za potvrdu, prijava na sajtu, brisanje naloga bez lozinke", t.oauthLogin)
	t.step("rezervna kopija kapije: šifrovanje, lozinka, bez tajnih fajlova", t.gatewayBackup)
	t.step("nadogradnja: ključ izdanja pod lozinkom, potpis samo kad su programi kao u spisku, Moba prima samo noviju verziju potpisanu poznatim ključem i program sa tačnim otiskom, prethodni program ostaje i vraća se, vraćena verzija se preskače, noću ili pri paljenju", t.selfUpdate)
	t.step("zdravlje za nadzor: /_moba/zdravlje kaže samo ok ili problem (disk, sertifikat, kopija), razlog je u upravljanju", t.publicHealth)
	t.step("Search Console: ključ servisnog naloga u upravljanju (nikad prikazan ni u kopiji), dnevno preuzimanje po sajtu, sitemap, izveštaj za vlasnika; sopstveni domen: vlasnikov Google nalog, svojstvo domena, odvezivanje opoziva pristup", t.searchConsole)
	t.step("preusmerenja: stara adresa vodi na stranicu sajta (301) i kad je vlasnik ugašen, samo unutar sajta, bez lanaca i petlji, stranica koja postoji ima prednost, kapija odbija neispravan spisak", t.redirects)
	t.step("graditelj sajta: šablon zaključan na objavljenom sajtu, sopstvena kolekcija pored vlasnikove, delatnost sa primerom, izvoz tek sa nalogom, objava izvezenog foldera na latinici i ćirilici, povezani folder prati cenu iz Podataka, brisanje sajta sa kolekcijom, portfolio sa primerima radova, blog sa stranicom za svaki tekst, povratak na folder", t.builderSite)
	t.step("uklanjanje sajta sa mreže (vlasnik)", t.unpublish)
	t.step("komšija briše kopiju uklonjenog sajta", t.neighbourDrops)
	t.step("ponovna objava posle uklanjanja", t.republish)
	return t.summary(start)
}

func (t *selfTest) step(name string, f func() error) bool {
	if t.quick && !slices.ContainsFunc(quickSteps, func(p string) bool { return strings.HasPrefix(name, p) }) {
		return true
	}
	s := time.Now()
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("pad: %v", r)
			}
		}()
		return f()
	}()
	d := time.Since(s).Round(10 * time.Millisecond)
	if err != nil {
		t.fail++
		fmt.Printf("✗ %s (%s)\n    %v\n", name, d, err)
		return false
	}
	t.pass++
	fmt.Printf("✓ %s (%s)\n", name, d)
	return true
}

func (t *selfTest) summary(start time.Time) int {
	fmt.Printf("\nUspešno: %d, neuspešno: %d, trajanje %s\n", t.pass, t.fail, time.Since(start).Round(time.Second))
	if t.fail > 0 {
		fmt.Println("Ponovi sa -v da vidiš dnevnik kapije i Mobe, ili sa -keep da ostanu privremeni fajlovi.")
		return 1
	}
	fmt.Println("Sve funkcije rade.")
	return 0
}

func until(d time.Duration, what string, ok func() bool) error {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if ok() {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	return errors.New("isteklo vreme čekanja: " + what)
}

// ---------- helpers ----------

type answer struct {
	code int
	body string
	hdr  http.Header
}

var stClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

// visit: a request to <label>.moba.test on the temporary gateway.
func (t *selfTest) visit(method, label, p string, body io.Reader, hdr map[string]string) (answer, error) {
	req, err := http.NewRequest(method, t.gwURL+p, body)
	if err != nil {
		return answer{}, err
	}
	if label != "" {
		req.Host = label + "." + t.domain
	}
	req.Header.Set("User-Agent", browserUA)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := stClient.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return answer{resp.StatusCode, string(b), resp.Header}, nil
}

func (t *selfTest) page(label, p string) (answer, error) { return t.visit("GET", label, p, nil, nil) }

func expect(a answer, err error, code int, contains string) error {
	if err != nil {
		return err
	}
	if a.code != code {
		return fmt.Errorf("očekivan status %d, stigao %d: %s", code, a.code, short(strings.TrimSpace(stripTags(a.body))))
	}
	if contains != "" && !strings.Contains(a.body, contains) {
		return fmt.Errorf("u odgovoru nema „%s“: %s", contains, short(strings.TrimSpace(stripTags(a.body))))
	}
	return nil
}

func expectPage(t *selfTest, code int, contains string, label, p string) error {
	a, err := t.page(label, p)
	return expect(a, err, code, contains)
}

func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func (t *selfTest) site() string { return t.owner.id.SiteID() }

func writeFiles(dir string, files map[string]string) error {
	for p, c := range files {
		fp := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil { // #nosec G301 -- privremeni folder selftesta
			return err
		}
		if err := os.WriteFile(fp, []byte(c), 0o644); err != nil { // #nosec G306 -- privremeni fajl selftesta
			return err
		}
	}
	return nil
}

func (t *selfTest) siteDir() string { return filepath.Join(t.root, "sajt") }

func siteFiles(marker string) map[string]string {
	return map[string]string{
		"index.html": `<!doctype html><html><head><title>Proba</title><meta name="description" content="proba"></head><body><h1>` + marker + `</h1>
<a href="onama.html">O nama</a>
<form action="_forms/kontakt" method="post"><input name="ime"><textarea name="poruka"></textarea><button>Pošalji</button></form>
<div id="ponuda"></div></body></html>`,
		"onama.html": `<!doctype html><title>O nama</title><meta name="description" content="o nama"><p>O nama</p>`,
		"404.html":   `<!doctype html><title>Nema</title><p>MOJA-404</p>`,
	}
}

func newTestNode(dir, gw string, replicate bool) (*Node, error) {
	n, err := newNode(nodeConfig{dataDir: dir, gateway: gw, gatewayExplicit: true, replicate: replicate, maxSiteMB: 50})
	if err != nil {
		return nil, err
	}
	go n.tunnelLoop()
	return n, nil
}

func (n *Node) isConnected() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.connected
}

// ---------- steps ----------

func (t *selfTest) startGateway() error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	t.gwURL = "http://" + l.Addr().String()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	g, err := newGateway(gwConfig{dataDir: filepath.Join(t.root, "kapija"), base: "http://" + t.domain + ":" + port, domain: t.domain, maxSiteMB: 50, noUserGate: true})
	if err != nil {
		return err
	}
	t.g = g
	go http.Serve(l, g) // #nosec G114 -- probni server u selftestu, samo 127.0.0.1
	if _, err := os.Stat(filepath.Join(t.root, "kapija", "admin.key")); err != nil {
		return errors.New("kapija nije napravila ključ za upravljanje")
	}
	return expectPage(t, 200, "", "", "/")
}

func (t *selfTest) startOwner() error {
	n, err := newTestNode(filepath.Join(t.root, "vlasnik"), t.gwURL, false)
	if err != nil {
		return err
	}
	t.owner = n
	return until(15*time.Second, "povezivanje", n.isConnected)
}

func (t *selfTest) publishFirst() error {
	if err := writeFiles(t.siteDir(), siteFiles("VERZIJA-1")); err != nil {
		return err
	}
	big := make([]byte, 1400000) // ~1.4 MB that does not compress, like photos
	rand.Read(big)
	if err := os.WriteFile(filepath.Join(t.siteDir(), "veliki.bin"), big, 0o644); err != nil { // #nosec G306 -- privremeni fajl selftesta
		return err
	}
	// collections first, so the published version already accepts them
	if err := t.owner.data.SaveCollection(Collection{Name: "ponuda", Mode: modePublic, Fields: []string{"naziv", "cena"}}); err != nil {
		return err
	}
	if err := t.owner.data.SaveCollection(Collection{Name: "porudzbine", Mode: modePrivate, Fields: []string{"ime", "artikal"}}); err != nil {
		return err
	}
	m, err := t.owner.Publish(t.siteDir())
	if err != nil {
		return err
	}
	if t.owner.publishWarn != "" {
		return errors.New("kapija nije prihvatila: " + t.owner.publishWarn)
	}
	t.firstVer = m.Version
	if st := t.g.store.Get(t.site()); st == nil || st.Manifest.Version != m.Version {
		return errors.New("kapija nema prihvaćenu verziju")
	}
	return nil
}

func (t *selfTest) serveSite() error {
	a, err := t.page(t.site(), "/")
	if err := expect(a, err, 200, "VERZIJA-1"); err != nil {
		return err
	}
	if cc := a.hdr.Get("Cache-Control"); cc != "no-cache" {
		return fmt.Errorf("Cache-Control je „%s“, treba „no-cache“ (inače Cloudflare i pregledači prikazuju staru verziju)", cc)
	}
	if et := a.hdr.Get("ETag"); et != "" {
		b, err := t.visit("GET", t.site(), "/", nil, map[string]string{"If-None-Match": et})
		if err != nil || b.code != http.StatusNotModified {
			return fmt.Errorf("ponovni zahtev sa ETag-om treba da da 304, stiglo %d", b.code)
		}
	} else {
		return errors.New("nema ETag zaglavlja")
	}
	return expectPage(t, 200, "O nama", t.site(), "/onama") // "page" → page.html
}

func (t *selfTest) notFound() error {
	return expectPage(t, 404, "MOJA-404", t.site(), "/nema-ove-stranice")
}

func (t *selfTest) noSuchSite() error {
	a, err := t.page("ovaj-sajt-ne-postoji", "/")
	if err != nil {
		return err
	}
	if a.code != 404 {
		return fmt.Errorf("očekivan 404, stigao %d", a.code)
	}
	return nil
}

func (t *selfTest) bigFile() error {
	a, err := t.page(t.site(), "/veliki.bin")
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	want, _ := os.ReadFile(filepath.Join(t.siteDir(), "veliki.bin"))
	if a.body != string(want) {
		return fmt.Errorf("stiglo %d bajtova, očekivano %d", len(a.body), len(want))
	}
	if by := a.hdr.Get("X-Moba-Served-By"); by != "gateway-cache" {
		return fmt.Errorf("veliki fajl je dao „%s“, a treba kapija iz svoje kopije", by)
	}
	return nil
}

// the owner's computer serves a changed file: the gateway must not pass it on
func (t *selfTest) ownerTamper() error {
	p := filepath.Join(t.owner.dataDir, "store", t.site(), "files", "onama.html")
	orig, err := os.ReadFile(p) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	if err != nil {
		return fmt.Errorf("ne nalazim fajl u kopiji vlasnika: %v", err)
	}
	defer os.WriteFile(p, orig, 0o644)                                          // #nosec G306 -- privremeni fajl selftesta
	if err := os.WriteFile(p, []byte("<p>PODMETNUTO</p>"), 0o644); err != nil { // #nosec G306 -- privremeni fajl selftesta
		return err
	}
	a, err := t.page(t.site(), "/onama.html")
	if err != nil {
		return err
	}
	if strings.Contains(a.body, "PODMETNUTO") {
		return errors.New("posetilac je dobio izmenjen fajl")
	}
	return expect(a, nil, 200, "O nama")
}

func (t *selfTest) claimName() error {
	name, err := t.owner.ClaimName("proba-sajt")
	if err != nil {
		return err
	}
	if !strings.Contains(name, "proba-sajt") {
		return fmt.Errorf("kapija je vratila %q", name)
	}
	return expectPage(t, 200, "VERZIJA-1", "proba-sajt", "/")
}

func (t *selfTest) badNames() error {
	if _, err := t.owner.ClaimName("admin"); err == nil {
		return errors.New("rezervisano ime „admin“ je prihvaćeno")
	}
	other, _ := loadOrCreateIdentity(filepath.Join(t.root, "drugi"))
	b, _ := json.Marshal(signNameClaim(other, "proba-sajt"))
	resp, err := stClient.Post(t.gwURL+"/_moba/api/name", "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		return errors.New("tuđe već zauzeto ime je prihvaćeno")
	}
	return nil
}

func formBody(v url.Values) io.Reader { return strings.NewReader(v.Encode()) }

func (t *selfTest) formMessage() error {
	before, _ := t.owner.msgs.List()
	a, err := t.visit("POST", t.site(), "/_forms/kontakt", formBody(url.Values{"ime": {"Proba"}, "poruka": {"TAJNA-PORUKA"}}),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil {
		return err
	}
	if a.code >= 400 {
		return fmt.Errorf("kapija je odbila formu (%d): %s", a.code, short(stripTags(a.body)))
	}
	if err := until(15*time.Second, "poruka kod vlasnika", func() bool { l, _ := t.owner.msgs.List(); return len(l) > len(before) }); err != nil {
		return err
	}
	l, _ := t.owner.msgs.List()
	found := false
	for _, m := range l {
		for _, v := range m.Fields["poruka"] {
			found = found || v == "TAJNA-PORUKA"
		}
	}
	if !found {
		return errors.New("poruka je stigla, ali bez upisanog teksta")
	}
	// the gateway keeps only ciphertext
	if hit := grepDir(filepath.Join(t.root, "kapija"), "TAJNA-PORUKA"); hit != "" {
		return errors.New("tekst poruke je nešifrovan na kapiji: " + hit)
	}
	return nil
}

// formSealedInBrowser (0.30.0): the script gets the site's key, a message sealed
// as the browser seals it reaches the owner, and the gateway never had the text.
func (t *selfTest) formSealedInBrowser() error {
	st := t.g.store.Get(t.owner.id.SiteID())
	if st == nil || st.Manifest.Inbox == "" {
		return errors.New("sajt nema ključ za poruke")
	}
	a, err := t.page(t.site(), "/_forma.js")
	if err != nil {
		return err
	}
	if a.code != 200 || !strings.Contains(a.body, `"inbox":"`+st.Manifest.Inbox+`"`) || !strings.Contains(a.body, "mobaForma") {
		return fmt.Errorf("_forma.js bez ključa sajta (%d): %s", a.code, short(a.body))
	}
	plain, _ := json.Marshal(map[string]any{"t": "polja", "f": map[string][]string{"ime": {"Pregledač"}, "poruka": {"TAJNA-IZ-PREGLEDACA"}}})
	blob, err := sealForInbox(st.Manifest.Inbox, plain)
	if err != nil {
		return err
	}
	before, _ := t.owner.msgs.List()
	body, _ := json.Marshal(map[string]string{"_moba_sealed": base64.StdEncoding.EncodeToString(blob), "_gotcha": ""})
	hdr := map[string]string{"Content-Type": "application/json", "Accept": "application/json"}
	if a, err = t.visit("POST", t.site(), "/_forms/kontakt", bytes.NewReader(body), hdr); err != nil {
		return err
	}
	if a.code != 202 {
		return fmt.Errorf("kapija je odbila šifrovanu poruku (%d): %s", a.code, a.body)
	}
	// sealed and plain fields at once: refused (the visitor's text must not pass in the clear)
	mixed, _ := json.Marshal(map[string]string{"_moba_sealed": base64.StdEncoding.EncodeToString(blob), "poruka": "x"})
	if a, _ = t.visit("POST", t.site(), "/_forms/kontakt", bytes.NewReader(mixed), hdr); a.code != 400 {
		return fmt.Errorf("šifrovana poruka sa nešifrovanim poljem je primljena (%d)", a.code)
	}
	if err := until(15*time.Second, "šifrovana poruka kod vlasnika", func() bool { l, _ := t.owner.msgs.List(); return len(l) > len(before) }); err != nil {
		return err
	}
	l, _ := t.owner.msgs.List()
	ok := false
	for _, m := range l {
		if len(m.Fields["poruka"]) == 1 && m.Fields["poruka"][0] == "TAJNA-IZ-PREGLEDACA" {
			if !m.E2E || m.Sealed != nil {
				return errors.New("poruka iz pregledača nije označena kao šifrovana u pregledaču")
			}
			ok = true
		}
	}
	if !ok {
		return errors.New("poruka šifrovana u pregledaču je stigla bez teksta")
	}
	if hit := grepDir(filepath.Join(t.root, "kapija"), "TAJNA-IZ-PREGLEDACA"); hit != "" {
		return errors.New("tekst je na kapiji: " + hit)
	}
	return nil
}

func grepDir(dir, s string) string {
	found := ""
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || fi.Size() > 20<<20 || found != "" {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte(s)) { // #nosec G122 G304 -- lokalni folder vlasnika na njegovom računaru; nema drugog korisnika koji bi menjao fajlove; putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
			found = p
		}
		return nil
	})
	return found
}

func (t *selfTest) publicData() error {
	if _, err := t.owner.data.Upsert("ponuda", "", map[string]string{"naziv": "RUZA-CRVENA", "cena": "250"}); err != nil {
		return err
	}
	t.owner.dataChanged()
	return until(20*time.Second, "objava podataka", func() bool {
		a, err := t.page(t.site(), "/_data/ponuda")
		return err == nil && a.code == 200 && strings.Contains(a.body, "RUZA-CRVENA")
	})
}

func (t *selfTest) visitorData() error {
	a, err := t.visit("POST", t.site(), "/_data/porudzbine", formBody(url.Values{"ime": {"Kupac"}, "artikal": {"LALE-10"}}),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil {
		return err
	}
	if a.code >= 400 {
		return fmt.Errorf("kapija je odbila upis (%d): %s", a.code, short(stripTags(a.body)))
	}
	if err := until(15*time.Second, "stavka kod vlasnika", func() bool {
		recs, _ := t.owner.data.Records("porudzbine")
		for _, r := range recs {
			if r.Data["artikal"] == "LALE-10" {
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}
	// publish again with the order in the data, then make sure it is not public
	before := t.g.store.Get(t.site()).Manifest.Version
	t.owner.dataChanged()
	if err := until(20*time.Second, "nova objava sa podacima", func() bool {
		st := t.g.store.Get(t.site())
		return st != nil && st.Manifest.Version != before
	}); err != nil {
		return err
	}
	for _, p := range []string{"/_data/porudzbine", "/_data/porudzbine.json"} {
		if b, _ := t.page(t.site(), p); strings.Contains(b.body, "LALE-10") {
			return errors.New("privatna kolekcija je javno vidljiva na " + p)
		}
	}
	if hit := grepDir(filepath.Join(t.root, "kapija", "cache"), "LALE-10"); hit != "" {
		return errors.New("privatna stavka je u javnoj kopiji na kapiji: " + hit)
	}
	return nil
}

func (t *selfTest) neighbourCopy() error {
	n, err := newTestNode(filepath.Join(t.root, "komsija"), t.gwURL, true)
	if err != nil {
		return err
	}
	t.neigh = n
	if err := until(15*time.Second, "povezivanje komšije", n.isConnected); err != nil {
		return err
	}
	if err := n.replicateOnce(); err != nil {
		return err
	}
	return until(15*time.Second, "kapija vidi kopiju", func() bool {
		for _, e := range t.g.catalog() {
			if e.Site == t.site() && e.Holders > 0 {
				return true
			}
		}
		return false
	})
}

func (t *selfTest) ownerOffline() error {
	if err := t.owner.SetGateway("http://127.0.0.1:9"); err != nil {
		return err
	}
	t.stopped = true
	return until(10*time.Second, "vlasnik van mreže", func() bool {
		t.g.mu.RLock()
		defer t.g.mu.RUnlock()
		return t.g.owners[t.site()] == nil
	})
}

func (t *selfTest) servedByNeighbour() error {
	if err := t.ownerOffline(); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/")
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	if by := a.hdr.Get("X-Moba-Served-By"); !strings.HasPrefix(by, "neighbour:") {
		return fmt.Errorf("stranicu je dao „%s“, a treba komšija", by)
	}
	return nil
}

func (t *selfTest) neighbourTamper() error {
	p := filepath.Join(t.neigh.dataDir, "store", t.site(), "files", "index.html")
	orig, err := os.ReadFile(p) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	if err != nil {
		return fmt.Errorf("ne nalazim kopiju kod komšije: %v", err)
	}
	defer os.WriteFile(p, orig, 0o644)                    // #nosec G306 -- privremeni fajl selftesta
	os.WriteFile(p, []byte("<h1>PODMETNUTO</h1>"), 0o644) // #nosec G306 -- privremeni fajl selftesta
	a, err := t.page(t.site(), "/")
	if err != nil {
		return err
	}
	if strings.Contains(a.body, "PODMETNUTO") {
		return errors.New("posetilac je dobio izmenjenu kopiju komšije")
	}
	if err := expect(a, nil, 200, "VERZIJA-1"); err != nil {
		return err
	}
	cs := t.g.checkCopies(t.site())
	if len(cs) == 0 || cs[0].State != "bad" {
		return fmt.Errorf("pregled kopija ne prijavljuje izmenu: %+v", cs)
	}
	return nil
}

func (t *selfTest) ownerBack() error {
	if err := t.owner.SetGateway(t.gwURL); err != nil {
		return err
	}
	t.stopped = false
	if err := until(20*time.Second, "ponovno povezivanje", t.owner.isConnected); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/")
	if err := expect(a, err, 200, "VERZIJA-1"); err != nil {
		return err
	}
	if by := a.hdr.Get("X-Moba-Served-By"); by != "owner" {
		return fmt.Errorf("stranicu je dao „%s“, a treba vlasnik", by)
	}
	return nil
}

func (t *selfTest) ownerStats() error {
	t.visit("GET", t.site(), "/", nil, map[string]string{"Referer": "https://www.google.com/search?q=moba"})
	t.visit("GET", t.site(), "/", nil, map[string]string{"User-Agent": "Googlebot/2.1 (+http://www.google.com/bot.html)"})
	raw, err := t.owner.fetchOwnerStats()
	if err != nil {
		return err
	}
	var r OwnerReport
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	d := r.Days[len(r.Days)-1]
	if d.Views < 3 || d.NF < 1 || d.Bytes < 1<<20 {
		return fmt.Errorf("brojevi za danas nisu dobri: %+v", d)
	}
	ref := false
	for _, x := range r.Refs {
		ref = ref || x.K == "google.com"
	}
	miss := false
	for _, x := range r.Missing {
		miss = miss || x.K == "/nema-ove-stranice"
	}
	if !ref || !miss {
		return fmt.Errorf("nedostaje izvor ili 404: izvori %v, 404 %v", r.Refs, r.Missing)
	}
	if len(r.Copies) == 0 {
		return errors.New("statistika ne vidi kopiju kod komšije")
	}
	if hit := grepDir(filepath.Join(t.root, "kapija"), "127.0.0.1"); strings.HasSuffix(hit, "owner-stats.json") {
		return errors.New("statistika sadrži IP adresu")
	}
	return nil
}

func (t *selfTest) ownerStatsForged() error {
	other, _ := loadOrCreateIdentity(filepath.Join(t.root, "drugi"))
	req := signOwnerReq(other, "stats")
	req.PubKey = t.owner.id.PubB64()
	b, _ := json.Marshal(req)
	resp, err := stClient.Post(t.gwURL+"/_moba/api/owner/stats", "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		return errors.New("kapija je dala statistiku za tuđ potpis")
	}
	return nil
}

func (t *selfTest) history() error {
	if err := writeFiles(t.siteDir(), map[string]string{"index.html": siteFiles("VERZIJA-2")["index.html"]}); err != nil {
		return err
	}
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	if err := expectPage(t, 200, "VERZIJA-2", t.site(), "/"); err != nil {
		return err
	}
	rows := t.owner.hist.List()
	if len(rows) < 2 {
		return fmt.Errorf("u istoriji je %d verzija", len(rows))
	}
	// 0.30.0: the differences between the oldest and the newest, through the panel's API
	old, cur := strconv.FormatInt(rows[len(rows)-1].Version, 10), strconv.FormatInt(rows[0].Version, 10)
	rec := httptest.NewRecorder()
	t.owner.apiHistoryDiff(rec, httptest.NewRequest("GET", "/api/history/diff?a="+old+"&b="+cur, nil))
	var cmp struct {
		Change HistChange `json:"change"`
	}
	json.Unmarshal(rec.Body.Bytes(), &cmp)
	if rec.Code != 200 || !contains(cmp.Change.Changed, "index.html") {
		return fmt.Errorf("razlike između objava: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	t.owner.apiHistoryDiff(rec, httptest.NewRequest("GET", "/api/history/diff?a="+old+"&b="+cur+"&file=index.html", nil))
	var fd FileDiff
	json.Unmarshal(rec.Body.Bytes(), &fd)
	var minus, plus bool
	for _, l := range fd.Lines {
		minus = minus || (l.Op == "-" && strings.Contains(l.T, "VERZIJA-1"))
		plus = plus || (l.Op == "+" && strings.Contains(l.T, "VERZIJA-2"))
	}
	if fd.Kind != "tekst" || !minus || !plus {
		return fmt.Errorf("razlike u index.html: %s", rec.Body.String())
	}
	if _, err := t.owner.restoreVersion(rows[len(rows)-1].Version); err != nil {
		return err
	}
	if err := expectPage(t, 200, "VERZIJA-1", t.site(), "/"); err != nil {
		return fmt.Errorf("posle vraćanja: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(t.siteDir(), "index.html")); !bytes.Contains(b, []byte("VERZIJA-2")) {
		return errors.New("vraćanje je izmenilo folder sajta")
	}
	return nil
}

func (t *selfTest) siteCheck() error {
	dir := filepath.Join(t.root, "los-sajt")
	writeFiles(dir, map[string]string{"index.html": `<title>x</title><a href="Nema.html">x</a><img src="slika.png">`, "nema.html": "x"})
	r, err := checkSite(dir)
	if err != nil {
		return err
	}
	if r.Errors < 2 {
		return fmt.Errorf("očekivane 2 greške (velika slova, slika), nađeno %d", r.Errors)
	}
	return nil
}

// ---------- administration ----------

func (t *selfTest) adminPost(c *http.Client, p string, body any, hdr bool) (answer, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", t.gwURL+"/_moba/admin"+p, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", t.gwURL)
	if hdr {
		req.Header.Set("X-Moba-Admin", "1")
	}
	resp, err := c.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return answer{resp.StatusCode, string(rb), resp.Header}, nil
}

func (t *selfTest) adminWrongKey() error {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	a, err := t.adminPost(c, "/login", map[string]string{"key": "pogresan-kljuc"}, false)
	if err != nil {
		return err
	}
	if a.code != http.StatusForbidden {
		return fmt.Errorf("pogrešan ključ: očekivan 403, stigao %d", a.code)
	}
	r, _ := c.Get(t.gwURL + "/_moba/admin/state")
	if r != nil {
		r.Body.Close()
		if r.StatusCode == 200 {
			return errors.New("pregled je dostupan bez prijave")
		}
	}
	return nil
}

func (t *selfTest) adminLogin() error {
	key, err := os.ReadFile(filepath.Join(t.root, "kapija", "admin.key"))
	if err != nil {
		return err
	}
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	a, err := t.adminPost(c, "/login", map[string]string{"key": strings.TrimSpace(string(key))}, false)
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	// on plain http the cookie has no __Host- prefix requirements; carry it along
	r, err := c.Get(t.gwURL + "/_moba/admin/state")
	if err != nil {
		return err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || !strings.Contains(string(b), t.site()) {
		return fmt.Errorf("pregled posle prijave: %d", r.StatusCode)
	}
	// 0.21.2: the operator sees the address and Moba version of a connected owner's computer
	var st struct {
		Accounts []struct {
			Site string
			Conn *adminConn
		}
	}
	json.Unmarshal(b, &st)
	seen := false
	for _, x := range st.Accounts {
		if x.Site == t.site() && x.Conn != nil && x.Conn.IP == "127.0.0.1" && x.Conn.Version == version && x.Conn.Since > 0 {
			seen = true
		}
	}
	if !seen {
		return errors.New("upravljanje ne pokazuje adresu povezanog računara")
	}
	t.admin = c
	return nil
}

func (t *selfTest) needAdmin() error {
	if t.admin == nil {
		return errors.New("prijava u upravljanje nije uspela (prethodni korak)")
	}
	return nil
}

func (t *selfTest) adminCSRF() error {
	if err := t.needAdmin(); err != nil {
		return err
	}
	a, err := t.adminPost(t.admin, "/account", map[string]any{"site": t.site(), "action": "block"}, false)
	if err != nil {
		return err
	}
	if a.code == 200 {
		t.adminPost(t.admin, "/account", map[string]any{"site": t.site(), "action": "unblock"}, true)
		return errors.New("izmena bez zaglavlja X-Moba-Admin je prihvaćena")
	}
	// a change of state never through GET (e.g. a link or an image on another page)
	r, err := t.admin.Get(t.gwURL + "/_moba/admin/logout-all")
	if err != nil {
		return err
	}
	r.Body.Close()
	if r.StatusCode == 200 {
		return errors.New("odjava svih sesija radi i preko GET zahteva")
	}
	if r, err := t.admin.Get(t.gwURL + "/_moba/admin/state"); err != nil || r.StatusCode != 200 {
		return errors.New("GET na odjavu svih je ipak odjavio upravljanje")
	} else {
		r.Body.Close()
	}
	return nil
}

func (t *selfTest) adminBlock() error {
	if err := t.needAdmin(); err != nil {
		return err
	}
	if err := expectOK(t.adminPost(t.admin, "/account", map[string]any{"site": t.site(), "action": "block"}, true)); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/")
	if err != nil {
		return err
	}
	if a.code == 200 && strings.Contains(a.body, "VERZIJA") {
		return errors.New("blokiran sajt se i dalje prikazuje")
	}
	if err := expectOK(t.adminPost(t.admin, "/account", map[string]any{"site": t.site(), "action": "unblock"}, true)); err != nil {
		return err
	}
	return until(10*time.Second, "sajt posle odblokiranja", func() bool {
		a, err := t.page(t.site(), "/")
		return err == nil && a.code == 200 && strings.Contains(a.body, "VERZIJA")
	})
}

func (t *selfTest) adminName() error {
	if err := t.needAdmin(); err != nil {
		return err
	}
	name := "dodeljeno-ime"
	if err := expectOK(t.adminPost(t.admin, "/account", map[string]any{"site": t.site(), "action": "name", "name": name}, true)); err != nil {
		return err
	}
	if err := expectPage(t, 200, "VERZIJA", name, "/"); err != nil {
		return err
	}
	return until(10*time.Second, "Moba preuzima dodeljeno ime", func() bool {
		t.owner.mu.Lock()
		defer t.owner.mu.Unlock()
		return strings.Contains(t.owner.publicURL, name)
	})
}

// expect for (answer, error) pairs with status 200
func expectOK(a answer, err error) error { return expect(a, err, 200, "") }

func (t *selfTest) ipLimit() error {
	if err := t.needAdmin(); err != nil {
		return err
	}
	// the owner already opened one trial account from 127.0.0.1
	pub := func(i int) error {
		n, err := newNode(nodeConfig{dataDir: filepath.Join(t.root, fmt.Sprintf("probni-%d", i)), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
		if err != nil {
			return err
		}
		dir := filepath.Join(t.root, fmt.Sprintf("probni-sajt-%d", i))
		writeFiles(dir, map[string]string{"index.html": "<title>p</title><p>probni</p>"})
		if _, err := n.Publish(dir); err != nil {
			return err
		}
		if n.publishWarn != "" {
			return errors.New(n.publishWarn)
		}
		return nil
	}
	for i := 2; i <= 3; i++ {
		if err := pub(i); err != nil {
			return fmt.Errorf("probni nalog %d je odbijen: %v", i, err)
		}
	}
	if err := pub(4); err == nil {
		return errors.New("četvrti probni nalog sa iste adrese je prihvaćen")
	} else if !strings.Contains(err.Error(), "probnih naloga") {
		return fmt.Errorf("četvrti nalog je odbijen sa neočekivanom porukom: %v", err)
	}
	p := t.g.accounts.Policy()
	p.IPLimits = map[string]int{"127.0.0.1": 10}
	if err := expectOK(t.adminPost(t.admin, "/policy", p, true)); err != nil {
		return err
	}
	if err := pub(5); err != nil {
		return fmt.Errorf("izuzetak za adresu ne radi: %v", err)
	}
	return nil
}

func (t *selfTest) gatewayBackup() error {
	if _, err := os.Stat(filepath.Join(t.root, "kapija", "oauth.json")); err != nil {
		os.WriteFile(filepath.Join(t.root, "kapija", "oauth.json"), []byte(`{"google_secret":"x"}`), 0o600)
		defer os.Remove(filepath.Join(t.root, "kapija", "oauth.json"))
	}
	plain, err := archiveDataDir(filepath.Join(t.root, "kapija"), true)
	if err != nil {
		return err
	}
	// a file that cannot be read makes the backup fail (no backup with silent holes)
	archiveReadFile = func(p string) ([]byte, error) {
		if strings.HasSuffix(p, ".json") {
			return nil, fs.ErrPermission
		}
		return os.ReadFile(p) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	}
	_, err = archiveDataDir(filepath.Join(t.root, "kapija"), true)
	archiveReadFile = os.ReadFile
	if err == nil || !strings.Contains(err.Error(), "nije potpuna") {
		return fmt.Errorf("kopija sa nečitljivim fajlom nije prijavila grešku: %v", err)
	}
	for _, secret := range []string{"admin.key", "admin-2fa.json", "notify.json", "oauth.json"} {
		if tarHas(plain, secret) {
			return fmt.Errorf("rezervna kopija sadrži %s", secret)
		}
	}
	blob, err := encryptBackup("proba-lozinka-123", plain)
	if err != nil {
		return err
	}
	if bytes.Contains(blob, []byte(t.site())) {
		return errors.New("šifrovana kopija sadrži čitljiv tekst")
	}
	if _, err := decryptBackup("pogresna-lozinka", blob); err == nil {
		return errors.New("kopija se otvara pogrešnom lozinkom")
	}
	back, err := decryptBackup("proba-lozinka-123", blob)
	if err != nil {
		return err
	}
	if !bytes.Equal(back, plain) {
		return errors.New("otvorena kopija se ne poklapa sa originalom")
	}
	// the local copy (stays on the server) holds everything, also the operator's key
	if all, err := archiveDataDirMode(filepath.Join(t.root, "kapija"), archiveAll); err != nil || !tarHas(all, "admin.key") {
		return fmt.Errorf("lokalna kopija nema ključ za upravljanje: %v", err)
	}
	// the restore drill: a temporary gateway from the copy, every site opened
	dir, _ := os.MkdirTemp("", "moba-st-kopija-")
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "k.mobakapija")
	os.WriteFile(file, blob, 0o600)
	rep, err := checkGatewayBackup(file, "proba-lozinka-123")
	if err != nil || !rep.OK || rep.Sites == 0 || rep.SitesOK != rep.Sites || !strings.Contains(rep.Format, "GCM") {
		return fmt.Errorf("proba oporavka nije prošla: %v %+v", err, rep)
	}
	if rep, err := checkGatewayBackup(file, "pogresna-lozinka"); err == nil || rep.OK {
		return errors.New("proba oporavka prolazi sa pogrešnom lozinkom")
	}
	// a copy in which a site's file is missing: the check must say so
	{
		var b bytes.Buffer
		gz := gzip.NewWriter(&b)
		tw := tar.NewWriter(gz)
		zr, _ := gzip.NewReader(bytes.NewReader(plain))
		tr := tar.NewReader(zr)
		dropped := false
		for {
			h, err := tr.Next()
			if err != nil {
				break
			}
			body, _ := io.ReadAll(tr)
			if !dropped && strings.HasPrefix(h.Name, "cache/") && strings.HasSuffix(h.Name, "/files/index.html") {
				dropped = true
				continue
			}
			tw.WriteHeader(h)
			tw.Write(body)
		}
		tw.Close()
		gz.Close()
		if !dropped {
			return errors.New("u kopiji za probu nema index.html nijednog sajta")
		}
		broken, _ := encryptBackup("proba-lozinka-123", b.Bytes())
		bf := filepath.Join(dir, "pokvarena.mobakapija")
		os.WriteFile(bf, broken, 0o600)
		if rep, _ := checkGatewayBackup(bf, "proba-lozinka-123"); rep.OK || len(rep.Problems) == 0 {
			return fmt.Errorf("kopija sa sajtom bez fajla je prošla probu: %+v", rep)
		}
	}
	bad := append([]byte{}, blob...)
	bad[len(bad)/2] ^= 1
	os.WriteFile(file, bad, 0o600)
	if rep, err := checkGatewayBackup(file, "proba-lozinka-123"); err == nil || rep.OK {
		return errors.New("izmenjena kopija nije otkrivena")
	}
	// the older local copies (tar -C DATA . | openssl enc -aes-256-cbc -pbkdf2 -iter 600000 -md sha256) still open
	{
		var b bytes.Buffer
		gz := gzip.NewWriter(&b)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755})
		zr, _ := gzip.NewReader(bytes.NewReader(plain))
		tr := tar.NewReader(zr)
		for {
			h, err := tr.Next()
			if err != nil {
				break
			}
			body, _ := io.ReadAll(tr)
			if dir := filepath.ToSlash(filepath.Dir(h.Name)); dir != "." {
				tw.WriteHeader(&tar.Header{Name: "./" + dir + "/", Typeflag: tar.TypeDir, Mode: 0o755})
			}
			h.Name = "./" + h.Name
			tw.WriteHeader(h)
			tw.Write(body)
		}
		tw.Close()
		gz.Close()
		plain = b.Bytes()
	}
	salt := []byte("12345678")
	kiv, _ := pbkdf2.Key(sha256.New, "proba-lozinka-123", salt, 600000, 48)
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	pt := append(append([]byte{}, plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	ct := make([]byte, len(pt))
	blk, _ := aes.NewCipher(kiv[:32])
	cipher.NewCBCEncrypter(blk, kiv[32:]).CryptBlocks(ct, pt)
	os.WriteFile(file, append(append([]byte("Salted__"), salt...), ct...), 0o600)
	if _, err := checkGatewayBackup(file, "pogresna-lozinka"); err == nil || !strings.Contains(err.Error(), "pogrešna lozinka") {
		return fmt.Errorf("stara kopija sa pogrešnom lozinkom: %v", err)
	}
	if rep, err := checkGatewayBackup(file, "proba-lozinka-123"); err != nil || !rep.OK || !strings.Contains(rep.Format, "openssl") || rep.Sites == 0 {
		return fmt.Errorf("stara lokalna kopija se ne otvara: %v %+v", err, rep)
	}
	return nil
}

func (t *selfTest) unpublish() error {
	if err := t.owner.Unpublish(); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/")
	if err != nil {
		return err
	}
	if a.code == 200 && strings.Contains(a.body, "VERZIJA") {
		return errors.New("uklonjen sajt se i dalje prikazuje")
	}
	return nil
}

func (t *selfTest) neighbourDrops() error {
	if t.neigh == nil {
		return errors.New("nema komšije (prethodni korak)")
	}
	t.neigh.replicateOnce()
	return until(15*time.Second, "komšija briše kopiju", func() bool {
		return t.neigh.store.Get(t.site()) == nil
	})
}

func (t *selfTest) republish() error {
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	return until(10*time.Second, "sajt ponovo na mreži", func() bool {
		a, err := t.page(t.site(), "/")
		return err == nil && a.code == 200 && strings.Contains(a.body, "VERZIJA-2")
	})
}

func tarHas(tgz []byte, name string) bool {
	zr, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return false
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			return false
		}
		if filepath.Base(h.Name) == name {
			return true
		}
	}
}

// ---------- publishing only the changed files ----------

func (t *selfTest) deltaPublish() error {
	full, err := t.owner.store.Bundle(t.site())
	if err != nil {
		return err
	}
	os.WriteFile(filepath.Join(t.siteDir(), "onama.html"), []byte(`<!doctype html><title>O nama</title><meta name="description" content="o nama"><p>O nama IZMENA-DELTA</p>`), 0o644) // #nosec G306 -- privremeni fajl selftesta
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	if t.owner.publishWarn != "" {
		return errors.New(t.owner.publishWarn)
	}
	if err := expectPage(t, 200, "IZMENA-DELTA", t.site(), "/onama.html"); err != nil {
		return err
	}
	if err := expectPage(t, 200, "", t.site(), "/veliki.bin"); err != nil {
		return fmt.Errorf("fajl koji nije poslat ponovo: %v", err)
	}
	t.owner.mu.Lock()
	sent := t.owner.lastUpload
	t.owner.mu.Unlock()
	if sent <= 0 || sent*10 > int64(len(full)) {
		return fmt.Errorf("poslato %d bajtova, a ceo paket ima %d: nije poslat samo izmenjeni deo", sent, len(full))
	}
	// the same version again (e.g. after reconnecting) sends nothing
	t.owner.mu.Lock()
	t.owner.lastUpload = -1
	t.owner.mu.Unlock()
	if err := t.owner.uploadOwn(); err != nil {
		return err
	}
	t.owner.mu.Lock()
	again := t.owner.lastUpload
	t.owner.mu.Unlock()
	if again != -1 {
		return fmt.Errorf("ista verzija je ponovo poslata (%d bajtova)", again)
	}
	return nil
}

func (t *selfTest) deltaNeighbour() error {
	resp, err := stClient.Get(t.gwURL + "/_moba/api/bundle/" + t.site())
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	m, files, err := readBundle(bytes.NewReader(raw), 200<<20)
	if err != nil {
		return fmt.Errorf("paket za komšije nije ceo i ispravan: %v", err)
	}
	if len(files) != len(m.Files) || !strings.Contains(string(files["onama.html"]), "IZMENA-DELTA") {
		return errors.New("paket za komšije nema sve fajlove nove verzije")
	}
	return nil
}

func (t *selfTest) deltaForged() error {
	raw, err := t.owner.store.Bundle(t.site())
	if err != nil {
		return err
	}
	m, _, err := readBundle(bytes.NewReader(raw), 200<<20)
	if err != nil {
		return err
	}
	// a signed version listing a file the gateway never received, sent without it
	m2 := *m
	m2.Files = map[string]FileEntry{}
	for k, v := range m.Files {
		m2.Files[k] = v
	}
	m2.Files["nepoznat.html"] = FileEntry{SHA256: strings.Repeat("ab", 32), Size: 10}
	m2.Version = time.Now().UnixNano()
	m2.Sig = ""
	m2.Sig = signManifest(t.owner.id, &m2)
	part, err := packBundle(&m2, map[string][]byte{})
	if err != nil {
		return err
	}
	resp, err := stClient.Post(t.gwURL+"/_moba/api/publish?delta=1", "application/gzip", bytes.NewReader(part))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		return errors.New("kapija je prihvatila verziju sa fajlom koji nema")
	}
	// and a different site cannot borrow this site's files
	other, _ := loadOrCreateIdentity(filepath.Join(t.root, "drugi"))
	m3 := *m
	m3.Site, m3.PubKey, m3.Version, m3.Sig = other.SiteID(), other.PubB64(), time.Now().UnixNano(), ""
	m3.Sig = signManifest(other, &m3)
	part, _ = packBundle(&m3, map[string][]byte{})
	resp, err = stClient.Post(t.gwURL+"/_moba/api/publish?delta=1", "application/gzip", bytes.NewReader(part))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		return errors.New("tuđi sajt je preuzeo fajlove ovog sajta")
	}
	return nil
}

// ---------- preview links ----------

func (t *selfTest) previewLabel() (string, error) {
	t.owner.mu.Lock()
	pl := t.owner.settings.Preview
	t.owner.mu.Unlock()
	if pl == nil {
		return "", errors.New("Moba nema link za pregled")
	}
	u, err := url.Parse(pl.URL)
	if err != nil {
		return "", err
	}
	host := u.Hostname()
	if !strings.HasPrefix(host, previewPrefix) || !strings.HasSuffix(host, "."+t.domain) {
		return "", fmt.Errorf("neočekivana adresa pregleda: %s", pl.URL)
	}
	return strings.TrimSuffix(host, "."+t.domain), nil
}

func (t *selfTest) previewLink() error {
	dir := filepath.Join(t.root, "pregled")
	if err := writeFiles(dir, siteFiles("VERZIJA-PREGLED")); err != nil {
		return err
	}
	liveBefore := t.g.store.Get(t.site()).Manifest.Version
	pl, err := t.owner.MakePreview(dir, 3)
	if err != nil {
		return err
	}
	if d := time.Until(time.Unix(pl.Until, 0)); d < 71*time.Hour || d > 73*time.Hour {
		return fmt.Errorf("link važi %s, a traženo je 3 dana", d.Round(time.Hour))
	}
	label, err := t.previewLabel()
	if err != nil {
		return err
	}
	a, err := t.page(label, "/")
	if err := expect(a, err, 200, "VERZIJA-PREGLED"); err != nil {
		return err
	}
	if !strings.Contains(a.hdr.Get("X-Robots-Tag"), "noindex") {
		return errors.New("pregled nema X-Robots-Tag: noindex")
	}
	if b, _ := t.page(t.site(), "/"); strings.Contains(b.body, "VERZIJA-PREGLED") {
		return errors.New("pregled je završio na pravom sajtu")
	}
	if st := t.g.store.Get(t.site()); st.Manifest.Version != liveBefore {
		return errors.New("pravljenje pregleda je promenilo objavljenu verziju")
	}
	if t.neigh != nil && t.neigh.store.Get(t.site()) != nil {
		if t.neigh.store.Get(t.site()).Manifest.Version > liveBefore {
			return errors.New("komšija je dobio verziju iz pregleda")
		}
	}
	if _, err := t.owner.ClaimName(previewPrefix + "moje"); err == nil {
		return errors.New("ime „pregled-…“ je prihvaćeno")
	}
	return nil
}

func (t *selfTest) previewForm() error {
	label, err := t.previewLabel()
	if err != nil {
		return err
	}
	before, _ := t.owner.msgs.List()
	a, err := t.visit("POST", label, "/_forms/kontakt", formBody(url.Values{"ime": {"Klijent"}, "poruka": {"IZ-PREGLEDA"}}),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err := expect(a, err, 200, "pregled"); err != nil {
		return err
	}
	time.Sleep(1500 * time.Millisecond)
	if l, _ := t.owner.msgs.List(); len(l) != len(before) {
		return errors.New("poruka iz pregleda je stigla vlasniku")
	}
	return nil
}

func (t *selfTest) previewStop() error {
	label, err := t.previewLabel()
	if err != nil {
		return err
	}
	if err := expectPage(t, 404, "", previewPrefix+"pogresan0kod0", "/"); err != nil {
		return fmt.Errorf("pogrešan link: %v", err)
	}
	if err := t.owner.StopPreview(); err != nil {
		return err
	}
	if err := expectPage(t, 404, "", label, "/"); err != nil {
		return fmt.Errorf("uklonjen link: %v", err)
	}
	if t.g.previews.store.Get(t.site()) != nil {
		return errors.New("kapija je zadržala fajlove pregleda")
	}
	return nil
}

// ---------- scheduled publishing ----------

func (t *selfTest) scheduled() error {
	dir := filepath.Join(t.root, "zakazano")
	if err := writeFiles(dir, siteFiles("VERZIJA-ZAKAZANA")); err != nil {
		return err
	}
	at := time.Now().Add(3 * time.Second)
	si, err := t.owner.Schedule(dir, at)
	if err != nil {
		return err
	}
	if a, _ := t.page(t.site(), "/"); strings.Contains(a.body, "VERZIJA-ZAKAZANA") {
		return errors.New("zakazana verzija se vidi pre vremena")
	}
	if err := t.ownerOffline(); err != nil {
		return err
	}
	defer func() { // whatever happens, the owner comes back for the next steps
		if t.stopped {
			t.owner.SetGateway(t.gwURL)
			until(20*time.Second, "vlasnik ponovo povezan", t.owner.isConnected)
			t.stopped = false
		}
	}()
	if err := until(15*time.Second, "objava u zadato vreme", func() bool {
		a, err := t.page(t.site(), "/")
		return err == nil && strings.Contains(a.body, "VERZIJA-ZAKAZANA")
	}); err != nil {
		return err
	}
	if time.Now().Before(at.Truncate(time.Second)) { // the time is kept to the second
		return errors.New("objavljeno pre zadatog vremena")
	}
	if err := t.owner.SetGateway(t.gwURL); err != nil {
		return err
	}
	t.stopped = false
	if err := until(20*time.Second, "vlasnik ponovo povezan", t.owner.isConnected); err != nil {
		return err
	}
	t.owner.checkSchedule()
	st := t.owner.store.Get(t.site())
	if st == nil || st.Manifest.Version != si.Version {
		return errors.New("Moba vlasnika nije preuzela zakazanu verziju")
	}
	t.owner.mu.Lock()
	left := t.owner.settings.Scheduled
	t.owner.mu.Unlock()
	if left != nil {
		return errors.New("Moba i dalje prikazuje zakazanu objavu")
	}
	return expectPage(t, 200, "VERZIJA-ZAKAZANA", t.site(), "/")
}

func (t *selfTest) scheduleCancel() error {
	dir := filepath.Join(t.root, "zakazano")
	writeFiles(dir, siteFiles("VERZIJA-OTKAZANA"))
	if _, err := t.owner.Schedule(dir, time.Now().Add(-time.Hour)); err == nil {
		return errors.New("prihvaćeno vreme u prošlosti")
	}
	if _, err := t.owner.Schedule(dir, time.Now().Add(3*time.Second)); err != nil {
		return err
	}
	if err := t.owner.CancelSchedule(); err != nil {
		return err
	}
	time.Sleep(4 * time.Second)
	if a, _ := t.page(t.site(), "/"); strings.Contains(a.body, "VERZIJA-OTKAZANA") {
		return errors.New("otkazana objava je ipak objavljena")
	}
	if _, has := t.g.schedules.Get(t.site()); has {
		return errors.New("kapija je zadržala otkazanu objavu")
	}
	return nil
}

// ---------- private sites ----------

const stPassword = "tajna-lozinka-7"

func (t *selfTest) privateOn() error {
	if err := t.owner.SetPrivate(true, "kratk"); err == nil {
		return errors.New("prihvaćena prekratka lozinka")
	}
	if err := t.owner.SetPrivate(true, stPassword); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/")
	if err := expect(a, err, 401, "Privatan sajt"); err != nil {
		return err
	}
	if strings.Contains(a.body, "VERZIJA") {
		return errors.New("stranica privatnog sajta se vidi bez lozinke")
	}
	if !strings.Contains(a.body, "pw-eye") {
		return errors.New("na stranici za lozinku nema dugmeta za prikaz lozinke")
	}
	if b, _ := t.page(t.site(), "/_data/ponuda"); b.code != 401 {
		return fmt.Errorf("javni podaci privatnog sajta bez lozinke: %d", b.code)
	}
	if b, _ := t.visit("POST", t.site(), "/_forms/kontakt", formBody(url.Values{"ime": {"x"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); b.code != 401 {
		return fmt.Errorf("forma privatnog sajta bez lozinke: %d", b.code)
	}
	if b, _ := t.page("", "/_moba/api/bundle/"+t.site()); b.code == 200 {
		return errors.New("paket privatnog sajta se može preuzeti")
	}
	for _, e := range t.g.catalog() {
		if e.Site == t.site() {
			return errors.New("privatan sajt je u spisku za komšije")
		}
	}
	if hit := grepDir(filepath.Join(t.root, "kapija"), stPassword); hit != "" {
		return errors.New("lozinka je na kapiji u čitljivom obliku: " + hit)
	}
	if hit := grepDir(t.owner.dataDir, stPassword); hit != "" {
		return errors.New("lozinka je sačuvana u Mobi u čitljivom obliku: " + hit)
	}
	return nil
}

func (t *selfTest) login(pw string) (answer, error) {
	return t.visit("POST", t.site(), "/_moba/pristup", formBody(url.Values{"lozinka": {pw}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
}

func (t *selfTest) privateLogin() error {
	a, err := t.login("pogresna-lozinka")
	if err := expect(a, err, 401, "nije tačna"); err != nil {
		return err
	}
	a, err = t.login(stPassword)
	if err != nil {
		return err
	}
	if a.code != http.StatusSeeOther {
		return fmt.Errorf("tačna lozinka: očekivano preusmeravanje, stiglo %d", a.code)
	}
	var cookie string
	for _, c := range (&http.Response{Header: a.hdr}).Cookies() {
		if c.Name == privateCookie {
			cookie = c.Name + "=" + c.Value
			if !c.HttpOnly {
				return errors.New("kolačić nije HttpOnly")
			}
		}
	}
	if cookie == "" {
		return errors.New("posle tačne lozinke nema kolačića")
	}
	b, err := t.visit("GET", t.site(), "/", nil, map[string]string{"Cookie": cookie})
	if err := expect(b, err, 200, "VERZIJA"); err != nil {
		return err
	}
	// a cookie changed by hand (longer validity) does not work
	parts := strings.SplitN(strings.TrimPrefix(cookie, privateCookie+"="), ".", 2)
	forged := privateCookie + "=" + strconv.FormatInt(time.Now().Add(9999*time.Hour).Unix(), 10) + "." + parts[1]
	if c, _ := t.visit("GET", t.site(), "/", nil, map[string]string{"Cookie": forged}); c.code == 200 {
		return errors.New("izmenjen kolačić je prihvaćen")
	}
	// the neighbour gives up its copy
	t.neigh.replicateOnce()
	return until(10*time.Second, "komšija briše kopiju privatnog sajta", func() bool { return t.neigh.store.Get(t.site()) == nil })
}

func (t *selfTest) privateLimit() error {
	for i := 0; i < 12; i++ {
		t.login("pogresna-" + strconv.Itoa(i))
	}
	a, err := t.login(stPassword)
	if err != nil {
		return err
	}
	if a.code != http.StatusTooManyRequests {
		return fmt.Errorf("posle 12 pogrešnih pokušaja: %d (treba 429)", a.code)
	}
	t.g.private.mu.Lock()
	t.g.private.tries = map[string][]time.Time{}
	t.g.private.mu.Unlock()
	return nil
}

func (t *selfTest) privateOff() error {
	if err := t.owner.SetPrivate(false, ""); err != nil {
		return err
	}
	if err := expectPage(t, 200, "VERZIJA", t.site(), "/"); err != nil {
		return err
	}
	t.neigh.replicateOnce()
	return until(15*time.Second, "komšija ponovo čuva kopiju", func() bool { return t.neigh.store.Get(t.site()) != nil })
}

// ---------- custom domains ----------

var (
	stTXT     sync.Map // "_moba.<domain>" → value (the test's DNS)
	stCNAME   sync.Map // host → CNAME target
	stIPs     sync.Map // host → []string
	stUnreach atomic.Bool
	stCertTTL atomic.Int64 // seconds the fake certificate is still valid
)

func (t *selfTest) fakeDNS() {
	t.g.lookupTXT = func(name string) ([]string, error) {
		if v, ok := stTXT.Load(name); ok {
			return []string{v.(string)}, nil
		}
		return nil, errors.New("no such host")
	}
	t.g.lookupNS = func(name string) ([]string, error) {
		switch name {
		case "mojafirma.test":
			return []string{"ns1.loopia.se", "ns2.loopia.se"}, nil
		case "oblak.test":
			return []string{"ana.ns.cloudflare.com"}, nil
		case "slobodan-domen.test":
			return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
		}
		return nil, errors.New("no such host")
	}
	t.g.lookupCNAME = func(host string) (string, error) {
		if v, ok := stCNAME.Load(host); ok {
			return v.(string), nil
		}
		return "", nil
	}
	t.g.lookupIPs = func(host string) ([]string, error) {
		if v, ok := stIPs.Load(host); ok {
			return v.([]string), nil
		}
		if strings.HasSuffix(host, "mojafirma.test") || strings.HasSuffix(host, "stara-firma.test") || strings.HasPrefix(host, domainsTarget+".") {
			return []string{"127.0.0.1"}, nil
		}
		return nil, errors.New("no such host")
	}
	t.g.lookupMX = func(name string) ([]string, error) {
		if name == "mojafirma.test" {
			return []string{"mail.mojafirma.test"}, nil
		}
		return nil, errors.New("no such host")
	}
	stCertTTL.Store(60 * 86400)
	t.g.certCheck = func(host string) (int64, string, error) {
		if !strings.HasSuffix(host, "mojafirma.test") {
			return 0, "", errors.New("no such host")
		}
		return time.Now().Unix() + stCertTTL.Load(), "Let's Encrypt", nil
	}
	// "the domain points here": both variants of mojafirma.test reach this gateway
	t.g.httpCheck = func(host, p string) (string, error) {
		if !(strings.HasSuffix(host, "mojafirma.test") || strings.HasSuffix(host, "stara-firma.test")) || stUnreach.Load() {
			return "", errors.New("no such host")
		}
		req, _ := http.NewRequest("GET", t.gwURL+p, nil)
		req.Host = host
		resp, err := stClient.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return strings.TrimSpace(string(b)), nil
	}
}

func (t *selfTest) hostGet(host, p string) (answer, error) {
	req, _ := http.NewRequest("GET", t.gwURL+p, nil)
	req.Host = host
	req.Header.Set("User-Agent", browserUA)
	resp, err := stClient.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return answer{resp.StatusCode, string(b), resp.Header}, nil
}

func (t *selfTest) domainNoTXT() error {
	t.fakeDNS()
	di, err := t.owner.domainCall(signDomainReq(t.owner.id, "www.mojafirma.test", false, false))
	if err != nil {
		return err
	}
	if di.State == "ok" {
		return errors.New("domen je povezan bez TXT zapisa")
	}
	if di.TXTName != "_moba.www.mojafirma.test" || di.TXTValue != "moba="+t.site() || di.Target != "domeni."+t.domain {
		return fmt.Errorf("uputstvo za DNS nije dobro: %+v", di)
	}
	if di.ApexRecord != "" {
		return fmt.Errorf("Loopia nema CNAME za domen bez www, a Moba kaže %q", di.ApexRecord)
	}
	if di.MX != "mail.mojafirma.test" || di.Unregistered {
		return fmt.Errorf("Moba ne upozorava da na domenu radi mejl (MX %q)", di.MX)
	}
	if di.Zone != "mojafirma.test" || di.Host != "www" || di.TXTHost != "_moba.www" || di.Provider != "Loopia" || di.ProviderHow == "" {
		return fmt.Errorf("uputstvo za DNS provajdera nije dobro: zona %q, ime %q, TXT ime %q, provajder %q", di.Zone, di.Host, di.TXTHost, di.Provider)
	}
	if a, _ := t.hostGet("www.mojafirma.test", "/"); a.code != 404 {
		return fmt.Errorf("nepovezan domen daje %d", a.code)
	}
	return nil
}

func (t *selfTest) domainOK() error {
	stTXT.Store("_moba.www.mojafirma.test", "moba="+t.site())
	di, err := t.owner.domainCall(signDomainReq(t.owner.id, "www.mojafirma.test", false, false))
	if err != nil {
		return err
	}
	if di.State != "ok" || di.Alt != "mojafirma.test" {
		return fmt.Errorf("domen nije povezan: %+v", di)
	}
	a, err := t.hostGet("www.mojafirma.test", "/")
	if err := expect(a, err, 200, "VERZIJA"); err != nil {
		return err
	}
	b, _ := t.hostGet("mojafirma.test", "/onama.html?x=1")
	if b.code != 301 || b.hdr.Get("Location") != "https://www.mojafirma.test/onama.html?x=1" {
		return fmt.Errorf("druga varijanta: %d → %s", b.code, b.hdr.Get("Location"))
	}
	for host, want := range map[string]int{"www.mojafirma.test": 200, "mojafirma.test": 200, "tudji-domen.test": 404} {
		c, _ := t.page("", "/_moba/api/domain-ok?domain="+host)
		if c.code != want {
			return fmt.Errorf("Caddy pitanje za %s: %d (treba %d)", host, c.code, want)
		}
	}
	t.owner.mu.Lock()
	d := t.owner.settings.Domain
	t.owner.mu.Unlock()
	if d == nil || d.URL != "https://www.mojafirma.test/" {
		return errors.New("Moba ne prikazuje povezan domen")
	}
	if d.CertUntil < time.Now().Unix()+50*86400 || d.CertIssuer != "Let's Encrypt" || d.Problem != "" {
		return fmt.Errorf("Moba ne vidi https sertifikat domena: do %d, izdavač %q, problem %q", d.CertUntil, d.CertIssuer, d.Problem)
	}
	return nil
}

func (t *selfTest) domainForeign() error {
	other, _ := loadOrCreateIdentity(filepath.Join(t.root, "drugi"))
	b, _ := json.Marshal(signDomainReq(other, "www.mojafirma.test", false, false))
	resp, err := stClient.Post(t.gwURL+"/_moba/api/domain", "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		return errors.New("tuđi sajt je preuzeo domen")
	}
	// a signed request with the domain changed afterwards
	req := signDomainReq(t.owner.id, "www.mojafirma.test", false, false)
	req.Domain = "www.drugi-domen.test"
	b, _ = json.Marshal(req)
	resp, err = stClient.Post(t.gwURL+"/_moba/api/domain", "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		return fmt.Errorf("izmenjen zahtev: %d (treba 403)", resp.StatusCode)
	}
	return nil
}

func (t *selfTest) domainRedirect() error {
	if _, err := t.owner.domainCall(signDomainReq(t.owner.id, "www.mojafirma.test", true, false)); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/onama.html")
	if err != nil {
		return err
	}
	if a.code != 301 || a.hdr.Get("Location") != "https://www.mojafirma.test/onama.html" {
		return fmt.Errorf("adresa na kapiji: %d → %s", a.code, a.hdr.Get("Location"))
	}
	if _, err := t.owner.domainCall(signDomainReq(t.owner.id, "www.mojafirma.test", false, false)); err != nil {
		return err
	}
	return expectPage(t, 200, "VERZIJA", t.site(), "/")
}

func (t *selfTest) domainLost() error {
	stTXT.Delete("_moba.www.mojafirma.test")
	e, ok := t.g.domains.BySite(t.site())
	if !ok {
		return errors.New("nema domena")
	}
	now := time.Now().Unix()
	e.Checked, e.Missing = now-90000, 0
	t.g.domains.put(e)
	t.g.domainTick() // first day without the record: still works
	if a, _ := t.hostGet("www.mojafirma.test", "/"); a.code != 200 {
		return errors.New("domen je isključen već prvog dana bez TXT zapisa")
	}
	if di, _ := t.owner.domainCall(signDomainReq(t.owner.id, "", false, false)); di == nil || di.TXTMissing == 0 {
		return errors.New("Moba ne vidi da je TXT zapis nestao")
	}
	t.owner.mu.Lock()
	al := t.owner.settings.DomainAlert
	t.owner.mu.Unlock()
	if al != "txt" {
		return fmt.Errorf("Moba nije upozorila da je TXT zapis nestao (%q)", al)
	}
	e, _ = t.g.domains.BySite(t.site())
	e.Checked, e.Missing = now-90000, now-4*86400
	t.g.domains.put(e)
	t.g.domainTick()
	if a, _ := t.hostGet("www.mojafirma.test", "/"); a.code != 404 {
		return fmt.Errorf("domen bez TXT zapisa 4 dana i dalje radi (%d)", a.code)
	}
	if _, err := t.owner.domainCall(signDomainReq(t.owner.id, "", false, true)); err != nil {
		return err
	}
	if _, ok := t.g.domains.BySite(t.site()); ok {
		return errors.New("domen nije odvezan")
	}
	return nil
}

// ---------- images, expiry, entry links ----------

// testPhoto: a 3000×1500 JPEG as phones make it: stored sideways, with EXIF
// orientation 6 ("turn 90° to the right").
func testPhoto() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 3000, 1500))
	for y := 0; y < 1500; y++ {
		for x := 0; x < 3000; x++ {
			o := (y*3000 + x) * 4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(x/12), uint8(y/6), uint8((x*y)>>9), 255 // #nosec G115 -- probna slika, vrednosti su namerno odsečene na bajt
		}
	}
	for y := 0; y < 90; y++ { // top-left corner red: after turning it is top-right
		for x := 0; x < 90; x++ {
			o := (y*3000 + x) * 4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2] = 255, 0, 0
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: 97})
	b := buf.Bytes()
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1, byte((len(seg) + 2) >> 8), byte(len(seg) + 2)} // #nosec G115 -- probna slika, vrednosti su namerno odsečene na bajt
	out := append([]byte{}, b[:2]...)
	out = append(out, app1...)
	out = append(out, seg...)
	return append(out, b[2:]...)
}

func (t *selfTest) imageOpt() error {
	photo := testPhoto()
	p := filepath.Join(t.siteDir(), "slike", "foto.jpg")
	os.MkdirAll(filepath.Dir(p), 0o755)                   // #nosec G301 -- privremeni folder selftesta
	if err := os.WriteFile(p, photo, 0o644); err != nil { // #nosec G306 -- privremeni fajl selftesta
		return err
	}
	defer os.RemoveAll(filepath.Dir(p))
	// On by default: a fresh Moba optimizes without any setting.
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/slike/foto.jpg")
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	if len(a.body) >= len(photo)*9/10 {
		return fmt.Errorf("slika nije manja: %d → %d bajtova", len(photo), len(a.body))
	}
	img, err := jpeg.Decode(strings.NewReader(a.body))
	if err != nil {
		return fmt.Errorf("objavljena slika nije ispravan JPEG: %v", err)
	}
	r := img.Bounds()
	if r.Dx() != 1000 || r.Dy() != 2000 {
		return fmt.Errorf("dimenzije %d×%d, a treba 1000×2000 (okrenuto i smanjeno)", r.Dx(), r.Dy())
	}
	if rr, gg, bb, _ := img.At(r.Dx()-10, 10).RGBA(); rr>>8 < 120 || gg>>8 > 120 || bb>>8 > 120 {
		return errors.New("slika nije okrenuta kako treba (crveni ugao nije gore desno)")
	}
	if jpegOrientation([]byte(a.body)) != 1 {
		return errors.New("u objavljenoj slici je ostao EXIF zapis")
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, photo) { // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
		return errors.New("original u folderu je izmenjen")
	}
	// Turned off by the owner: the original goes out unchanged.
	t.owner.mu.Lock()
	t.owner.settings.NoOptimizeImages = true
	t.owner.mu.Unlock()
	defer func() {
		t.owner.mu.Lock()
		t.owner.settings.NoOptimizeImages = false
		t.owner.mu.Unlock()
	}()
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	a, err = t.page(t.site(), "/slike/foto.jpg")
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	if a.body != string(photo) {
		return errors.New("optimizacija je isključena, a slika je ipak izmenjena")
	}
	return nil
}

func (t *selfTest) pageExpiry() error {
	past := time.Now().Add(-time.Hour).Format("2006-01-02 15:04")
	future := time.Now().Add(48 * time.Hour).Format("2006-01-02")
	writeFiles(t.siteDir(), map[string]string{
		"akcija.html": `<!doctype html><title>Akcija</title><meta name="description" content="a"><meta name="moba-expires" content="` + past + `"><p>STARA-AKCIJA</p>`,
		"nova.html":   `<!doctype html><title>Nova</title><meta name="description" content="n"><meta name="moba-expires" content="` + future + `"><p>NOVA-AKCIJA</p>`,
	})
	defer os.Remove(filepath.Join(t.siteDir(), "akcija.html"))
	defer os.Remove(filepath.Join(t.siteDir(), "nova.html"))
	// The check before publishing warns about the page that already expired, not the other one.
	rep, err := checkSite(t.siteDir())
	if err != nil {
		return err
	}
	warned := map[string]bool{}
	for _, i := range rep.Issues {
		if strings.Contains(i.Msg, "moba-expires") {
			warned[i.File] = true
		}
	}
	if !warned["akcija.html"] || warned["nova.html"] {
		return fmt.Errorf("provera sajta i rok važenja stranica: %v", warned)
	}
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/akcija.html")
	if err != nil {
		return err
	}
	if a.code != http.StatusGone || strings.Contains(a.body, "STARA-AKCIJA") {
		return fmt.Errorf("istekla stranica: %d", a.code)
	}
	return expectPage(t, 200, "NOVA-AKCIJA", t.site(), "/nova.html")
}

func (t *selfTest) accessLinks() error {
	if err := t.owner.SetPrivate(true, stPassword); err != nil {
		return err
	}
	defer t.owner.SetPrivate(false, "")
	pl, err := t.owner.AccessLink(3, false)
	if err != nil {
		return err
	}
	u, err := url.Parse(pl.URL)
	if err != nil {
		return err
	}
	a, err := t.visit("GET", t.site(), u.RequestURI(), nil, nil)
	if err != nil {
		return err
	}
	if a.code != http.StatusSeeOther {
		return fmt.Errorf("link za ulaz: %d (treba preusmeravanje)", a.code)
	}
	var cookie string
	for _, c := range (&http.Response{Header: a.hdr}).Cookies() {
		if c.Name == privateCookie {
			cookie = c.Name + "=" + c.Value
		}
	}
	if cookie == "" {
		return errors.New("link za ulaz nije dao kolačić")
	}
	if b, _ := t.visit("GET", t.site(), "/", nil, map[string]string{"Cookie": cookie}); b.code != 200 || !strings.Contains(b.body, "VERZIJA") {
		return fmt.Errorf("posle linka za ulaz: %d", b.code)
	}
	if _, err := t.owner.AccessLink(0, true); err != nil {
		return err
	}
	if b, _ := t.visit("GET", t.site(), "/", nil, map[string]string{"Cookie": cookie}); b.code == 200 {
		return errors.New("posle poništavanja link i dalje otvara sajt")
	}
	if b, _ := t.visit("GET", t.site(), u.RequestURI(), nil, nil); b.code == http.StatusSeeOther {
		return errors.New("poništen link i dalje pušta unutra")
	}
	return nil
}

func (t *selfTest) siteExpiry() error {
	if err := t.owner.SetExpire(time.Now().Add(-time.Minute).Unix()); err == nil {
		return errors.New("prihvaćeno vreme uklanjanja u prošlosti")
	}
	if err := t.owner.SetExpire(time.Now().Add(3 * time.Second).Unix()); err != nil {
		return err
	}
	if err := expectPage(t, 200, "VERZIJA", t.site(), "/"); err != nil {
		return fmt.Errorf("sajt je uklonjen pre vremena: %v", err)
	}
	if err := until(15*time.Second, "uklanjanje u zadato vreme", func() bool {
		a, err := t.page(t.site(), "/")
		return err == nil && !strings.Contains(a.body, "VERZIJA")
	}); err != nil {
		return err
	}
	t.owner.checkExpire()
	t.owner.mu.Lock()
	un, ex := t.owner.settings.Unpublished, t.owner.settings.Expire
	t.owner.mu.Unlock()
	if !un || ex != 0 {
		return errors.New("Moba nije zabeležila da je sajt uklonjen")
	}
	if t.g.copyGoals.Get(t.site()) != 0 {
		return errors.New("uklonjen sajt je zadržao cilj za broj kopija")
	}
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	return until(10*time.Second, "sajt ponovo na mreži", func() bool {
		a, err := t.page(t.site(), "/")
		return err == nil && a.code == 200 && strings.Contains(a.body, "VERZIJA")
	})
}

func (t *selfTest) copyGoal() error {
	holders := func(site string) (int, int) {
		for _, e := range t.g.catalog() {
			if e.Site == site {
				return e.Holders, e.Want
			}
		}
		return -1, 0
	}
	// Another site, X, placed straight into the gateway (no new trial account).
	idX, err := loadOrCreateIdentity(filepath.Join(t.root, "sajt-x"))
	if err != nil {
		return err
	}
	dirX := filepath.Join(t.root, "sajt-x-fajlovi")
	writeFiles(dirX, map[string]string{"index.html": "<title>X</title><p>SAJT-X</p>"})
	rawX, _, err := buildBundle(idX, "", dirX, 50<<20, nil, nil, nil)
	if err != nil {
		return err
	}
	x := idX.SiteID()
	if _, err := t.g.store.Put(rawX); err != nil {
		return err
	}
	defer t.g.store.Remove(x)
	if t.neigh == nil {
		return errors.New("nema komšije iz ranijeg koraka")
	}
	t.neigh.replicateOnce()
	// A second neighbour with room for one copy only, holding X.
	n2, err := newTestNode(filepath.Join(t.root, "komsija-2"), t.gwURL, true)
	if err != nil {
		return err
	}
	if err := until(15*time.Second, "povezivanje druge komšije", n2.isConnected); err != nil {
		return err
	}
	n2.mu.Lock()
	n2.settings.ReplicaMax = 1
	n2.mu.Unlock()
	n2.replMu.Lock() // a copy taken on connecting is replaced by X
	for _, s := range n2.replicaList() {
		n2.store.Remove(s)
	}
	_, err = n2.store.Put(rawX)
	n2.replMu.Unlock()
	if err != nil {
		return err
	}
	n2.announce()
	n2has := func(site string) bool {
		t.g.mu.RLock()
		defer t.g.mu.RUnlock()
		for s := range t.g.sessions {
			if s.site == n2.id.SiteID() && s.hasReplica(site) {
				return true
			}
		}
		return false
	}
	if err := until(10*time.Second, "kapija vidi kopije druge komšije", func() bool { return n2has(x) && !n2has(t.site()) }); err != nil {
		return err
	}
	base, _ := holders(t.site())
	if base < 1 || base >= 3 {
		return fmt.Errorf("sajt vlasnika čuva %d komšija, a za ovaj korak treba 1 ili 2", base)
	}
	// Without a goal a full neighbour keeps what it has.
	n2.replicateOnce()
	if n2.store.Get(t.site()) != nil || n2.store.Get(x) == nil {
		return errors.New("puna komšija je zamenila kopiju iako vlasnik nije tražio više kopija")
	}
	if err := t.owner.SetCopyGoal(9); err == nil {
		return errors.New("prihvaćen cilj od 9 kopija")
	}
	if err := t.owner.SetCopyGoal(3); err != nil {
		return err
	}
	cat := t.g.catalog()
	if len(cat) == 0 || cat[0].Site != t.site() || cat[0].Want != 3 {
		return fmt.Errorf("sajt kome fale kopije nije prvi u katalogu: %+v", cat)
	}
	raw, err := t.owner.fetchOwnerStats()
	if err != nil {
		return err
	}
	var r OwnerReport
	if json.Unmarshal(raw, &r) != nil || r.Want != 3 {
		return errors.New("statistika za vlasnika ne pokazuje cilj za broj kopija")
	}
	// X also asks for 2 copies and has exactly 2: no copy of X may be given away.
	t.g.copyGoals.Set(x, 2)
	n2.replicateOnce()
	if n2.store.Get(x) == nil {
		return errors.New("puna komšija je dala kopiju sajta koji ima tačno onoliko kopija koliko traži")
	}
	t.g.copyGoals.Set(x, 0)
	// The catalog order itself: the site below its goal comes before a site with fewer copies.
	order := []CatalogEntry{{Site: "a", Holders: 0}, {Site: "b", Holders: 2, Want: 5}}
	sortCatalog(order)
	if order[0].Site != "b" {
		return errors.New("katalog ne stavlja na prvo mesto sajt kome fale kopije")
	}
	// Now the full neighbour drops X (two copies, needs one) and keeps the owner's site.
	n2.replicateOnce()
	if n2.store.Get(t.site()) == nil || n2.store.Get(x) != nil {
		return errors.New("puna komšija nije napravila mesto sajtu kome fale kopije")
	}
	if err := until(10*time.Second, "kapija vidi novu kopiju", func() bool {
		a, _ := holders(t.site())
		b, _ := holders(x)
		return a == base+1 && b == 1
	}); err != nil {
		a, _ := holders(t.site())
		b, _ := holders(x)
		return fmt.Errorf("%v (kopije vlasnikovog sajta %d, a treba %d; sajta X %d, a treba 1)", err, a, base+1, b)
	}
	// Stable: X now has only the copy it needs, so nothing more moves.
	n2.replicateOnce()
	if n2.store.Get(t.site()) == nil || n2.store.Get(x) != nil {
		return errors.New("kopije se premeštaju u krug")
	}
	return nil
}

func (t *selfTest) splashFrames() error {
	const sz = 120
	a, b := splashFrame(sz, 0.1, 1), splashFrame(sz, 0.7, 1)
	opaque, diff := 0, 0
	for i := range a {
		if a[i]>>24 > 200 {
			opaque++
		}
		if a[i] != b[i] {
			diff++
		}
	}
	if opaque < sz*sz/2 {
		return fmt.Errorf("znak je skoro prazan (%d neprovidnih tačaka)", opaque)
	}
	if a[0]>>24 != 0 {
		return errors.New("uglovi prozora nisu providni")
	}
	if diff < 100 {
		return errors.New("znak se ne pomera (animacija stoji)")
	}
	for _, p := range splashFrame(sz, 0.4, 0) {
		if p != 0 {
			return errors.New("posle bleđenja znak nije potpuno nestao")
		}
	}
	return nil
}

func (t *selfTest) panelTabs() error {
	// small things of the panel (0.12.3): the menu stays on top, the width does not jump with
	// a scroll bar, the form help starts closed, the editor can be closed, the password can be shown,
	// the tab icon is redrawn from the mark when the state changes
	for _, c := range [][2]string{
		{".topbar{position:sticky;top:0", "gornja traka nije zalepljena na vrhu"}, {".sidenav{position:sticky;top:0;height:100vh", "leva lista nije zalepljena"},
		// 0.19.1: nothing shrinks on scroll, the content takes the whole width, other sites right under the current one, the SEO report
		{"main>section{max-width:none}", "sadržaj ne zauzima celu širinu"},
		{"if(SITES.length){m.appendChild(mk('div','sitesH',", "sajtovi u Mobi nisu odmah ispod tekućeg sajta"}, {"g.innerHTML=icon('swap');it.appendChild(g)", "drugi sajtovi nemaju znak za prelazak"},
		{"pdf.onclick=()=>{try{seoPrint(r,stt)}", "SEO analiza ne može da se izveze u PDF"}, {"html.printing #seoPrint,html.printing #seoPrint *{visibility:visible!important}", "SEO izveštaj se ne vidi pri štampi"},
		{".ovch{height:clamp(120px,calc(100vh - 525px),420px)}", "Pregled ne staje na ekran"},
		// 0.20.1: on a phone nothing goes past the right edge, and the top bar stays sticky (clip, not a scroll container)
		{"body{overflow-x:hidden;overflow-x:clip}", "telo panela pravi okvir za pomeranje (traka se ne lepi na telefonu)"}, {`<div class="row mtools"`, "alatke poruka ne prelaze u novi red"},
		{".mtools,.mtools>.row{flex-wrap:wrap", "alatke poruka izlaze van ekrana"}, {".mh .due{display:block;margin-left:0;white-space:normal}", "rok porudžbine izlazi van ekrana na telefonu"},
		{"table.bk,table.bk tbody,table.bk tr,table.bk td{display:block;width:100%}", "termini su na telefonu široka tabela"},
		// 0.20.2: the menu of the site holds only what is common to all sites (account, login and 2FA, recovery key, phone)
		{"T('Zajedničko za sve sajtove','Common to all sites')", "meni sajta nema zajednička podešavanja"}, {"T('Prijava i 2FA','Login and 2FA')", "u meniju nema prijave i 2FA"},
		{"goCard('pc','nalogBox')", "u meniju nema naloga"}, {"goCard('pc','recCard')", "u meniju nema ključa za oporavak"},
		{"html{scrollbar-gutter:stable}", "širina sadržaja skače kad se pojavi traka za pomeranje"},
		{"Zatvori uređivač", "uređivač formi nema dugme za zatvaranje"},
		{"ic.replaceWith(n)", "ikonica kartice se ne crta ponovo"},
	} {
		if !strings.Contains(panelHTML, c[0]) {
			return errors.New(c[1])
		}
	}
	if strings.Contains(panelHTML, "item('msg',T('Poruke','Messages')") || strings.Contains(panelHTML, "item('up',T('Moj sajt'") {
		return errors.New("u meniju sajta su opet stavke jednog sajta (one su u levoj listi)")
	}
	if strings.Contains(panelHTML, "h.classList.add('sc')") {
		return errors.New("leva lista i traka se menjaju pri skrolovanju")
	}
	if strings.Contains(panelHTML, `<details open><summary class="muted">Kako da dodam formu na sajt?`) {
		return errors.New("pomoć „Kako da dodam formu“ nije skupljena")
	}
	if !strings.Contains(loginHTML, `id="pwShow"`) || !strings.Contains(loginHTML, "i.type=v?'text':'password'") {
		return errors.New("na prijavi u Mobu lozinka ne može da se prikaže")
	}
	if !strings.Contains(loginHTML, `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 12s3.6-7 10-7`) || !strings.Contains(loginHTML, ".pwwrap .pwshow{position:absolute;right:5px;top:50%;transform:translateY(-50%);width:36px") {
		return errors.New("prikaz lozinke na prijavi nije ikonica oka u polju")
	}
	// most visited pages in the panel: the page's title, read from the site folder
	dir, _ := t.owner.sourceDir()
	idx, _ := os.ReadFile(filepath.Join(dir, "index.html")) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	m := titleRe.FindSubmatch(idx)
	if m == nil {
		return errors.New("probni sajt nema naslov na index.html")
	}
	outside := filepath.Join(filepath.Dir(dir), "van-sajta.html")    // a page next to the site folder must not be read
	os.WriteFile(outside, []byte("<title>VAN-SAJTA</title>"), 0o644) // #nosec G306 -- privremeni fajl selftesta
	defer os.Remove(outside)
	out := string(t.owner.withPageTitles([]byte(`{"days":[],"pages":[{"k":"/","n":3},{"k":"/index","n":2},{"k":"/nema.html","n":1},{"k":"/../van-sajta.html","n":1},{"k":"…","n":1}]}`)))
	want := `{"k":"/","n":3,"t":` + strconv.Quote(strings.TrimSpace(string(m[1])))
	if !strings.Contains(out, want) || !strings.Contains(out, `{"k":"/index","n":2,"t":`) || strings.Count(out, `"t":`) != 2 || !strings.Contains(out, `"days":[]`) {
		return fmt.Errorf("najposećenije stranice u Mobi nemaju naslove: %s", out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr := l.Addr().String()
	l.Close()
	go t.owner.servePanel(addr)
	t.panelAddr = addr
	base := "http://" + addr
	var page string
	if err := until(5*time.Second, "panel se otvara", func() bool {
		r, err := stClient.Get(base + "/")
		if err != nil {
			return false
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		page = string(b)
		return r.StatusCode == 200
	}); err != nil {
		return err
	}
	// "Otvori Mobu" on the gateway's site: a link from another site opens the page,
	// but another site still cannot read the panel's data or open it in a frame.
	for _, c := range []struct {
		path, mode, dest string
		want             int
	}{
		{"/", "navigate", "document", 200},
		{"/api/status", "navigate", "document", 403},
		{"/", "navigate", "iframe", 403},
		{"/", "cors", "empty", 403},
		{"/", "cors", "document", 403},
		{"/", "no-cors", "script", 403},
	} {
		req, _ := http.NewRequest("GET", base+c.path, nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Sec-Fetch-Mode", c.mode)
		req.Header.Set("Sec-Fetch-Dest", c.dest)
		r, err := stClient.Do(req)
		if err != nil {
			return err
		}
		r.Body.Close()
		if r.StatusCode != c.want {
			return fmt.Errorf("zahtev sa drugog sajta %s (%s/%s): %d, a treba %d", c.path, c.mode, c.dest, r.StatusCode, c.want)
		}
	}
	// Inter: the panel and the management page serve it themselves (no outside fonts)
	for _, u := range []string{base + "/fonts/inter-latin-wght-normal.woff2", base + "/fonts/inter-latin-wght-italic.woff2", t.gwURL + "/_moba/fonts/inter-latin-ext-wght-normal.woff2", t.gwURL + "/_moba/fonts/inter-latin-wght-italic.woff2"} {
		r, err := stClient.Get(u)
		if err != nil {
			return err
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != 200 || !bytes.HasPrefix(b, []byte("wOF2")) || !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
			return fmt.Errorf("font %s: %d", u, r.StatusCode)
		}
	}
	if !strings.Contains(adminHTML, `font-family:"Inter";src:url(/_moba/fonts/inter-latin-wght-italic.woff2)`) || !strings.Contains(loginHTML, `font-family:"Inter"`) {
		return errors.New("stranica za upravljanje ili prijava u Mobu ne koristi Inter")
	}
	// zvaničan znak je „moba“ malim slovima (kao na sajtu); drugačije ime proizvoda ostaje kako je upisano
	if !strings.Contains(page, `<h1 id="prod" data-product="Moba">moba</h1>`) || !strings.Contains(page, "function wordmark(p){return p==='Moba'?'moba':p}") ||
		!strings.Contains(page, "txt($('prod'),wordmark(b.product))") || !strings.Contains(page, ".sn-brand h1,header h1{font:italic 800 22px/1 var(--head);letter-spacing:-.03em") ||
		!strings.Contains(loginHTML, "<div><h1>moba</h1>") {
		return errors.New("znak u panelu ili na prijavi nije „moba“ malim slovima")
	}
	// 0.19.0: the left list (like the gateway's management) with the overview first
	tabs := []string{"over", "home", "domain", "stats", "seo", "msgs", "forms", "book", "data", "pc", "phone", "mesh", "help"}
	for _, id := range tabs {
		if !strings.Contains(page, `data-t="`+id+`"`) || !strings.Contains(page, `<section id="t-`+id+`"`) {
			return fmt.Errorf("nema kartice %q", id)
		}
		if id != "help" && !strings.Contains(page, "{tab:'"+id+"'") {
			return fmt.Errorf("pomoć ne opisuje karticu %q", id)
		}
	}
	if !strings.Contains(page, `<section id="t-over"><div id="ovBox"></div></section>`) || !strings.Contains(page, `<aside class="sidenav" id="sidenav"`) || !strings.Contains(page, `data-t="msgs" data-f="orders"`) {
		return errors.New("nema leve liste, Pregleda ili Porudžbina")
	}
	// Publishing: "Tvoj sajt" first, with the name above the folder (0.19.0); Kapija after the history
	home := page[strings.Index(page, `<section id="t-home"`):]
	homeSec := home[:strings.Index(home, "</section>")]
	if i := strings.Index(homeSec, "<h2>"); i < 0 || !strings.HasPrefix(homeSec[i:], "<h2>Tvoj sajt</h2>") {
		return errors.New("Tvoj sajt nije prva kartica na Objavi")
	}
	if a, b, c := strings.Index(homeSec, `id="nameRow"`), strings.Index(homeSec, `id="dir"`), strings.Index(homeSec, "<h2>Pristup sajtu</h2>"); a < 0 || a > b || b > c {
		return errors.New("izbor imena nije u kartici Tvoj sajt, iznad foldera")
	}
	if a, b := strings.Index(homeSec, `id="histCard"`), strings.Index(homeSec, "<h2>Kapija</h2>"); a < 0 || b < a {
		return errors.New("Kapija nije posle istorije")
	}
	if !strings.Contains(page, "const own=!!(d&&d.state==='ok'&&d.domain),nr=$('nameRow')") || !strings.Contains(page, "$('name').disabled=own") {
		return errors.New("izbor imena nije isključen dok je sajt na sopstvenom domenu")
	}
	if !strings.Contains(page, "el:'nameRow',n:'1/4'") || !strings.Contains(page, `id="dmBuy"`) {
		return errors.New("vodič nema korak za ime sajta ili nema dugmeta Kupi domen")
	}
	for _, h := range []string{`id="nameRow"`, "<h2>Pristup sajtu</h2>"} {
		if i := strings.Index(homeSec, h); i < 0 || i > strings.Index(homeSec, `id="histCard"`) {
			return fmt.Errorf("%s nije na prvoj kartici iznad istorije", h)
		}
	}
	domSec := page[strings.Index(page, `<section id="t-domain"`):]
	domSec = domSec[:strings.Index(domSec, "</section>")]
	if !strings.Contains(domSec, "<h2>Sopstveni domen</h2>") || strings.Count(domSec, "<h2>") != 1 {
		return errors.New("kartica Sopstveni domen ne sadrži samo sopstveni domen")
	}
	// what lives where (0.10.32): copies with the neighbours, forms and bookings on their own tabs, mail account on This computer
	section := func(id string) string {
		x := page[strings.Index(page, `<section id="t-`+id+`"`):]
		return x[:strings.Index(x, "</section>")]
	}
	for id, hs := range map[string][]string{"pc": {"<h2>Mejl nalog i obaveštenja</h2>", `id="bkCard"`}, "mesh": {"<h2>Komšije</h2>", "<h2>Kopije kod komšija</h2>"}, "phone": {`id="phoneCard"`}, "seo": {`id="seoCard"`}, "forms": {`id="feBox"`, "<h2>Predlozi sa sajta</h2>", `id="bizBox"`}, "book": {"<h2>Rezervacije termina</h2>"}, "msgs": {"<h2>Poruke sa sajta"}, "data": {"<h2>Podaci (baza)"}} {
		for _, h := range hs {
			if !strings.Contains(section(id), h) {
				return fmt.Errorf("kartica %q nema %s", id, h)
			}
		}
	}
	if strings.Contains(section("stats"), "Kopije kod komšija") || strings.Count(section("data"), "<h2>") != 1 {
		return errors.New("statistika ili podaci i dalje sadrže stvari koje su premeštene")
	}
	if !strings.Contains(page, "summary','helphd'") || !strings.Contains(page, "x.grp.open=!!w&&") {
		return errors.New("celine u pomoći nisu zatvorene dok se ne otvore")
	}
	if !strings.Contains(page, `s.version!==window._ver){location.reload()`) {
		return errors.New("panel se ne osveži sam kad nova verzija Mobe preuzme")
	}
	if !strings.Contains(page, "function markState") || !strings.Contains(page, ".mark.down{filter:grayscale(1)") {
		return errors.New("znak u zaglavlju ne postaje siv kad Moba ne odgovara")
	}
	if !strings.Contains(page, `id="tourBox"`) || !strings.Contains(page, "function tourStart") {
		return errors.New("nema vodiča za prvu objavu")
	}
	// the guide waits for "Next" at every step (no jumping ahead by itself) and can go back
	if !strings.Contains(page, `id="tourBack"`) || strings.Contains(page, "done:()=>") {
		return errors.New("vodič ne čeka „Dalje“ na svakom koraku ili nema „Nazad“")
	}
	status := func() (bool, error) {
		r, err := stClient.Get(base + "/api/status")
		if err != nil {
			return false, err
		}
		defer r.Body.Close()
		var s struct {
			Settings struct {
				TourDone bool `json:"tour_done"`
			} `json:"settings"`
		}
		return s.Settings.TourDone, json.NewDecoder(r.Body).Decode(&s)
	}
	if done, err := status(); err != nil || done {
		return fmt.Errorf("vodič je označen kao završen pre nego što je pokrenut (%v)", err)
	}
	req, _ := http.NewRequest("POST", base+"/api/settings", strings.NewReader(`{"tour_done":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Moba-Panel", panelToken)
	r, err := stClient.Do(req)
	if err != nil {
		return err
	}
	r.Body.Close()
	if done, err := status(); err != nil || !done {
		return fmt.Errorf("završen vodič se ne pamti (%v)", err)
	}
	return nil
}

func (t *selfTest) domainDiagnose() error {
	want := "moba=" + t.site()
	ask := func(domain string) (*DomainInfo, error) {
		return t.owner.domainCall(signDomainReq(t.owner.id, domain, false, false))
	}
	check := func(what string, di *DomainInfo, err error, needs ...string) error {
		if err != nil {
			return err
		}
		if di.State == "ok" {
			return fmt.Errorf("%s: domen je povezan", what)
		}
		for _, n := range needs {
			if !strings.Contains(di.Err+" | "+di.ErrEN, n) {
				return fmt.Errorf("%s: poruka ne kaže %q: %s", what, n, di.Err)
			}
		}
		return nil
	}
	// the panel added the zone again: _moba.www.mojafirma.test.mojafirma.test
	stTXT.Store("_moba.www.mojafirma.test.mojafirma.test", want)
	di, err := ask("www.mojafirma.test")
	stTXT.Delete("_moba.www.mojafirma.test.mojafirma.test")
	if err := check("TXT pod pogrešnim imenom", di, err, "samo _moba.www", "only _moba.www"); err != nil {
		return err
	}
	stTXT.Store("_moba.www.mojafirma.test", "moba=pogresno")
	di, err = ask("www.mojafirma.test")
	stTXT.Delete("_moba.www.mojafirma.test")
	if err := check("pogrešna vrednost TXT zapisa", di, err, "moba=pogresno", want); err != nil {
		return err
	}
	// a domain behind the Cloudflare proxy
	stTXT.Store("_moba.www.oblak.test", want)
	stIPs.Store("www.oblak.test", []string{"104.16.1.1"})
	di, err = ask("www.oblak.test")
	if err := check("Cloudflare proxy", di, err, "Cloudflare", "DNS only"); err != nil {
		return err
	}
	if di.ApexRecord != "CNAME" {
		return fmt.Errorf("Cloudflare dozvoljava CNAME i za domen bez www, a Moba kaže %q", di.ApexRecord)
	}
	if !di.Proxied || di.Provider != "Cloudflare" || !strings.Contains(di.Err, "zapisa za www") {
		return fmt.Errorf("Cloudflare: proxy %v, provajder %q, poruka %s", di.Proxied, di.Provider, di.Err)
	}
	// a CNAME left pointing at the old hosting
	stTXT.Store("_moba.www.drugo.test", want)
	stCNAME.Store("www.drugo.test", "stari-hosting.test")
	stIPs.Store("www.drugo.test", []string{"5.6.7.8"})
	di, err = ask("www.drugo.test")
	if err := check("CNAME na starom hostingu", di, err, "stari-hosting.test", "domeni."+t.domain); err != nil {
		return err
	}
	// a domain nobody has bought yet
	di, err = ask("www.slobodan-domen.test")
	if err := check("neregistrovan domen", di, err, "nije registrovan", "slobodan-domen.test"); err != nil {
		return err
	}
	if !di.Unregistered || di.Registrable != "slobodan-domen.test" {
		return fmt.Errorf("Moba ne vidi da je domen slobodan (%v, %q)", di.Unregistered, di.Registrable)
	}
	if registrable("www.mojafirma.co.rs") != "mojafirma.co.rs" || registrable("blog.mojafirma.rs") != "mojafirma.rs" {
		return errors.New("pogrešno ime koje se kupuje (registrable)")
	}
	for _, k := range []string{"_moba.www.oblak.test", "_moba.www.drugo.test"} {
		stTXT.Delete(k)
	}
	_, err = t.owner.domainCall(signDomainReq(t.owner.id, "", false, true))
	return err
}

func (t *selfTest) domainHealth() error {
	var mails []string
	var mu sync.Mutex
	alerts := 0
	origMail := sendAlertMail
	sendAlertMail = func(m MailSettings, subject, body string) error {
		mu.Lock()
		mails = append(mails, subject+"\n"+body)
		mu.Unlock()
		return nil
	}
	t.owner.mu.Lock()
	origSettings := t.owner.settings.Mail
	t.owner.settings.Mail = MailSettings{Enabled: true, Host: "smtp.test", Port: 587, To: "vlasnik@mojafirma.test"}
	t.owner.OnAlert = func(title, msg string) { mu.Lock(); alerts++; mu.Unlock() }
	t.owner.mu.Unlock()
	defer func() {
		sendAlertMail = origMail
		stUnreach.Store(false)
		stCertTTL.Store(60 * 86400)
		t.owner.mu.Lock()
		t.owner.settings.Mail = origSettings
		t.owner.OnAlert = nil
		t.owner.mu.Unlock()
	}()
	tick := func() {
		e, _ := t.g.domains.BySite(t.site())
		e.Checked = time.Now().Unix() - 90000
		t.g.domains.put(e)
		t.g.domainTick()
	}
	status := func() *DomainInfo {
		di, _ := t.owner.domainCall(signDomainReq(t.owner.id, "", false, false))
		return di
	}
	count := func() (int, int) {
		time.Sleep(200 * time.Millisecond) // mail and notification go out in the background
		mu.Lock()
		defer mu.Unlock()
		return len(mails), alerts
	}
	// the domain stops reaching the gateway
	stUnreach.Store(true)
	tick()
	di := status()
	if di == nil || di.State != "ok" || di.Problem == "" {
		return fmt.Errorf("kapija ne vidi da domen ne stiže do nje: %+v", di)
	}
	if a, _ := t.hostGet("www.mojafirma.test", "/"); a.code != 200 {
		return errors.New("problem sa DNS-om je isključio domen (treba samo da upozori)")
	}
	status() // asked again: no second message
	if m, a := count(); m != 1 || a != 1 {
		return fmt.Errorf("posle problema: %d mejlova i %d obaveštenja (treba po 1)", m, a)
	}
	mu.Lock()
	first := mails[0]
	mu.Unlock()
	if !strings.Contains(first, "www.mojafirma.test") {
		return errors.New("mejl ne kaže koji domen")
	}
	// it works again
	stUnreach.Store(false)
	tick()
	if di := status(); di == nil || di.Problem != "" {
		return errors.New("problem je ostao i kad je domen proradio")
	}
	if !strings.Contains(t.owner.logText(), "ponovo radi") {
		return errors.New("Moba ne kaže da domen ponovo radi")
	}
	// the certificate is not renewed in time
	stCertTTL.Store(5 * 86400)
	tick()
	if di := status(); di == nil || !strings.Contains(di.Problem, "ističe") {
		return fmt.Errorf("kapija ne upozorava na sertifikat koji ističe: %+v", di)
	}
	if m, _ := count(); m != 2 {
		return fmt.Errorf("za sertifikat koji ističe: %d mejlova (treba ukupno 2)", m)
	}
	stCertTTL.Store(60 * 86400)
	tick()
	status()
	return nil
}

func (n *Node) logText() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return strings.Join(n.log, "\n")
}

func (t *selfTest) autoSitemap() error {
	// on the custom domain: addresses on the domain, every page, not 404.html
	a, err := t.hostGet("www.mojafirma.test", "/sitemap.xml")
	if err := expect(a, err, 200, "<urlset"); err != nil {
		return err
	}
	if !strings.Contains(a.body, "://www.mojafirma.test/</loc>") || !strings.Contains(a.body, "://www.mojafirma.test/onama.html</loc>") || strings.Contains(a.body, "404.html") {
		return fmt.Errorf("sitemap.xml na domenu nije dobar: %s", short(a.body))
	}
	a, err = t.hostGet("www.mojafirma.test", "/robots.txt")
	if err := expect(a, err, 200, "Sitemap: "); err != nil {
		return err
	}
	if !strings.Contains(a.body, "://www.mojafirma.test/sitemap.xml") {
		return fmt.Errorf("robots.txt ne pokazuje na sitemap na domenu: %s", a.body)
	}
	// through the gateway address: the sitemap still names the domain, and every page says
	// (HTTP header) that its real address is on the domain
	a, err = t.page(t.site(), "/sitemap.xml")
	if err := expect(a, err, 200, "https://www.mojafirma.test/onama.html</loc>"); err != nil {
		return fmt.Errorf("sitemap preko adrese na kapiji: %v", err)
	}
	a, err = t.page(t.site(), "/onama.html")
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	if l := a.hdr.Get("Link"); l != `<https://www.mojafirma.test/onama.html>; rel="canonical"` {
		return fmt.Errorf("stranica preko adrese na kapiji ne upućuje na domen: Link %q", l)
	}
	if a, _ := t.hostGet("www.mojafirma.test", "/onama.html"); a.hdr.Get("Link") != "" {
		return errors.New("stranica na samom domenu ima suvišno upućivanje")
	}
	// the site's own sitemap.xml wins
	writeFiles(t.siteDir(), map[string]string{"sitemap.xml": "<urlset>MOJ-SITEMAP</urlset>"})
	defer func() {
		os.Remove(filepath.Join(t.siteDir(), "sitemap.xml"))
		t.owner.Publish(t.siteDir())
	}()
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	a, err = t.hostGet("www.mojafirma.test", "/sitemap.xml")
	return expect(a, err, 200, "MOJ-SITEMAP")
}

func (t *selfTest) replaceOld() error {
	if t.panelAddr == "" {
		return errors.New("panel nije pokrenut u ranijem koraku")
	}
	panelURL := "http://" + t.panelAddr + "/"
	tokFile := filepath.Join(t.root, "panel.token")
	origPath, origQuit, origVer := panelTokenPath, quitApp, myVersion
	var quits atomic.Int32
	panelTokenPath = func() string { return tokFile }
	quitApp = func() { quits.Add(1) }
	defer func() { panelTokenPath, quitApp, myVersion = origPath, origQuit, origVer }()
	savePanelToken()
	if askOlderToQuit(panelURL) {
		return errors.New("ista verzija je zatvorila Mobu koja radi")
	}
	myVersion = "99.0.0" // this Moba is newer than the running one
	os.Remove(tokFile)   // a Moba before 0.10.20 leaves no key: older, but cannot be asked
	if older, agreed := olderRunning(panelURL); !older || agreed {
		return fmt.Errorf("Moba bez ključa: starija %v, pristala %v (treba starija, nije pristala)", older, agreed)
	}
	os.WriteFile(tokFile, []byte("pogresan-kljuc"), 0o600)
	if askOlderToQuit(panelURL) {
		return errors.New("Moba se zatvorila na zahtev sa pogrešnim ključem")
	}
	savePanelToken()
	// also when the running Moba's panel has a password (0.10.29 could not be replaced then)
	if _, err := t.owner.SetPanelPassword("", "lozinka-za-proveru"); err != nil {
		return err
	}
	defer t.owner.removePanelAuth("selftest: lozinka panela uklonjena")
	if !askOlderToQuit(panelURL) {
		return errors.New("starija Moba sa lozinkom na panelu nije pristala da se zatvori")
	}
	if err := until(3*time.Second, "starija Moba se zatvara", func() bool { return quits.Load() == 1 }); err != nil {
		return err
	}
	if !strings.Contains(t.owner.logText(), "ova ("+origVer+") se zatvara") {
		return errors.New("u dnevniku nema zašto se Moba zatvorila")
	}
	return nil
}

func (t *selfTest) domainExtra() error {
	const x = "www.stara-firma.test"
	extra := func(d string, remove bool) (*DomainInfo, error) {
		return t.owner.domainCall(signDomainExtra(t.owner.id, d, remove))
	}
	find := func(di *DomainInfo, d string) *ExtraInfo {
		for i := range di.Extra {
			if di.Extra[i].Domain == d {
				return &di.Extra[i]
			}
		}
		return nil
	}
	ok := func(host string) int {
		r, err := stClient.Get(t.gwURL + "/_moba/api/domain-ok?domain=" + host)
		if err != nil {
			return 0
		}
		r.Body.Close()
		return r.StatusCode
	}
	// without its TXT record it waits, with a precise reason
	di, err := extra(x, false)
	if err != nil {
		return err
	}
	if e := find(di, x); e == nil || e.State != "pending" || !strings.Contains(e.Err, "TXT") || e.TXTHost != "_moba.www" {
		return fmt.Errorf("dodatni domen bez TXT zapisa: %+v", e)
	}
	if a, _ := t.hostGet(x, "/"); a.code != 404 {
		return errors.New("dodatni domen bez TXT zapisa već vodi na sajt")
	}
	stTXT.Store("_moba."+x, "moba="+t.site())
	defer stTXT.Delete("_moba." + x)
	if di, err = extra(x, false); err != nil {
		return err
	}
	if e := find(di, x); e == nil || e.State != "ok" || e.Alt != "stara-firma.test" {
		return fmt.Errorf("dodatni domen sa TXT zapisom nije povezan: %+v", e)
	}
	for _, h := range []string{x, "stara-firma.test"} {
		a, _ := t.hostGet(h, "/onama.html?x=1")
		if a.code != 301 || a.hdr.Get("Location") != "https://www.mojafirma.test/onama.html?x=1" {
			return fmt.Errorf("%s ne preusmerava na glavni domen: %d %s", h, a.code, a.hdr.Get("Location"))
		}
		if ok(h) != 200 {
			return fmt.Errorf("Caddy ne dobija dozvolu za sertifikat za %s", h)
		}
	}
	// the main domain is not an extra; a forged request and another site are refused
	if _, err := extra("www.mojafirma.test", false); err == nil {
		return errors.New("glavni domen je dodat kao dodatni")
	}
	r := signDomainExtra(t.owner.id, "www.nesto.test", false)
	r.Extra = "www.drugo-nesto.test"
	if _, err := t.owner.domainCall(r); err == nil {
		return errors.New("izmenjen zahtev za dodatni domen je prihvaćen")
	}
	if t.neigh != nil {
		if _, err := t.neigh.domainCall(signDomainExtra(t.neigh.id, x, false)); err == nil {
			return errors.New("drugi sajt je preuzeo tuđi dodatni domen")
		}
	}
	// removed: it leads nowhere again
	if di, err = extra(x, true); err != nil {
		return err
	}
	if find(di, x) != nil {
		return errors.New("uklonjen dodatni domen je ostao na spisku")
	}
	if a, _ := t.hostGet(x, "/"); a.code != 404 || ok(x) != 404 {
		return errors.New("uklonjen dodatni domen i dalje vodi na sajt")
	}
	return nil
}

func (t *selfTest) bookings() error {
	t.g.formLimit = newRateLimiter(10, 10*time.Minute) // a fresh limit for this step's many bookings
	all := [7][][2]int{}
	for d := range all {
		all[d] = [][2]int{{0, 24 * 60}}
	}
	cal := BookingCal{Name: "termini", Title: "Zakaži", TZ: "Europe/Belgrade", Hours: all, SlotMin: 60, Capacity: 1, DaysAhead: 3}
	bad := cal
	bad.SlotMin = 0
	if err := t.owner.SetBookingCal(bad); err == nil {
		return errors.New("prihvaćen kalendar sa terminom od 0 minuta")
	}
	if err := t.owner.SetBookingCal(cal); err != nil {
		return err
	}
	// a forged request (signed for other settings) is refused
	forged := signBookingReq(t.owner.id, BookingReq{Cal: &cal})
	more := cal
	more.Capacity = 50
	forged.Cal = &more
	raw, _ := json.Marshal(forged)
	if r, err := stClient.Post(t.gwURL+"/_moba/api/booking", "application/json", bytes.NewReader(raw)); err != nil || r.StatusCode != 403 {
		return fmt.Errorf("izmenjen zahtev za kalendar nije odbijen (%v)", err)
	}
	type slotList struct {
		OK   bool `json:"ok"`
		Days []struct {
			Slots []struct {
				T    int64 `json:"t"`
				Free int   `json:"free"`
			} `json:"slots"`
		} `json:"days"`
	}
	free := func() (map[int64]int, []int64, error) {
		a, err := t.page(t.site(), "/_book/termini?dana=3")
		if err := expect(a, err, 200, `"ok":true`); err != nil {
			return nil, nil, err
		}
		var l slotList
		json.Unmarshal([]byte(a.body), &l)
		m, order := map[int64]int{}, []int64{}
		for _, d := range l.Days {
			for _, s := range d.Slots {
				m[s.T] = s.Free
				order = append(order, s.T)
			}
		}
		return m, order, nil
	}
	book := func(v map[string]any) (answer, error) {
		b, _ := json.Marshal(v)
		return t.visit("POST", t.site(), "/_book/termini", bytes.NewReader(b), map[string]string{"Content-Type": "application/json"})
	}
	_, order, err := free()
	if err != nil {
		return err
	}
	if len(order) < 3 {
		return fmt.Errorf("premalo slobodnih termina: %d", len(order))
	}
	t0, t1 := order[0], order[1]
	const name = "Petar Proba-Rezervacija"
	a, err := book(map[string]any{"t": t0, "ime": name, "telefon": "060 123 4567", "napomena": "prvi put"})
	if err := expect(a, err, 201, `"code"`); err != nil {
		return fmt.Errorf("rezervacija: %v", err)
	}
	var res struct {
		Code  string `json:"code"`
		Label string `json:"label"`
	}
	json.Unmarshal([]byte(a.body), &res)
	if a, err := book(map[string]any{"t": t0, "ime": "Drugi", "email": "drugi@proba.test"}); expect(a, err, 409, "zauzet") != nil {
		return fmt.Errorf("isti termin je rezervisan dvaput: %d %s", a.code, a.body)
	}
	if m, _, _ := free(); m[t0] != 0 {
		return errors.New("zauzet termin se i dalje nudi kao slobodan")
	}
	for what, v := range map[string]map[string]any{
		"pola sata posle početka termina": {"t": t1 + 1800, "ime": "X", "telefon": "1"},
		"prošli termin":                   {"t": t0 - 2*3600, "ime": "X", "telefon": "1"},
		"posle dozvoljenih dana":          {"t": t0 + 10*86400, "ime": "X", "telefon": "1"},
		"bez telefona i mejla":            {"t": t1, "ime": "X"},
	} {
		if a, err := book(v); err != nil || a.code != 400 {
			return fmt.Errorf("prihvaćena rezervacija: %s (%d)", what, a.code)
		}
	}
	if a, err := book(map[string]any{"t": t1, "ime": "Robot", "telefon": "1", "_gotcha": "x"}); err != nil || a.code != 200 {
		return errors.New("robot (skriveno polje) nije dobio lažnu potvrdu")
	}
	if m, _, _ := free(); m[t1] != 1 {
		return errors.New("robot je zauzeo termin")
	}
	// the gateway keeps no name, only the taken slot and a hash of the code
	if raw, _ := os.ReadFile(filepath.Join(t.g.dataDir, "bookings", t.site()+".json")); len(raw) == 0 || strings.Contains(string(raw), name) || strings.Contains(string(raw), "060 123") || strings.Contains(string(raw), res.Code) {
		return errors.New("kapija čuva ime, telefon ili kod rezervacije otvoreno")
	}
	var entry BookingEntry
	if err := until(10*time.Second, "rezervacija stiže vlasniku", func() bool {
		for _, e := range t.owner.bookings.upcoming() {
			if e.Slot == t0 && e.Name == name && e.Phone == "060 123 4567" && e.Note == "prvi put" {
				entry = e
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}
	// the visitor checks and cancels with the code
	a, err = t.page(t.site(), "/_book/termini/kod?k="+url.QueryEscape(strings.ToLower(res.Code)))
	if err := expect(a, err, 200, res.Label); err != nil {
		return fmt.Errorf("provera koda: %v", err)
	}
	if a, err := t.visit("POST", t.site(), "/_book/termini/otkazi", strings.NewReader(`{"k":"POGRESAN-KOD"}`), map[string]string{"Content-Type": "application/json"}); err != nil || a.code != 404 {
		return errors.New("otkazivanje pogrešnim kodom nije odbijeno")
	}
	a, err = t.visit("POST", t.site(), "/_book/termini/otkazi", strings.NewReader(`{"k":"`+res.Code+`"}`), map[string]string{"Content-Type": "application/json"})
	if err := expect(a, err, 200, `"ok":true`); err != nil {
		return fmt.Errorf("otkazivanje kodom: %v", err)
	}
	if m, _, _ := free(); m[t0] != 1 {
		return errors.New("otkazan termin se nije oslobodio")
	}
	if err := until(10*time.Second, "vlasnik vidi da je kupac otkazao", func() bool {
		e, _ := t.owner.bookings.get(entry.ID)
		return e.State == "kupac"
	}); err != nil {
		return err
	}
	// the owner cancels a booking
	t.g.formLimit = newRateLimiter(10, 10*time.Minute)
	if a, err := book(map[string]any{"t": t0, "ime": "Ana", "email": "ana@proba.test"}); expect(a, err, 201, "") != nil {
		return errors.New("oslobođen termin ne može ponovo da se rezerviše")
	}
	var ana BookingEntry
	if err := until(10*time.Second, "nova rezervacija stiže vlasniku", func() bool {
		for _, e := range t.owner.bookings.upcoming() {
			if e.Name == "Ana" && e.State == "" {
				ana = e
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}
	if err := t.owner.CancelBooking(ana.ID); err != nil {
		return err
	}
	if err := t.owner.CancelBooking(ana.ID); err == nil {
		return errors.New("ista rezervacija je otkazana dvaput")
	}
	if m, _, _ := free(); m[t0] != 1 {
		return errors.New("termin koji je vlasnik otkazao se nije oslobodio")
	}
	// two places per slot: two bookings, the third is refused
	cal.Capacity = 2
	if err := t.owner.SetBookingCal(cal); err != nil {
		return err
	}
	for i, want := range []int{201, 201, 409} {
		if a, err := book(map[string]any{"t": t1, "ime": fmt.Sprintf("Gost %d", i), "telefon": "1"}); err != nil || a.code != want {
			return fmt.Errorf("termin sa 2 mesta, rezervacija %d: %d (treba %d)", i+1, a.code, want)
		}
	}
	// with the owner's computer off, a booking still works and waits for Moba
	if err := t.ownerOffline(); err != nil {
		return err
	}
	t.g.formLimit = newRateLimiter(10, 10*time.Minute)
	if a, err := book(map[string]any{"t": order[2], "ime": "Dok je ugašen", "telefon": "1"}); expect(a, err, 201, "") != nil {
		t.ownerReconnect()
		return errors.New("rezervacija ne radi dok je vlasnik ugašen")
	}
	if a, err := book(map[string]any{"t": order[2], "ime": "Drugi dok je ugašen", "telefon": "1"}); err != nil || a.code != 201 {
		t.ownerReconnect()
		return fmt.Errorf("drugo mesto u terminu dok je vlasnik ugašen: %d", a.code)
	}
	if a, err := book(map[string]any{"t": order[2], "ime": "Treći dok je ugašen", "telefon": "1"}); err != nil || a.code != 409 {
		t.ownerReconnect()
		return errors.New("pun termin je rezervisan dok je vlasnik ugašen")
	}
	if err := t.ownerReconnect(); err != nil {
		return err
	}
	if err := until(15*time.Second, "rezervacija iz vremena kad je bio ugašen", func() bool {
		for _, e := range t.owner.bookings.upcoming() {
			if e.Name == "Dok je ugašen" {
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}
	// the block for the site, and an unknown calendar
	if a, err := t.page(t.site(), "/_book.js"); expect(a, err, 200, "data-moba-termini") != nil {
		return errors.New("kapija ne daje /_book.js za sajt")
	}
	if a, err := t.page(t.site(), "/_book/nema-ga"); err != nil || a.code != 404 {
		return errors.New("nepostojeći kalendar ne vraća 404")
	}
	return nil
}

func (t *selfTest) bookingsMore() error {
	t.g.formLimit = newRateLimiter(20, 10*time.Minute)
	loc, _ := time.LoadLocation("Europe/Belgrade")
	var hours [7][][2]int
	for d := range hours {
		hours[d] = [][2]int{{0, 600}, {660, 24 * 60}} // a break 10:00-11:00 every day
	}
	cal := BookingCal{Name: "pauza", Title: "Šišanje", TZ: "Europe/Belgrade", Hours: hours, SlotMin: 60, Capacity: 1, DaysAhead: 3, ConfirmMail: true}
	if err := t.owner.SetBookingCal(cal); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/_book/pauza?dana=3")
	if err := expect(a, err, 200, `"ok":true`); err != nil {
		return err
	}
	var l struct {
		Days []struct {
			Slots []struct {
				T int64 `json:"t"`
			} `json:"slots"`
		} `json:"days"`
	}
	json.Unmarshal([]byte(a.body), &l)
	var slots []int64
	for _, d := range l.Days {
		for _, x := range d.Slots {
			if time.Unix(x.T, 0).In(loc).Hour() == 10 {
				return errors.New("termin u pauzi (10:00) se nudi posetiocima")
			}
			slots = append(slots, x.T)
		}
	}
	if len(slots) < 4 {
		return fmt.Errorf("premalo termina oko pauze: %d", len(slots))
	}
	n := time.Now().In(loc).AddDate(0, 0, 1)
	pause := time.Date(n.Year(), n.Month(), n.Day(), 10, 0, 0, 0, loc).Unix()
	book := func(v map[string]any) (answer, error) {
		b, _ := json.Marshal(v)
		return t.visit("POST", t.site(), "/_book/pauza", bytes.NewReader(b), map[string]string{"Content-Type": "application/json", "Referer": t.gwURL + "/zakazi.html"})
	}
	if a, err := book(map[string]any{"t": pause, "ime": "X", "telefon": "1"}); err != nil || a.code != 400 {
		return fmt.Errorf("prihvaćena rezervacija u pauzi (%d)", a.code)
	}
	// the owner takes a slot (a booking by phone): it is gone for visitors
	if _, err := t.owner.AddBooking("pauza", pause, "Pera", "061", "", ""); err == nil {
		return errors.New("vlasnik je upisao termin u pauzi")
	}
	if _, err := t.owner.AddBooking("pauza", slots[0], "", "061", "", ""); err == nil {
		return errors.New("prihvaćen ručni termin bez imena")
	}
	if _, err := t.owner.AddBooking("pauza", slots[0]-86400, "Pera", "061", "", ""); err == nil {
		return errors.New("vlasnik je upisao prošli termin")
	}
	e, err := t.owner.AddBooking("pauza", slots[0], "Pera Telefonom", "061 555", "", "")
	if err != nil {
		return fmt.Errorf("ručni termin: %v", err)
	}
	if !e.ByOwner || e.Code == "" {
		return errors.New("ručni termin nije označen kao vlasnikov")
	}
	if a, err := book(map[string]any{"t": slots[0], "ime": "Y", "telefon": "1"}); err != nil || a.code != 409 {
		return fmt.Errorf("termin koji je vlasnik zauzeo je dat posetiocu (%d)", a.code)
	}
	if _, err := t.owner.AddBooking("pauza", slots[0], "Još jedan", "1", "", ""); err == nil {
		return errors.New("vlasnik je upisao pun termin")
	}
	if raw, _ := os.ReadFile(filepath.Join(t.g.dataDir, "bookings", t.site()+".json")); strings.Contains(string(raw), "Pera Telefonom") || strings.Contains(string(raw), "061 555") {
		return errors.New("kapija čuva ime ili telefon iz ručnog termina")
	}
	if err := t.owner.CancelBooking(e.ID); err != nil {
		return fmt.Errorf("otkazivanje ručnog termina: %v", err)
	}
	if a, err := book(map[string]any{"t": slots[0], "ime": "Z", "telefon": "1"}); err != nil || a.code != 201 {
		return fmt.Errorf("otkazan ručni termin se nije oslobodio (%d)", a.code)
	}
	// a confirmation mail to the visitor, with the code and the link
	var mu sync.Mutex
	type sent struct{ to, subject, body, replyTo string }
	var mails []sent
	orig := sendBookingMail
	sendBookingMail = func(m MailSettings, subject, body, replyTo string) error {
		mu.Lock()
		mails = append(mails, sent{m.To, subject, body, replyTo})
		mu.Unlock()
		return nil
	}
	t.owner.mu.Lock()
	origMail := t.owner.settings.Mail
	t.owner.settings.Mail = MailSettings{Enabled: true, Host: "smtp.test", Port: 587, To: "vlasnik@mojafirma.test"}
	t.owner.mu.Unlock()
	defer func() {
		sendBookingMail = orig
		t.owner.mu.Lock()
		t.owner.settings.Mail = origMail
		t.owner.mu.Unlock()
	}()
	a, err = book(map[string]any{"t": slots[1], "ime": "Mila", "email": "mila@proba.test"})
	if err := expect(a, err, 201, `"code"`); err != nil {
		return err
	}
	var res struct {
		Code string `json:"code"`
	}
	json.Unmarshal([]byte(a.body), &res)
	if err := until(10*time.Second, "potvrda termina mejlom", func() bool { mu.Lock(); defer mu.Unlock(); return len(mails) > 0 }); err != nil {
		return err
	}
	mu.Lock()
	m := mails[0]
	mu.Unlock()
	if m.to != "mila@proba.test" || m.replyTo != "vlasnik@mojafirma.test" || !strings.Contains(m.body, res.Code) || !strings.Contains(m.body, "moba-kod="+url.QueryEscape(res.Code)) {
		return fmt.Errorf("potvrda nije dobra: za %q, odgovor na %q\n%s", m.to, m.replyTo, m.body)
	}
	for _, b := range t.owner.bookings.upcoming() {
		if b.Name == "Mila" {
			if b.Code == res.Code {
				return errors.New("vlasnik čuva otvoren kod posetioca")
			}
		}
	}
	msgs, _ := t.owner.msgs.List()
	for _, x := range msgs {
		if raw, _ := json.Marshal(x); strings.Contains(string(raw), res.Code) {
			return errors.New("otvoren kod posetioca je ostao u porukama")
		}
	}
	// no mail when the calendar does not ask for it, or the visitor gave none
	cal.ConfirmMail = false
	if err := t.owner.SetBookingCal(cal); err != nil {
		return err
	}
	arrived := func(name string) error {
		return until(10*time.Second, "rezervacija stiže: "+name, func() bool {
			for _, b := range t.owner.bookings.upcoming() {
				if b.Name == name {
					return true
				}
			}
			return false
		})
	}
	book(map[string]any{"t": slots[2], "ime": "Bez potvrde", "email": "bez@proba.test"})
	if err := arrived("Bez potvrde"); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond) // the mail goes out a moment after the booking; let it decide with the old setting
	cal.ConfirmMail = true
	if err := t.owner.SetBookingCal(cal); err != nil {
		return err
	}
	book(map[string]any{"t": slots[3], "ime": "Samo telefon", "telefon": "1"})
	if err := arrived("Samo telefon"); err != nil {
		return err
	}
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	extra := len(mails)
	mu.Unlock()
	if extra != 1 {
		return fmt.Errorf("poslato je %d potvrda (treba 1)", extra)
	}
	// the ready page zakazi.html
	t.owner.mu.Lock()
	dir := t.owner.settings.SiteDir
	t.owner.mu.Unlock()
	p := filepath.Join(dir, "zakazi.html")
	os.Remove(p)
	defer os.Remove(p)
	if _, err := t.owner.MakeBookingPage("pauza"); err != nil {
		return fmt.Errorf("stranica zakazi.html: %v", err)
	}
	raw, _ := os.ReadFile(p) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	if !strings.Contains(string(raw), `data-moba-termini="pauza"`) || !strings.Contains(string(raw), `src="_book.js"`) || !strings.Contains(string(raw), "Šišanje") {
		return errors.New("stranica zakazi.html nema blok za termine")
	}
	os.WriteFile(p, []byte("moja stranica"), 0o644) // #nosec G306 -- privremeni fajl selftesta
	if _, err := t.owner.MakeBookingPage("pauza"); err == nil {
		return errors.New("postojeća zakazi.html je pregažena")
	}
	if raw, _ := os.ReadFile(p); string(raw) != "moja stranica" { // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
		return errors.New("postojeća zakazi.html je promenjena")
	}
	return nil
}

func (t *selfTest) business() error {
	t.g.formLimit = newRateLimiter(30, 10*time.Minute)
	var mu sync.Mutex
	type sent struct{ to, subject, body string }
	var mails []sent
	orig := sendBookingMail
	sendBookingMail = func(m MailSettings, subject, body, replyTo string) error {
		mu.Lock()
		mails = append(mails, sent{m.To, subject, body})
		mu.Unlock()
		return nil
	}
	t.owner.mu.Lock()
	origMail := t.owner.settings.Mail
	t.owner.settings.Mail = MailSettings{Enabled: true, Host: "smtp.test", Port: 587, To: "vlasnik@mojafirma.test"}
	t.owner.mu.Unlock()
	defer func() {
		sendBookingMail = orig
		t.owner.mu.Lock()
		t.owner.settings.Mail = origMail
		t.owner.mu.Unlock()
		t.owner.SetBiz(BizSettings{})
	}()
	mailTo := func(to, has string) bool {
		mu.Lock()
		defer mu.Unlock()
		for _, m := range mails {
			if m.to == to && strings.Contains(m.subject+m.body, has) {
				return true
			}
		}
		return false
	}
	if err := t.owner.SetBiz(BizSettings{Track: []string{"porudzbina", "loše ime!"}}); err == nil {
		return errors.New("prihvaćeno neispravno ime forme za praćenje")
	}
	if err := t.owner.SetBiz(BizSettings{Track: []string{"Porudzbina"}, Words: []string{"Kazino", " kazino "}, MaxLinks: 2, OrderMail: true}); err != nil {
		return err
	}
	if b := t.owner.bizSettings(); len(b.Words) != 1 || b.Words[0] != "kazino" || b.Track[0] != "porudzbina" {
		return fmt.Errorf("pravila nisu sređena: %+v", b)
	}
	// a forged rule change is refused
	forged := signBizReq(t.owner.id, BizReq{Rules: &BizRules{PerDay: 1}})
	forged.Rules.PerDay = 1000
	raw, _ := json.Marshal(forged)
	if r, err := stClient.Post(t.gwURL+"/_moba/api/business", "application/json", bytes.NewReader(raw)); err != nil || r.StatusCode != 403 {
		return errors.New("izmenjen zahtev za pravila nije odbijen")
	}
	form := func(name string, v url.Values, js bool) (answer, error) {
		h := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
		if js {
			h["Accept"] = "application/json"
		}
		return t.visit("POST", t.site(), "/_forms/"+name, formBody(v), h)
	}
	// an order gets a code; the gateway keeps only its hash
	a, err := form("porudzbina", url.Values{"ime": {"Kupac Porudžbine"}, "email": {"kupac@proba.test"}, "porudzbina": {"10 lala"}}, true)
	if err := expect(a, err, 202, `"code"`); err != nil {
		return fmt.Errorf("porudžbina: %v", err)
	}
	var res struct {
		Code string `json:"code"`
	}
	json.Unmarshal([]byte(a.body), &res)
	if raw, _ := os.ReadFile(filepath.Join(t.g.dataDir, "bookings", t.site()+".json")); !strings.Contains(string(raw), codeHash(res.Code)) || strings.Contains(string(raw), res.Code) || strings.Contains(string(raw), "10 lala") {
		return errors.New("kapija ne čuva samo otisak koda porudžbine")
	}
	status := func(code string) (string, string, int) {
		a, _ := t.visit("GET", t.site(), "/_status?format=json&k="+url.QueryEscape(code), nil, nil)
		var s struct {
			Status string `json:"status"`
			Note   string `json:"note"`
		}
		json.Unmarshal([]byte(a.body), &s)
		return s.Status, s.Note, a.code
	}
	if st, _, c := status(strings.ToLower(res.Code)); c != 200 || st != "primljeno" {
		return fmt.Errorf("status nove porudžbine: %d %q", c, st)
	}
	if _, _, c := status("NEMA-OVOG"); c != 404 {
		return errors.New("nepostojeći kod ne vraća 404")
	}
	if a, err := t.visit("GET", t.site(), "/_status?k="+url.QueryEscape(res.Code), nil, nil); expect(a, err, 200, "Primljeno") != nil {
		return errors.New("stranica za proveru statusa ne pokazuje status")
	}
	var order Submission
	if err := until(10*time.Second, "porudžbina stiže vlasniku", func() bool {
		list, _ := t.owner.msgs.List()
		for _, m := range list {
			if m.Form == "porudzbina" && m.Order != nil {
				order = m
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}
	if b, _ := json.Marshal(order); strings.Contains(string(b), res.Code) {
		return errors.New("otvoren kod porudžbine je ostao u porukama")
	}
	if err := until(10*time.Second, "kupac dobija kod mejlom", func() bool { return mailTo("kupac@proba.test", res.Code) }); err != nil {
		return err
	}
	// the owner changes the status; the customer sees it and gets an email
	if err := t.owner.SetOrderStatus(order.ID, "nepoznato", ""); err == nil {
		return errors.New("prihvaćen nepoznat status")
	}
	// the gateway itself also refuses an unknown status and an unknown order
	for what, req := range map[string]BizReq{"nepoznat status": {Order: order.Order.Code, Status: "obrisano"}, "nepostojeća porudžbina": {Order: codeHash("NEMA-1234"), Status: "spremno"}} {
		raw, _ := json.Marshal(signBizReq(t.owner.id, req))
		if r, err := stClient.Post(t.gwURL+"/_moba/api/business", "application/json", bytes.NewReader(raw)); err != nil || r.StatusCode == 200 {
			return fmt.Errorf("kapija je prihvatila: %s", what)
		}
	}
	if err := t.owner.SetOrderStatus(order.ID, "spremno", "Dođi posle 17h"); err != nil {
		return fmt.Errorf("promena statusa: %v", err)
	}
	if st, note, _ := status(res.Code); st != "spremno" || note != "Dođi posle 17h" {
		return fmt.Errorf("kupac ne vidi novi status: %q %q", st, note)
	}
	if m, _ := t.owner.msgs.Get(order.ID); m.Order.Status != "spremno" {
		return errors.New("Moba ne pamti status porudžbine")
	}
	if err := until(10*time.Second, "mejl o novom statusu", func() bool { return mailTo("kupac@proba.test", "Spremno za preuzimanje") }); err != nil {
		return err
	}
	// a form page with _next gets the code in the address; an untracked form gets none
	a, _ = form("porudzbina", url.Values{"ime": {"Drugi"}, "telefon": {"1"}, "_next": {"/hvala.html"}}, false)
	if loc := a.hdr.Get("Location"); a.code != 303 || !strings.Contains(loc, "/hvala.html?moba-kod=") {
		return fmt.Errorf("posle porudžbine nema koda u adresi: %d %s", a.code, loc)
	}
	// _next that leads to another site is ignored (also with a tab that browsers drop)
	for _, bad := range []string{"//zli.example/x", "/\t/zli.example", "/\n/zli.example", "/\\zli.example", "https://zli.example/"} {
		a, _ = form("porudzbina", url.Values{"ime": {"Zli"}, "telefon": {"1"}, "_next": {bad}}, false)
		if loc := a.hdr.Get("Location"); a.code == 303 || strings.Contains(loc, "zli.example") {
			return fmt.Errorf("_next %q je odveo na drugi sajt: %d %s", bad, a.code, loc)
		}
	}
	if !localPath("/hvala.html") || !localPath("/a/b?x=1") || localPath("/\t/x") || localPath("//x") || localPath("/\\x") || localPath("x") {
		return errors.New("provera putanje unutar sajta (localPath) ne radi")
	}
	a, _ = form("porudzbina", url.Values{"ime": {"Treći"}, "telefon": {"1"}}, false)
	if a.code != 200 || !strings.Contains(a.body, "/_status?k=") {
		return errors.New("stranica posle porudžbine nema kod i link za proveru")
	}
	if a, err := form("kontakt", url.Values{"ime": {"Obična"}, "poruka": {"zdravo"}}, true); err != nil || a.code != 202 || strings.Contains(a.body, `"code"`) {
		return errors.New("forma bez praćenja je dobila kod")
	}
	// unwanted messages go to "Neželjeno", without a notice
	form("kontakt", url.Values{"ime": {"Spamer"}, "poruka": {"Najbolji KAZINO ovde"}}, true)
	form("kontakt", url.Values{"ime": {"Linkovi"}, "poruka": {"http://a.test www.b.test https://c.test"}}, true)
	form("kontakt", url.Values{"ime": {"Dva linka"}, "poruka": {"http://a.test i www.b.test"}}, true)
	want := map[string]bool{"Spamer": true, "Linkovi": true, "Dva linka": false, "Obična": false}
	if err := until(10*time.Second, "neželjene poruke su razvrstane", func() bool {
		list, _ := t.owner.msgs.List()
		got := 0
		for _, m := range list {
			if w, ok := want[strings.Join(m.Fields["ime"], "")]; ok {
				if m.Spam != w {
					return false
				}
				got++
			}
		}
		return got == len(want)
	}); err != nil {
		return err
	}
	// the daily limit from one address
	if err := t.owner.SetBiz(BizSettings{PerDay: 2}); err != nil {
		return err
	}
	t.g.bookings.mu.Lock()
	t.g.bookings.daily = nil
	t.g.bookings.mu.Unlock()
	for i, wantCode := range []int{202, 202, 429} {
		if a, err := form("kontakt", url.Values{"ime": {fmt.Sprintf("Dnevno %d", i)}}, true); err != nil || a.code != wantCode {
			return fmt.Errorf("dnevno ograničenje, poruka %d: %d (treba %d)", i+1, a.code, wantCode)
		}
	}
	if err := t.owner.SetBiz(BizSettings{}); err != nil {
		return err
	}
	if a, err := form("kontakt", url.Values{"ime": {"Posle"}}, true); err != nil || a.code != 202 {
		return errors.New("bez dnevnog ograničenja poruka se i dalje odbija")
	}
	// a reminder the day before the slot, once; not for a slot booked today
	cal := BookingCal{Name: "podsetnik", TZ: "Europe/Belgrade", SlotMin: 60, Capacity: 5, DaysAhead: 5, RemindMail: true}
	for d := range cal.Hours {
		cal.Hours[d] = [][2]int{{0, 24 * 60}}
	}
	if err := t.owner.SetBookingCal(cal); err != nil {
		return err
	}
	now := time.Now()
	slot := now.Add(20 * time.Hour).Unix()
	t.owner.bookings.add(BookingEntry{ID: "p1", Cal: "podsetnik", Slot: slot, Label: "sutra u 10", Name: "Rano", Email: "rano@proba.test", Received: now.Add(-3 * 24 * time.Hour).Unix()})
	t.owner.bookings.add(BookingEntry{ID: "p2", Cal: "podsetnik", Slot: slot, Label: "sutra u 10", Name: "Danas", Email: "danas@proba.test", Received: now.Unix()})
	t.owner.bookings.add(BookingEntry{ID: "p3", Cal: "podsetnik", Slot: now.Add(40 * time.Hour).Unix(), Label: "prekosutra", Name: "Daleko", Email: "daleko@proba.test", Received: now.Add(-3 * 24 * time.Hour).Unix()})
	t.owner.remindBookings(now)
	t.owner.remindBookings(now)
	mu.Lock()
	n := 0
	for _, m := range mails {
		if strings.HasPrefix(m.subject, "Podsetnik") {
			n++
		}
	}
	mu.Unlock()
	if n != 1 || !mailTo("rano@proba.test", "Podsetnik") {
		mu.Lock()
		var who []string
		for _, m := range mails {
			if strings.HasPrefix(m.subject, "Podsetnik") {
				who = append(who, m.to)
			}
		}
		mu.Unlock()
		return fmt.Errorf("poslato je %d podsetnika (treba 1, za „Rano“): %v", n, who)
	}
	if e, _ := t.owner.bookings.get("p1"); !e.Reminded {
		return errors.New("podsetnik nije zapamćen")
	}
	return nil
}

func (t *selfTest) formEditor() error {
	t.g.formLimit = newRateLimiter(30, 10*time.Minute)
	for what, f := range map[string]FormDef{
		"bez polja":         {Name: "x"},
		"loše ime forme":    {Name: "Moja Forma!", Fields: []FormField{{Label: "Ime", Type: "text"}}},
		"nepoznata vrsta":   {Name: "x", Fields: []FormField{{Label: "Ime", Type: "script"}}},
		"izbor bez izbora":  {Name: "x", Fields: []FormField{{Label: "Boja", Type: "select", Options: []string{" ", ""}}}},
		"polje bez naziva":  {Name: "x", Fields: []FormField{{Label: "  ", Type: "text"}}},
		"strana van sajta":  {Name: "x", Next: "//zli.test/x", Fields: []FormField{{Label: "Ime", Type: "text"}}},
		"strana sa navodom": {Name: "x", Next: `/a"onmouseover="x`, Fields: []FormField{{Label: "Ime", Type: "text"}}},
	} {
		if err := f.normalize(); err == nil {
			return fmt.Errorf("uređivač je prihvatio formu: %s", what)
		}
	}
	f := FormDef{Name: "upit", Title: "Upit <za> ponudu", Next: "hvala.html", Fields: []FormField{
		{Label: "Šta želite?", Type: "textarea", Required: true},
		{Label: "Ime", Type: "text", Required: true},
		{Label: "Ime", Type: "text"},
		{Label: "E-mail adresa", Type: "email"},
		{Label: "Boja", Type: "select", Options: []string{"Crvena", `<script>alert(1)</script>`}},
		{Label: "Dostava", Type: "radio", Options: []string{"Da", "Ne"}, Required: true},
		{Label: "Slažem se", Type: "checkbox", Required: true},
	}}
	if err := f.normalize(); err != nil {
		return err
	}
	names := []string{}
	for _, x := range f.Fields {
		names = append(names, x.Name)
	}
	if strings.Join(names, ",") != "sta_zelite,ime,ime_2,e_mail_adresa,boja,dostava,slazem_se" || f.Next != "/hvala.html" || f.Button != "Pošalji" {
		return fmt.Errorf("imena polja ili podrazumevane vrednosti nisu dobre: %v %q %q", names, f.Next, f.Button)
	}
	h := f.FormHTML()
	for _, want := range []string{`action="_forms/upit"`, `name="sta_zelite" rows="4" required`, `name="_gotcha"`, `name="_next" value="/hvala.html"`, `type="email" autocomplete="email"`, `&lt;script&gt;`, `type="radio" name="dostava" value="Da" required`, `type="checkbox" name="slazem_se" value="da" required`} {
		if !strings.Contains(h, want) {
			return fmt.Errorf("HTML forme nema %q:\n%s", want, h)
		}
	}
	if strings.Contains(h, "<script>") || strings.Contains(f.PageHTML(), "<za>") {
		return errors.New("tekst iz uređivača je ušao u HTML kao kod")
	}
	// saved with "order with a code": the gateway rules follow
	f.Track = true
	saved, err := t.owner.SaveForm(f)
	if err != nil {
		return err
	}
	if b := t.owner.bizSettings(); len(b.Track) != 1 || b.Track[0] != "upit" {
		return fmt.Errorf("forma sa kodom nije u pravilima: %v", b.Track)
	}
	saved.Track = false
	if _, err := t.owner.SaveForm(saved); err != nil {
		return err
	}
	if b := t.owner.bizSettings(); len(b.Track) != 0 {
		return errors.New("forma bez koda je ostala u pravilima")
	}
	if fs := t.owner.savedForms(); len(fs) != 1 || fs[0].Name != "upit" {
		return fmt.Errorf("sačuvane forme: %d", len(fs))
	}
	// the page: made once, never over an existing file, and the site check finds nothing wrong
	t.owner.mu.Lock()
	dir := t.owner.settings.SiteDir
	t.owner.mu.Unlock()
	p := filepath.Join(dir, "upit-test.html")
	os.Remove(p)
	defer os.Remove(p)
	if _, err := t.owner.MakeFormPage(saved, "../van"); err == nil {
		return errors.New("stranica je napravljena van foldera sajta")
	}
	if _, err := t.owner.MakeFormPage(saved, "upit-test"); err != nil {
		return err
	}
	if _, err := t.owner.MakeFormPage(saved, "upit-test.html"); err == nil {
		return errors.New("postojeća stranica je pregažena")
	}
	rep, err := checkSite(dir)
	if err != nil {
		return err
	}
	for _, is := range rep.Issues {
		if is.Level == "error" && strings.Contains(is.File, "upit-test") {
			return fmt.Errorf("provera sajta nalazi grešku u stranici iz uređivača: %s", is.Msg)
		}
	}
	// what the form sends arrives as a message with the same fields
	a, err := t.visit("POST", t.site(), "/_forms/upit", formBody(url.Values{"sta_zelite": {"buket"}, "ime": {"Iz uređivača"}, "dostava": {"Da"}, "slazem_se": {"da"}, "_gotcha": {""}}),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/json"})
	if err := expect(a, err, 202, ""); err != nil {
		return err
	}
	if err := until(10*time.Second, "poruka sa forme iz uređivača", func() bool {
		list, _ := t.owner.msgs.List()
		for _, m := range list {
			if m.Form == "upit" && strings.Join(m.Fields["ime"], "") == "Iz uređivača" && strings.Join(m.Fields["slazem_se"], "") == "da" {
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}
	t.owner.DeleteForm("upit")
	if len(t.owner.savedForms()) != 0 {
		return errors.New("forma nije obrisana")
	}
	return nil
}

func (t *selfTest) panelLogin() error {
	base := "http://" + t.panelAddr
	n := t.owner
	defer func() {
		n.auth.succeeded()
		if n.panelAuth() != nil {
			n.removePanelAuth("selftest: lozinka panela uklonjena")
		}
	}()
	type res struct {
		code int
		body string
		hdr  http.Header
	}
	call := func(c *http.Client, method, p, body, tok string, hdr ...string) res {
		req, _ := http.NewRequest(method, base+p, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("X-Moba-Panel", tok)
		}
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		r, err := c.Do(req)
		if err != nil {
			return res{code: -1, body: err.Error()}
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return res{r.StatusCode, string(b), r.Header}
	}
	browser := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	b1 := browser()
	if r := call(b1, "GET", "/api/status", "", ""); r.code != 200 {
		return fmt.Errorf("bez lozinke panel ne radi: %d", r.code)
	}
	if _, err := n.SetPanelPassword("", "kratka"); err == nil {
		return errors.New("prihvaćena lozinka kraća od 8 znakova")
	}
	rec, err := n.SetPanelPassword("", "dobra-lozinka-1")
	if err != nil {
		return err
	}
	if _, err := n.SetPanelPassword("pogrešna", "nova-lozinka-22"); err == nil {
		return errors.New("lozinka je promenjena bez tačne trenutne")
	}
	// without a session: only the login page
	if r := call(b1, "GET", "/api/status", "", ""); r.code != 401 || r.hdr.Get("X-Moba-Login") != "1" {
		return fmt.Errorf("podaci panela su dostupni bez prijave: %d", r.code)
	}
	if r := call(b1, "POST", "/api/settings", `{"tour_done":true}`, panelToken); r.code != 401 {
		return fmt.Errorf("izmena bez prijave nije odbijena: %d", r.code)
	}
	splashMu.Lock()
	closed := false
	splashClose = func() { closed = true }
	splashMu.Unlock()
	if r := call(b1, "GET", "/", "", ""); r.code != 200 || !strings.Contains(r.body, `id="pw"`) || strings.Contains(r.body, `id="nav"`) {
		return errors.New("bez prijave se ne prikazuje stranica za prijavu (ili se vidi panel)")
	}
	if !closed {
		splashMu.Lock()
		splashClose = nil
		splashMu.Unlock()
		return errors.New("znak pri pokretanju ostaje preko stranice za prijavu")
	}
	if r := call(b1, "GET", "/api/status", "", panelCLIToken); r.code != 200 {
		return errors.New("lokalni program (komanda moba) ne može do panela sa svojim ključem")
	}
	if r := call(b1, "GET", "/api/status", "", panelToken); r.code != 401 {
		return errors.New("ključ iz stranice panela zamenjuje prijavu")
	}
	login := func(c *http.Client, body string) res { return call(c, "POST", "/api/login", body, panelToken) }
	if r := login(b1, `{"password":"pogrešna"}`); r.code != 401 {
		return fmt.Errorf("pogrešna lozinka: %d", r.code)
	}
	n.auth.succeeded()
	if r := login(b1, `{"password":"dobra-lozinka-1"}`); r.code != 200 || !strings.Contains(r.body, `"ok":true`) {
		return fmt.Errorf("prijava tačnom lozinkom: %d %s", r.code, r.body)
	}
	if r := call(b1, "GET", "/api/status", "", ""); r.code != 200 {
		return errors.New("posle prijave panel ne radi")
	}
	for _, secret := range []string{n.panelAuth().Hash, n.panelAuth().Salt} {
		if r := call(b1, "GET", "/api/status", "", ""); strings.Contains(r.body, secret) {
			return errors.New("panel pokazuje otisak lozinke")
		}
	}
	// two-step login
	r := call(b1, "POST", "/api/auth", `{"action":"totp_begin"}`, panelToken)
	var tb struct {
		Secret string `json:"secret"`
		QR     string `json:"qr"`
	}
	json.Unmarshal([]byte(r.body), &tb)
	if tb.Secret == "" || !strings.Contains(tb.QR, "<svg") {
		return fmt.Errorf("uključivanje koda iz aplikacije: %d %s", r.code, r.body)
	}
	key, _ := b32.DecodeString(tb.Secret)
	code := func() string { return totpCode(key, time.Now().Unix()/30) }
	if r := call(b1, "POST", "/api/auth", `{"action":"totp_confirm","code":"000000"}`, panelToken); r.code != 400 || n.panelAuth().TOTP != "" {
		return errors.New("prihvaćen pogrešan kod pri uključivanju")
	}
	if r := call(b1, "POST", "/api/auth", `{"action":"totp_confirm","code":"`+code()+`"}`, panelToken); r.code != 200 || n.panelAuth().TOTP == "" {
		return fmt.Errorf("potvrda koda: %d %s", r.code, r.body)
	}
	b2 := browser()
	if r := login(b2, `{"password":"dobra-lozinka-1"}`); !strings.Contains(r.body, `"need_code":true`) {
		return fmt.Errorf("posle lozinke se ne traži kod: %s", r.body)
	}
	if r := call(b2, "GET", "/api/status", "", ""); r.code != 401 {
		return errors.New("sama lozinka otvara panel iako je uključen kod")
	}
	if r := login(b2, `{"password":"dobra-lozinka-1","code":"123456"}`); r.code != 401 && code() != "123456" {
		return errors.New("prihvaćen pogrešan kod iz aplikacije")
	}
	n.auth.succeeded()
	if r := login(b2, `{"password":"dobra-lozinka-1","code":"`+code()+`","remember":true}`); r.code != 200 {
		return fmt.Errorf("prijava sa kodom: %d %s", r.code, r.body)
	}
	if raw, _ := os.ReadFile(filepath.Join(n.dataDir, "panel-sessions.json")); len(raw) == 0 {
		return errors.New("zapamćena prijava nije sačuvana")
	} else {
		u, _ := url.Parse(base)
		for _, c := range b2.Jar.Cookies(u) {
			if strings.Contains(string(raw), c.Value) {
				return errors.New("fajl sa prijavama čuva sam ključ prijave")
			}
		}
	}
	// lock after inactivity: refreshing does not count, the owner's activity does
	call(b1, "POST", "/api/auth", `{"action":"lock","minutes":1}`, panelToken)
	if r := call(b1, "GET", "/api/status", "", "", "X-Moba-Idle", "0"); r.code != 200 {
		return errors.New("aktivan vlasnik je zaključan")
	}
	setLast := func(ago int64) {
		n.auth.mu.Lock()
		for _, s := range n.auth.sessions {
			s.Last = time.Now().Unix() - ago
		}
		n.auth.mu.Unlock()
	}
	setLast(40)
	if r := call(b1, "GET", "/api/status", "", "", "X-Moba-Idle", "40"); r.code != 200 {
		return errors.New("zaključano pre roka")
	}
	n.auth.mu.Lock()
	moved := false
	for _, s := range n.auth.sessions {
		moved = moved || time.Now().Unix()-s.Last < 30
	}
	n.auth.mu.Unlock()
	if moved {
		return errors.New("osvežavanje panela (bez rada vlasnika) produžava prijavu")
	}
	setLast(90)
	if r := call(b1, "GET", "/api/status", "", "", "X-Moba-Idle", "90"); r.code != 401 {
		return errors.New("panel se ne zaključava posle neaktivnosti (osvežavanje ga drži otvorenim)")
	}
	if r := call(b2, "GET", "/api/status", "", ""); r.code != 401 {
		return errors.New("zapamćena prijava se ne zaključava posle neaktivnosti")
	}
	call(b1, "POST", "/api/auth", `{"action":"lock","minutes":0}`, panelCLIToken)
	// log out
	b3 := browser()
	login(b3, `{"password":"dobra-lozinka-1","code":"`+code()+`"}`)
	if r := call(b3, "POST", "/api/auth", `{"action":"logout"}`, panelToken); r.code != 200 {
		return errors.New("odjava ne radi")
	}
	if r := call(b3, "GET", "/api/status", "", ""); r.code != 401 {
		return errors.New("posle odjave panel je i dalje otvoren")
	}
	// guessing: after 5 wrong tries even the right password waits
	n.auth.succeeded()
	for i := 0; i < 5; i++ {
		login(b3, `{"password":"pogadjam-`+strconv.Itoa(i)+`"}`)
	}
	if r := login(b3, `{"password":"dobra-lozinka-1","code":"`+code()+`"}`); r.code != 429 {
		return fmt.Errorf("posle 5 pogrešnih pokušaja prijava ne čeka: %d", r.code)
	}
	n.auth.succeeded()
	// the recovery code opens the panel and removes the password
	if r := login(b3, `{"recovery":"AAAA-BBBB-CCCC-DDDD"}`); r.code != 401 || n.panelAuth() == nil {
		return errors.New("pogrešan kod za oporavak je prihvaćen")
	}
	n.auth.succeeded()
	if r := login(b3, `{"recovery":"`+strings.ToLower(rec)+`"}`); r.code != 200 || !strings.Contains(r.body, `"recovered":true`) || n.panelAuth() != nil {
		return fmt.Errorf("kod za oporavak: %d %s", r.code, r.body)
	}
	if r := call(browser(), "GET", "/api/status", "", ""); r.code != 200 {
		return errors.New("posle oporavka panel nije otvoren")
	}
	return nil
}

func (t *selfTest) durableWrites() error {
	t.g.formLimit = newRateLimiter(50, 10*time.Minute)
	cal := BookingCal{Name: "disk", TZ: "Europe/Belgrade", SlotMin: 60, Capacity: 1, DaysAhead: 3}
	for d := range cal.Hours {
		cal.Hours[d] = [][2]int{{0, 24 * 60}}
	}
	if err := t.owner.SetBookingCal(cal); err != nil {
		return err
	}
	if err := t.owner.SetBiz(BizSettings{Track: []string{"narudzba"}}); err != nil {
		return err
	}
	defer t.owner.SetBiz(BizSettings{})
	broken := errors.New("disk je pun (proba)")
	diskOff := func() { bookingDiskFail = func() error { return broken } }
	diskOn := func() { bookingDiskFail = nil }
	defer diskOn()
	a, err := t.page(t.site(), "/_book/disk?dana=3")
	if err := expect(a, err, 200, `"ok":true`); err != nil {
		return err
	}
	var l struct {
		Days []struct {
			Slots []struct {
				T int64 `json:"t"`
			} `json:"slots"`
		} `json:"days"`
	}
	json.Unmarshal([]byte(a.body), &l)
	var slots []int64
	for _, d := range l.Days {
		for _, x := range d.Slots {
			slots = append(slots, x.T)
		}
	}
	if len(slots) < 3 {
		return errors.New("premalo termina za proveru")
	}
	book := func(t0 int64, name string) (answer, error) {
		b, _ := json.Marshal(map[string]any{"t": t0, "ime": name, "telefon": "1"})
		return t.visit("POST", t.site(), "/_book/disk", bytes.NewReader(b), map[string]string{"Content-Type": "application/json"})
	}
	taken := func(t0 int64) int {
		t.g.bookings.mu.Lock()
		defer t.g.bookings.mu.Unlock()
		return len(t.g.bookings.siteLocked(t.site()).Taken["disk"][t0])
	}
	// a visitor's booking
	diskOff()
	if a, _ := book(slots[0], "Bez diska"); a.code != 503 || strings.Contains(a.body, `"code"`) {
		return fmt.Errorf("rezervacija je potvrđena iako nije sačuvana: %d", a.code)
	}
	if taken(slots[0]) != 0 {
		return errors.New("nesačuvana rezervacija je ostala zauzeta u memoriji")
	}
	diskOn()
	a, _ = book(slots[0], "Sa diskom")
	if a.code != 201 {
		return fmt.Errorf("posle popravke diska rezervacija ne radi: %d", a.code)
	}
	var res struct {
		Code string `json:"code"`
	}
	json.Unmarshal([]byte(a.body), &res)
	if raw, _ := os.ReadFile(filepath.Join(t.g.dataDir, "bookings", t.site()+".json")); !strings.Contains(string(raw), codeHash(res.Code)) {
		return errors.New("potvrđena rezervacija nije na disku")
	}
	// a visitor's cancellation
	diskOff()
	b, _ := json.Marshal(map[string]string{"k": res.Code})
	if a, _ := t.visit("POST", t.site(), "/_book/disk/otkazi", bytes.NewReader(b), map[string]string{"Content-Type": "application/json"}); a.code != 503 {
		return fmt.Errorf("otkazivanje je potvrđeno iako nije sačuvano: %d", a.code)
	}
	if taken(slots[0]) != 1 {
		return errors.New("nesačuvano otkazivanje je oslobodilo termin")
	}
	// the owner: a booking by hand, a calendar change
	if _, err := t.owner.AddBooking("disk", slots[1], "Telefonom", "1", "", ""); err == nil || taken(slots[1]) != 0 {
		return errors.New("ručni termin je prihvaćen iako nije sačuvan")
	}
	cal2 := cal
	cal2.Capacity = 3
	if err := t.owner.SetBookingCal(cal2); err == nil {
		return errors.New("izmena kalendara je prihvaćena iako nije sačuvana")
	}
	t.g.bookings.mu.Lock()
	capNow := t.g.bookings.siteLocked(t.site()).Cals["disk"].Capacity
	t.g.bookings.mu.Unlock()
	if capNow != 1 {
		return errors.New("nesačuvana izmena kalendara je ostala u memoriji")
	}
	// an order with a code
	t.g.bookings.mu.Lock()
	before := len(t.g.bookings.siteLocked(t.site()).Orders)
	t.g.bookings.mu.Unlock()
	a, _ = t.visit("POST", t.site(), "/_forms/narudzba", formBody(url.Values{"ime": {"Kupac"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/json"})
	t.g.bookings.mu.Lock()
	after := len(t.g.bookings.siteLocked(t.site()).Orders)
	t.g.bookings.mu.Unlock()
	if a.code != 503 || strings.Contains(a.body, `"code"`) || after != before {
		return fmt.Errorf("porudžbina je dobila kod iako nije sačuvana: %d", a.code)
	}
	diskOn()
	// the owner changes the calendar in the middle of a booking (revision 0.13.21, 3.3)
	setCal := func(change func(c *BookingCal)) {
		t.g.bookings.mu.Lock()
		s := t.g.bookings.siteLocked(t.site())
		n := *s.Cals["disk"]
		change(&n)
		s.Cals["disk"] = &n
		t.g.bookings.mu.Unlock()
	}
	mid := func(change func(c *BookingCal)) {
		bookBeforeLock = func() { bookBeforeLock = nil; setCal(change) }
	}
	defer func() { bookBeforeLock = nil }()
	loc, _ := time.LoadLocation(cal.TZ)
	day := time.Unix(slots[2], 0).In(loc).Format("2006-01-02")
	mid(func(c *BookingCal) { c.Closed = append(append([]string(nil), c.Closed...), day) })
	if a, _ := book(slots[2], "Stara pravila"); a.code != http.StatusConflict || taken(slots[2]) != 0 {
		return fmt.Errorf("rezervacija po starim pravilima (dan zatvoren usred rezervacije): %d", a.code)
	}
	setCal(func(c *BookingCal) { c.Closed = nil; c.Capacity = 2 })
	mid(func(c *BookingCal) { c.Capacity = 1 })
	if a, _ := book(slots[0], "Staro mesto"); a.code != http.StatusConflict || taken(slots[0]) != 1 {
		return fmt.Errorf("rezervacija po starom kapacitetu (smanjen usred rezervacije): %d, zauzeto %d", a.code, taken(slots[0]))
	}
	if a, _ := book(slots[2], "Po novim pravilima"); a.code != 201 {
		return fmt.Errorf("rezervacija posle izmene kalendara: %d", a.code)
	}
	return nil
}

func (t *selfTest) ownerReconnect() error {
	if err := t.owner.SetGateway(t.gwURL); err != nil {
		return err
	}
	t.stopped = false
	return until(20*time.Second, "ponovno povezivanje", t.owner.isConnected)
}
