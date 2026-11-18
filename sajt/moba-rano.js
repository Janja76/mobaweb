/* runs in <head>, before the page is drawn: a signed-in visitor sees the header in its final form at once (e-mail, "Odjava", no call to action) */
(function(){try{if(!/(^|; )moba_prijava=1/.test(document.cookie))return;var h=document.documentElement;h.classList.add('signed');
 var e=localStorage.getItem('moba_email');if(e)h.style.setProperty('--acct-email',JSON.stringify(e))}catch(x){}})();
