// Pekara Mrvica: the small script of the demo site. Everything works without
// it too (forms are plain HTML forms); with it, answers appear on the page.
// Text from visitors is always put in with textContent, never as HTML.
(function () {
  'use strict';
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function say(box, ok, text) { box.classList.remove('ok', 'err'); box.classList.add('msg', ok ? 'ok' : 'err'); box.textContent = text; box.hidden = false; }

  // forms: send as JSON, show the answer (and the code of an order) here
  document.querySelectorAll('form[data-ajax]').forEach(function (f) {
    var out = f.querySelector('.out');
    f.addEventListener('submit', function (e) {
      e.preventDefault();
      var data = {};
      new FormData(f).forEach(function (v, k) { data[k] = v; });
      var btn = f.querySelector('button[type=submit],button:not([type])');
      if (btn) btn.disabled = true;
      fetch(f.getAttribute('action'), { method: 'POST', headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' }, body: JSON.stringify(data) })
        .then(function (r) { return r.json().catch(function () { return { ok: r.ok }; }); })
        .then(function (j) {
          if (btn) btn.disabled = false;
          if (!j.ok) { say(out, false, j.error || 'Slanje nije uspelo. Pokušaj ponovo.'); return; }
          f.reset();
          say(out, true, f.getAttribute('data-ajax'));
          if (j.code) {
            out.appendChild(el('br'));
            out.appendChild(document.createTextNode('Kod porudžbine: '));
            out.appendChild(el('span', 'code', j.code));
            out.appendChild(el('br'));
            var a = el('a', '', 'Proveri status porudžbine');
            a.href = 'status.html?k=' + encodeURIComponent(j.code);
            out.appendChild(a);
            out.appendChild(document.createTextNode(' (sačuvaj kod: njime proveravaš šta se dešava sa porudžbinom)'));
          }
        })
        .catch(function () { if (btn) btn.disabled = false; say(out, false, 'Nema veze sa sajtom. Pokušaj ponovo.'); });
    });
  });

  // order status: the gateway answers /_status for orders with a code
  var st = document.getElementById('statusForma');
  if (st) {
    var out = document.getElementById('statusOdgovor');
    var inp = st.querySelector('input[name=k]');
    var show = function (k) {
      fetch('_status?format=json&k=' + encodeURIComponent(k)).then(function (r) { return r.json().catch(function () { return {}; }); }).then(function (j) {
        if (j && j.status) {
          say(out, true, 'Porudžbina ' + k + ': ' + (j.label || j.status) + (j.note ? ' (' + j.note + ')' : ''));
        } else {
          say(out, false, (j && j.error) || 'Porudžbina sa tim kodom nije pronađena. Proveri kod.');
        }
      }).catch(function () { say(out, false, 'Nema veze sa sajtom. Pokušaj ponovo.'); });
    };
    st.addEventListener('submit', function (e) { e.preventDefault(); if (inp.value.trim()) show(inp.value.trim().toUpperCase()); });
    var q = new URLSearchParams(location.search).get('k');
    if (q) { inp.value = q; show(q); }
  }

  // mark the current page in the menu
  var here = location.pathname.split('/').pop() || 'index.html';
  document.querySelectorAll('nav.menu a').forEach(function (a) { if (a.getAttribute('href') === here) a.setAttribute('aria-current', 'page'); });
})();
