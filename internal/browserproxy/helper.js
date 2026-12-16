/*
 * Script bantu Shikigami browser internal (disuntik oleh proxy ke setiap dokumen HTML).
 * Batasan yang diterima: location.assign/replace, script.src dinamis, CSS url(/x),
 * dan srcset tidak ditulis ulang; router SPA yang membaca location.pathname
 * akan melihat path ber-prefiks.
 */
(function () {
  var SID = "__SHIKIGAMI_SESSION_ID__";
  var m = /^\/p\/([^/]+)\/([^/]+)(\/.*)?$/.exec(location.pathname);
  if (!m || m[1] !== SID) return;
  var seg = m[2];
  var PREFIX = '/p/' + SID + '/' + seg;
  var SIDPFX = '/p/' + SID + '/';
  var tScheme = 'http', tHost = seg;
  if (seg.indexOf('https~') === 0) { tScheme = 'https'; tHost = seg.slice(6); }
  var tOrigin = tScheme + '://' + tHost;

  function isRootAbs(u) { return u.charAt(0) === '/' && u.charAt(1) !== '/'; }

  // Prefiks proxy untuk host lain (mis. API di subdomain berbeda dari frontend).
  // Proxy sendiri yang memutuskan lewat allowlist; host yang tidak diizinkan menghasilkan halaman error.
  function prefixFor(p) {
    var https = p.protocol === 'https:' || p.protocol === 'wss:';
    return SIDPFX + (https ? 'https~' : '') + p.host;
  }

  function rw(u) {
    try {
      if (u instanceof URL) u = u.href;
      if (typeof u !== 'string') return u;
      if (isRootAbs(u)) {
        return u.indexOf(SIDPFX) === 0 ? u : PREFIX + u;
      }
      if (u.indexOf('//') === 0) u = tScheme + ':' + u;
      if (/^https?:\/\//i.test(u)) {
        var p = new URL(u);
        if (p.origin === location.origin) {
          if (p.pathname.indexOf(SIDPFX) === 0) return u;
          return location.origin + PREFIX + p.pathname + p.search + p.hash;
        }
        if (p.origin === tOrigin) {
          return location.origin + PREFIX + p.pathname + p.search + p.hash;
        }
        return location.origin + prefixFor(p) + p.pathname + p.search + p.hash;
      }
    } catch (e) {}
    return u;
  }

  function rwWS(u) {
    try {
      var p = new URL(String(u), location.href);
      if (p.protocol !== 'ws:' && p.protocol !== 'wss:') return u;
      if (p.host === location.host) {
        if (p.pathname.indexOf(SIDPFX) === 0) return u;
        return 'ws://' + location.host + PREFIX + p.pathname + p.search;
      }
      if (p.host === tHost) return 'ws://' + location.host + PREFIX + p.pathname + p.search;
      return 'ws://' + location.host + prefixFor(p) + p.pathname + p.search;
    } catch (e) {}
    return u;
  }

  var last = '';
  function report() {
    try {
      if (window.parent === window) return;
      var url = tScheme + '://' + tHost + (location.pathname.slice(PREFIX.length) || '/') + location.search + location.hash;
      var title = document.title;
      var key = url + '\n' + title;
      if (key === last) return;
      last = key;
      window.parent.postMessage({ src: 'shikigami-browser', sessionId: SID, type: 'nav', url: url, title: title }, '*');
    } catch (e) {}
  }

  try {
    var oFetch = window.fetch;
    if (oFetch) {
      window.fetch = function (input, init) {
        try {
          if (typeof input === 'string' || input instanceof URL) {
            input = rw(input);
          } else if (input && typeof Request !== 'undefined' && input instanceof Request) {
            var nu = rw(input.url);
            if (nu !== input.url) input = new Request(nu, input);
          }
        } catch (e) {}
        return oFetch.call(this, input, init);
      };
    }
  } catch (e) {}

  try {
    var oOpen = XMLHttpRequest.prototype.open;
    XMLHttpRequest.prototype.open = function (method, url) {
      var args = Array.prototype.slice.call(arguments);
      try { args[1] = rw(url); } catch (e) {}
      return oOpen.apply(this, args);
    };
  } catch (e) {}

  try {
    var OWS = window.WebSocket;
    if (OWS) {
      var WS = function (url, protocols) {
        var u = rwWS(url);
        return protocols === undefined ? new OWS(u) : new OWS(u, protocols);
      };
      WS.prototype = OWS.prototype;
      WS.CONNECTING = 0; WS.OPEN = 1; WS.CLOSING = 2; WS.CLOSED = 3;
      window.WebSocket = WS;
    }
  } catch (e) {}

  try {
    var OES = window.EventSource;
    if (OES) {
      var ES = function (url, cfg) { return new OES(rw(url), cfg); };
      ES.prototype = OES.prototype;
      ES.CONNECTING = 0; ES.OPEN = 1; ES.CLOSED = 2;
      window.EventSource = ES;
    }
  } catch (e) {}

  try {
    var oWinOpen = window.open;
    window.open = function (url) {
      var args = Array.prototype.slice.call(arguments);
      try { if (url != null) args[0] = rw(url); } catch (e) {}
      return oWinOpen.apply(this, args);
    };
  } catch (e) {}

  try {
    ['pushState', 'replaceState'].forEach(function (name) {
      var orig = history[name];
      history[name] = function (state, title, url) {
        var args = Array.prototype.slice.call(arguments);
        try { if (url != null) args[2] = rw(url); } catch (e) {}
        var r = orig.apply(this, args);
        report();
        return r;
      };
    });
  } catch (e) {}

  try {
    var oBeacon = Navigator.prototype.sendBeacon;
    if (oBeacon) {
      Navigator.prototype.sendBeacon = function (url, data) {
        var u = url;
        try { u = rw(url); } catch (e) {}
        return oBeacon.call(this, u, data);
      };
    }
  } catch (e) {}

  function fix(el, attr) {
    try {
      var v = el.getAttribute(attr);
      if (v && isRootAbs(v) && v.indexOf(SIDPFX) !== 0) el.setAttribute(attr, rw(v));
    } catch (e) {}
  }
  document.addEventListener('click', function (ev) {
    try {
      var t = ev.target;
      var a = t && t.closest ? t.closest('a[href]') : null;
      if (a) fix(a, 'href');
    } catch (e) {}
  }, true);
  document.addEventListener('submit', function (ev) {
    try {
      var f = ev.target;
      if (f && f.getAttribute) fix(f, 'action');
    } catch (e) {}
  }, true);

  report();
  document.addEventListener('DOMContentLoaded', function () {
    report();
    try {
      var t = document.querySelector('title');
      if (t) new MutationObserver(report).observe(t, { childList: true, characterData: true, subtree: true });
      if (document.head) new MutationObserver(report).observe(document.head, { childList: true });
    } catch (e) {}
  });
  window.addEventListener('load', report);
  window.addEventListener('popstate', report);
  window.addEventListener('hashchange', report);
})();
