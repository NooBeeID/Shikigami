try {
  (function () {
    var CFG = __SHIKIGAMI_EMU_CONFIG__;
    var SID = String((CFG && CFG.sessionId) || '');
    if (window.__shikigamiEmu) return;
    try {
      Object.defineProperty(window, '__shikigamiEmu', { value: true, enumerable: false, configurable: true });
    } catch (e) {
      window.__shikigamiEmu = true;
    }

    function defGetter(obj, name, getter) {
      try {
        Object.defineProperty(obj, name, { get: getter, configurable: true, enumerable: true });
      } catch (e) {}
    }

    // UA
    try {
      if (typeof CFG.userAgent === 'string' && CFG.userAgent) {
        var ua = CFG.userAgent;
        var navProto = (typeof Navigator !== 'undefined' && Navigator.prototype) || navigator;
        defGetter(navProto, 'userAgent', function () { return ua; });
        defGetter(navProto, 'appVersion', function () { return ua.replace(/^Mozilla\//, ''); });
        var plat = null;
        var m = /iPhone|iPad|iPod/.exec(ua);
        if (m) plat = m[0] === 'iPad' ? 'iPad' : 'iPhone';
        else if (/Android/.test(ua)) plat = 'Linux armv81';
        else if (/Macintosh|Mac OS X/.test(ua)) plat = 'MacIntel';
        else if (/Windows/.test(ua)) plat = 'Win32';
        else if (/Linux|X11/.test(ua)) plat = 'Linux x86_64';
        if (plat) defGetter(navProto, 'platform', function () { return plat; });
      }
    } catch (e) {}

    // DPR
    try {
      if (typeof CFG.dpr === 'number' && CFG.dpr > 0) {
        defGetter(window, 'devicePixelRatio', function () { return CFG.dpr; });
      }
    } catch (e) {}

    // Touch
    try {
      if (CFG.touch === true) {
        try {
          defGetter((typeof Navigator !== 'undefined' && Navigator.prototype) || navigator, 'maxTouchPoints', function () { return 5; });
        } catch (e) {}

        try {
          if (!('ontouchstart' in window)) {
            var makeAccessor = function (target) {
              var handler = null;
              var wrapper = function (ev) {
                if (typeof handler === 'function') return handler.call(this, ev);
              };
              var attached = false;
              Object.defineProperty(target, 'ontouchstart', {
                configurable: true,
                enumerable: true,
                get: function () { return handler; },
                set: function (fn) {
                  handler = typeof fn === 'function' ? fn : null;
                  if (handler && !attached) {
                    attached = true;
                    window.addEventListener('touchstart', wrapper);
                  }
                }
              });
            };
            makeAccessor(window);
            try {
              if (typeof Document !== 'undefined' && !('ontouchstart' in document)) makeAccessor(Document.prototype);
            } catch (e) {}
          }
        } catch (e) {}

        try {
          if (typeof Touch === 'function' && typeof TouchEvent === 'function') {
            var down = false;
            var target = null;
            var fire = function (type, e) {
              try {
                if (!target || !target.isConnected) return;
                var t = new Touch({
                  identifier: 1, target: target,
                  clientX: e.clientX, clientY: e.clientY,
                  screenX: e.screenX, screenY: e.screenY,
                  pageX: e.pageX, pageY: e.pageY,
                  radiusX: 1, radiusY: 1, force: 1
                });
                var list = type === 'touchend' ? [] : [t];
                var ev = new TouchEvent(type, {
                  bubbles: true, cancelable: true, composed: true,
                  touches: list, targetTouches: list, changedTouches: [t]
                });
                target.dispatchEvent(ev);
              } catch (err) {}
            };
            document.addEventListener('mousedown', function (e) {
              try {
                if (e.button !== 0 || !e.isTrusted) return;
                down = true;
                target = e.target;
                fire('touchstart', e);
              } catch (err) {}
            }, { capture: true, passive: true });
            document.addEventListener('mousemove', function (e) {
              try { if (down) fire('touchmove', e); } catch (err) {}
            }, { capture: true, passive: true });
            var up = function (e) {
              try {
                if (!down) return;
                fire('touchend', e);
                down = false;
                target = null;
              } catch (err) { down = false; }
            };
            document.addEventListener('mouseup', up, { capture: true, passive: true });
            window.addEventListener('mouseup', up, { passive: true });
          }
        } catch (e) {}
      }
    } catch (e) {}

    // Console forwarding
    try {
      var MAX_ARGS = 20, MAX_ARG_LEN = 2000, MAX_PER_SEC = 100;
      var winStart = 0, sent = 0, dropped = 0, busy = false;

      var cut = function (s) {
        s = String(s);
        return s.length > MAX_ARG_LEN ? s.slice(0, MAX_ARG_LEN) + '...' : s;
      };

      var safeStr = function (v) {
        try {
          if (typeof v === 'string') return cut(v);
          if (v === undefined) return 'undefined';
          if (v instanceof Error || (v && typeof v === 'object' && (typeof v.stack === 'string' || typeof v.message === 'string') && typeof v.message === 'string')) {
            return cut(v.stack || (v.name + ': ' + v.message));
          }
          if (typeof v === 'function') {
            try { return cut(String(v)); } catch (e) { return '[function]'; }
          }
          if (typeof v === 'bigint') return cut(String(v));
          if (v && typeof v === 'object') {
            try {
              var seen = typeof WeakSet === 'function' ? new WeakSet() : null;
              var s = JSON.stringify(v, function (k, val) {
                if (typeof val === 'bigint') return String(val);
                if (val && typeof val === 'object' && seen) {
                  if (seen.has(val)) return '[Circular]';
                  seen.add(val);
                }
                return val;
              });
              if (typeof s === 'string') return cut(s);
            } catch (e) {}
            try { return cut(String(v)); } catch (e) { return '[unserializable]'; }
          }
          return cut(String(v));
        } catch (e) {
          return '[unserializable]';
        }
      };

      var rawSend = function (msg) {
        try {
          if (window.parent === window) return;
          msg.src = 'shikigami-browser';
          msg.sessionId = SID;
          window.parent.postMessage(msg, '*');
        } catch (e) {}
      };

      var send = function (msg) {
        var now = Date.now();
        if (now - winStart >= 1000) {
          winStart = now;
          sent = 0;
          if (dropped > 0) {
            var n = dropped;
            dropped = 0;
            rawSend({ type: 'console', level: 'warn', args: ['[shikigami] ' + n + ' pesan console dibuang (batas laju)'] });
          }
        }
        if (sent >= MAX_PER_SEC) {
          dropped++;
          return;
        }
        sent++;
        rawSend(msg);
      };

      ['log', 'warn', 'error'].forEach(function (level) {
        var orig = console[level];
        console[level] = function () {
          try {
            if (typeof orig === 'function') orig.apply(console, arguments);
          } catch (e) {}
          if (busy) return;
          busy = true;
          try {
            var args = Array.prototype.slice.call(arguments, 0, MAX_ARGS).map(safeStr);
            send({ type: 'console', level: level, args: args });
          } catch (e) {} finally {
            busy = false;
          }
        };
      });

      window.addEventListener('error', function (e) {
        try {
          if (e.target !== window && !e.message) return;
          var message = e.message || (e.error && e.error.message) || 'Error';
          var stack = (e.error && e.error.stack) || (e.filename ? e.filename + ':' + e.lineno + ':' + e.colno : '');
          send({ type: 'error', message: cut(message), stack: cut(stack) });
        } catch (err) {}
      }, true);

      window.addEventListener('unhandledrejection', function (e) {
        try {
          var r = e.reason;
          var message = 'Unhandled rejection: ' + ((r && r.message) ? String(r.message) : safeStr(r));
          var stack = (r && r.stack) ? String(r.stack) : '';
          send({ type: 'error', message: cut(message), stack: cut(stack) });
        } catch (err) {}
      });
    } catch (e) {}
  })();
} catch (e) {}
