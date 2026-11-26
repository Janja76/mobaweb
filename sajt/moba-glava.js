/* runs right after the header is parsed, before the page is drawn: a signed-in visitor's header is
   built in its final form (e-mail, "Odjava") at once, so the menu does not move when moba.js runs. */
(function(){var ac=document.querySelector('.acct');if(!ac)return;
 var ab=ac.querySelector('.acct-btn'),H=document.documentElement,sp=ab.querySelector('span'),label=sp.textContent;
 function forget(){try{localStorage.removeItem('moba_email')}catch(x){}}
 function signedIn(email){H.classList.add('signed');ac.classList.add('in');ab.removeAttribute('aria-expanded');sp.textContent='';sp.className='two';var bb=document.createElement('b'),sm=document.createElement('small');bb.textContent=ab.dataset.in;sm.textContent=email;sp.append(bb,sm);ab.title=ab.dataset.in+': '+email;H.style.removeProperty('--acct-email');
  if(!ac.querySelector('.acct-out')){var f=document.createElement('form');f.method='post';f.action='/nalog/odjava';f.className='acct-out';f.addEventListener('submit',forget);
   var b=document.createElement('button');b.type='submit';b.textContent=ab.dataset.out;f.appendChild(b);ac.appendChild(f)}}
 function signedOut(){H.classList.remove('signed');H.style.removeProperty('--acct-email');ac.classList.remove('in');sp.className='';sp.textContent=label;ab.removeAttribute('title');
  var f=ac.querySelector('.acct-out');if(f)f.remove();forget()}
 window.MobaNalog={signedIn:signedIn,signedOut:signedOut};
 if(H.classList.contains('signed')){var c=null;try{c=localStorage.getItem('moba_email')}catch(x){}if(c)signedIn(c)}})();
