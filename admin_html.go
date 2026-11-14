package main

// Operator's page: /_moba/admin
const adminHTML = `<!doctype html><html lang="sr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>Moba kapija: upravljanje</title>
<style>
:root{--bg:#f3f5fa;--card:#fff;--ink:#15142b;--muted:#63627c;--line:#dcdfec;--acc:#3b2f6e;--ok:#1f7a4a;--warn:#b25e00;--bad:#b3261e}
*{box-sizing:border-box}[hidden]{display:none!important}
body{margin:0;background:var(--bg);color:var(--ink);font:15px/1.5 system-ui,-apple-system,Segoe UI,sans-serif}
main{max-width:1180px;margin:0 auto;padding:28px 20px 60px}
h1{font-size:24px;margin:0}h2{font-size:14px;color:var(--muted);margin:0 0 12px;font-weight:600}
header{display:flex;align-items:center;gap:16px;margin-bottom:20px}header .sp{margin-left:auto}
.card{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:18px 20px;margin-bottom:16px}
input,select{font:inherit;padding:8px 10px;border:1px solid var(--line);border-radius:8px;background:#fff;color:var(--ink)}
input[type=number]{width:90px}input[type=checkbox]{width:auto}
button{font:inherit;font-weight:600;border:0;border-radius:8px;padding:8px 14px;background:var(--acc);color:#fff;cursor:pointer}
button.g{background:#fff;color:var(--acc);box-shadow:inset 0 0 0 1px var(--acc)}button.d{background:#fff;color:var(--bad);box-shadow:inset 0 0 0 1px var(--bad)}
button.s{padding:5px 10px;font-size:13px}
.row{display:flex;gap:10px;align-items:center;flex-wrap:wrap}.muted{color:var(--muted)}.err{color:var(--bad)}
.stats{display:flex;gap:28px;flex-wrap:wrap}.stats b{font-size:26px;display:block;line-height:1.1}
table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:10px 8px;border-top:1px solid var(--line);vertical-align:top;font-size:14px}
th{color:var(--muted);font-weight:600;border-top:0}td.act{white-space:nowrap;text-align:right}td.act button{margin-left:4px}
.id{font:12px ui-monospace,Consolas,monospace;color:var(--muted)}
.b{display:inline-block;white-space:nowrap;border-radius:99px;padding:2px 10px;font-size:12px;font-weight:600}
.b.ok{background:#e3f4ea;color:var(--ok)}.b.trial{background:#e9e6fb;color:var(--acc)}.b.grace{background:#fff1dc;color:var(--warn)}
.b.suspended,.b.blocked{background:#fde7e5;color:var(--bad)}.b.pending{background:#eceef5;color:var(--muted)}
.dot{width:8px;height:8px;border-radius:50%;display:inline-block;background:#c5c7d6;margin-right:6px}.dot.on{background:var(--ok)}
tr.edit td{background:#fafbff}
.pol label{display:flex;gap:8px;align-items:center}
dialog.mdl{border:0;border-radius:14px;padding:22px 24px 18px;max-width:min(440px,calc(100vw - 32px));color:var(--ink);background:#fff;box-shadow:0 20px 60px rgba(30,20,10,.28);font:inherit}
dialog.mdl::backdrop{background:rgba(30,24,18,.45)}
dialog.mdl p{margin:0 0 16px;white-space:pre-line;line-height:1.5}
dialog.mdl input{width:100%;box-sizing:border-box;margin-bottom:16px}
dialog.mdl .mdl-row{display:flex;gap:10px;justify-content:flex-end}
</style></head><body><main>

<div id="login" class="card" style="max-width:440px;margin:80px auto" hidden>
 <h1 style="margin-bottom:6px">Upravljanje kapijom</h1>
 <p class="muted">Upiši ključ za upravljanje. Na serveru ga prikazuje komanda<br><code>sudo cat /var/lib/moba/admin.key</code></p>
 <div class="row"><input type="password" id="key" placeholder="Ključ" style="flex:1" autocomplete="current-password"><button id="go">Prijavi se</button></div>
 <div class="err" id="lerr" style="margin-top:8px"></div>
</div>

<div id="app" hidden>
<header><h1>Moba kapija</h1><span class="muted" id="base"></span><span class="sp"></span><button class="g s" id="out">Odjavi se</button></header>

<div class="card"><div class="stats" id="stats"></div></div>

<div class="card pol"><h2>Pravila za nove korisnike</h2>
 <div class="row">
  <label><input type="checkbox" id="pTrial"> Probni period bez odobrenja</label>
  <label>traje <input type="number" id="pDays" min="1"> dana</label>
  <label>do <input type="number" id="pMB" min="1"> MB</label>
  <label>poček posle isteka <input type="number" id="pGrace" min="0"> dana</label>
  <label>najviše <input type="number" id="pIP" min="1"> probnih naloga sa iste adrese</label>
 </div>
 <div class="row" style="margin-top:10px"><label style="flex:1">Kontakt koji korisnici vide <input type="text" id="pContact" style="flex:1" placeholder="npr. podrska@mobaweb.rs ili 06x xxx xxxx" maxlength="200"></label><button id="pSave">Sačuvaj pravila</button><span class="muted" id="pMsg"></span></div>
 <div class="muted" style="font-size:13px;margin-top:8px">Kad je probni period isključen, novi korisnik ne može da objavi sajt dok ga ne odobriš. Poček važi za sve naloge sa rokom.</div>
</div>

<div class="card"><div class="row" style="justify-content:space-between;margin-bottom:6px"><h2 style="margin:0">Sajtovi</h2>
 <span class="row"><input type="text" id="q" placeholder="Traži po imenu ili napomeni"><label class="muted"><input type="checkbox" id="onlyAtt"> samo oni koji traže pažnju</label></span></div>
 <div style="overflow-x:auto"><table id="tbl"></table></div>
</div>
</div>
</main>
<script>
function modal(text,o){o=o||{};return new Promise(res=>{const d=document.createElement('dialog');d.className='mdl';
 const p=document.createElement('p');p.textContent=text;d.appendChild(p);
 let inp=null;if(o.input!==undefined){inp=document.createElement('input');inp.type='text';inp.value=o.input;d.appendChild(inp)}
 const r=document.createElement('div');r.className='mdl-row';
 const done=v=>{d.close();d.remove();res(v)};
 if(o.cancel!==false){const c=document.createElement('button');c.className='g';c.textContent='Odustani';c.onclick=()=>done(inp?null:false);r.appendChild(c)}
 const ok=document.createElement('button');ok.textContent=o.ok||'U redu';ok.onclick=()=>done(inp?inp.value:true);r.appendChild(ok);
 d.appendChild(r);d.addEventListener('cancel',e=>{e.preventDefault();done(inp?null:false)});
 if(inp)inp.onkeydown=e=>{if(e.key==='Enter')ok.click()};
 document.body.appendChild(d);d.showModal();(inp||ok).focus();if(inp)inp.select()})}
const mAsk=(t,ok)=>modal(t,{ok:ok||'Potvrdi'}),mTell=t=>modal(t,{cancel:false}),mText=(t,v)=>modal(t,{input:v,ok:'Sačuvaj'});
const $=id=>document.getElementById(id);
function mk(t,c,x){const e=document.createElement(t);if(c)e.className=c;if(x!=null)e.textContent=x;return e}
async function api(path,body){const o=body?{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Admin':'1'},body:JSON.stringify(body)}:{};
 const r=await fetch('/_moba/admin/'+path,o);if(r.status===401){show(false);throw new Error('prijavi se')}if(!r.ok)throw new Error((await r.text()).trim());return r.json()}
function show(inApp){$('login').hidden=inApp;$('app').hidden=!inApp}
const dt=u=>u?new Date(u*1000).toLocaleDateString('sr-RS'):'bez roka';
const stName={ok:'Aktivan',trial:'Probni',grace:'Ističe: poček',suspended:'Ugašen',pending:'Čeka odobrenje',blocked:'Blokiran'};
let S=null,polTouched=false,openEdit='';
document.querySelectorAll('.pol input').forEach(i=>i.addEventListener('input',()=>polTouched=true));
function badge(a){const k=a.state==='ok'&&a.status==='trial'?'trial':a.state;return mk('span','b '+k,stName[k]||k)}
function attention(a){return a.state==='grace'||a.state==='suspended'||a.state==='pending'}
function render(){
 if(!S)return;$('base').textContent=S.base+' · v'+S.version;
 const st=$('stats');st.textContent='';const cnt=k=>S.accounts.filter(k).length;
 [['Sajtova',S.accounts.length],['Povezanih računara',S.nodes],['Probnih',cnt(a=>a.status==='trial'&&a.state==='ok')],['U počeku',cnt(a=>a.state==='grace')],['Ugašenih',cnt(a=>a.state==='suspended')],['Čeka odobrenje',cnt(a=>a.state==='pending')]]
  .forEach(x=>{const d=mk('div');d.appendChild(mk('b','',String(x[1])));d.appendChild(mk('span','muted',x[0]));st.appendChild(d)});
 if(!polTouched){const p=S.policy;$('pTrial').checked=p.trial;$('pDays').value=p.trial_days;$('pMB').value=p.trial_mb;$('pGrace').value=p.grace_days;$('pIP').value=p.trials_per_ip;$('pContact').value=p.contact||''}
 const t=$('tbl');t.textContent='';const h=mk('tr');['Sajt','Stanje','Važi do','Veličina','Napomena',''].forEach(x=>h.appendChild(mk('th','',x)));t.appendChild(h);
 const q=$('q').value.trim().toLowerCase();
 let rows=S.accounts.filter(a=>(!$('onlyAtt').checked||attention(a))&&(!q||(a.name||'').includes(q)||a.site.includes(q)||(a.note||'').toLowerCase().includes(q)));
 rows.sort((a,b)=>(attention(b)-attention(a))||(b.created-a.created));
 if(!rows.length){const tr=mk('tr');const td=mk('td','muted','Nema sajtova za prikaz.');td.colSpan=6;tr.appendChild(td);t.appendChild(tr)}
 rows.forEach(a=>{const tr=mk('tr');
  const c1=mk('td');const dot=mk('span','dot'+(a.online?' on':''));dot.title=a.online?'vlasnik je povezan':'vlasnik nije povezan';c1.appendChild(dot);
  if(a.kb){const l=mk('a','',a.name||a.site);l.href=a.url;l.target='_blank';l.rel='noopener';c1.appendChild(l)}else c1.appendChild(mk('span','',a.name||'(bez imena)'));
  c1.appendChild(mk('div','id',a.site+' · otvoren '+dt(a.created)+(a.ip?' · '+a.ip:'')));tr.appendChild(c1);
  const c2=mk('td');c2.appendChild(badge(a));tr.appendChild(c2);
  const c3=mk('td','',dt(a.until));if(a.until&&a.state==='grace')c3.appendChild(mk('div','muted','gasi se '+dt(a.off_at)));if(a.until&&a.state==='ok'){const d=Math.ceil((a.until-S.now)/86400);if(d<=7)c3.appendChild(mk('div','muted','još '+d+' d'))}tr.appendChild(c3);
  tr.appendChild(mk('td','',(a.kb>=1024?(a.kb/1024).toFixed(1)+' MB':a.kb+' KB')+(a.max_mb?' / '+a.max_mb+' MB':'')));
  tr.appendChild(mk('td','',a.note||''));
  const c6=mk('td','act');const btn=(l,cls,fn)=>{const b=mk('button','s '+cls,l);b.onclick=fn;c6.appendChild(b)};
  const act=async(body,ask)=>{if(ask&&!await mAsk(ask))return;try{await api('account',Object.assign({site:a.site},body));load()}catch(e){mTell(e.message)}};
  if(a.status==='blocked')btn('Odblokiraj','g',()=>act({action:'unblock'}));
  else{const sel=mk('select');[['','Odobri…'],['1','+ 1 mesec'],['3','+ 3 meseca'],['12','+ 12 meseci'],['0','bez roka']].forEach(o=>{const op=mk('option','',o[1]);op.value=o[0];sel.appendChild(op)});
   sel.onchange=()=>{if(sel.value==='')return;act({action:'approve',months:parseInt(sel.value,10)})};c6.appendChild(sel);
   btn('Blokiraj','d',()=>act({action:'block'},'Blokirati sajt „'+(a.name||a.site)+'“? Odmah prestaje da se prikazuje.'))}
  btn('Izmeni','g',()=>{openEdit=openEdit===a.site?'':a.site;render()});
  btn('Obriši','d',()=>act({action:'delete'},'Obrisati nalog, kopiju sajta i ime „'+(a.name||a.site)+'“? Ovo se ne može vratiti.'));
  tr.appendChild(c6);t.appendChild(tr);
  if(openEdit===a.site){const er=mk('tr','edit');const td=mk('td');td.colSpan=6;const f=mk('div','row');
   const d=mk('input');d.type='date';if(a.until){const x=new Date(a.until*1000);d.value=x.getFullYear()+'-'+String(x.getMonth()+1).padStart(2,'0')+'-'+String(x.getDate()).padStart(2,'0')}
   const mb=mk('input');mb.type='number';mb.min=0;mb.value=a.max_mb||0;const nt=mk('input');nt.type='text';nt.value=a.note||'';nt.style.flex='1';nt.maxLength=500;nt.placeholder='ime, telefon, da li je platio…';
   f.append(mk('span','muted','Važi do'),d,mk('span','muted','(prazno = bez roka)  Najviše MB'),mb,mk('span','muted','(0 = bez ograničenja)  Napomena'),nt);
   const sv=mk('button','s','Sačuvaj');sv.onclick=async()=>{try{await api('account',{site:a.site,action:'edit',until:d.value?Math.floor(new Date(d.value+'T23:59:59').getTime()/1000):0,max_mb:parseInt(mb.value,10)||0,note:nt.value});openEdit='';load()}catch(e){mTell(e.message)}};
   f.appendChild(sv);td.appendChild(f);er.appendChild(td);t.appendChild(er)}
 });
}
async function load(){try{S=await api('state');show(true);render()}catch(e){}}
$('go').onclick=async()=>{try{const r=await fetch('/_moba/admin/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({key:$('key').value})});
 if(!r.ok)throw new Error((await r.text()).trim());$('key').value='';$('lerr').textContent='';load()}catch(e){$('lerr').textContent=e.message}};
$('key').addEventListener('keydown',e=>{if(e.key==='Enter')$('go').click()});
$('out').onclick=async()=>{await fetch('/_moba/admin/logout',{method:'POST'});S=null;show(false)};
$('pSave').onclick=async()=>{try{await api('policy',{trial:$('pTrial').checked,trial_days:parseInt($('pDays').value,10),trial_mb:parseInt($('pMB').value,10),grace_days:parseInt($('pGrace').value,10),trials_per_ip:parseInt($('pIP').value,10),contact:$('pContact').value});
 polTouched=false;$('pMsg').textContent='Sačuvano.';setTimeout(()=>$('pMsg').textContent='',2000);load()}catch(e){$('pMsg').textContent=e.message}};
$('q').oninput=render;$('onlyAtt').onchange=render;
show(false);load();setInterval(()=>{if(!$('app').hidden&&!openEdit)load()},15000);
</script></body></html>`
