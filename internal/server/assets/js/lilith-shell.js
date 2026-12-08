// Lilith shell: masthead/nav behaviour shared by every page.
(() => {
  'use strict';
  const $ = id => document.getElementById(id);
  const page = document.body.dataset.page || '';

  window.Lilith = window.Lilith || {};
  const L = window.Lilith;

  L.toast = (text, ms = 4000) => {
    const el = document.createElement('div');
    el.className = 'lil-toast';
    el.textContent = text;
    document.body.appendChild(el);
    setTimeout(() => el.remove(), ms);
  };

  L.post = async (url, body) => {
    const res = await fetch(url, {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const text = await res.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch (_) { data = {message: text}; }
    if (!res.ok) throw Object.assign(new Error((data && (data.error || data.message)) || res.statusText), {data, status: res.status});
    return data;
  };

  // Active rail item + page name in the cockpit.
  const NAV_NAMES = {
    dashboard: 'Dashboard', runs: 'Runs', logs: 'Logs', drops: 'Drop history', armory: 'Armory',
    pickit: 'Pickit', sequence: 'Leveling sequences', runewords: 'Runeword maker',
    'drop-manager': 'Drop manager', settings: 'Settings', debug: 'Debug',
  };
  function markNav() {
    const path = location.pathname.toLowerCase();
    let current = '';
    if (path === '/') current = location.hash === '#runs' ? 'runs' : location.hash === '#logs' ? 'logs' : 'dashboard';
    else if (path === '/config') current = 'settings';
    else if (path === '/supervisorsettings') current = 'settings';
    else if (['/all-drops', '/drops'].includes(path)) current = 'drops';
    else if (path.startsWith('/armory')) current = 'armory';
    else if (path.startsWith('/pickit') || path.startsWith('/itemfilter')) current = 'pickit';
    else if (path.startsWith('/sequence')) current = 'sequence';
    else if (path.startsWith('/runewords')) current = 'runewords';
    else if (path.startsWith('/drop-manager')) current = 'drop-manager';
    else if (path.startsWith('/debug')) current = 'debug';
    document.querySelectorAll('.lil-nav a[data-nav]').forEach(a => {
      if (a.dataset.nav === current) a.setAttribute('aria-current', 'page');
      else a.removeAttribute('aria-current');
    });
    const title = $('lil-cockpit-page');
    if (title) title.textContent = path === '/supervisorsettings' ? 'Character settings' : (NAV_NAMES[current] || document.title.replace(/^Lilith\s*[-–|·]?\s*/i, ''));
  }
  markNav();
  window.addEventListener('hashchange', markNav);

  // Dashboard-only controls are hidden elsewhere.
  if (page !== 'dashboard') {
    document.querySelectorAll('[data-dashboard-only]').forEach(el => el.classList.add('lil-hidden'));
  }

  // Version badge.
  fetch('/api/version').then(r => r.json()).then(v => {
    $('lil-version').firstChild.textContent = 'v' + (v.version || 'dev');
    $('lil-build').textContent = v.build || '';
  }).catch(() => {});

  // Tools menu.
  $('lil-reload-config')?.addEventListener('click', async () => {
    try {
      const res = await fetch('/api/reload-config');
      L.toast(res.ok ? 'Configuration reloaded.' : 'Reload failed: ' + await res.text());
    } catch (e) { L.toast('Reload failed: ' + e.message); }
  });
  $('lil-autostart-once')?.addEventListener('click', async () => {
    try { await L.post('/autostart/run-once', {}); L.toast('Starting the auto-start characters.'); }
    catch (e) { L.toast('Auto start failed: ' + e.message); }
  });
  // Report a problem: saves the description + the character's last 2000 log
  // lines as reports\report-<id>.zip (nothing is uploaded).
  $('lil-report-open')?.addEventListener('click', async () => {
    let dlg = $('lil-report');
    if (!dlg) {
      dlg = document.createElement('dialog');
      dlg.id = 'lil-report';
      dlg.className = 'lil-dialog';
      dlg.style.maxWidth = '560px';
      dlg.innerHTML = `<div class="lil-dialog-head"><h2>Report a problem</h2><button type="button" class="lil-btn lil-btn--icon" data-x aria-label="Close"><i class="bi bi-x-lg"></i></button></div>
        <div class="lil-dialog-body">
          <label>Character <select id="lil-report-char"></select></label>
          <label>Description <textarea id="lil-report-text" rows="6" placeholder="What happened, and what did you expect?"></textarea></label>
          <p class="lil-hero-sub">The last 2000 lines of this character's log will be attached. The report is saved on this PC as a zip file; nothing is sent anywhere.</p>
          <p id="lil-report-result"></p>
        </div>
        <div class="lil-dialog-foot"><span></span><span class="lil-wz-nav"><button type="button" class="lil-btn" data-x>Cancel</button><button type="button" class="lil-btn lil-btn--primary" id="lil-report-send">Save report</button></span></div>`;
      document.body.appendChild(dlg);
      dlg.addEventListener('click', e => { if (e.target.closest('[data-x]')) dlg.close(); });
      $('lil-report-send').addEventListener('click', async () => {
        const btn = $('lil-report-send'), out = $('lil-report-result');
        btn.disabled = true; btn.textContent = 'Saving…';
        try {
          const r = await L.post('/api/report', {character: $('lil-report-char').value, description: $('lil-report-text').value});
          out.innerHTML = `Report saved. Report number: <b>${r.id}</b><br><small>${r.path.replace(/[&<>]/g, '')}</small> <button type="button" class="lil-btn" id="lil-report-show">Show in folder</button>`;
          $('lil-report-show').onclick = () => fetch('/api/report/open?id=' + encodeURIComponent(r.id));
          $('lil-report-text').value = '';
        } catch (err) { out.textContent = err.message; }
        finally { btn.disabled = false; btn.textContent = 'Save report'; }
      });
    }
    const sel = $('lil-report-char');
    const names = await fetch('/initial-data?skipAutoStartPrompt=true').then(r => r.json()).then(d => d.supervisors || []).catch(() => []);
    const keep = sel.value;
    sel.innerHTML = names.map(n => `<option>${n.replace(/[&<>"]/g, '')}</option>`).join('');
    if (keep) sel.value = keep;
    $('lil-report-result').textContent = '';
    dlg.showModal();
  });
  document.querySelectorAll('.lil-menu').forEach(menu => {
    menu.addEventListener('click', e => { if (e.target.closest('a,button.lil-menu-item')) menu.open = false; });
  });
  document.addEventListener('click', e => {
    document.querySelectorAll('.lil-menu[open]').forEach(menu => { if (!menu.contains(e.target)) menu.open = false; });
  });

  // Bot status pill: running / idle / offline.
  L.setConnection = (state, text) => {
    const pill = $('lil-conn');
    if (!pill) return;
    pill.dataset.state = state;
    $('lil-conn-text').textContent = text;
  };
  L.summarizeStatus = data => {
    const status = (data && data.Status) || {};
    const names = Object.keys(status);
    const running = names.filter(n => ['In game', 'Paused', 'Starting'].includes(status[n].SupervisorStatus));
    if (running.length) return ['running', running.length === 1 ? 'running' : `running (${running.length})`];
    return ['idle', 'stopped'];
  };
  if (page !== 'dashboard') {
    let failed = 0;
    const poll = () => fetch('/initial-data?skipAutoStartPrompt=true').then(r => r.json())
      .then(d => { failed = 0; L.setConnection(...L.summarizeStatus(d)); })
      .catch(() => { if (++failed >= 3) L.setConnection('offline', 'offline'); });
    poll();
    setInterval(poll, 5000);
  }
})();
