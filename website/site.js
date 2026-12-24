/* tfwatch site script. No dependencies, no network requests. */
(function () {
  'use strict';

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

  /* ---- home: pinned sheet, scrubbed by scroll ---- */
  var track = document.querySelector('.track');
  if (!track) return;

  var pinned = document.documentElement.classList.contains('js'); // off for reduced motion
  var els = Array.prototype.slice.call(document.querySelectorAll('.sheet [data-a], .sheet [data-fa]'));
  var beats = Array.prototype.slice.call(document.querySelectorAll('.beat'));
  var railFill = document.querySelector('.rail-fill');
  var railLabel = document.querySelector('.rail-label');

  els.forEach(function (el) {
    if (el.classList.contains('ln') || el.classList.contains('box')) {
      el.setAttribute('pathLength', '1');
      el.style.strokeDasharray = '1';
      el._draw = true;
    }
  });

  function clamp(v, lo, hi) { return v < lo ? lo : v > hi ? hi : v; }
  function ease(t) { t = clamp(t, 0, 1); return t * t * (3 - 2 * t); }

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
  }

  function renderBeats(p) {
    var active = -1;
    beats.forEach(function (b, i) {
      if (p >= +b.dataset.from && p < +b.dataset.to) active = i;
    });
    beats.forEach(function (b, i) { b.classList.toggle('on', i === active); });
    if (railFill) railFill.style.height = (p * 100) + '%';
    if (railLabel && active >= 0) railLabel.textContent = beats[active].dataset.name || '';
  }

  function render(p) { renderSheet(p); if (pinned) renderBeats(p); }

  /* no pinning (reduced motion): show the complete, tagged dependency tree; content reads top to bottom */
  if (!pinned) { render(0.55); return; }

  var params = new URLSearchParams(location.search);
  var fixed = params.has('p') ? clamp(parseFloat(params.get('p')) || 0, 0, 1) : null;
  if (fixed !== null) { document.documentElement.classList.add('still'); render(fixed); return; }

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
