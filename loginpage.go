package main

// loginHTML: the panel's login page (when the panel has a password).
const loginHTML = `<!doctype html><html lang="sr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Moba: prijava</title>
<style>
@font-face{font-family:"Inter";src:url(/fonts/inter-latin-wght-normal.woff2) format("woff2");font-weight:100 900;font-style:normal;font-display:swap;unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}@font-face{font-family:"Inter";src:url(/fonts/inter-latin-ext-wght-normal.woff2) format("woff2");font-weight:100 900;font-style:normal;font-display:swap;unicode-range:U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C0,U+2113,U+2C60-2C7F,U+A720-A7FF}@font-face{font-family:"Inter";src:url(/fonts/inter-latin-wght-italic.woff2) format("woff2");font-weight:100 900;font-style:italic;font-display:swap;unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}


*{box-sizing:border-box}body{margin:0;min-height:100vh;display:flex;flex-direction:column;background:#eef2f8;color:#141d38;font:15.5px/1.55 "Inter",system-ui,sans-serif}
.top{background:#0f1a3c;height:40px}.wrap{flex:1;display:grid;place-items:center;padding:32px 16px}
.box{width:min(400px,100%);background:#fff;border:1px solid #dfe5f1;border-radius:14px;box-shadow:0 8px 30px rgba(15,26,60,.08);overflow:hidden}
.hd{background:#0f1a3c;color:#fff;padding:22px 26px;display:flex;gap:12px;align-items:center}.hd h1{font:italic 800 22px/1.1 "Inter",system-ui;margin:0;letter-spacing:-.02em}.hd p{margin:2px 0 0;color:#aebce0;font-size:14px}
.bd{padding:22px 26px 24px}label{display:block;font-size:14px;font-weight:600;margin:0 0 6px}
input[type=password],input[type=text]{width:100%;padding:11px 12px;border:1px solid #cfd7e6;border-radius:8px;font:inherit;margin-bottom:14px}
.pwwrap{position:relative;margin-bottom:14px}.pwwrap input{padding-right:46px;margin-bottom:0;display:block}.pwwrap .pwshow{position:absolute;right:5px;top:50%;transform:translateY(-50%);width:36px;height:36px;padding:0;display:grid;place-items:center;border:0;border-radius:8px;background:transparent;color:#5a6785;cursor:pointer}.pwwrap .pwshow:hover{background:#eef2fa;color:#1a2a5e}.pwwrap .pwshow:focus-visible{outline:2px solid #1f6fe5;outline-offset:1px}.pwshow svg{width:20px;height:20px;fill:none;stroke:currentColor;stroke-width:2;stroke-linecap:round;stroke-linejoin:round}.pwshow .x{display:none}.pwshow[aria-pressed="true"] .x{display:inline}
input:focus-visible,button:focus-visible{outline:3px solid #8fb8ff;outline-offset:1px}
.rm{display:flex;gap:8px;align-items:center;font-size:14px;margin:-2px 0 16px;font-weight:400}
button{width:100%;background:#1f6fe5;color:#fff;border:0;border-radius:8px;padding:11px;font:inherit;font-weight:600;cursor:pointer}button:hover{background:#1657b8}button:disabled{opacity:.6}
.err{color:#b3261e;font-size:14px;min-height:20px;margin-top:10px}.lk{background:none;color:#1f6fe5;width:auto;padding:0;font-weight:500;font-size:14px;margin-top:14px}.lk:hover{background:none;text-decoration:underline}
.muted{color:#6b7693;font-size:13px}
</style></head><body><div class="top"></div><div class="wrap"><div class="box">
<div class="hd"><svg width="40" height="40" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="15.6" fill="#1a2a5e"/><path d="M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#6fa0f0" stroke-width="1.4"/><circle cx="16" cy="16" r="4.6" fill="#fff"/><circle cx="16" cy="16" r="2.9" fill="#1f6fe5"/></svg><div><h1>Moba</h1><p id="sub">Prijava na panel</p></div></div>
<form class="bd" id="f">
<div id="pwBox"><label for="pw" id="lPw">Lozinka</label><div class="pwwrap"><input type="password" id="pw" autocomplete="current-password" required autofocus><button type="button" id="pwShow" class="pwshow" aria-pressed="false" aria-label="Prikaži lozinku" title="Prikaži lozinku"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/><path class="x" d="M4 4l16 16"/></svg></button></div></div>
<div id="codeBox" hidden><label for="code" id="lCode">Kod iz aplikacije za prijavu</label><input type="text" id="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" placeholder="123456"></div>
<div id="recBox" hidden><label for="rec" id="lRec">Kod za oporavak</label><input type="text" id="rec" autocomplete="off" placeholder="XXXX-XXXX-XXXX-XXXX"><p class="muted" id="recHint">Kod za oporavak otvara panel i uklanja lozinku. Posle postavi novu (Ovaj računar → Prijava na panel).</p></div>
<label class="rm"><input type="checkbox" id="rem"> <span id="lRem">Zapamti me na ovom računaru 30 dana</span></label>
<button id="go">Prijavi se</button><div class="err" id="err" role="alert"></div>
<button type="button" class="lk" id="forgot">Zaboravio si lozinku?</button>
</form></div></div>
<script>
const EN='__LANG__'==='en',$=id=>document.getElementById(id),T=(s,e)=>EN?e:s;
(function(){const b=$('pwShow'),i=$('pw');if(!b||!i)return;const lab=v=>{const t=v?T('Sakrij lozinku','Hide password'):T('Prikaži lozinku','Show password');b.setAttribute('aria-label',t);b.title=t};lab(false);b.onclick=()=>{const v=i.type==='password';i.type=v?'text':'password';lab(v);b.setAttribute('aria-pressed',v);i.focus()}})();
// one panel tab: a newly opened tab (e.g. a click on the tray icon) asks the older ones to close
(function(){if(!window.BroadcastChannel)return;const ch=new BroadcastChannel('moba-panel'),me=Math.random().toString(36).slice(2);
 const T2=(a,b)=>(EN?b:a);
 function elsewhere(){if(document.getElementById('mobaElse'))return;const o=document.createElement('div');o.id='mobaElse';
  o.style.cssText='position:fixed;inset:0;z-index:100;background:rgba(16,27,59,.72);display:grid;place-items:center;padding:20px;font:16px/1.5 system-ui,sans-serif';
  const b=document.createElement('div');b.style.cssText='background:#fff;color:#141d38;border-radius:14px;padding:22px 24px;max-width:420px;text-align:center;box-shadow:0 20px 60px rgba(0,0,0,.3)';
  const p=document.createElement('p');p.style.margin='0 0 16px';p.textContent=T2('Moba je otvorena u drugoj kartici pregledača. Ovu karticu možeš da zatvoriš.','Moba is open in another browser tab. You can close this tab.');
  const u=document.createElement('button');u.textContent=T2('Koristi ovu karticu','Use this tab');u.style.cssText='background:#1f6fe5;color:#fff;border:0;border-radius:8px;padding:10px 18px;font:inherit;font-weight:600;cursor:pointer';
  u.onclick=()=>{ch.postMessage({t:'novi',id:me});o.remove();location.reload()};b.append(p,u);o.appendChild(b);document.body.appendChild(o)}
 ch.onmessage=e=>{const m=e.data||{};if(m.t==='novi'&&m.id!==me){window.close();setTimeout(elsewhere,400)}};
 ch.postMessage({t:'novi',id:me})})();

if(EN){document.documentElement.lang='en';$('sub').textContent='Log in to the panel';$('lPw').textContent='Password';$('lCode').textContent='Code from the authenticator app';$('lRec').textContent='Recovery code';$('recHint').textContent='The recovery code opens the panel and removes the password. Then set a new one (This computer → Panel login).';$('lRem').textContent='Remember me on this computer for 30 days';$('go').textContent='Log in';$('forgot').textContent='Forgot the password?';document.title='Moba: log in'}
let rec=false;
$('forgot').onclick=()=>{rec=!rec;$('recBox').hidden=!rec;$('pwBox').hidden=rec;$('codeBox').hidden=true;$('pw').required=!rec;$('forgot').textContent=rec?T('Nazad na lozinku','Back to the password'):T('Zaboravio si lozinku?','Forgot the password?');(rec?$('rec'):$('pw')).focus()};
$('f').onsubmit=async e=>{e.preventDefault();const b=$('go');b.disabled=true;$('err').textContent='';
 try{const r=await fetch('/api/login',{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Panel':'1'},body:JSON.stringify(rec?{recovery:$('rec').value}:{password:$('pw').value,code:$('code').value,remember:$('rem').checked})});
  if(!r.ok)throw new Error((await r.text()).trim());const x=await r.json();
  if(x.need_code){$('codeBox').hidden=false;$('code').required=true;$('code').focus();b.disabled=false;return}
  history.replaceState(null,'','/'+(x.recovered?'#oporavak':location.hash));location.reload()}catch(err){$('err').textContent=err.message;b.disabled=false}};
</script></body></html>`
