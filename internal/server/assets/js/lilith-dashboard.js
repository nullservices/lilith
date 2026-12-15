// Lilith dashboard: the overview grid (roster, hero card, items, runs, assistant)
// drawn over the upstream dashboard data feed (/initial-data + /ws).
(() => {
  'use strict';
  const L = window.Lilith;
  const $ = id => document.getElementById(id);
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
  const store = {
    get(k, d) { try { const v = localStorage.getItem(k); return v === null ? d : JSON.parse(v); } catch (_) { return d; } },
    set(k, v) { try { localStorage.setItem(k, JSON.stringify(v)); } catch (_) { /* storage unavailable */ } },
  };

  let data = null;
  let selected = store.get('lilith.selected', '');
  const checked = new Set(store.get('lilith.checked', []));
  let itemTab = 'equipment';
  const xpTrack = {};
  const itemState = {};
  let runsView = 'history';
  let historyData = null;

  // ---------- data feed ----------
  const upstreamUpdate = window.updateDashboard;
  window.updateDashboard = d => {
    try { if (typeof upstreamUpdate === 'function') upstreamUpdate(d); } catch (_) { /* upstream view is hidden */ }
    onData(d);
  };
  // The panel only reports "offline" after several failed polls in a row:
  // a single slow answer while the bot is busy is not an outage.
  let failedPolls = 0, polling = false;
  function load() {
    if (polling) return;
    polling = true;
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), 8000);
    fetch('/initial-data?skipAutoStartPrompt=true', {signal: ctl.signal}).then(r => r.json())
      .then(d => { failedPolls = 0; onData(d); })
      .catch(() => {
        failedPolls++;
        if (failedPolls >= 3) { L.setConnection('offline', 'offline'); setInfobar('The bot is not responding.', 'warn'); }
      })
      .finally(() => { clearTimeout(timer); polling = false; });
  }

  function onData(d) {
    if (!d || !d.Status) return;
    data = d;
    const names = d.supervisors || Object.keys(d.Status);
    if (!selected || !names.includes(selected)) {
      selected = names[0] || '';
      store.set('lilith.selected', selected);
    }
    L.setConnection(...L.summarizeStatus(d));
    renderInfobar(names);
    renderRoster(names);
    renderHero();
    renderControls();
  }

  // Reflect the run state on the cockpit controls: Start dims once the
  // targeted characters are running, Pause/Stop/Kill light up, and Pause
  // shows as active (Resume) while paused. Without this the green Start
  // button looked unchanged after a run began.
  function renderControls() {
    const names = targets();
    const startBtn = $('lil-start'), pauseBtn = $('lil-pause'), stopBtn = $('lil-stop'),
          killBtn = $('lil-kill'), manualBtn = $('lil-manual');
    if (!startBtn) return;
    const anyRunning = names.some(isRunning);
    const anyStopped = names.some(n => !isRunning(n));
    const anyPaused = names.some(n => statusOf(n).SupervisorStatus === 'Paused');
    const running = anyRunning && !anyStopped;
    startBtn.disabled = names.length === 0 || !anyStopped;
    startBtn.classList.toggle('is-running', running);
    const startLbl = startBtn.querySelector('span');
    if (startLbl) startLbl.textContent = running ? 'Running' : 'Start';
    [pauseBtn, stopBtn, killBtn].forEach(b => { if (b) b.disabled = !anyRunning; });
    if (manualBtn) manualBtn.disabled = names.length === 0;
    if (pauseBtn) {
      pauseBtn.classList.toggle('is-active', anyPaused);
      pauseBtn.title = anyPaused ? 'Resume selected characters' : 'Pause / resume selected characters';
      const lbl = pauseBtn.querySelector('span');
      if (lbl) lbl.textContent = anyPaused ? 'Resume' : '';
    }
  }

  function setInfobar(text, state) {
    $('lil-infobar-text').textContent = text;
    $('lil-infobar').dataset.state = state || '';
    $('lil-infobar-time').textContent = new Date().toLocaleTimeString();
  }
  function renderInfobar(names) {
    const running = names.filter(n => isRunning(n)).length;
    const windows = Number($('lil-window-count').textContent) || 0;
    setInfobar(`Bot ${running ? 'running' : 'stopped'} · characters: ${names.length} · game windows: ${windows}`, running ? '' : 'warn');
  }

  const statusOf = n => (data && data.Status[n]) || {};
  const isRunning = n => ['In game', 'Paused', 'Starting'].includes(statusOf(n).SupervisorStatus);
  const stageOf = n => {
    const s = statusOf(n).SupervisorStatus;
    if (s === 'In game') return ['running', 'RUNNING'];
    if (s === 'Paused') return ['paused', 'PAUSED'];
    if (s === 'Starting') return ['running', 'STARTING'];
    if (s === 'Crashed') return ['stopped', 'CRASHED'];
    return ['stopped', 'IDLE'];
  };
  const cap = s => s ? s.charAt(0).toUpperCase() + s.slice(1) : '';

  // ---------- roster ----------
  let lastRosterKey = '';
  function renderRoster(names) {
    $('lil-roster-count').textContent = `(${names.length})`;
    const roster = $('lil-roster');
    if (!names.length) { roster.innerHTML = '<div class="lil-empty">No characters yet. Use + to add one.</div>'; lastRosterKey = ''; return; }
    // Only rebuild the DOM when the SET of characters changes (add/remove).
    // On a plain status poll we update each card in place instead, so an
    // in-progress drag-to-reorder isn't wiped out from under the cursor and the
    // user's order isn't reverted before the reorder POST lands.
    const key = [...names].sort().join('\u0001');
    if (key === lastRosterKey && roster.querySelector('.lil-char')) {
      roster.querySelectorAll('.lil-char').forEach(updateRosterCard);
      return;
    }
    lastRosterKey = key;
    roster.innerHTML = names.map(n => {
      const st = statusOf(n), [state, label] = stageOf(n);
      const cls = cap(st.UI && st.UI.Class) || 'Character';
      const where = isRunning(n) ? (st.Details || st.activity || 'In game') : 'Out of game';
      return `<div class="lil-char${n === selected ? ' is-selected' : ''}" data-name="${esc(n)}">
        <i class="bi bi-grip-vertical grip"></i>
        <input type="checkbox" data-check="${esc(n)}"${checked.has(n) ? ' checked' : ''} aria-label="Select ${esc(n)}">
        <div class="lil-char-main"><div class="lil-char-name">${esc(n)} <span class="lil-state-dot" data-state="${state}"></span><span class="state">${label}</span></div>
        <div class="lil-char-sub">${esc(cls)} · ${esc(where)}</div></div>
        <button type="button" class="lil-btn lil-btn--icon" data-toggle="${esc(n)}" title="${isRunning(n) ? 'Stop' : 'Start'}"><i class="bi bi-${isRunning(n) ? 'stop-fill' : 'play-fill'}"></i></button>
      </div>`;
    }).join('');
  }

  // updateRosterCard refreshes the live bits (state, activity, start/stop) of an
  // existing roster row without replacing it, so Sortable's drag survives polls.
  function updateRosterCard(el) {
    const n = el.dataset.name;
    const st = statusOf(n), [state, label] = stageOf(n);
    const cls = cap(st.UI && st.UI.Class) || 'Character';
    const where = isRunning(n) ? (st.Details || st.activity || 'In game') : 'Out of game';
    const dot = el.querySelector('.lil-state-dot'); if (dot) dot.dataset.state = state;
    const stv = el.querySelector('.state'); if (stv) stv.textContent = label;
    const sub = el.querySelector('.lil-char-sub'); if (sub) sub.textContent = `${cls} · ${where}`;
    const tg = el.querySelector('[data-toggle]');
    if (tg) {
      tg.title = isRunning(n) ? 'Stop' : 'Start';
      const i = tg.querySelector('i'); if (i) i.className = `bi bi-${isRunning(n) ? 'stop-fill' : 'play-fill'}`;
    }
  }
  $('lil-roster').addEventListener('click', e => {
    const box = e.target.closest('[data-check]');
    if (box) {
      box.checked ? checked.add(box.dataset.check) : checked.delete(box.dataset.check);
      store.set('lilith.checked', [...checked]);
      return;
    }
    const tog = e.target.closest('[data-toggle]');
    if (tog) { e.stopPropagation(); act(isRunning(tog.dataset.toggle) ? 'stop' : 'start', [tog.dataset.toggle]); return; }
    const row = e.target.closest('.lil-char');
    if (row) select(row.dataset.name);
  });
  if (window.Sortable) {
    Sortable.create($('lil-roster'), {handle: '.grip', animation: 120, onEnd: () => {
      const order = [...document.querySelectorAll('#lil-roster .lil-char')].map(el => el.dataset.name);
      L.post('/api/supervisors/reorder', {supervisors: order}).catch(() => {});
    }});
  }

  function select(name) {
    selected = name;
    store.set('lilith.selected', name);
    document.querySelectorAll('#lil-roster .lil-char').forEach(el => el.classList.toggle('is-selected', el.dataset.name === name));
    renderHero();
    loadBuild();
    loadNextRuns();
    loadReadiness();
    loadItems();
    loadHistory();
    loadInstall();
    loadPreflight();
    $('lil-ai-character').value = name;
  }

  // ---------- toolbar ----------
  const targets = () => checked.size ? [...checked] : (selected ? [selected] : []);
  async function act(action, names) {
    if (!names.length) { L.toast('Select a character first.'); return; }
    for (const n of names) {
      const q = 'characterName=' + encodeURIComponent(n);
      const url = {start: '/start?' + q, pause: '/togglePause?' + q, stop: '/stop?' + q, kill: '/stop?kill=true&' + q,
        manual: '/start?manualMode=true&' + q}[action];
      try {
        const res = await fetch(url);
        if (!res.ok) L.toast(`${n}: ${(await res.text()).trim() || res.statusText}`, 7000);
      } catch (e) { L.toast(`${n}: ${e.message}`); }
    }
    setTimeout(load, 600);
  }
  $('lil-start').addEventListener('click', () => act('start', targets()));
  $('lil-pause').addEventListener('click', () => act('pause', targets()));
  $('lil-stop').addEventListener('click', () => act('stop', targets()));
  $('lil-kill').addEventListener('click', () => act('kill', targets()));
  $('lil-manual').addEventListener('click', () => act('manual', selected ? [selected] : []));
  $('lil-restore-window').addEventListener('click', () => {
    if (!selected) return;
    L.post('/api/window/restore?supervisor=' + encodeURIComponent(selected)).catch(e => L.toast(e.message));
  });

  // ---------- hero ----------
  function pct(a, b) { return b > 0 ? Math.max(0, Math.min(100, Math.round(a * 100 / b))) : 0; }
  function renderHero() {
    const n = selected;
    const st = statusOf(n), ui = st.UI || {};
    $('lil-hero-name').textContent = n || '—';
    $('lil-portrait').textContent = n ? n.charAt(0).toUpperCase() : '?';
    const lvl = ui.Level ? ` · Level ${ui.Level}` : '';
    $('lil-hero-sub').textContent = n ? `${cap(ui.Class) || 'Character'}${lvl} · ${isRunning(n) ? (ui.Area || st.Details || 'In game') : 'Out of game'}` : 'Select a character';
    $('lil-hero-edit').href = '/supervisorSettings?supervisor=' + encodeURIComponent(n);
    $('lil-char-settings').href = '/supervisorSettings?supervisor=' + encodeURIComponent(n);
    $('lil-run-settings').href = '/supervisorSettings?supervisor=' + encodeURIComponent(n) + '#run-settings';
    const [, label] = stageOf(n);
    $('lil-stage').textContent = label;
    $('lil-session-text').textContent = st.StartedAt && !st.StartedAt.startsWith('0001') ? 'Session since ' + new Date(st.StartedAt).toLocaleTimeString() : 'Session not started';
    $('lil-ping').textContent = ui.Ping ? ui.Ping + ' ms' : '— ms';
    const lp = pct(ui.Life, ui.MaxLife), mp = pct(ui.Mana, ui.MaxMana);
    $('lil-life-text').textContent = ui.MaxLife ? `${ui.Life} / ${ui.MaxLife}` : '—';
    $('lil-mana-text').textContent = ui.MaxMana ? `${ui.Mana} / ${ui.MaxMana}` : '—';
    $('lil-life-orb').style.setProperty('--fill', lp + '%'); $('lil-life-bar').style.setProperty('--fill', lp + '%');
    $('lil-mana-orb').style.setProperty('--fill', mp + '%'); $('lil-mana-bar').style.setProperty('--fill', mp + '%');
    {
      const exp = Number(ui.Experience || 0), last = Number(ui.LastExp || 0), next = Number(ui.NextExp || 0);
      const span = next - last, xp = span > 0 ? Math.max(0, Math.min(100, (exp - last) / span * 100)) : (ui.Level >= 99 ? 100 : 0);
      $('lil-xp-level').textContent = ui.Level ? (ui.Level >= 99 ? '· level 99' : `· level ${ui.Level} → ${ui.Level + 1}`) : '';
      $('lil-xp-text').textContent = ui.Level ? (ui.Level >= 99 ? 'Max level' : xp.toFixed(1) + '%') : '—';
      $('lil-xp-bar').style.setProperty('--fill', xp + '%');
      const sub = $('lil-xp-sub');
      if (!ui.Level || ui.Level >= 99 || span <= 0) sub.textContent = '';
      else {
        // Rough time-to-level from the XP gained since this page started watching.
        const now = Date.now(), key = n + ':' + ui.Level;
        if (!xpTrack[key] || exp < xpTrack[key].exp) xpTrack[key] = {exp, t: now};
        const gained = exp - xpTrack[key].exp, mins = (now - xpTrack[key].t) / 60000;
        let eta = '';
        if (gained > 0 && mins >= 1) {
          const left = (next - exp) / (gained / mins);
          eta = ` · about ${left >= 60 ? Math.floor(left / 60) + 'h ' + Math.round(left % 60) + 'm' : Math.max(1, Math.round(left)) + 'm'} to level ${ui.Level + 1}`;
        }
        sub.textContent = `${(exp - last).toLocaleString()} / ${span.toLocaleString()} XP · ${(next - exp).toLocaleString()} to go${eta}`;
      }
    }
    $('lil-mf').textContent = (ui.MagicFind || 0) + '%';
    $('lil-gf').textContent = (ui.GoldFind || 0) + '%';
    $('lil-gold').textContent = (ui.Gold || 0).toLocaleString();
    $('lil-fr').textContent = ui.FireResist || 0; $('lil-cr').textContent = ui.ColdResist || 0;
    $('lil-lr').textContent = ui.LightningResist || 0; $('lil-pr').textContent = ui.PoisonResist || 0;
    $('lil-current-run').textContent = isRunning(n) ? (st.Details || st.activity || 'Running') : 'Out of game';

    const games = st.Games || [];
    const runs = games.flatMap(g => g.Runs || []);
    const by = r => runs.filter(x => x.Reason === r).length;
    $('lil-s-games').textContent = games.length;
    $('lil-s-loot').textContent = (st.Drops || []).length;
    $('lil-s-chicken').textContent = by('chicken') + by('merc chicken');
    $('lil-s-deaths').textContent = by('death');
    $('lil-s-errors').textContent = by('error');

    const problem = st.lastProblem && st.lastProblem.text;
    $('lil-hero-warning').classList.toggle('lil-hidden', !problem);
    $('lil-hero-warning-text').textContent = problem || '';

    const hdKnown = data && data.NoHD && Object.hasOwn(data.NoHD, n);
    $('lil-hd-box').classList.toggle('lil-hidden', !hdKnown);
    if (hdKnown && !hdBusy) $('lil-hd-input').checked = !data.NoHD[n];
    const tz = data && data.TerrorZonesEnabled ? data.TerrorZonesEnabled[n] : null;
    $('lil-tz-input').checked = tz === true;
    renderRegion();
  }

  let hdBusy = false;
  $('lil-hd-input').addEventListener('change', async e => {
    const name = selected, nohd = !e.target.checked;
    hdBusy = true;
    try {
      await L.post('/api/nohd/toggle', {character: name, enabled: nohd});
      if (data && data.NoHD) data.NoHD[name] = nohd;
      L.toast(`${name}: HD ${nohd ? 'off — the game will start with -mod nohd' : 'on'} from the next game start.`);
    } catch (err) {
      e.target.checked = !e.target.checked;
      const reasons = {not_installed: 'the No HD mod is not installed — install it in the character settings, No HD section',
        other_mod: 'the launch arguments already name another mod', battlenet: 'could not change the Battle.net settings — close Battle.net and try again'};
      L.toast(`Failed to switch HD for ${name}: ${reasons[err.message] || err.message}`);
    } finally { hdBusy = false; }
  });
  $('lil-tz-input').addEventListener('change', e => {
    L.post('/api/terror-zones/toggle', {character: selected, enabled: e.target.checked})
      .then(() => L.toast(`Terror zones ${e.target.checked ? 'on' : 'off'} for ${selected}.`))
      .catch(err => { e.target.checked = !e.target.checked; L.toast(err.message); });
  });

  // Install chip (Battle.net · 3.4.95032).
  function loadInstall() {
    if (!selected) return;
    fetch('/api/game-install?supervisor=' + encodeURIComponent(selected)).then(r => r.json()).then(g => {
      const plat = {battlenet: 'Battle.net', steam: 'Steam'}[g.platform] || 'Game';
      $('lil-hero-install').textContent = g.version ? `${plat} · ${g.version}` : plat;
    }).catch(() => {});
  }

  // ---------- readiness ----------
  function loadReadiness() {
    const el = $('lil-readiness');
    if (!el || !selected) { if (el) el.innerHTML = ''; return; }
    fetch('/api/build-readiness?supervisor=' + encodeURIComponent(selected)).then(r => r.json()).then(d => {
      const issues = d.issues || [];
      if (!issues.length) {
        el.innerHTML = '<span style="color:var(--lil-gf,#5c9)">✓ Ready to run</span>';
        return;
      }
      el.innerHTML = issues.map(i =>
        `<div style="color:${i.level === 'error' ? '#e06' : '#da3'}">${i.level === 'error' ? '✗' : '⚠'} ${esc(i.msg)}</div>`
      ).join('');
    }).catch(() => { el.innerHTML = ''; });
  }

  // ---------- build ----------
  function loadBuild() {
    if (!selected) return;
    fetch('/api/supervisors/build?supervisor=' + encodeURIComponent(selected)).then(r => r.json()).then(d => {
      const sel = $('lil-build-select');
      const groups = {};
      (d.choices || []).forEach(c => { (groups[c.group] = groups[c.group] || []).push(c); });
      sel.innerHTML = Object.keys(groups).map(g =>
        `<optgroup label="${esc(g)}">` +
        groups[g].map(c => `<option value="${esc(c.id)}">${esc(c.name)}</option>`).join('') +
        `</optgroup>`).join('');
      if (d.current) sel.value = d.current;
    }).catch(() => {});
  }
  $('lil-build-apply').addEventListener('click', () => {
    const sel = $('lil-build-select');
    const v = sel.value;
    if (!v || !selected) { L.toast('Select a character first.'); return; }
    const label = (sel.selectedOptions[0] && sel.selectedOptions[0].text) || v;
    L.post('/api/supervisors/build', {supervisor: selected, class: v}).then(res => {
      if (res.running) {
        if (confirm(`Build saved: ${label}.\n\n${selected} is running. A build change only takes effect on a fresh start — restart now? (this ends the current game)`)) {
          act('stop', [selected]);
          setTimeout(() => act('start', [selected]), 1800);
          L.toast(`Restarting ${selected} as ${label}…`);
        } else {
          L.toast(`Build saved. Stop and Start ${selected} to apply.`);
        }
      } else {
        L.toast(`Build saved: ${label}. Press Start to apply.`);
      }
    }).catch(e => L.toast(e.message));
  });

  // ---------- next route ----------
  function loadNextRuns() {
    if (!selected) return;
    fetch('/api/supervisors/next-runs?supervisor=' + encodeURIComponent(selected)).then(r => r.json()).then(d => {
      const sel = $('lil-next-runs');
      const configured = (d.configured || []).join(' + ') || 'none';
      sel.innerHTML = `<option value="__configured__">Saved setup (${esc(configured)})</option>` +
        (d.choices || []).map(c => `<option value="${esc(c.id)}">${esc(c.name)}</option>`).join('');
      if (d.pending && d.pending.length === 1) sel.value = d.pending[0];
    }).catch(() => {});
  }
  $('lil-next-apply').addEventListener('click', () => {
    const v = $('lil-next-runs').value;
    L.post('/api/supervisors/next-runs', {supervisor: selected, runs: v === '__configured__' ? [] : [v]})
      .then(() => L.toast(v === '__configured__' ? 'The next game uses the saved setup.' : `The next game runs: ${v}.`))
      .catch(e => L.toast(e.message));
  });

  // ---------- items ----------
  $('lil-item-tabs').addEventListener('click', e => {
    const b = e.target.closest('[data-tab]');
    if (!b) return;
    itemTab = b.dataset.tab;
    document.querySelectorAll('#lil-item-tabs [data-tab]').forEach(x => x.classList.toggle('is-active', x === b));
    loadItems();
  });
  const qClass = q => 'q-' + String(q || 'normal').toLowerCase().replace(/\s+/g, '');
  const itemCard = (it, sub) => `<div class="lil-item"><img src="/items/${esc(it.name || it.Name)}.webp" alt="" onerror="this.style.visibility='hidden'">
    <div style="min-width:0"><div class="lil-item-name ${qClass(it.quality)}">${esc(it.identifiedName || it.runewordName || it.name)}</div><div class="lil-item-slot">${esc(sub || '')}</div></div></div>`;
  function loadItems() {
    const body = $('lil-items-body');
    if (!selected) { body.innerHTML = '<div class="lil-empty">Select a character.</div>'; return; }
    if (itemTab === 'drop') { renderDrops(body); return; }
    fetch('/api/armory?character=' + encodeURIComponent(selected)).then(r => r.ok ? r.json() : null).then(a => {
      if (!a) { body.innerHTML = '<div class="lil-empty">No equipment snapshot yet. Items will appear after a character snapshot is saved.</div>'; return; }
      if (itemTab === 'stats') {
        const gold = (a.stashedGold || []).reduce((x, y) => x + y, 0);
        body.innerHTML = `<div class="lil-statline" style="padding:6px">
          <span class="lil-stat">Level <b>${a.level}</b></span><span class="lil-stat">Experience <b>${Number(a.experience || 0).toLocaleString()}</b></span>
          <span class="lil-stat gf">Gold <b>${Number(a.gold || 0).toLocaleString()}</b></span><span class="lil-stat gf">Stash gold <b>${gold.toLocaleString()}</b></span>
          <span class="lil-stat">Snapshot <b>${esc(new Date(a.dumpTime).toLocaleString())}</b></span></div>`;
        return;
      }
      if (window.LilithItems) {
        itemState[itemTab] = itemState[itemTab] || {};
        window.LilithItems.render(body, a, itemTab, itemState[itemTab]);
        return;
      }
    }).catch(() => { body.innerHTML = '<div class="lil-empty">No equipment snapshot yet.</div>'; });
  }
  function renderDrops(body) {
    const from = new Date(Date.now() - 86400000).toISOString();
    fetch('/api/item-history?from=' + encodeURIComponent(from)).then(r => r.json()).then(d => {
      const rows = (d.records || []).filter(r => r.supervisor === selected && r.events.some(e => ['kept', 'stashed'].includes(e.outcome))).slice(0, 60);
      body.innerHTML = rows.length ? `<div class="lil-item-grid">${rows.map(r => itemCard({name: r.name, quality: r.quality}, new Date(r.time).toLocaleTimeString())).join('')}</div>`
        : '<div class="lil-empty">No kept items in the last 24 hours.</div>';
    }).catch(() => { body.innerHTML = '<div class="lil-empty">Drop history unavailable.</div>'; });
  }

  // ---------- runs & statistics ----------
  const fmtDur = ms => {
    if (!ms && ms !== 0) return '—';
    const s = Math.round(ms / 1000), m = Math.floor(s / 60);
    return m ? `${m}m ${String(s % 60).padStart(2, '0')}s` : `${s}s`;
  };
  function loadHistory() {
    if (!selected) return;
    fetch('/api/history?limit=200&character=' + encodeURIComponent(selected)).then(r => r.json()).then(d => {
      historyData = d;
      const filter = $('lil-runs-filter'), cur = filter.value;
      filter.innerHTML = '<option value="">All routes</option>' + ((d.aggregates && d.aggregates.by_run) || []).map(a => `<option>${esc(a.run)}</option>`).join('');
      filter.value = cur;
      renderRuns();
    }).catch(() => { $('lil-runs-view').innerHTML = '<div class="lil-empty">Run history unavailable.</div>'; });
  }
  $('lil-runs-filter').addEventListener('change', renderRuns);
  document.querySelectorAll('[data-runs-view]').forEach(b => b.addEventListener('click', () => {
    runsView = b.dataset.runsView;
    document.querySelectorAll('[data-runs-view]').forEach(x => x.classList.toggle('is-active', x === b));
    renderRuns();
  }));
  function renderRuns() {
    const view = $('lil-runs-view');
    const route = $('lil-runs-filter').value;
    const recs = ((historyData && historyData.records) || []).filter(r => !route || r.run === route);
    const ok = recs.filter(r => r.result === 'ok').map(r => r.duration_ms);
    $('lil-sum-best').textContent = ok.length ? fmtDur(Math.min(...ok)) : '—';
    $('lil-sum-worst').textContent = ok.length ? fmtDur(Math.max(...ok)) : '—';
    $('lil-sum-avg').textContent = ok.length ? fmtDur(ok.reduce((a, b) => a + b, 0) / ok.length) : '—';
    $('lil-sum-total').textContent = recs.length;
    if (!recs.length) { view.innerHTML = '<div class="lil-empty">No completed runs yet for selected conditions.</div>'; return; }
    if (runsView === 'chart') { view.innerHTML = runsChart(recs.slice(0, 40).reverse()); return; }
    view.innerHTML = `<table class="lil-runs-table"><thead><tr><th>Started</th><th>Route</th><th>Result</th><th>Duration</th><th>Items</th><th>XP</th></tr></thead><tbody>${
      recs.slice(0, 50).map(r => {
        const xp = r.before && r.after ? r.after.experience - r.before.experience : 0;
        return `<tr><td>${esc(new Date(r.started_at).toLocaleString())}</td><td>${esc(r.run)}</td>
          <td><span class="lil-result ${esc(r.result.replace(/\s+/g, '-'))}" title="${esc(r.error || '')}">${esc(r.result)}</span></td>
          <td>${fmtDur(r.duration_ms)}</td><td>${r.item_count}</td><td>${xp > 0 ? '+' + xp.toLocaleString() : '—'}</td></tr>`;
      }).join('')}</tbody></table>`;
  }
  function runsChart(recs) {
    const max = Math.max(...recs.map(r => r.duration_ms), 1), w = 100 / recs.length;
    const color = r => r.result === 'ok' ? 'var(--lil-ok)' : (['chicken', 'stopped'].includes(r.result) ? 'var(--lil-warn)' : 'var(--lil-danger)');
    return `<svg class="lil-chart" viewBox="0 0 100 50" preserveAspectRatio="none">${recs.map((r, i) => {
      const h = 46 * r.duration_ms / max;
      return `<rect x="${i * w + w * 0.15}" y="${50 - h}" width="${w * 0.7}" height="${h}" fill="${color(r)}"><title>${esc(r.run)} · ${esc(r.result)} · ${fmtDur(r.duration_ms)}</title></rect>`;
    }).join('')}</svg>`;
  }
  // ---------- Runs / Logs views (hash routes) ----------
  const overviewEls = ['lil-overview', 'lil-infobar'].map($).concat([document.querySelector('.lil-bottom')]);
  let hPeriod = 'session', hOffset = 0;
  const H_LIMIT = 25;
  function view() {
    const page = location.hash.slice(1);
    const special = page === 'runs' || page === 'logs';
    overviewEls.forEach(el => el && el.classList.toggle('lil-hidden', special));
    $('lil-runs-page').classList.toggle('lil-hidden', page !== 'runs');
    $('lil-logs-page').classList.toggle('lil-hidden', page !== 'logs');
    if (page === 'runs') { if (!$('lil-h-character').value && selected) { ensureOption($('lil-h-character'), selected); $('lil-h-character').value = selected; } hOffset = 0; loadRunsPage(); }
    if (page === 'logs') { const cards = $('characters-container'); if (cards && cards.parentElement.id !== 'lil-logs-cards') $('lil-logs-cards').appendChild(cards); }
  }
  function ensureOption(sel, v) { if (![...sel.options].some(o => o.value === v)) sel.add(new Option(v, v)); }
  window.addEventListener('hashchange', view);
  document.querySelectorAll('[data-period]').forEach(b => b.addEventListener('click', () => {
    hPeriod = b.dataset.period; hOffset = 0;
    document.querySelectorAll('[data-period]').forEach(x => x.classList.toggle('is-active', x === b));
    loadRunsPage();
  }));
  ['lil-h-character', 'lil-h-route', 'lil-h-result', 'lil-h-from', 'lil-h-to'].forEach(id => $(id).addEventListener('change', () => { hOffset = 0; loadRunsPage(); }));
  $('lil-h-prev').addEventListener('click', () => { hOffset = Math.max(0, hOffset - H_LIMIT); loadRunsPage(); });
  $('lil-h-next').addEventListener('click', () => { hOffset += H_LIMIT; loadRunsPage(); });
  function loadRunsPage() {
    const q = new URLSearchParams({limit: H_LIMIT, offset: hOffset});
    const ch = $('lil-h-character').value, rt = $('lil-h-route').value, rs = $('lil-h-result').value;
    if (ch) q.set('character', ch);
    if (rt) q.set('run', rt);
    if (rs) q.set('result', rs);
    if ($('lil-h-from').value) q.set('from', $('lil-h-from').value);
    if ($('lil-h-to').value) q.set('to', $('lil-h-to').value + 'T23:59');
    fetch('/api/history?' + q).then(r => r.json()).then(d => {
      let recs = d.records || [];
      if (hPeriod === 'session' && d.sessions && d.sessions.length) {
        const sid = d.sessions[0].session_id;
        recs = recs.filter(r => r.session_id === sid);
      }
      ((data && data.supervisors) || []).forEach(n => ensureOption($('lil-h-character'), n));
      ((d.aggregates && d.aggregates.by_run) || []).forEach(a => ensureOption($('lil-h-route'), a.run));
      const a = d.aggregates || {};
      $('lil-h-summary').textContent = `${a.runs || 0} runs · ${a.successful || 0} ok · ${a.chickens || 0} chickens · ${a.deaths || 0} deaths · ${a.errors || 0} errors · ${a.items || 0} items`;
      $('lil-h-range').textContent = d.total ? `${hOffset + 1}–${Math.min(hOffset + H_LIMIT, d.total)} of ${d.total}` : '';
      $('lil-h-prev').disabled = hOffset === 0;
      $('lil-h-next').disabled = hOffset + H_LIMIT >= (d.total || 0);
      $('lil-h-content').innerHTML = recs.length ? `<table class="lil-runs-table"><thead><tr><th>Started</th><th>Character</th><th>Route</th><th>Result</th><th>Duration</th><th>Items</th><th>XP</th><th>Gold</th></tr></thead><tbody>${
        recs.map(r => {
          const xp = r.before && r.after ? r.after.experience - r.before.experience : 0;
          const gold = r.before && r.after ? r.after.gold - r.before.gold : 0;
          return `<tr><td>${esc(new Date(r.started_at).toLocaleString())}</td><td>${esc(r.character)}</td><td>${esc(r.run)}</td>
            <td><span class="lil-result ${esc(r.result.replace(/\s+/g, '-'))}" title="${esc(r.error || '')}">${esc(r.result)}</span></td>
            <td>${fmtDur(r.duration_ms)}</td><td>${r.item_count}</td><td>${xp > 0 ? '+' + xp.toLocaleString() : '—'}</td><td>${gold ? (gold > 0 ? '+' : '') + gold.toLocaleString() : '—'}</td></tr>`;
        }).join('')}</tbody></table>` : `<div class="lil-empty">${hPeriod === 'session' ? 'No run data yet' : 'History has not loaded yet'}</div>`;
    }).catch(() => { $('lil-h-content').innerHTML = '<div class="lil-empty">History unavailable</div>'; });
  }
  view();

  // ---------- game windows ----------
  // Each window shows the character inside it: Add creates its profile,
  // Start bot attaches the matching profile, a running bot shows Running.
  function loadWindows() {
    fetch('/api/game-windows').then(r => r.json()).then(list => {
      const wins = Array.isArray(list) ? list : [];
      $('lil-window-count').textContent = wins.length;
      $('lil-windows-menu').innerHTML = wins.length ? wins.map(w => {
        const who = w.character ? `${esc(w.character)}${w.level ? ` <small>· ${esc(cap(w.class || ''))} ${w.level}</small>` : ''}` : '<i>Character not loaded</i>';
        const act = w.running ? `<span class="lil-chip pk-covered">Running · ${esc(w.supervisor)}</span>`
          : w.supervisor ? `<button type="button" class="lil-btn lil-btn--primary" data-gw-start="${w.pid}" data-sup="${esc(w.supervisor)}">Start bot</button>`
          : w.character ? `<button type="button" class="lil-btn" data-gw-add="${w.pid}">Add</button>` : '';
        return `<div class="lil-gw-row"><i class="bi bi-window"></i><div><b>${who}</b><small>${esc(w.title || 'Diablo II: Resurrected')} · PID ${w.pid}</small></div>${act}</div>`;
      }).join('') : '<div class="lil-empty">No running game windows.</div>';
    }).catch(() => {});
  }
  $('lil-windows-menu').addEventListener('click', async e => {
    const add = e.target.closest('[data-gw-add]'), start = e.target.closest('[data-gw-start]');
    if (!add && !start) return;
    e.stopPropagation();
    try {
      if (add) {
        add.disabled = true;
        const res = await L.post('/api/game-windows/add', {pid: Number(add.dataset.gwAdd)});
        selected = res.supervisor; store.set('lilith.selected', selected);
        L.toast(res.created ? `Profile ${res.supervisor} created. Check its settings, then select Start bot.` : `${res.supervisor} already has a profile.`, 7000);
        load(); loadWindows();
        if (res.created) location.href = '/supervisorSettings?supervisor=' + encodeURIComponent(res.supervisor);
        return;
      }
      const sup = start.dataset.sup;
      const r = await fetch(`/attach-process?characterName=${encodeURIComponent(sup)}&pid=${start.dataset.gwStart}`, {method: 'POST'});
      L.toast(r.ok ? `Starting ${sup} in its game window.` : `${sup}: ${(await r.text()).trim() || 'attach failed'}`);
      selected = sup; store.set('lilith.selected', sup);
      setTimeout(() => { load(); loadWindows(); }, 800);
    } catch (err) { L.toast(err.message, 7000); if (add) add.disabled = false; }
  });

  // ---------- preview ----------
  // States: off (toggle unchecked), active (live JPEG), minimized (restore
  // button), none (no game window for the character).
  const previewInput = $('lil-preview-toggle');
  previewInput.checked = store.get('lilith.preview', false);
  function previewState(state) {
    $('lil-preview').classList.toggle('lil-hidden', !selected);
    const labels = {active: 'Live', minimized: 'Minimized', off: 'Off', none: 'Offline'};
    $('lil-preview-state').textContent = labels[state];
    $('lil-preview-state').dataset.state = state;
    $('lil-preview-img').classList.toggle('lil-hidden', state !== 'active');
    $('lil-preview-min').classList.toggle('lil-hidden', state !== 'minimized');
    $('lil-preview-off').classList.toggle('lil-hidden', state !== 'off');
    $('lil-preview-none').classList.toggle('lil-hidden', state !== 'none');
  }
  let previewBusy = false;
  function tickPreview() {
    if (!selected) { previewState('none'); return; }
    if (!previewInput.checked) { previewState('off'); return; }
    if (previewBusy || document.hidden) return;
    previewBusy = true;
    fetch(`/api/window/preview?supervisor=${encodeURIComponent(selected)}&_t=${Date.now()}`, {cache: 'no-store'})
      .then(async r => {
        const state = r.headers.get('X-Preview-State');
        if (r.status === 204 || state === 'minimized') { previewState('minimized'); return; }
        if (!r.ok) { previewState('none'); return; }
        const img = $('lil-preview-img'), old = img.src;
        img.src = URL.createObjectURL(await r.blob());
        if (old.startsWith('blob:')) URL.revokeObjectURL(old);
        previewState('active');
      }).catch(() => previewState('none')).finally(() => { previewBusy = false; });
  }
  function setPreview(on) { previewInput.checked = on; store.set('lilith.preview', on); tickPreview(); }
  previewInput.addEventListener('change', () => setPreview(previewInput.checked));
  $('lil-preview-enable').addEventListener('click', () => setPreview(true));
  $('lil-preview-close').addEventListener('click', () => setPreview(false));
  $('lil-preview-restore').addEventListener('click', () =>
    L.post('/api/window/restore?supervisor=' + encodeURIComponent(selected)).then(tickPreview).catch(e => L.toast(e.message)));
  $('lil-preview-expand').addEventListener('click', () => {
    const p = $('lil-preview'), on = !p.classList.contains('is-expanded');
    p.classList.toggle('is-expanded', on);
    $('lil-preview-expand').textContent = on ? 'Collapse ↙' : 'Expand ↗';
  });
  $('lil-preview-img').addEventListener('click', () =>
    L.post('/api/window/restore?supervisor=' + encodeURIComponent(selected)).catch(() => {}));
  setInterval(tickPreview, 1000);

  // ---------- launch region + character actions ----------
  function renderRegion() {
    const r = data && data.LaunchRegions ? (data.LaunchRegions[selected] || '') : '';
    if (document.activeElement !== $('lil-region')) $('lil-region').value = r;
    $('lil-more-settings').href = '/supervisorSettings?supervisor=' + encodeURIComponent(selected);
  }
  $('lil-region').addEventListener('change', e => {
    const region = e.target.value;
    if (!region) return;
    L.post('/api/launch-region', {character: selected, region})
      .then(() => { if (data && data.LaunchRegions) data.LaunchRegions[selected] = region; L.toast(`${selected}: launch region ${e.target.selectedOptions[0].text}.`); })
      .catch(err => { L.toast(err.message === 'region_in_launcher' ? 'Stop the character before changing its region.' : err.message); renderRegion(); });
  });
  $('lil-more').addEventListener('click', async e => {
    const b = e.target.closest('[data-act]');
    if (!b) return;
    $('lil-more').open = false;
    const n = selected;
    if (!n) { L.toast('Select a character first.'); return; }
    try {
      switch (b.dataset.act) {
        case 'focus': await L.post('/api/window/restore?supervisor=' + encodeURIComponent(n)); break;
        case 'join': {
          const game = prompt(`Game name for ${n} to join:`); if (!game) return;
          const password = prompt('Password (leave empty for none):') || '';
          await L.post('/api/companion-join', {supervisor: n, gameName: game, password});
          L.toast(`${n} will join ${game}.`); break;
        }
        case 'rename': {
          const newName = (prompt(`New name for ${n}:`, n) || '').trim(); if (!newName || newName === n) return;
          await L.post('/api/supervisors/rename', {supervisor: n, newName});
          selected = newName; store.set('lilith.selected', newName); L.toast(`Renamed to ${newName}.`); break;
        }
        case 'copy': await L.post('/api/supervisors/copy', {supervisor: n}); L.toast(`${n} duplicated.`); break;
        case 'reset-muling': await fetch('/reset-muling?characterName=' + encodeURIComponent(n), {method: 'POST'}); L.toast(`Muling progress reset for ${n}.`); break;
        case 'hide': await L.post('/api/supervisors/hide', {supervisor: n}); L.toast(`${n} hidden. Show it again from Supervisors.`); break;
        case 'delete':
          if (!confirm(`Delete ${n} and its settings folder? This cannot be undone.`)) return;
          await L.post('/api/supervisors/delete', {supervisor: n}); selected = ''; L.toast(`${n} deleted.`); break;
      }
      load();
    } catch (err) { L.toast(`${n}: ${err.message}`); }
  });
  document.addEventListener('click', e => { if (!e.target.closest('#lil-more')) $('lil-more').open = false; });

  // ---------- LoD files + installation wizard ----------
  const wizard = $('lil-wizard');
  function checkLod(quiet) {
    return fetch('/api/d2lod/status').then(r => r.json()).then(s => {
      $('lil-lod-folder').textContent = s.folder;
      $('lil-lod-status').textContent = s.found ? 'Files found — the map is exact' : 'd2data.mpq was not found in that folder';
      $('lil-lod-warning').classList.toggle('lil-hidden', s.found);
      return s;
    }).catch(() => { if (!quiet) $('lil-lod-status').textContent = 'Check failed'; });
  }
  $('lil-lod-check').addEventListener('click', () => checkLod(false));
  wizard.addEventListener('click', e => { if (e.target.closest('[data-close]')) { store.set('lilith.wizardDone', true); wizard.close(); } });
  $('lil-lod-detect').addEventListener('click', () => {
    $('lil-lod-status').textContent = 'Checking files…';
    fetch('/api/d2lod/detect', {method: 'POST'}).then(r => r.json()).then(d => {
      if (d.found) { $('lil-lod-folder').textContent = d.folder; checkLod(false); }
      else $('lil-lod-status').textContent = 'No Diablo II 1.13c install found — choose its folder in Settings → Advanced.';
    }).catch(() => { $('lil-lod-status').textContent = 'Could not check files. Please try again.'; });
  });

  // Step-by-step guides: intro page, then the AI or the manual path.
  let wzPath = '', wzStep = 0;
  const wzSteps = () => wzPath ? [...wizard.querySelectorAll(`[data-wz-path-steps="${wzPath}"] [data-wz-step]`)] : [];
  function wzRender() {
    wizard.querySelector('[data-wz-page="intro"]').classList.toggle('lil-hidden', !!wzPath);
    wizard.querySelectorAll('[data-wz-path-steps]').forEach(p => p.classList.toggle('lil-hidden', p.dataset.wzPathSteps !== wzPath));
    const steps = wzSteps();
    steps.forEach((s, i) => s.classList.toggle('lil-hidden', i !== wzStep));
    $('lil-wz-back').classList.toggle('lil-hidden', !wzPath);
    $('lil-wz-next').classList.toggle('lil-hidden', !wzPath);
    $('lil-wz-skip').classList.toggle('lil-hidden', !!wzPath);
    $('lil-wz-next').textContent = wzStep === steps.length - 1 ? 'Done' : 'Next';
    $('lil-wz-note').textContent = wzPath ? `Step ${wzStep + 1} of ${steps.length}` : 'You can reopen it from Tools → Installation Wizard.';
  }
  wizard.querySelectorAll('[data-wz-path]').forEach(b => b.addEventListener('click', () => { wzPath = b.dataset.wzPath; wzStep = 0; wzRender(); }));
  $('lil-wz-back').addEventListener('click', () => { if (wzStep > 0) wzStep--; else wzPath = ''; wzRender(); });
  $('lil-wz-next').addEventListener('click', () => {
    if (wzStep < wzSteps().length - 1) { wzStep++; wzRender(); return; }
    store.set('lilith.wizardDone', true); wizard.close(); wzPath = ''; wzStep = 0; wzRender();
  });
  wizard.querySelectorAll('[data-wz-open]').forEach(b => b.addEventListener('click', () => {
    wizard.close();
    if (b.dataset.wzOpen === 'ai') document.querySelector('#lil-ai a[href="/config#ai"]')?.click();
    else { const m = document.querySelector('.lil-game-windows'); if (m) { m.open = true; m.scrollIntoView({block: 'nearest'}); } }
  }));
  wzRender();
  checkLod(true);
  if (location.hash === '#setup-wizard' || !store.get('lilith.wizardDone', false)) {
    history.replaceState(null, '', location.pathname);
    wizard.showModal();
  }
  window.addEventListener('hashchange', () => {
    if (location.hash === '#setup-wizard') { history.replaceState(null, '', location.pathname); wizard.showModal(); }
  });

  // ---------- preflight (game settings + windows) ----------
  async function applyRecommended() {
    if (!confirm('Write the recommended settings to Settings.json?\nWindowed 1280x720, 30 FPS, no VSync and sound off. D2R must be closed; a backup is kept alongside.')) return;
    try {
      const r = await L.post('/api/preflight/apply-recommended');
      L.toast('Done. Backup: ' + ((r && r.backup) || 'none (new file)'), 8000);
      loadPreflight();
    } catch (e) { L.toast('Not applied: ' + e.message, 8000); }
  }
  $('lil-apply-recommended').addEventListener('click', applyRecommended);

  function renderPreflight(issues) {
    const box = $('lil-preflight');
    if (!issues.length) { box.classList.add('lil-hidden'); return; }
    const warn = issues.some(i => i.level === 'warn');
    const focus = issues.find(i => i.action === 'focus');
    const btns = [];
    if (issues.some(i => i.action === 'resize')) btns.push('<button type="button" class="lil-btn" data-pf="resize">Set 1280x720</button>');
    if (focus) btns.push(`<button type="button" class="lil-btn" data-pf="focus" data-pid="${focus.pid}" title="Restore the collapsed game window (${esc(focus.character || 'PID ' + focus.pid)}) and focus it.">Focus window</button>`);
    else if (issues.some(i => i.action === 'settings')) btns.push('<button type="button" class="lil-btn" data-pf="recommended" title="Window 1280x720, 30 fps, no VSync or audio. Only with D2R closed, backup saved.">Recommended settings</button>');
    box.className = 'lil-preflight ' + (warn ? 'is-warn' : 'is-info');
    box.innerHTML = `<div class="lil-preflight-head"><i class="bi ${warn ? 'bi-exclamation-triangle' : 'bi-info-circle'}"></i><b>Game Settings</b><span class="lil-wz-nav">${btns.join('')}</span></div>` +
      issues.map(i => `<div class="lil-preflight-row is-${i.level}"><span>${esc(i.titleEn || i.title)}</span><small>${i.action === 'inventory-lock'
        ? `<a href="/supervisorSettings?supervisor=${encodeURIComponent(selected)}#items">Character settings → Inventory</a>` : esc(i.fixEn || i.fix)}</small></div>`).join('');
  }
  function loadPreflight() {
    fetch('/api/preflight' + (selected ? '?characterName=' + encodeURIComponent(selected) : ''))
      .then(r => r.json()).then(list => renderPreflight(Array.isArray(list) ? list : [])).catch(() => {});
  }
  $('lil-preflight').addEventListener('click', async e => {
    const b = e.target.closest('[data-pf]');
    if (!b) return;
    if (b.dataset.pf === 'recommended') { applyRecommended(); return; }
    b.disabled = true;
    try {
      if (b.dataset.pf === 'focus') {
        await L.post('/api/clients/focus?pid=' + b.dataset.pid);
        L.toast('Window restored and brought to foreground');
      } else {
        const r = await L.post('/api/preflight/resize-windows');
        const lines = (r.clients || []).map(c => `${c.character ? `${c.character} (PID ${c.pid})` : 'PID ' + c.pid}: ${c.before} → ${c.after}${c.error ? ' — ' + c.error : ''}`);
        if (!lines.length) lines.push('No running game windows found.');
        lines.push(r.settingsErrors && r.settingsErrors.length ? 'Settings error: ' + r.settingsErrors.join('; ') : 'Existing game settings updated.');
        L.toast(lines.join(' · '), 9000);
      }
    } catch (err) { L.toast(err.message, 7000); }
    finally { b.disabled = false; setTimeout(loadPreflight, 600); }
  });
  setInterval(loadPreflight, 60000);

  // ---------- assistant ----------
  if (window.LilithAI) window.LilithAI.mount({getSelected: () => selected, getNames: () => (data && data.supervisors) || []});

  // ---------- boot ----------
  load();
  loadWindows();
  setInterval(loadWindows, 10000);
  document.querySelector('.lil-game-windows')?.addEventListener('toggle', e => { if (e.target.open) loadWindows(); });
  setInterval(load, 5000);
  setTimeout(() => { if (selected) select(selected); }, 300);
})();
