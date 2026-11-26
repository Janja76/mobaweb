// Pekara Mrvica: the offer from Moba (Podaci → proizvodi), text only with textContent.
(function () {
  'use strict';
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  // the offer: a public collection, edited in Moba (Podaci → proizvodi)
  var grid = document.getElementById('ponuda');
  if (grid) {
    fetch('_data/proizvodi').then(function (r) { if (!r.ok) throw 0; return r.json(); }).then(function (items) {
      if (!Array.isArray(items) || !items.length) return;
      grid.textContent = '';
      items.forEach(function (it) {
        var c = el('div', 'item');
        c.appendChild(el('h3', '', it.naziv || ''));
        if (it.cena) c.appendChild(el('div', 'price', it.cena + ' din'));
        var na = String(it.na_stanju || '').toLowerCase();
        if (na === 'ne' || na === 'no' || na === 'false' || na === '0') c.appendChild(el('div', 'out', 'Danas nema'));
        if (it.opis) c.appendChild(el('p', '', it.opis));
        grid.appendChild(c);
      });
      var n = document.getElementById('ponudaIzvor');
      if (n) n.hidden = false;
    }).catch(function () { /* the built-in list stays */ });
  }

})();
