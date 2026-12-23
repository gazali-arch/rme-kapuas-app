// Prototipe portal publik SIKDA-RME Kab. Kapuas. JavaScript murni, tanpa pustaka.
// Setelah HTMX dan Alpine tersedia, pemuat fragmen di bawah dapat diganti atribut hx-*.
(function () {
  'use strict';

  var body = document.body;
  var timeoutMs = parseInt(body.getAttribute('data-timeout'), 10) || 8000;
  var SKELETON_DELAY_MS = 200;

  function $(sel, root) { return (root || document).querySelector(sel); }
  function $all(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }

  /* ---------- Tema dan kepadatan (tersimpan di localStorage) ---------- */
  var root = document.documentElement;
  function setTheme(t) {
    root.setAttribute('data-theme', t);
    try { localStorage.setItem('rme-theme', t); } catch (e) { /* abaikan */ }
    markPressed();
  }
  function setDensity(d) {
    root.setAttribute('data-density', d);
    try { localStorage.setItem('rme-density', d); } catch (e) { /* abaikan */ }
    markPressed();
  }
  var URUTAN_TEMA = ['light', 'mixed', 'dark'];
  var NAMA_TEMA = { light: 'Terang', mixed: 'Campuran', dark: 'Gelap' };
  function markPressed() {
    var t = root.getAttribute('data-theme') || 'light';
    var bt = document.getElementById('btn-tema');
    if (bt) {
      var next = URUTAN_TEMA[(URUTAN_TEMA.indexOf(t) + 1) % URUTAN_TEMA.length];
      bt.setAttribute('data-tema', t);
      bt.setAttribute('aria-label', 'Tema: ' + NAMA_TEMA[t] + '. Klik untuk ' + NAMA_TEMA[next]);
      bt.setAttribute('title', 'Tema: ' + NAMA_TEMA[t] + '. Klik untuk ' + NAMA_TEMA[next]);
    }
    var d = root.getAttribute('data-density') || 'nyaman';
    $all('[data-set-theme]').forEach(function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-set-theme') === t)); });
    $all('[data-set-density]').forEach(function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-set-density') === d)); });
    var m = 'satu';
    try { m = localStorage.getItem('rme-sec-mode') === 'semua' ? 'semua' : 'satu'; } catch (e) { /* abaikan */ }
    $all('[data-pref-bagian]').forEach(function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-pref-bagian') === m)); });
  }
  var btnTema = document.getElementById('btn-tema');
  if (btnTema) {
    btnTema.addEventListener('click', function () {
      var t = root.getAttribute('data-theme') || 'light';
      setTheme(URUTAN_TEMA[(URUTAN_TEMA.indexOf(t) + 1) % URUTAN_TEMA.length]);
    });
  }
  document.addEventListener('click', function (e) {
    var el = e.target.closest ? e.target.closest('[data-set-theme],[data-set-density],[data-pref-bagian]') : null;
    if (!el) { return; }
    if (el.hasAttribute('data-set-theme')) { setTheme(el.getAttribute('data-set-theme')); }
    if (el.hasAttribute('data-set-density')) { setDensity(el.getAttribute('data-set-density')); }
    if (el.hasAttribute('data-pref-bagian')) {
      try { localStorage.setItem('rme-sec-mode', el.getAttribute('data-pref-bagian')); } catch (err) { /* abaikan */ }
      markPressed();
    }
  });
  markPressed();

  /* ---------- Bilah menu atas: klik grup membuka panel ubin ikon ---------- */
  var mbBtns = $all('.mb-btn');
  var mbPanels = $all('.mb-panel');
  var tutupMenu = function () {
    mbBtns.forEach(function (b) { b.setAttribute('aria-expanded', 'false'); });
    mbPanels.forEach(function (p) { p.hidden = true; });
  };
  mbBtns.forEach(function (btn) {
    btn.addEventListener('click', function (e) {
      e.stopPropagation();
      var panel = document.getElementById(btn.getAttribute('aria-controls'));
      var buka = btn.getAttribute('aria-expanded') !== 'true';
      tutupMenu();
      if (buka && panel) {
        btn.setAttribute('aria-expanded', 'true');
        panel.hidden = false;
      }
    });
  });
  document.addEventListener('click', function (e) {
    if (e.target.closest && !e.target.closest('.mb-panel') && !e.target.closest('.mb-btn')) { tutupMenu(); }
  });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') { tutupMenu(); } });
  // Tandai grup yang memuat halaman saat ini (ubin dengan alamat terpanjang yang cocok dengan alamat sekarang).
  (function () {
    var path = window.location.pathname;
    var terbaik = null;
    var panjang = 0;
    mbPanels.forEach(function (p) {
      $all('a.mb-tile', p).forEach(function (a) {
        var h = a.getAttribute('href').split('#')[0];
        if (h && (path === h || path.indexOf(h + '/') === 0) && h.length > panjang) { panjang = h.length; terbaik = p; }
      });
    });
    if (terbaik) {
      mbBtns.forEach(function (b) { if (b.getAttribute('aria-controls') === terbaik.id) { b.classList.add('aktif'); b.setAttribute('aria-current', 'page'); } });
    }
  }());

  /* ---------- Menu tarik-turun: portal, pemberitahuan, akun ---------- */
  var dropdowns = [['btn-portal', 'portal-dropdown'], ['btn-notif', 'notif-panel'], ['btn-user', 'user-panel']]
    .map(function (p) { return { btn: document.getElementById(p[0]), panel: document.getElementById(p[1]) }; })
    .filter(function (d) { return d.btn && d.panel; });
  function tutupDropdown(except) {
    dropdowns.forEach(function (d) {
      if (d !== except) { d.panel.hidden = true; d.btn.setAttribute('aria-expanded', 'false'); }
    });
  }
  dropdowns.forEach(function (d) {
    d.btn.addEventListener('click', function (e) {
      e.stopPropagation();
      var buka = d.panel.hidden;
      tutupDropdown(d);
      d.panel.hidden = !buka;
      d.btn.setAttribute('aria-expanded', String(buka));
    });
  });
  document.addEventListener('click', function (e) {
    var dalam = dropdowns.some(function (d) { return d.panel.contains(e.target); });
    if (!dalam) { tutupDropdown(null); }
  });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') { tutupDropdown(null); } });

  /* ---------- Pencarian menu (Ctrl+K). Hanya menu dan pengaturan, tidak mencari data pasien ---------- */
  var palette = $('#palette');
  var palInput = $('#palette-input');
  if (palette && palInput) {
    var palItems = $all('.palette-item', palette);
    var palAktif = -1;
    var terlihat = function () { return palItems.filter(function (i) { return !i.parentNode.hidden; }); };
    var tandai = function (idx) {
      var v = terlihat();
      v.forEach(function (i) { i.classList.remove('aktif'); });
      if (!v.length) { palAktif = -1; return; }
      palAktif = (idx + v.length) % v.length;
      v[palAktif].classList.add('aktif');
      v[palAktif].scrollIntoView({ block: 'nearest' });
    };
    var saring = function () {
      var terms = palInput.value.toLowerCase().split(/\s+/).filter(Boolean);
      palItems.forEach(function (i) {
        var teks = ((i.getAttribute('data-kata') || '') + ' ' + i.textContent).toLowerCase();
        i.parentNode.hidden = !terms.every(function (t) { return teks.indexOf(t) !== -1; });
      });
      tandai(0);
    };
    var bukaPalet = function () {
      tutupDropdown(null);
      palette.hidden = false;
      palInput.value = '';
      saring();
      palInput.focus();
    };
    var tutupPalet = function () { palette.hidden = true; };
    var btnCari = $('#btn-search');
    if (btnCari) { btnCari.addEventListener('click', bukaPalet); }
    document.addEventListener('keydown', function (e) {
      if ((e.ctrlKey || e.metaKey) && (e.key === 'k' || e.key === 'K')) { e.preventDefault(); bukaPalet(); return; }
      if (palette.hidden) { return; }
      if (e.key === 'Escape') { tutupPalet(); }
      else if (e.key === 'ArrowDown') { e.preventDefault(); tandai(palAktif + 1); }
      else if (e.key === 'ArrowUp') { e.preventDefault(); tandai(palAktif - 1); }
      else if (e.key === 'Enter') {
        var v = terlihat();
        if (v[palAktif]) { e.preventDefault(); v[palAktif].click(); }
      }
    });
    palInput.addEventListener('input', saring);
    palette.addEventListener('click', function (e) {
      if (e.target === palette) { tutupPalet(); return; }
      if (e.target.closest && e.target.closest('.palette-item')) { tutupPalet(); }
    });
  }

  /* ---------- Tooltip peta ---------- */
  var tip = $('#map-tooltip');
  if (tip) {
    document.addEventListener('mouseover', function (e) {
      var el = e.target.closest ? e.target.closest('[data-tip]') : null;
      if (el) { tip.textContent = el.getAttribute('data-tip'); tip.hidden = false; return; }
    });
    document.addEventListener('mousemove', function (e) {
      if (!tip.hidden) { tip.style.left = (e.clientX + 14) + 'px'; tip.style.top = (e.clientY + 14) + 'px'; }
    });
    document.addEventListener('mouseout', function (e) {
      var el = e.target.closest ? e.target.closest('[data-tip]') : null;
      if (el) { tip.hidden = true; }
    });
  }

  /* ---------- Pemuat fragmen dengan skeleton dan batas waktu ---------- */
  function simDelay() {
    var s = $('#sim-delay');
    return s ? s.value : '0';
  }

  // Mengambil url sebagai fragmen. Skeleton tampil setelah jeda singkat (tidak berkedip pada
  // respons cepat). Setelah timeoutMs, ditampilkan pesan "Koneksi lambat" dengan tombol Coba Lagi.
  function loadFragment(url, target, done, fail) {
    var ctrl = new AbortController();
    var abortTimer = setTimeout(function () { ctrl.abort(); }, timeoutMs);
    var skelTimer = setTimeout(function () { target.classList.add('show-skel'); }, SKELETON_DELAY_MS);
    target.classList.add('is-loading');
    target.setAttribute('aria-busy', 'true');
    var headers = { 'X-Fragment': '1' };
    var d = simDelay();
    if (d !== '0') { headers['X-Simulate-Delay-Ms'] = d; }

    function cleanup() {
      clearTimeout(abortTimer);
      clearTimeout(skelTimer);
      target.classList.remove('is-loading', 'show-skel');
      target.removeAttribute('aria-busy');
    }
    fetch(url, { headers: headers, signal: ctrl.signal, credentials: 'same-origin' })
      .then(function (r) {
        if (!r.ok) { throw new Error('HTTP ' + r.status); }
        return r.text();
      })
      .then(function (html) { cleanup(); done(html); })
      .catch(function () { cleanup(); fail(); });
  }

  function slowMessage(retry) {
    var box = document.createElement('div');
    box.className = 'slow-msg';
    box.setAttribute('role', 'alert');
    var p = document.createElement('p');
    p.textContent = 'Koneksi lambat atau terputus. Aplikasi masih mencoba; Anda dapat mengulang.';
    var b = document.createElement('button');
    b.type = 'button';
    b.className = 'btn btn-outline';
    b.textContent = 'Coba Lagi';
    b.addEventListener('click', retry);
    box.appendChild(p);
    box.appendChild(b);
    return box;
  }

  function navigateFragment(href, selector, push) {
    var target = $(selector);
    if (!target) { window.location.href = href; return; }
    loadFragment(href, target, function (html) {
      target.innerHTML = html;
      var t = $('[data-title]', target);
      if (t) { document.title = t.getAttribute('data-title') + ' · SIKDA-RME Kab. Kapuas'; }
      if (push) { history.pushState({ frag: selector }, '', href); }
    }, function () {
      var old = $('.slow-msg', target);
      if (old) { old.remove(); }
      target.insertBefore(slowMessage(function () { navigateFragment(href, selector, push); }), target.firstChild);
    });
  }

  window.addEventListener('popstate', function () {
    if ($('#peta-area')) { navigateFragment(window.location.pathname, '#peta-area', false); }
  });


  /* ---------- Zoom peta: kabupaten, provinsi, pulau ---------- */
  var zooming = false;
  function parseBox(str) { return str.split(' ').map(parseFloat); }

  function setZoom(svg, level) {
    var boxes = svg.getAttribute('data-levels').split('|').map(parseBox);
    var names = svg.getAttribute('data-names').split('|');
    var cur = parseInt(svg.getAttribute('data-zoom'), 10) || 0;
    if (level < 0 || level >= boxes.length || level === cur || zooming) { return false; }
    var from = svg.getAttribute('viewBox').split(' ').map(parseFloat);
    var to = boxes[level];
    var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    var start = null, dur = reduce ? 1 : 420;
    zooming = true;
    svg.setAttribute('data-zoom', String(level));
    var label = $('#zoom-label');
    if (label) { label.textContent = names[level]; }
    function step(ts) {
      if (start === null) { start = ts; }
      var t = Math.min(1, (ts - start) / dur);
      var e = t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2; // easeInOut
      var vb = from.map(function (v, i) { return v + (to[i] - v) * e; });
      svg.setAttribute('viewBox', vb.join(' '));
      if (t < 1) { requestAnimationFrame(step); } else { zooming = false; }
    }
    requestAnimationFrame(step);
    return true;
  }

  // Lapisan Pulau Kalimantan dimuat hanya saat pertama kali dibutuhkan (hemat kuota).
  function ensurePulau(svg, ok) {
    var url = svg.getAttribute('data-pulau-url');
    if (!url || svg.getAttribute('data-pulau-loaded') === '1') { ok(); return; }
    var label = $('#zoom-label');
    var holder = svg.closest('.map-wrap');
    if (label) { label.textContent = 'Memuat peta pulau…'; }
    loadFragment(url, holder, function (html) {
      svg.insertAdjacentHTML('afterbegin', html);
      // label provinsi harus berada di atas bentuk wilayah
      var lab = $('.ctx-label.prov', svg);
      var first = $('a.area', svg);
      if (lab && first) { svg.insertBefore(lab, first); }
      svg.setAttribute('data-pulau-loaded', '1');
      ok();
    }, function () {
      if (label) { label.textContent = 'Gagal memuat peta pulau. Coba lagi.'; }
    });
  }

  function requestZoom(svg, level) {
    var max = svg.getAttribute('data-levels').split('|').length - 1;
    if (level === max && max >= 2) {
      ensurePulau(svg, function () { setZoom(svg, level); });
    } else {
      setZoom(svg, level);
    }
  }

  document.addEventListener('click', function (e) {
    var b = e.target.closest ? e.target.closest('[data-zoom-step]') : null;
    if (!b) { return; }
    var svg = $('svg.peta[data-levels]');
    if (svg) { requestZoom(svg, (parseInt(svg.getAttribute('data-zoom'), 10) || 0) + parseInt(b.getAttribute('data-zoom-step'), 10)); }
  });

  // Gulir ke bawah = cakupan lebih luas; gulir ke atas = lebih dekat. Di batas tingkat,
  // gulir diteruskan ke halaman agar halaman tidak "terkunci".
  var lastWheel = 0;
  document.addEventListener('wheel', function (e) {
    var wrap = e.target.closest ? e.target.closest('.map-wrap[data-zoomable]') : null;
    if (!wrap) { return; }
    var svg = $('svg.peta[data-levels]', wrap);
    var cur = parseInt(svg.getAttribute('data-zoom'), 10) || 0;
    var max = svg.getAttribute('data-levels').split('|').length - 1;
    var dir = e.deltaY > 0 ? 1 : -1;
    var next = cur + dir;
    // Gulir di atas peta tidak menggeser halaman, supaya peta tetap di tempat.
    e.preventDefault();
    if (next < 0 || next > max) { return; }
    var now = Date.now();
    if (now - lastWheel < 450) { return; }
    lastWheel = now;
    requestZoom(svg, next);
  }, { passive: false });

  /* ---------- Drawer profil Puskesmas ---------- */
  var drawer = $('#drawer');
  var drawerBody = $('#drawer-body');
  var scrim = $('#drawer-scrim');
  var lastOpener = null;

  function openDrawer(href, opener) {
    if (!drawer) { window.location.href = href; return; }
    lastOpener = opener || null;
    drawer.hidden = false;
    scrim.hidden = false;
    drawerBody.innerHTML = '<div class="skel w60 h-lg"></div><div class="skel w80"></div><div class="skel"></div><div class="skel w60"></div>';
    $('#drawer-close').focus();
    loadFragment(href, drawerBody, function (html) { drawerBody.innerHTML = html; }, function () {
      drawerBody.innerHTML = '';
      drawerBody.appendChild(slowMessage(function () { openDrawer(href, opener); }));
    });
  }
  function closeDrawer() {
    if (!drawer || drawer.hidden) { return; }
    drawer.hidden = true;
    scrim.hidden = true;
    if (lastOpener && lastOpener.focus) { lastOpener.focus(); }
  }
  if (drawer) {
    $('#drawer-close').addEventListener('click', closeDrawer);
    scrim.addEventListener('click', closeDrawer);
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape') { closeDrawer(); } });
  }

  /* ---------- Kotak pencarian bersaran (diagnosis ICD-10 dan obat) ---------- */
  $all('[data-suggest]').forEach(function (input) {
    var target = document.getElementById(input.getAttribute('data-suggest-target'));
    if (!target) { return; }
    var timer = null;
    var seq = 0;
    input.addEventListener('input', function () {
      clearTimeout(timer);
      var q = input.value.trim();
      if (q.length < 2) { target.innerHTML = ''; return; }
      timer = setTimeout(function () {
        var mine = ++seq;
        loadFragment(input.getAttribute('data-suggest') + '&q=' + encodeURIComponent(q), target, function (html) {
          if (mine === seq) { target.innerHTML = html; }
        }, function () {
          if (mine === seq) { target.innerHTML = '<p class="muted small" role="alert">Saran gagal dimuat. Coba ketik ulang.</p>'; }
        });
      }, 250);
    });
  });

  /* ---------- Isian cepat: chip menambah frasa, tombol normal mengisi kolom kosong ---------- */
  document.addEventListener('click', function (e) {
    var t = e.target.closest ? e.target.closest('[data-isi-ke]') : null;
    if (t) {
      var el = document.getElementById(t.getAttribute('data-isi-ke'));
      if (!el) { return; }
      var teks = t.getAttribute('data-teks');
      var cur = el.value.trim();
      if (cur === '') { el.value = teks; }
      else if (cur.toLowerCase().indexOf(teks.toLowerCase()) === -1) { el.value = cur + ', ' + teks; }
      el.dispatchEvent(new Event('input', { bubbles: true }));
      el.dispatchEvent(new Event('change', { bubbles: true }));
      el.focus();
      return;
    }
    var n = e.target.closest ? e.target.closest('[data-isi-normal]') : null;
    if (n) {
      $all('[data-normal]').forEach(function (inp) {
        if (inp.value.trim() === '' && inp.getAttribute('data-normal')) {
          inp.value = inp.getAttribute('data-normal');
          inp.dispatchEvent(new Event('input', { bubbles: true }));
          inp.dispatchEvent(new Event('change', { bubbles: true }));
        }
      });
    }
  });

  /* ---------- Layar pemeriksaan: satu bagian terbuka, simpan otomatis ---------- */
  var secs = $all('details.sec');
  if (secs.length) {
    var info = $('#autosave');
    var MODE_KEY = 'rme-sec-mode';
    var mode = 'satu';
    try { mode = localStorage.getItem(MODE_KEY) === 'semua' ? 'semua' : 'satu'; } catch (e) { /* abaikan */ }

    var setInfo = function (teks, buruk) {
      if (!info) { return; }
      info.textContent = teks;
      info.classList.toggle('bad', !!buruk);
    };
    var targetAwal = function () {
      var id = window.location.hash.replace('#', '');
      var d = id ? document.getElementById(id) : null;
      if (d && d.tagName === 'DETAILS') { return d; }
      for (var i = 0; i < secs.length; i++) {
        var st = $('[data-stat="' + secs[i].id + '"]', secs[i]);
        if (st && (st.classList.contains('wait') || st.classList.contains('warn'))) { return secs[i]; }
      }
      return secs[0];
    };
    var terapkanMode = function (m) {
      mode = m;
      try { localStorage.setItem(MODE_KEY, m); } catch (e) { /* abaikan */ }
      $all('[data-mode-bagian]').forEach(function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-mode-bagian') === m)); });
      document.body.classList.toggle('mode-satu', m === 'satu');
      if (m === 'semua') { secs.forEach(function (d) { d.open = true; }); }
      else { var t = targetAwal(); secs.forEach(function (d) { d.open = (d === t); }); }
    };
    var bukaSatu = function (d) {
      if (!d) { return; }
      if (mode === 'satu') { secs.forEach(function (o) { o.open = (o === d); }); } else { d.open = true; }
      d.scrollIntoView({ block: 'start' });
    };
    secs.forEach(function (d) {
      d.addEventListener('toggle', function () {
        if (mode === 'satu' && d.open) { secs.forEach(function (o) { if (o !== d && o.open) { o.open = false; } }); }
      });
    });
    terapkanMode(mode);
    window.addEventListener('hashchange', function () {
      var d = document.getElementById(window.location.hash.replace('#', ''));
      if (d && d.tagName === 'DETAILS') { bukaSatu(d); }
    });
    document.addEventListener('click', function (e) {
      var j = e.target.closest ? e.target.closest('.jump-item') : null;
      if (j) {
        var dj = document.getElementById(j.getAttribute('href').replace('#', ''));
        if (dj && dj.tagName === 'DETAILS') { e.preventDefault(); bukaSatu(dj); }
        return;
      }
      var l = e.target.closest ? e.target.closest('[data-lanjut]') : null;
      if (l) { bukaSatu(document.getElementById(l.getAttribute('data-lanjut'))); return; }
      var m = e.target.closest ? e.target.closest('[data-mode-bagian]') : null;
      if (m) { terapkanMode(m.getAttribute('data-mode-bagian')); }
    });

    // Simpan otomatis: formulir bertanda data-autosave dikirim saat fokus keluar atau pilihan berubah.
    var perbaruiStat = function (stat) {
      Object.keys(stat || {}).forEach(function (id) {
        var st = $('[data-stat="' + id + '"]');
        if (st) { st.className = 'stat ' + stat[id].Kelas; st.textContent = stat[id].Teks; }
        var jp = $('[data-jump="' + id + '"]');
        if (jp) { jp.className = 'jump-item ' + stat[id].Kelas; jp.setAttribute('title', stat[id].Teks); }
      });
    };
    var tandaiErr = function (form, err) {
      var sudah = [];
      $all('[name]', form).forEach(function (inp) {
        var grup = inp.type === 'checkbox' ? inp.closest('.cek-grid') : null;
        if (grup) {
          // Kelompok kotak centang: satu galat di bawah kelompok, hanya menyentuh galat milik kelompok ini.
          if (sudah.indexOf(grup) >= 0) { return; }
          sudah.push(grup);
          var sib = grup.nextElementSibling;
          if (sib && sib.classList.contains('field-err')) { sib.remove(); }
          var pesan = '';
          $all('[name]', grup).forEach(function (k) { if (!pesan && err[k.name]) { pesan = err[k.name]; } });
          if (pesan) {
            var pg = document.createElement('p');
            pg.className = 'field-err';
            pg.setAttribute('data-auto', '1');
            pg.textContent = pesan;
            grup.insertAdjacentElement('afterend', pg);
          }
          return;
        }
        var wrap = inp.parentNode;
        var old = $('.field-err[data-auto]', wrap);
        if (old) { old.remove(); }
        if (err[inp.name]) {
          inp.setAttribute('aria-invalid', 'true');
          var p = document.createElement('p');
          p.className = 'field-err';
          p.setAttribute('data-auto', '1');
          p.textContent = err[inp.name];
          wrap.appendChild(p);
        } else if (inp.getAttribute('aria-invalid')) {
          inp.removeAttribute('aria-invalid');
          var lama = $('.field-err', wrap);
          if (lama) { lama.remove(); }
        }
      });
    };
    var kirim = function (form, keepalive) {
      var body = new URLSearchParams();
      new FormData(form).forEach(function (v, k) { if (typeof v === 'string') { body.append(k, v); } });
      form.removeAttribute('data-dirty');
      setInfo('Menyimpan…', false);
      fetch(form.action, {
        method: 'POST', keepalive: !!keepalive, credentials: 'same-origin',
        headers: { 'X-Autosave': '1', 'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8' },
        body: body.toString()
      }).then(function (r) { return r.json(); }).then(function (j) {
        if (j.ok) { setInfo('Tersimpan ' + j.waktu + ' WIB', false); perbaruiStat(j.stat); tandaiErr(form, j.err || {}); }
        else { form.setAttribute('data-dirty', '1'); setInfo(j.pesan || 'Gagal menyimpan.', true); }
      }).catch(function () {
        form.setAttribute('data-dirty', '1');
        setInfo('Belum tersimpan, periksa koneksi. Isian masih ada di layar.', true);
      });
    };
    var timers = new WeakMap();
    var jadwal = function (form, ms) {
      clearTimeout(timers.get(form));
      timers.set(form, setTimeout(function () { kirim(form, false); }, ms));
    };
    document.addEventListener('input', function (e) {
      var f = e.target.closest ? e.target.closest('form[data-autosave]') : null;
      if (f) { f.setAttribute('data-dirty', '1'); }
    });
    document.addEventListener('change', function (e) {
      var f = e.target.closest ? e.target.closest('form[data-autosave]') : null;
      if (f) { f.setAttribute('data-dirty', '1'); jadwal(f, 300); }
    });
    document.addEventListener('focusout', function (e) {
      var f = e.target.closest ? e.target.closest('form[data-autosave]') : null;
      if (f && f.hasAttribute('data-dirty') && !(e.relatedTarget && f.contains(e.relatedTarget))) { jadwal(f, 0); }
    });
    window.addEventListener('pagehide', function () {
      $all('form[data-autosave][data-dirty]').forEach(function (f) { kirim(f, true); });
    });
  }

  /* ---------- Klik dua kali pada nama pasien membuka detail di drawer ---------- */
  document.addEventListener('dblclick', function (e) {
    var el = e.target.closest ? e.target.closest('[data-dblclick-drawer]') : null;
    if (!el) { return; }
    if (window.getSelection) { window.getSelection().removeAllRanges(); }
    openDrawer(el.getAttribute('data-dblclick-drawer'), el);
  });
  // Pengganti papan ketik: Enter pada nama yang sedang fokus.
  document.addEventListener('keydown', function (e) {
    var el = document.activeElement;
    if (e.key === 'Enter' && el && el.hasAttribute && el.hasAttribute('data-dblclick-drawer')) {
      e.preventDefault();
      openDrawer(el.getAttribute('data-dblclick-drawer'), el);
    }
  });

  /* ---------- Klik terdelegasi ---------- */
  document.addEventListener('click', function (e) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) { return; }
    var t = e.target;
    var frag = t.closest ? t.closest('a[data-frag]') : null;
    if (frag) {
      e.preventDefault();
      navigateFragment(frag.getAttribute('href'), frag.getAttribute('data-frag'), true);
      return;
    }
    var dr = t.closest ? t.closest('a[data-drawer]') : null;
    if (dr) {
      e.preventDefault();
      openDrawer(dr.getAttribute('href'), dr);
      return;
    }
    var tab = t.closest ? t.closest('.tab') : null;
    if (tab) {
      var root = tab.closest('.pkm-profile');
      $all('.tab', root).forEach(function (x) { x.setAttribute('aria-selected', String(x === tab)); });
      $all('[data-panel]', root).forEach(function (p) { p.hidden = p.getAttribute('data-panel') !== tab.getAttribute('data-tab'); });
    }
  });

  /* ---------- Cek QR ---------- */
  var qrForm = $('#qr-form');
  if (qrForm) {
    qrForm.addEventListener('submit', function (e) {
      e.preventDefault();
      var out = $('#qr-result');
      var url = qrForm.getAttribute('action') + '?kode=' + encodeURIComponent($('#qr-kode').value);
      loadFragment(url, out, function (html) { out.innerHTML = html; }, function () {
        out.innerHTML = '';
        out.appendChild(slowMessage(function () { qrForm.requestSubmit(); }));
      });
    });
  }

  /* ---------- Layar masuk ---------- */
  var loginForm = $('#login-form');
  if (loginForm) {
    var frame = $('#login-frame');
    var btn = $('#login-btn');
    var btnText = $('#login-btn-text');
    var msg = $('#login-msg');
    var pass = $('#password');

    $('#toggle-pass').addEventListener('click', function () {
      var show = pass.type === 'password';
      pass.type = show ? 'text' : 'password';
      this.setAttribute('data-shown', show ? '1' : '0');
      this.setAttribute('aria-label', show ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi');
    });
    function reset() {
      frame.classList.remove('is-loading', 'is-success', 'is-error');
      btn.classList.remove('is-loading', 'is-success');
      btn.disabled = false;
      btnText.textContent = 'Masuk ke Aplikasi';
    }
    loginForm.addEventListener('submit', function (e) {
      e.preventDefault();
      msg.textContent = '';
      if (!$('#username').value.trim() || !pass.value) {
        msg.textContent = 'Isi pengguna dan kata sandi.';
        return;
      }
      reset();
      frame.classList.add('is-loading');
      btn.classList.add('is-loading');
      btn.disabled = true;
      btnText.textContent = 'Memproses…';
      var ctrl = new AbortController();
      var timer = setTimeout(function () { ctrl.abort(); }, timeoutMs);
      fetch(loginForm.getAttribute('action'), {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
        body: new URLSearchParams(new FormData(loginForm)).toString(),
        signal: ctrl.signal,
        credentials: 'same-origin'
      }).then(function (r) { return r.json().then(function (j) { return { ok: r.ok, j: j }; }); })
        .then(function (res) {
          clearTimeout(timer);
          frame.classList.remove('is-loading');
          if (res.ok && res.j.ok) {
            frame.classList.add('is-success');
            btn.classList.remove('is-loading');
            btn.classList.add('is-success');
            btnText.textContent = '✓ Berhasil';
            if (navigator.vibrate) { navigator.vibrate(10); }
            setTimeout(function () { window.location.href = res.j.next; }, 550);
          } else {
            frame.classList.add('is-error');
            msg.textContent = res.j.msg || 'Gagal masuk.';
            if (res.j.captcha) {
              $('#captcha-img').src = res.j.captcha;
              $('#captcha-id').value = res.j.captcha_id;
              $('#captcha').value = '';
              $('#captcha-box').hidden = false;
              pass.value = '';
            }
            setTimeout(reset, 1500);
          }
        })
        .catch(function () {
          clearTimeout(timer);
          frame.classList.remove('is-loading');
          frame.classList.add('is-error');
          msg.textContent = 'Koneksi lambat atau terputus. Isian Anda tetap tersimpan; silakan coba lagi.';
          setTimeout(reset, 1500);
        });
    });
  }

  /* ---------- Peringatan sesi (AGENTS 3.7): menit ke-28 dari batas diam 30 menit ---------- */
  var idleMs = parseInt(body.getAttribute('data-idle-ms'), 10) || 0;
  var dlgSesi = $('#sesi-peringatan');
  if (idleMs > 0 && dlgSesi) {
    var dlgHabis = $('#sesi-habis');
    var KUNCI = 'rme-aktif-terakhir';
    var tandai = function () {
      try { localStorage.setItem(KUNCI, String(Date.now())); } catch (e) { /* mode privat */ }
    };
    var terakhir = function () {
      var v = 0;
      try { v = parseInt(localStorage.getItem(KUNCI), 10) || 0; } catch (e) { v = 0; }
      return v;
    };
    tandai();
    // Setiap permintaan ke server (simpan otomatis, fragmen) ikut memperpanjang sesi di server.
    var fetchAsli = window.fetch;
    window.fetch = function () { tandai(); return fetchAsli.apply(this, arguments); };
    var habis = false;
    var tampil = function (el, ya) { el.hidden = !ya; };
    setInterval(function () {
      if (habis) { return; }
      var sisa = idleMs - (Date.now() - terakhir());
      if (sisa <= 0) {
        habis = true;
        tampil(dlgSesi, false);
        var masuk = $('#sesi-masuk');
        masuk.href = (masuk.getAttribute('href') || '/login/rme').split('?')[0] + '?next=' + encodeURIComponent(location.pathname + location.search);
        tampil(dlgHabis, true);
        return;
      }
      if (sisa <= 120000) {
        var dtk = Math.ceil(sisa / 1000);
        $('#sesi-hitung').textContent = Math.floor(dtk / 60) + ':' + ('0' + (dtk % 60)).slice(-2);
        if (dlgSesi.hidden) { tampil(dlgSesi, true); $('#sesi-lanjut').focus(); }
      } else if (!dlgSesi.hidden) {
        tampil(dlgSesi, false); // diperpanjang dari tab lain
      }
    }, 1000);
    $('#sesi-lanjut').addEventListener('click', function () {
      fetch('/rme/sesi', { method: 'POST', credentials: 'same-origin', headers: { 'X-Fragment': '1' } })
        .then(function (r) {
          if (r.status === 204) { tandai(); tampil(dlgSesi, false); return; }
          habis = true; tampil(dlgSesi, false); tampil(dlgHabis, true);
        })
        .catch(function () { $('#sesi-isi').textContent = 'Koneksi terputus. Coba tekan Tetap masuk sekali lagi.'; });
    });
  }
})();

/* ---------- Tombol cetak (tiket antrean, kuitansi) ---------- */
document.addEventListener('click', function (e) {
  var t = e.target.closest ? e.target.closest('[data-print]') : null;
  if (t) { e.preventDefault(); window.print(); }
});

/* ---------- Lonceng pemberitahuan: jumlah pekerjaan menunggu, diperbarui lewat SSE (AGENTS 8B.D) ---------- */
(function () {
  var wadah = document.getElementById('notif');
  if (!wadah) { return; }
  var jalur = wadah.getAttribute('data-notif');
  var badge = document.getElementById('notif-badge');
  var isi = document.getElementById('notif-isi');
  var tombol = document.getElementById('btn-notif');
  function tampil(data) {
    var total = (data && data.total) || 0;
    var penting = false;
    while (isi.firstChild) { isi.removeChild(isi.firstChild); }
    (data && data.butir || []).forEach(function (b) {
      var a = document.createElement('a');
      a.className = 'dropdown-item' + (b.penting ? ' notif-penting' : '');
      a.href = b.href;
      var s = document.createElement('span');
      var n = document.createElement('strong');
      n.className = 'num';
      n.textContent = String(b.jumlah);
      s.appendChild(n);
      s.appendChild(document.createTextNode(' ' + b.teks));
      a.appendChild(s);
      isi.appendChild(a);
      penting = penting || b.penting;
    });
    if (!isi.firstChild) {
      var p = document.createElement('p');
      p.className = 'dd-field muted small';
      p.textContent = 'Tidak ada pekerjaan yang menunggu.';
      isi.appendChild(p);
    }
    badge.hidden = total === 0;
    badge.textContent = total > 99 ? '99+' : String(total);
    badge.classList.toggle('tenang', !penting);
    tombol.setAttribute('aria-label', total ? 'Pemberitahuan, ' + total + ' pekerjaan menunggu' : 'Pemberitahuan, tidak ada');
  }
  function muat() {
    fetch(jalur, { headers: { 'X-Fragment': '1' }, credentials: 'same-origin' })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) { if (d) { tampil(d); } })
      .catch(function () { /* jaringan putus: biarkan isi terakhir */ });
  }
  muat();
  if (window.EventSource) {
    var es = new EventSource(jalur + '/sse');
    es.addEventListener('ringkasan', function (e) {
      try { tampil(JSON.parse(e.data)); } catch (err) { /* abaikan data rusak */ }
    });
    es.addEventListener('sesi', function () { es.close(); });
  } else {
    setInterval(muat, 60000);
  }
}());

/* ---------- e-Pustu: indikator koneksi permanen (PRD 3.2) dan getar ringan saat simpan (AGENTS 4) ---------- */
(function () {
  var el = document.getElementById('koneksi');
  if (!el) { return; }
  var teks = el.querySelector('.m-koneksi-teks');
  var pita = document.getElementById('m-offline');
  function perbarui() {
    var on = navigator.onLine !== false;
    el.setAttribute('data-online', on ? '1' : '0');
    if (teks) { teks.textContent = on ? 'Daring' : 'Tanpa sinyal'; }
    if (pita) { pita.hidden = on; }
  }
  window.addEventListener('online', perbarui);
  window.addEventListener('offline', perbarui);
  perbarui();
  document.addEventListener('submit', function () {
    if (navigator.vibrate) { navigator.vibrate(10); }
  });
}());

/* ---------- Keluar: konfirmasi di tempat (AGENTS 4, tanpa pindah halaman) ----------
   Tautan /rme/keluar membuka kotak konfirmasi di atas halaman; latar dikaburkan. Klik di luar kotak, Esc, atau Batal
   menutupnya. Halaman /rme/keluar tetap ada untuk peramban tanpa JavaScript. */
(function () {
  var asal = null;
  function tutup() {
    var d = document.getElementById('keluar-dialog');
    if (!d) { return; }
    d.parentNode.removeChild(d);
    document.removeEventListener('keydown', esc);
    if (asal && asal.focus) { asal.focus(); }
  }
  function esc(e) { if (e.key === 'Escape') { tutup(); } }
  function el(tag, kelas, teks) {
    var x = document.createElement(tag);
    if (kelas) { x.className = kelas; }
    if (teks) { x.textContent = teks; }
    return x;
  }
  function buka() {
    if (document.getElementById('keluar-dialog')) { return; }
    asal = document.activeElement;
    var panel = document.getElementById('user-panel');
    if (panel) {
      panel.hidden = true;
      var tb = document.getElementById('btn-user');
      if (tb) { tb.setAttribute('aria-expanded', 'false'); }
    }
    var judul = panel ? panel.querySelector('.dd-judul') : null;
    var nama = judul ? judul.textContent.trim() : '';
    var w = el('div', 'sesi-peringatan kabur');
    w.id = 'keluar-dialog';
    w.setAttribute('role', 'alertdialog');
    w.setAttribute('aria-modal', 'true');
    w.setAttribute('aria-labelledby', 'keluar-judul');
    var k = el('div', 'sesi-kotak');
    var h = el('h2', '', 'Keluar dari akun?');
    h.id = 'keluar-judul';
    k.appendChild(h);
    if (nama) {
      var p = el('p', '', 'Akun ');
      p.appendChild(el('strong', '', nama));
      p.appendChild(document.createTextNode('.'));
      k.appendChild(p);
    }
    k.appendChild(el('p', 'muted small', 'Isian yang sedang dikerjakan sudah tersimpan otomatis. Setelah keluar, Anda perlu masuk lagi untuk melanjutkan.'));
    var aksi = el('div', 'keluar-aksi');
    var f = el('form');
    f.method = 'post';
    f.action = '/keluar';
    var ya = el('button', 'btn btn-primary', 'Ya, keluar');
    ya.type = 'submit';
    f.appendChild(ya);
    var batal = el('button', 'btn btn-outline', 'Batal');
    batal.type = 'button';
    batal.addEventListener('click', tutup);
    aksi.appendChild(f);
    aksi.appendChild(batal);
    k.appendChild(aksi);
    w.appendChild(k);
    w.addEventListener('click', function (e) { if (e.target === w) { tutup(); } });
    document.addEventListener('keydown', esc);
    document.body.appendChild(w);
    ya.focus();
  }
  document.addEventListener('click', function (e) {
    var a = e.target.closest ? e.target.closest('a[href="/rme/keluar"]') : null;
    if (!a || e.defaultPrevented || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey) { return; }
    e.preventDefault();
    buka();
  });
}());
