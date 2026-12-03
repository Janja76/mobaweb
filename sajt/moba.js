(function(){
var L=document.documentElement.lang==='en'?'en':'sr';
var bar=document.querySelector('.bar'),up=document.getElementById('up');
function onScroll(){var y=window.scrollY;bar.classList.toggle('stuck',y>50);up.classList.toggle('on',y>500)}
addEventListener('scroll',onScroll,{passive:true});onScroll();
up.onclick=function(){scrollTo({top:0,behavior:'smooth'})};
var bg=document.querySelector('.burger'),menu=document.querySelector('.menu');
/* telefon: meni preko celog ekrana ispod trake; stranica iza se ne pomera; zatvara ga X, Esc, izbor stavke ili širi ekran */
function meni(o){if(!menu||!bg)return;if(o)document.documentElement.style.setProperty('--meni-vrh',Math.max(0,Math.round(bar.getBoundingClientRect().bottom))+'px');
 menu.classList.toggle('open',o);bg.setAttribute('aria-expanded',o);bg.setAttribute('aria-label',o?(L==='en'?'Close menu':'Zatvori meni'):(L==='en'?'Menu':'Meni'));document.documentElement.classList.toggle('meni-otvoren',o)}
if(bg){if(menu&&!menu.id)menu.id='meni';bg.onclick=function(){meni(!menu.classList.contains('open'))};
 menu.addEventListener('click',function(e){if(e.target.closest('a')&&!e.target.closest('.acct-btn'))meni(false)});
 addEventListener('keydown',function(e){if(e.key==='Escape'&&menu.classList.contains('open')){meni(false);bg.focus()}});
 addEventListener('resize',function(){if(innerWidth>980&&menu.classList.contains('open'))meni(false)})}
document.querySelectorAll('.soc a').forEach(function(a){a.addEventListener('click',function(e){if(a.getAttribute('href')==='#')e.preventDefault()})});
/* account: "Prijava" opens the sign-in form; when signed in, the header shows the e-mail (link to /nalog/) and "Odjava".
   moba-rano.js and moba-glava.js have already drawn the signed-in header, so nothing jumps; here it is only confirmed. */
var ac=document.querySelector('.acct');
if(ac){var ab=ac.querySelector('.acct-btn'),pop=ac.querySelector('.acct-pop'),H=document.documentElement;
 function closePop(){pop.hidden=true;ab.setAttribute('aria-expanded','false')}
 var oa=pop.querySelector('.acct-oa');
 if(oa&&window.fetch)fetch('/nalog/oauth/dostupno',{cache:'no-store'}).then(function(r){return r.ok?r.json():[]}).then(function(l){var n=0;(l||[]).forEach(function(p){var a=oa.querySelector('[data-p="'+p+'"]');if(a){a.hidden=false;n++}});if(n)oa.hidden=false}).catch(function(){});
 if(!ac.classList.contains('in'))ab.setAttribute('aria-expanded','false');
 ab.addEventListener('click',function(e){if(ac.classList.contains('in'))return;e.preventDefault();pop.hidden=!pop.hidden;ab.setAttribute('aria-expanded',!pop.hidden);if(!pop.hidden)pop.querySelector('input,a.oa:not([hidden])').focus()});
 document.addEventListener('click',function(e){if(!ac.contains(e.target))closePop()});
 document.addEventListener('keydown',function(e){if(e.key==='Escape'&&!pop.hidden){closePop();ab.focus()}});
 var NAL=window.MobaNalog;
 if(NAL&&H.classList.contains('signed')){
  fetch('/nalog/ja',{credentials:'same-origin',cache:'no-store'}).then(function(r){if(!r.ok)throw 0;return r.json()}).then(function(d){if(!d||!d.email)throw 0;NAL.signedIn(d.email);try{localStorage.setItem('moba_email',d.email)}catch(x){}}).catch(function(){NAL.signedOut()})}}
var y=document.getElementById('yr');if(y)y.textContent=new Date().getFullYear();

/* guide: contents built from the headings */
var doc=document.querySelector('.doc');
if(doc){var toc=document.createElement('aside');toc.className='toc';var tb=document.createElement('b');tb.textContent=L==='en'?'On this page':'Na ovoj strani';toc.appendChild(tb);
 doc.querySelectorAll('.prose h2').forEach(function(h,i){h.id='d'+i;var a=document.createElement('a');a.href='#d'+i;a.textContent=h.textContent;toc.appendChild(a)});doc.appendChild(toc)}

/* map of the network */
var mp=document.getElementById('mapa');
// 1. 12. 2026: the map is hidden for now (data-skriveno on the section); remove the attribute in build.py to show it again
if(mp&&!mp.hasAttribute('data-skriveno')){fetch('/_moba/api/map').then(function(r){if(!r.ok)throw 0;return r.json()}).then(function(S){if(!S.length)return;
 var L0=12.5,L1=30,B0=39,B1=49.5,box=mp.querySelector('.dots'),out=[],max=Math.max.apply(null,S.map(function(s){return s.n}));
 S.sort(function(a,b){return b.n-a.n});var lab=0;
 S.forEach(function(s){if(L==='en'&&s.en)s.name=s.en;if(s.lon<L0||s.lon>L1||s.lat<B0||s.lat>B1){out.push(s.name+' ('+s.n+')');return}
  var d=document.createElement('div');d.className='dot'+(lab++<6?' lab':'');var z=10+10*Math.sqrt(s.n/max);d.style.width=d.style.height=z+'px';
  d.style.left=((s.lon-L0)/(L1-L0)*100)+'%';d.style.top=((B1-s.lat)/(B1-B0)*100)+'%';var t=document.createElement('span');t.textContent=s.name+' · '+s.n;d.appendChild(t);box.appendChild(d)});
 var m=mp.querySelector('.map-more');if(out.length)m.textContent=m.dataset.more+out.join(', ');mp.hidden=false}).catch(function(){})}

/* counters */
var cs=document.querySelectorAll('[data-count]');
if(cs.length){var cbox=document.querySelector('section.counters');if(cbox)cbox.hidden=true;
 fetch('/_moba/api/public').then(function(r){if(!r.ok)throw 0;return r.json()}).then(function(d){
 if((d.sites||0)<20)return;if(cbox)cbox.hidden=false;
 cs.forEach(function(el){var to=d[el.dataset.count]||0,t0=null,red=matchMedia('(prefers-reduced-motion:reduce)').matches;
  function fmt(n){return Math.round(n).toLocaleString(L==='en'?'en-GB':'sr-RS')}
  if(red||!to){el.textContent=fmt(to);return}
  function step(t){if(!t0)t0=t;var p=Math.min(1,(t-t0)/1200);el.textContent=fmt(to*(1-Math.pow(1-p,3)));if(p<1)requestAnimationFrame(step)}
  requestAnimationFrame(step)})}).catch(function(){})}

/* contact form */
var f=document.getElementById('cf');
if(f){var kind=new URLSearchParams(location.search).get('k');if(kind==='q'||kind==='izrada')f.kind.value='question';if(kind==='izrada'&&!f.message.value)f.message.value=L==='en'?'I would like help making my site. My business: ':'Treba mi pomoć oko izrade sajta. Čime se bavim: ';if(kind==='abuse'){f.kind.value='abuse';f.message.placeholder=L==='en'?'Address of the site and what is wrong with it':'Adresa sajta i šta nije u redu sa njim'}
 f.addEventListener('submit',function(e){e.preventDefault();var m=f.querySelector('.msg'),b=f.querySelector('button');
  var T=L==='en'?{ok:'Thank you, your message has been sent. We will get back to you soon.',err:'The message was not sent. Please try again later.',many:'Too many messages from this address. Please try again later.'}
                :{ok:'Hvala, poruka je poslata. Javićemo ti se uskoro.',err:'Poruka nije poslata. Pokušaj ponovo malo kasnije.',many:'Previše poruka sa ove adrese. Pokušaj ponovo kasnije.'};
  var msg=f.message.value.trim();if(f.site.value.trim()&&f.kind.value!=='abuse')msg=(L==='en'?'Wanted site name: ':'Željeno ime sajta: ')+f.site.value.trim()+(msg?'\n\n'+msg:'');
  b.disabled=true;m.className='msg';m.textContent='';
  fetch('/_moba/api/contact',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({kind:f.kind.value,name:f.name.value,contact:f.contact.value,message:msg,lang:L,_gotcha:f._gotcha.value})})
  .then(function(r){if(r.status===429)throw new Error(T.many);if(!r.ok)throw new Error(T.err);m.className='msg ok';m.textContent=T.ok;f.reset()})
  .catch(function(er){m.className='msg err';m.textContent=er.message===T.many?T.many:T.err}).then(function(){b.disabled=false})})}

/* network animation in the hero: the network grows, sites travel to the gateway
   and to neighbours, visitors' requests are answered even when the owner is off */
var cv=document.getElementById('net');if(!cv)return;
var cx=cv.getContext('2d'),W=0,H=0,dpr=Math.min(2,devicePixelRatio||1),red=matchMedia('(prefers-reduced-motion:reduce)').matches;
var seed=11;function rnd(){seed=(seed*16807)%2147483647;return seed/2147483647}
var N=[],P=[],G={x:.5,y:.5},T0=performance.now();
for(var i=0;i<16;i++){var a=i/16*Math.PI*2+rnd()*.3,r=.22+rnd()*.22;N.push({x:G.x+Math.cos(a)*r,y:G.y+Math.sin(a)*r,born:.6+i*.9,off:0,nb:[]})}
N.forEach(function(n,i){var d=N.map(function(m,j){return{j:j,d:j===i?9:Math.hypot(m.x-n.x,m.y-n.y)}}).sort(function(a,b){return a.d-b.d});n.nb=[d[0].j,d[1].j]});
function size(){var r=cv.getBoundingClientRect();W=r.width;H=r.height;cv.width=W*dpr;cv.height=H*dpr;cx.setTransform(dpr,0,0,dpr,0,0)}
function px(p){return{x:p.x*W,y:p.y*H}}
function pulse(a,b,col,t,dur,next){P.push({a:a,b:b,col:col,t:t,dur:dur||1.1,next:next})}
var lastPub=0,lastVis=0,lastOff=0;
function draw(now){var t=red?60:(now-T0)/1000;cx.clearRect(0,0,W,H);var g=px(G),alive=N.filter(function(n){return t>n.born});
 N.forEach(function(n){if(t<n.born)return;var p=px(n),k=Math.min(1,(t-n.born)/.9);
  n.nb.forEach(function(j){var m=N[j];if(t<m.born)return;var q=px(m);cx.strokeStyle='rgba(140,170,240,.16)';cx.setLineDash([3,5]);cx.lineWidth=1;cx.beginPath();cx.moveTo(p.x,p.y);cx.lineTo(q.x,q.y);cx.stroke()});
  cx.setLineDash([]);cx.strokeStyle='rgba(140,180,255,'+(.34*k)+')';cx.lineWidth=1.2;cx.beginPath();cx.moveTo(p.x,p.y);cx.lineTo(p.x+(g.x-p.x)*k,p.y+(g.y-p.y)*k);cx.stroke()});
 if(!red){
  if(alive.length>1&&t-lastPub>2){lastPub=t;var o=alive[Math.floor(rnd()*alive.length)];if(!o.off||t>o.off)pulse(o,G,'#8fb8ff',t,1,function(tt){var k=0;alive.forEach(function(m){if(m!==o&&k<3&&rnd()<.5&&!(m.off&&tt<m.off)){k++;pulse(G,m,'#8fb8ff',tt+k*.15,1.1)}})})}
  if(alive.length>2&&t-lastVis>.9){lastVis=t;var edge={x:G.x+(rnd()-.5)*.5,y:rnd()<.5?0:1},tg=alive[Math.floor(rnd()*alive.length)];
   if(tg.off&&t<tg.off){var alt=N[tg.nb[0]];tg=(t>alt.born&&!(alt.off&&t<alt.off))?alt:null}
   pulse(edge,G,'#6fe0c0',t,.8,function(tt){if(tg)pulse(G,tg,'#6fe0c0',tt,.7,function(t3){pulse(tg,G,'#6fe0c0',t3,.7)})})}
  if(alive.length>5&&t-lastOff>7){lastOff=t;alive[Math.floor(rnd()*alive.length)].off=t+4.5}
  P=P.filter(function(p){var k=(t-p.t)/p.dur;if(k<0)return true;if(k>=1){if(p.next)p.next(t);return false}var a=px(p.a),b=px(p.b),x=a.x+(b.x-a.x)*k,y=a.y+(b.y-a.y)*k;
   cx.fillStyle=p.col;cx.globalAlpha=.25;cx.beginPath();cx.arc(x,y,7,0,7);cx.fill();cx.globalAlpha=1;cx.beginPath();cx.arc(x,y,3,0,7);cx.fill();return true})}
 N.forEach(function(n){if(t<n.born)return;var p=px(n),k=Math.min(1,(t-n.born)/.5),off=n.off&&t<n.off;
  cx.fillStyle=off?'#2a3a6c':'#0f1a3c';cx.strokeStyle=off?'rgba(140,170,240,.4)':'#8fb8ff';cx.lineWidth=2;cx.beginPath();cx.arc(p.x,p.y,7*k,0,7);cx.fill();cx.stroke();
  if(!off){cx.fillStyle='#8fb8ff';cx.beginPath();cx.arc(p.x,p.y,2.6*k,0,7);cx.fill()}});
 var pu=red?0:(Math.sin(t*2)+1)/2;cx.fillStyle='rgba(31,111,229,'+(.18+.1*pu)+')';cx.beginPath();cx.arc(g.x,g.y,26+5*pu,0,7);cx.fill();
 cx.fillStyle='#1f6fe5';cx.strokeStyle='#fff';cx.lineWidth=2.5;cx.beginPath();cx.arc(g.x,g.y,17,0,7);cx.fill();cx.stroke();
 cx.strokeStyle='#fff';cx.lineWidth=2;cx.beginPath();cx.moveTo(g.x-7,g.y+6);cx.lineTo(g.x-7,g.y-2);cx.arc(g.x,g.y-2,7,Math.PI,0);cx.lineTo(g.x+7,g.y+6);cx.stroke();
 if(!red){if(t>70){T0=now;P=[];lastPub=lastVis=lastOff=0;N.forEach(function(n){n.off=0})}requestAnimationFrame(draw)}}
size();addEventListener('resize',function(){size();if(red)draw(0)});requestAnimationFrame(draw);
})();
