package main

import (
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Forms sealed in the visitor's browser (0.30.0). A page that loads
//
//	<script src="_forma.js" defer></script>
//
// sends its forms (those posting to _forms/<name>) sealed in the browser with
// the site's inbox key from the signed manifest, the same way the gateway
// seals them (X25519, HKDF-SHA256, AES-256-GCM): the gateway gets only the
// sealed message and puts it, sealed once more, in the owner's queue. For
// the owner's phones the browser seals a copy for each phone's key too. A
// browser without X25519 in WebCrypto, a form with files, or a page without
// the script send the form as before (sealed by the gateway). The script is
// given the key only once the site's Moba is new enough to open such messages.

const sealedFormsSince = "0.30.0"

// sealedSites: sites whose Moba (last seen) opens messages sealed in the browser.
type sealedSites struct {
	mu   sync.Mutex
	path string
	m    map[string]bool
}

func openSealedSites(dataDir string) *sealedSites {
	s := &sealedSites{path: filepath.Join(dataDir, "forme-sifrovane.json"), m: map[string]bool{}}
	if b, err := os.ReadFile(s.path); err == nil {
		json.Unmarshal(b, &s.m)
	}
	return s
}

// note: the site's Moba connected with this version.
func (s *sealedSites) note(site, version string) {
	if s == nil || site == "" {
		return
	}
	ok := !newerVersion(sealedFormsSince, version) // version >= sealedFormsSince
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m[site] == ok {
		return
	}
	if ok {
		s.m[site] = true
	} else {
		delete(s.m, site)
	}
	if err := writeJSONFile(s.path, s.m); err != nil {
		delete(s.m, site) // not kept: the next connection tries again
	}
}

func (s *sealedSites) ok(site string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[site]
}

type formKeys struct {
	Inbox  string     `json:"inbox"`
	Phones []phoneKey `json:"phones"`
}

type phoneKey struct {
	ID  string `json:"id"`
	Box string `json:"box"`
}

// serveFormJS: /_forma.js for one site, with its keys.
func (g *Gateway) serveFormJS(w http.ResponseWriter, r *http.Request, site string) {
	k := formKeys{Phones: []phoneKey{}}
	if st := g.store.Get(site); st != nil && g.sealedForms.ok(site) {
		k.Inbox = st.Manifest.Inbox
		if g.phones != nil {
			for _, p := range g.phones.forSite(site) {
				if p.BoxPub != "" {
					k.Phones = append(k.Phones, phoneKey{ID: p.ID, Box: p.BoxPub})
				}
			}
		}
	}
	kb, _ := json.Marshal(k)
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Write([]byte(strings.Replace(formSealJS, "__KLJUCEVI__", string(kb), 1)))
}

const (
	maxSealedBytes   = maxFormBytes
	maxPhoneBoxBytes = 32 << 10
)

// sealedFrom: the message sealed in the browser and the copies for the
// phones (phone ID → box), from the posted values; ok is false when they
// are not there or not well formed.
func sealedFrom(sealedB64, phonesJSON string) (blob []byte, phones map[string]string, ok bool) {
	blob, err := base64.StdEncoding.DecodeString(sealedB64)
	if err != nil || len(blob) < 32+12+16 || len(blob) > maxSealedBytes {
		return nil, nil, false
	}
	phones = map[string]string{}
	if phonesJSON != "" {
		var in map[string]string
		if json.Unmarshal([]byte(phonesJSON), &in) != nil {
			return nil, nil, false
		}
		for id, box := range in {
			raw, err := base64.RawURLEncoding.DecodeString(box)
			if err != nil || len(raw) < 65+16+12+16 || len(box) > maxPhoneBoxBytes || !msgIDRe.MatchString(id) || len(phones) >= 20 {
				continue
			}
			phones[id] = box
		}
	}
	return blob, phones, true
}

// notifyPhonesSealed: like notifyPhones for a message the gateway cannot read:
// the phone keeps the copy the browser sealed for it, and the notification
// says only what kind of message came (the content is on the phone when the
// app opens).
func (g *Gateway) notifyPhonesSealed(sub Submission, boxes map[string]string) {
	if g.phones == nil {
		return
	}
	ph := g.phones.forSite(sub.Site)
	if len(ph) == 0 {
		return
	}
	meta := phoneMsgOf(sub, hostOf(g.siteURL(sub.Site)))
	meta.Fields, meta.Sealed = nil, true
	plain, _ := json.Marshal(meta)
	for _, p := range ph {
		if box := boxes[p.ID]; box != "" {
			if err := g.phones.keepSealed(p, sub.ID, sub.Time, box, meta); err != nil {
				log.Printf("telefon %s (%s): šifrovana poruka nije sačuvana za kasnije preuzimanje: %v", p.ID, sub.Site, err)
			}
		}
		gone, err := g.phones.sendPush(p, plain, true)
		g.phones.noted(p.ID, err, gone)
		if err != nil {
			log.Printf("telefon %s (%s): %v", p.ID, sub.Site, err)
		}
	}
}

// openSealedFields: in the owner's Moba, the fields of a message sealed in the
// visitor's browser (the gateway sealed it once more; that is already open).
func openSealedFields(priv *ecdh.PrivateKey, s *Submission) {
	if len(s.Sealed) == 0 {
		return
	}
	blob := s.Sealed
	s.Sealed, s.E2E = nil, true
	var in struct {
		T string              `json:"t"`
		F map[string][]string `json:"f"`
	}
	plain, err := openFromInbox(priv, blob)
	if err != nil || json.Unmarshal(plain, &in) != nil || in.T != "polja" {
		s.Fields = map[string][]string{tr("Greška", "Error"): {tr("Poruka šifrovana u pregledaču posetioca nije mogla da se otvori.", "The message sealed in the visitor's browser could not be opened.")}}
		return
	}
	out := map[string][]string{}
	for k, v := range in.F {
		if k == "" || strings.HasPrefix(k, "_") || len(out) >= maxFormFields {
			continue
		}
		out[k] = v
	}
	s.Fields = out
}

// formSealJS: the script for the visitor's browser. __KLJUCEVI__ is replaced
// with {"inbox": the site's key, "phones": [{"id","box"}]}.
const formSealJS = `(function(){
var K=__KLJUCEVI__;
var me=document.currentScript,base=me&&me.src?me.src.replace(/_forma\.js(\?.*)?$/,''):location.href.replace(/[^\/]*$/,'');
var S=window.crypto&&crypto.subtle,enc=new TextEncoder(),LG=(document.documentElement||{}).lang||'';
function L(l,c,e){return LG==='en'?e:LG==='sr-Cyrl'?c:l}
function b64(u){var s='';for(var i=0;i<u.length;i++)s+=String.fromCharCode(u[i]);return btoa(s)}
function b64u(u){return b64(u).replace(/\+/g,'-').replace(/\//g,'_').replace(/=+$/,'')}
function unb64(s){s=s.replace(/-/g,'+').replace(/_/g,'/');while(s.length%4)s+='=';var b=atob(s),u=new Uint8Array(b.length);for(var i=0;i<b.length;i++)u[i]=b.charCodeAt(i);return u}
function cat(){var n=0,i,o;for(i=0;i<arguments.length;i++)n+=arguments[i].length;var u=new Uint8Array(n);for(i=0,o=0;i<arguments.length;i++){u.set(arguments[i],o);o+=arguments[i].length}return u}
async function aes(bits,salt,info){var hk=await S.importKey('raw',bits,'HKDF',false,['deriveKey']);return S.deriveKey({name:'HKDF',hash:'SHA-256',salt:salt,info:enc.encode(info)},hk,{name:'AES-GCM',length:256},false,['encrypt'])}
// for the site's Moba: eph(32) | nonce(12) | AES-256-GCM, as the gateway seals (inbox.go)
async function sealOwner(plain){var rp=unb64(K.inbox);var recip=await S.importKey('raw',rp,{name:'X25519'},false,[]);var eph=await S.generateKey({name:'X25519'},true,['deriveBits']);
 var bits=new Uint8Array(await S.deriveBits({name:'X25519',public:recip},eph.privateKey,256));var ep=new Uint8Array(await S.exportKey('raw',eph.publicKey));
 var key=await aes(bits,cat(ep,rp),'moba-inbox-v1');var iv=crypto.getRandomValues(new Uint8Array(12));return b64(cat(ep,iv,new Uint8Array(await S.encrypt({name:'AES-GCM',iv:iv},key,plain))))}
// for a phone: eph(65) | salt(16) | nonce(12) | AES-256-GCM, as Moba seals for phones (phones2.go)
async function sealPhone(box,plain){var peer=await S.importKey('raw',unb64(box),{name:'ECDH',namedCurve:'P-256'},false,[]);var eph=await S.generateKey({name:'ECDH',namedCurve:'P-256'},true,['deriveBits']);
 var bits=new Uint8Array(await S.deriveBits({name:'ECDH',public:peer},eph.privateKey,256));var salt=crypto.getRandomValues(new Uint8Array(16)),iv=crypto.getRandomValues(new Uint8Array(12));
 var key=await aes(bits,salt,'moba-telefon-v1');var ep=new Uint8Array(await S.exportKey('raw',eph.publicKey));return b64u(cat(ep,salt,iv,new Uint8Array(await S.encrypt({name:'AES-GCM',iv:iv},key,plain))))}
var ready=null;
function supported(){if(!ready)ready=(async function(){if(!S||!K.inbox||!window.fetch)return false;try{await S.generateKey({name:'X25519'},true,['deriveBits']);return true}catch(e){return false}})();return ready}
supported();
// seal: the body to post (sealed for Moba and for each phone); it fails only on encryption
async function seal(fields,meta){var plain=enc.encode(JSON.stringify({t:'polja',f:fields}));var body={_moba_sealed:await sealOwner(plain)};
 if(K.phones.length){var ph={};for(var i=0;i<K.phones.length;i++){try{ph[K.phones[i].id]=await sealPhone(K.phones[i].box,plain)}catch(e){}}body._moba_phones=JSON.stringify(ph)}
 for(var k in meta)if(k==='_gotcha'||k==='_next')body[k]=meta[k];return body}
async function post(url,body){var r=await fetch(url,{method:'POST',headers:{'Content-Type':'application/json','Accept':'application/json'},body:JSON.stringify(body),credentials:'same-origin'});var j={};try{j=await r.json()}catch(e){}
 if(!r.ok||!j.ok)throw new Error(j.error||(L('Poruka nije poslata (greška ','Порука није послата (грешка ','The message was not sent (error ')+r.status+L('). Pokušaj ponovo.','). Покушај поново.','). Please try again.')));return j}
function fieldsOf(form){var f={},meta={},n=0;new FormData(form).forEach(function(v,k){if(typeof v!=='string')return;if(k.charAt(0)==='_'){meta[k]=v;return}if(!f[k]){f[k]=[];n++}f[k].push(v)});return{f:f,meta:meta,n:n}}
function note(form,text,err){var d=form.parentNode&&form.parentNode.querySelector('.moba-poslato');if(!d){d=document.createElement('div');d.className='moba-poslato';d.setAttribute('role','status');form.parentNode.insertBefore(d,form.nextSibling)}
 d.textContent=text;d.style.cssText='padding:12px 14px;border-radius:8px;margin:12px 0;'+(err?'background:#fdecea;color:#8a1c12':'background:#e8f5e9;color:#1b5e20');return d}
document.addEventListener('submit',function(e){var form=e.target;if(!form||form.tagName!=='FORM'||e.defaultPrevented||form.hasAttribute('data-moba-obicno'))return;
 var url;try{url=new URL(form.getAttribute('action')||'',location.href)}catch(x){return}
 if(url.origin!==location.origin||!/\/_forms\/[A-Za-z0-9_-]{1,40}$/.test(url.pathname)||(form.getAttribute('method')||'get').toLowerCase()!=='post'||form.querySelector('input[type=file]'))return;
 e.preventDefault();var x=fieldsOf(form),btn=form.querySelector('[type=submit],button:not([type])');if(btn)btn.disabled=true;
 (async function(){var j;
  var body=null;try{if(x.n&&(await supported()))body=await seal(x.f,x.meta)}catch(err){body=null}
  if(!body){if(btn)btn.disabled=false;HTMLFormElement.prototype.submit.call(form);return} // as before: the gateway seals it
  try{j=await post(url.href,body)}catch(err){if(btn)btn.disabled=false;note(form,err.message||L('Poruka nije poslata. Pokušaj ponovo.','Порука није послата. Покушај поново.','The message was not sent. Please try again.'),true);return}
  form.dispatchEvent(new CustomEvent('moba:poslato',{detail:j,bubbles:true}));
  var next=x.meta._next;if(next&&next.charAt(0)==='/'&&next.charAt(1)!=='/'){location.href=new URL(next.slice(1),base).href;return}
  var d=note(form,j.code?L('Poruka je poslata. Tvoj kod: ','Порука је послата. Твој код: ','Your message is sent. Your code: ')+j.code+L(' (sačuvaj ga). ',' (сачувај га). ',' (keep it). '):L('Hvala! Poruka je poslata.','Хвала! Порука је послата.','Thank you! Your message is sent.'));
  if(j.check){var a=document.createElement('a');a.href=j.check;a.textContent=L('Proveri stanje','Провери стање','Check the status');d.appendChild(a)}
  var s=document.createElement('div');s.style.cssText='font-size:13px;opacity:.75;margin-top:4px';s.textContent=L('Šifrovano u tvom pregledaču: vidi je samo vlasnik sajta.','Шифровано у твом прегледачу: види је само власник сајта.','Encrypted in your browser: only the owner of the site can read it.');d.appendChild(s);form.reset();form.hidden=true;if(btn)btn.disabled=false})()},false);
// for a form made with JavaScript: mobaForma.posalji('kontakt', {ime:'…', poruka:'…'})
window.mobaForma={posalji:async function(name,obj){if(!/^[A-Za-z0-9_-]{1,40}$/.test(name))throw new Error('ime forme');if(!(await supported()))throw new Error('Ovaj pregledač ne može da šifruje poruku.');
 var f={},m={};for(var k in obj){var v=obj[k];if(k.charAt(0)==='_'){m[k]=String(v);continue}f[k]=Array.isArray(v)?v.map(String):[String(v)]}return post(new URL('_forms/'+name,base).href,await seal(f,m))},
 sifruje:supported};
})();`
