/* tfwatch site script. No dependencies, no network requests. */
(function () {
  'use strict';

  var root = document.documentElement;
  var reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  var KEY = 'tfwatch-theme';

  // ?still shows the settled state (no reveal animation), for previews and screenshots
  if (new URLSearchParams(location.search).has('still')) root.classList.remove('anim');

  function clamp(v, lo, hi) { return v < lo ? lo : v > hi ? hi : v; }
  function ease(t) { t = clamp(t, 0, 1); return t * t * (3 - 2 * t); }

  /* ---- theme toggle (all pages) ---- */
  function setTheme(t, persist) {
    root.setAttribute('data-theme', t);
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', t === 'light' ? '#f4f1ea' : '#0c0f13');
    if (persist) { try { localStorage.setItem(KEY, t); } catch (e) { /* private mode */ } }
  }
  document.querySelectorAll('.theme-toggle').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var next = root.getAttribute('data-theme') === 'light' ? 'dark' : 'light';
      if (!reduced) {
        root.classList.add('theme-anim');
        setTimeout(function () { root.classList.remove('theme-anim'); }, 450);
      }
      setTheme(next, true);
    });
  });
  // follow the system setting until the visitor makes a choice
  if (window.matchMedia) {
    var mq = window.matchMedia('(prefers-color-scheme: light)');
    var onSys = function (e) {
      var saved = null;
      try { saved = localStorage.getItem(KEY); } catch (err) { /* ignore */ }
      if (!saved) setTheme(e.matches ? 'light' : 'dark', false);
    };
    if (mq.addEventListener) mq.addEventListener('change', onSys);
  }

  /* ---- mobile menu (all pages) ---- */
  var menuBtn = document.querySelector('.mobile-menu-btn');
  var navMenu = document.querySelector('.nav-menu');
  if (menuBtn && navMenu) {
    menuBtn.addEventListener('click', function () {
      var open = navMenu.classList.toggle('active');
      menuBtn.classList.toggle('active', open);
      menuBtn.setAttribute('aria-expanded', String(open));
    });
  }

  /* ---- copy buttons ---- */
  document.querySelectorAll('[data-copy]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var text = btn.getAttribute('data-copy');
      if (navigator.clipboard) {
        navigator.clipboard.writeText(text).then(function () {
          var old = btn.textContent;
          btn.textContent = 'Copied';
          setTimeout(function () { btn.textContent = old; }, 1400);
        });
      }
    });
  });

  /* ---- scroll reveal (pages with .reveal elements) ---- */
  var revealEls = Array.prototype.slice.call(document.querySelectorAll('.reveal, .section-header'));
  if (revealEls.length) {
    if (!root.classList.contains('anim') || !('IntersectionObserver' in window)) {
      revealEls.forEach(function (el) { el.classList.add('in'); });
    } else {
      var io = new IntersectionObserver(function (entries) {
        entries.forEach(function (en) {
          if (en.isIntersecting) { en.target.classList.add('in'); io.unobserve(en.target); }
        });
      }, { threshold: 0.12, rootMargin: '0px 0px -6% 0px' });
      revealEls.forEach(function (el) { io.observe(el); });
      // safety net: never leave content hidden if an observer callback is missed
      var sweep = function () {
        revealEls.forEach(function (el) {
          if (!el.classList.contains('in') && el.getBoundingClientRect().top < window.innerHeight) {
            el.classList.add('in'); io.unobserve(el);
          }
        });
      };
      setTimeout(sweep, 700);
      setTimeout(sweep, 2400);
    }
  }

  /* ---- roadmap route: spine fills with scroll, stops light up ---- */
  var route = document.querySelector('.route');
  if (route) {
    var fill = route.querySelector('.spine-fill');
    var stops = Array.prototype.slice.call(route.querySelectorAll('.stop, .milestone'));
    var rafPending = false;
    var updateRoute = function () {
      rafPending = false;
      var rect = route.getBoundingClientRect();
      var reach = clamp(window.innerHeight * 0.62 - rect.top, 0, rect.height);
      if (!root.classList.contains('anim')) reach = rect.height;
      fill.style.height = reach + 'px';
      stops.forEach(function (s) {
        var r = s.getBoundingClientRect();
        var center = r.top - rect.top + (s.classList.contains('milestone') ? r.height / 2 : 36);
        s.classList.toggle('lit', reach >= center);
      });
    };
    var onRoute = function () { if (!rafPending) { rafPending = true; requestAnimationFrame(updateRoute); } };
    window.addEventListener('scroll', onRoute, { passive: true });
    window.addEventListener('resize', onRoute);
    updateRoute();
  }

  /* ---- home: pinned sheet, scrubbed by scroll ---- */
  var track = document.querySelector('.track');
  if (!track) return;

  var pinned = root.classList.contains('js'); // off for reduced motion
  var sheet = document.querySelector('.sheet');
  var els = Array.prototype.slice.call(document.querySelectorAll('.sheet [data-a], .sheet [data-fa]'));
  var beats = Array.prototype.slice.call(document.querySelectorAll('.beat'));
  var railFill = document.querySelector('.rail-fill');

  els.forEach(function (el) {
    if (el.classList.contains('ln') || el.classList.contains('box')) {
      el.setAttribute('pathLength', '1');
      el.style.strokeDasharray = '1';
      el._draw = true;
    }
  });

  function renderSheet(p) {
    els.forEach(function (el) {
      var d = el.dataset;
      var t = d.a !== undefined ? ease((p - +d.a) / (+d.b - +d.a)) : 1;
      var dim = 1;
      if (d.fa !== undefined) dim = 1 - (1 - +d.fo) * ease((p - +d.fa) / (+d.fb - +d.fa));
      if (el._draw) {
        el.style.strokeDashoffset = String(1 - t);
        if (el.classList.contains('box')) el.style.fillOpacity = String(t);
        el.style.opacity = String(dim);
      } else {
        el.style.opacity = String(t * dim);
      }
    });
    if (sheet) sheet.classList.toggle('flowing', p > 0.74);
  }

  function renderBeats(p) {
    var active = -1;
    beats.forEach(function (b, i) {
      if (p >= +b.dataset.from && p < +b.dataset.to) active = i;
    });
    beats.forEach(function (b, i) { b.classList.toggle('on', i === active); });
    if (railFill) railFill.style.height = (p * 100) + '%';
  }

  function render(p) { renderSheet(p); if (pinned) renderBeats(p); }

  /* no pinning (reduced motion): show the complete, tagged dependency tree; content reads top to bottom */
  if (!pinned) { render(0.55); return; }

  var params = new URLSearchParams(location.search);
  var fixed = params.has('p') ? clamp(parseFloat(params.get('p')) || 0, 0, 1) : null;
  if (fixed !== null) { root.classList.add('still'); render(fixed); return; }

  var target = 0, current = 0, running = false;

  function measure() {
    var rect = track.getBoundingClientRect();
    var span = rect.height - window.innerHeight;
    target = span > 0 ? clamp(-rect.top / span, 0, 1) : 0;
  }

  function tick() {
    current += (target - current) * 0.12;
    if (Math.abs(target - current) < 0.0005) current = target;
    render(current);
    if (current !== target) requestAnimationFrame(tick); else running = false;
  }

  function onScroll() {
    measure();
    if (!running) { running = true; requestAnimationFrame(tick); }
  }

  window.addEventListener('scroll', onScroll, { passive: true });
  window.addEventListener('resize', onScroll);
  measure();
  current = target;
  render(current);
})();
