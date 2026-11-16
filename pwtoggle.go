package main

// pwToggleJS: an eye button in every password field (also fields added
// later), to show what was typed. Bilingual by the page's language. Used in
// Moba's panel, the gateway's admin page and the private-site password page.
const pwToggleJS = `<style>
.pw-wrap{position:relative;display:block;flex:1;min-width:0}.pw-wrap>input{width:100%;padding-right:42px!important;box-sizing:border-box}
.pw-eye{position:absolute;right:6px;top:50%;transform:translateY(-50%);width:32px;height:32px;border:0;background:transparent;border-radius:8px;cursor:pointer;display:grid;place-items:center;color:#5a6680;padding:0;margin:0}
.pw-eye:hover{background:rgba(31,111,235,.08);color:#1f3a7a}.pw-eye:focus-visible{outline:2px solid #1f6feb;outline-offset:1px}
.pw-eye svg{width:20px;height:20px;fill:none;stroke:currentColor;stroke-width:1.8;stroke-linecap:round;stroke-linejoin:round}
</style><script>(function(){
var EYE='<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/></svg>';
var NOEYE='<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 3l18 18"/><path d="M10.6 5.1A10.9 10.9 0 0 1 12 5c6.4 0 10 7 10 7a17.6 17.6 0 0 1-3.2 4.1M6.6 6.6C3.8 8.4 2 12 2 12s3.6 7 10 7a9.8 9.8 0 0 0 5.4-1.6"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/></svg>';
function en(){var l=(document.documentElement.lang||'')+'';if(typeof LANG!=='undefined')l=LANG;return /^en/i.test(l)}
function label(b,shown){var t=shown?(en()?'Hide password':'Sakrij lozinku'):(en()?'Show password':'Prikaži lozinku');b.title=t;b.setAttribute('aria-label',t);b.setAttribute('aria-pressed',shown?'true':'false');b.innerHTML=shown?NOEYE:EYE}
function add(i){if(i.dataset.pwEye)return;i.dataset.pwEye='1';var w=document.createElement('span');w.className='pw-wrap';
 if(i.style.flex){w.style.flex=i.style.flex;i.style.flex=''}if(i.style.minWidth){w.style.minWidth=i.style.minWidth;i.style.minWidth=''}
 i.parentNode.insertBefore(w,i);w.appendChild(i);var b=document.createElement('button');b.type='button';b.className='pw-eye';label(b,false);
 b.addEventListener('click',function(){var s=i.type==='password';i.type=s?'text':'password';label(b,s);i.focus()});w.appendChild(b)}
function scan(r){if(r.querySelectorAll)r.querySelectorAll('input[type=password]').forEach(add)}
function start(){scan(document);new MutationObserver(function(ms){ms.forEach(function(m){m.addedNodes.forEach(function(n){if(n.nodeType===1){if(n.matches&&n.matches('input[type=password]'))add(n);scan(n)}})})}).observe(document.body,{childList:true,subtree:true})}
if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',start);else start()})();</script>`
