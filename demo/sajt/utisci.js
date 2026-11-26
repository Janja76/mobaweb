// Pekara Mrvica: reviews approved in Moba (Podaci → recenzije), text only with textContent.
(function () {
  'use strict';
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  // reviews: visitors write, the owner approves in Moba, then everyone sees them
  var revs = document.getElementById('recenzije');
  if (revs) {
    fetch('_data/recenzije').then(function (r) { if (!r.ok) throw 0; return r.json(); }).then(function (items) {
      if (!Array.isArray(items) || !items.length) return;
      revs.textContent = '';
      items.slice(-6).reverse().forEach(function (it) {
        var c = el('div', 'rev');
        var n = Math.max(0, Math.min(5, parseInt(it.ocena, 10) || 0));
        if (n) c.appendChild(el('div', 'stars', '★★★★★'.slice(0, n) + '☆☆☆☆☆'.slice(0, 5 - n)));
        c.appendChild(el('p', '', it.tekst || ''));
        c.appendChild(el('b', '', it.ime || 'Gost'));
        revs.appendChild(c);
      });
    }).catch(function () {});
  }

})();
