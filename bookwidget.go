package main

import "net/http"

// serveBookWidget: /_book.js, the booking block a site puts on a page with
//
//	<div data-moba-termini="termini"></div>
//	<script src="/_book.js" defer></script>
//
// It shows the free slots, takes the booking, and with ?moba-kod=… lets the
// visitor see or cancel it. Plain JavaScript, no outside files; the look can
// be changed with the CSS variable --mbk-accent and the .mbk classes.
func serveBookWidget(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Write([]byte(bookWidgetJS))
}

const bookWidgetJS = `(function(){
var me=document.currentScript,base=me&&me.src?me.src.replace(/_book\.js(\?.*)?$/,''):'/';
var EN=/^en/i.test(document.documentElement.lang||'');
function t(sr,en){return EN?en:sr}
if(!document.getElementById('mbk-css')){var st=document.createElement('style');st.id='mbk-css';st.textContent=
'.mbk{--a:var(--mbk-accent,#1f6fe5);font:inherit;max-width:640px}.mbk *{box-sizing:border-box}'+
'.mbk-days,.mbk-slots{display:flex;flex-wrap:wrap;gap:8px;margin:10px 0}'+
'.mbk button{font:inherit;cursor:pointer;border-radius:10px;border:1.5px solid var(--a);background:#fff;color:var(--a);padding:8px 12px}'+
'.mbk button.on,.mbk button.go{background:var(--a);color:#fff}.mbk button:disabled{opacity:.4;cursor:default}'+
'.mbk-day{min-width:72px;line-height:1.2}.mbk-day small{display:block;opacity:.8}'+
'.mbk label{display:block;margin:10px 0 4px;font-size:.92em}.mbk input,.mbk textarea{font:inherit;width:100%;padding:9px 11px;border:1px solid #c9d2e3;border-radius:9px}'+
'.mbk-msg{margin:10px 0;padding:10px 12px;border-radius:10px;background:#eef4ff}.mbk-err{background:#fdecea;color:#a3221a}'+
'.mbk-code{font:700 1.4em ui-monospace,Menlo,monospace;letter-spacing:.06em}.mbk-hp{position:absolute;left:-9999px;width:1px;height:1px;overflow:hidden}'+
'.mbk-nav{display:flex;justify-content:space-between;margin-top:6px}';
document.head.appendChild(st)}
function el(tag,cls,txt){var e=document.createElement(tag);if(cls)e.className=cls;if(txt!=null)e.textContent=txt;return e}
function api(path,opt){return fetch(base+'_book/'+path,opt).then(function(r){return r.json().then(function(j){j._status=r.status;return j})})}
function fmtDay(d,tz){var x=new Date(d+'T12:00:00Z');return{wd:x.toLocaleDateString(EN?'en-GB':'sr-Latn-RS',{weekday:'short',timeZone:'UTC'}),dm:x.toLocaleDateString(EN?'en-GB':'sr-Latn-RS',{day:'numeric',month:'numeric',timeZone:'UTC'})}}
function msg(box,text,err){var m=el('div','mbk-msg'+(err?' mbk-err':''),text);box.appendChild(m);return m}
function err(j){return(EN&&j.error_en)?j.error_en:(j.error||t('Nešto nije u redu. Pokušaj ponovo.','Something went wrong. Please try again.'))}
function start(box){var cal=box.getAttribute('data-moba-termini')||'termini';box.classList.add('mbk');
 var q=new URLSearchParams(location.search).get('moba-kod');if(q){showCode(box,cal,q);return}
 var from=0,data=null,day=null;
 function load(){box.textContent='';msg(box,t('Učitavam slobodne termine…','Loading free slots…'));
  var d=new Date();d.setDate(d.getDate()+from);var od=d.toISOString().slice(0,10);
  api(encodeURIComponent(cal)+'?dana=14&od='+od).then(function(j){if(!j.ok){box.textContent='';msg(box,err(j),1);return}data=j;day=null;draw()}).catch(function(e){if(window.console)console.warn('moba termini:',e);box.textContent='';msg(box,t('Termini trenutno nisu dostupni.','Slots are not available right now.'),1)})}
 function draw(){box.textContent='';if(data.title)box.appendChild(el('h3','',data.title));
  box.appendChild(el('div','',t('Izaberi dan:','Choose a day:')));
  var ds=el('div','mbk-days'),any=false;data.days.forEach(function(x){x.slots=x.slots||[];var f=fmtDay(x.date),b=el('button','mbk-day'+(day===x?' on':''));b.type='button';
   b.appendChild(el('span','',f.wd));b.appendChild(el('small','',f.dm));b.disabled=!x.slots.length;if(x.slots.length)any=true;b.onclick=function(){day=x;draw()};ds.appendChild(b)});box.appendChild(ds);
  var nav=el('div','mbk-nav'),p=el('button','',t('← Ranije','← Earlier')),n=el('button','',t('Kasnije →','Later →'));p.type=n.type='button';
  p.disabled=from<=0;n.disabled=from+14>(data.days_ahead||14);p.onclick=function(){from=Math.max(0,from-14);load()};n.onclick=function(){from+=14;load()};nav.appendChild(p);nav.appendChild(n);box.appendChild(nav);
  if(!any)msg(box,t('U ovim danima nema slobodnih termina.','There are no free slots on these days.'));
  if(day){box.appendChild(el('div','',t('Izaberi vreme:','Choose a time:')));var ss=el('div','mbk-slots');day.slots.forEach(function(s){var b=el('button','',s.time);b.type='button';b.onclick=function(){form(s)};ss.appendChild(b)});box.appendChild(ss)}}
 function form(s){var f=fmtDay(day.date);box.textContent='';msg(box,t('Termin: ','Slot: ')+f.wd+' '+f.dm+' '+s.time);
  var fm=el('form');function field(name,label,type,req){fm.appendChild(el('label','',label+(req?' *':'')));var i=document.createElement(type==='area'?'textarea':'input');if(type!=='area')i.type=type;i.name=name;if(req)i.required=true;fm.appendChild(i);return i}
  field('ime',t('Ime i prezime','Name'),'text',1);field('telefon',t('Telefon','Phone'),'tel');field('email',t('Mejl','Email'),'email');field('napomena',t('Napomena','Note'),'area');
  var hp=el('div','mbk-hp');var hi=document.createElement('input');hi.name='_gotcha';hi.tabIndex=-1;hi.autocomplete='off';hp.appendChild(hi);fm.appendChild(hp);
  var row=el('div','mbk-nav');row.style.marginTop='14px';var back=el('button','',t('Nazad','Back'));back.type='button';back.onclick=draw;var go=el('button','go',t('Rezerviši','Book'));row.appendChild(back);row.appendChild(go);fm.appendChild(row);
  var out=el('div');fm.appendChild(out);
  fm.onsubmit=function(e){e.preventDefault();var v={t:s.t};['ime','telefon','email','napomena','_gotcha'].forEach(function(k){v[k]=fm.elements[k].value});
   out.textContent='';if(!v.telefon.trim()&&!v.email.trim()){msg(out,t('Upiši telefon ili mejl.','Enter a phone number or email.'),1);return}go.disabled=true;
   api(encodeURIComponent(cal),{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(v)}).then(function(j){go.disabled=false;
    if(!j.ok){msg(out,err(j),1);if(j._status===409)setTimeout(load,1500);return}done(j)}).catch(function(){go.disabled=false;msg(out,t('Rezervacija nije poslata. Pokušaj ponovo.','The booking was not sent. Please try again.'),1)})};
  box.appendChild(fm)}
 function done(j){box.textContent='';var m=msg(box,'');m.appendChild(el('b','',t('Termin je rezervisan: ','Your slot is booked: ')+(j.label||'')));
  m.appendChild(el('div','',t('Tvoj kod (sačuvaj ga, njime proveravaš ili otkazuješ termin):','Your code (keep it: you use it to check or cancel the booking):')));m.appendChild(el('div','mbk-code',j.code));
  var u=location.href.split('#')[0].replace(/([?&])moba-kod=[^&]*&?/,'$1').replace(/[?&]$/,'');var a=el('a','',t('Link za proveru i otkazivanje','Link to check or cancel'));a.href=u+(u.indexOf('?')<0?'?':'&')+'moba-kod='+encodeURIComponent(j.code);m.appendChild(a)}
 load()}
function showCode(box,cal,code){box.textContent='';msg(box,t('Proveravam rezervaciju…','Checking the booking…'));
 api(encodeURIComponent(cal)+'/kod?k='+encodeURIComponent(code)).then(function(j){box.textContent='';if(!j.ok){msg(box,err(j),1);return}
  var m=msg(box,'');m.appendChild(el('b','',t('Tvoj termin: ','Your slot: ')+j.label));box.appendChild(el('div','mbk-code',code));
  if(!j.past){var c=el('button','',t('Otkaži termin','Cancel the booking'));c.type='button';c.style.marginTop='10px';c.onclick=function(){if(!confirm(t('Otkazati termin '+j.label+'?','Cancel the booking for '+j.label+'?')))return;c.disabled=true;
   api(encodeURIComponent(cal)+'/otkazi',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({k:code})}).then(function(x){box.textContent='';msg(box,x.ok?t('Termin je otkazan.','The booking is cancelled.'):err(x),!x.ok)})};box.appendChild(c)}})}
function init(){var bs=document.querySelectorAll('[data-moba-termini]');for(var i=0;i<bs.length;i++)start(bs[i])}
if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',init);else init();
})();
`
