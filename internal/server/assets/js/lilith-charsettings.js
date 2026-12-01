// Lilith character settings layout: the long upstream form regrouped into five
// task groups (Character, Routes, Survival & Health, Inventory & Crafting,
// Game & Launch) with a sidebar, titled cards and a save header. Inputs stay in
// the same form, so saving posts exactly the same fields.
(() => {
  'use strict';
  if (document.body.dataset.page !== 'character-settings') return;
  const form = document.querySelector('form.compact-form');
  if (!form) return;
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
  const params = new URLSearchParams(location.search);
  const supervisor = params.get('supervisor') || '';

  const GROUPS = [
    {id: 'character', title: 'Character', icon: 'bi-person-badge', ids: ['general-settings', 'class-specific-settings']},
    {id: 'routes', title: 'Routes', icon: 'bi-play-circle', ids: ['run-settings']},
    {id: 'survival', title: 'Survival & Health', icon: 'bi-shield', ids: ['health-settings', 'chicken-curses-auras', 'merc-settings', 'back-to-town-settings']},
    {id: 'items', title: 'Inventory & Crafting', icon: 'bi-box', ids: ['inventory-settings', 'gambling-settings', 'muling-settings', 'mule-settings', 'farmer-mule-settings', 'mule-character-settings', 'runeword-settings', 'cube-recipes']},
    {id: 'launch', title: 'Game & Launch', icon: 'bi-display', ids: ['client-settings', 'battle-net-settings', 'game-settings', 'companion-settings', 'scheduler-section', 'scheduler-settings']},
  ];
  const TITLES = {
    'general-settings': 'Character & Build', 'class-specific-settings': 'Class Features', 'client-settings': 'Game Client',
    'battle-net-settings': 'Battle.net', 'scheduler-section': 'Scheduler', 'health-settings': 'Potions & Health',
    'chicken-curses-auras': 'Curses & Auras', 'merc-settings': 'Mercenary', 'inventory-settings': 'Locked Slots',
    'game-settings': 'Game Creation', 'companion-settings': 'Companion Settings', 'run-settings': 'Routes',
    'gambling-settings': 'Gambling', 'muling-settings': 'Muling', 'runeword-settings': 'Runewords',
    'cube-recipes': 'Cube Recipes', 'back-to-town-settings': 'Back to Town',
  };

  // Top-level children of the form; each <h3 id> starts a section.
  const saveBar = form.querySelector('fieldset.sticky-bottom');
  const top = [...form.childNodes].filter(n => n !== saveBar);
  const headOf = n => n.nodeType === 1 ? (n.matches('h3[id]') ? n : n.querySelector(':scope h3[id]')) : null;
  const sections = [{id: 'general-settings', nodes: []}];
  for (const n of top) {
    const h = headOf(n);
    if (h && h.id !== 'general-settings') sections.push({id: h.id, nodes: []});
    sections[sections.length - 1].nodes.push(n);
  }
  // The class-specific block lives inside the first section: give it its own card.
  const classBlock = form.querySelector('#class-specific-settings');

  const card = (id, nodes) => {
    const el = document.createElement('section');
    el.className = 'lil-panel lil-card lil-cs-card';
    el.dataset.section = id;
    el.innerHTML = `<div class="lil-panel-head"><h3>${esc(TITLES[id] || id)}</h3></div>`;
    nodes.forEach(n => el.appendChild(n));
    el.querySelectorAll(':scope h3[id]').forEach(h => { h.dataset.anchor = h.id; h.classList.add('lil-hidden'); });
    return el;
  };
  const groupOf = id => GROUPS.find(g => g.ids.includes(id)) || GROUPS[0];

  const layout = document.createElement('div');
  layout.className = 'lil-settings';
  layout.innerHTML = `
    <aside class="lil-panel lil-settings-nav">
      <a href="/"><i class="bi bi-arrow-left"></i>Overview</a>
      <h4>General</h4>
      <a href="/config"><i class="bi bi-gear"></i>General Settings</a>
      <h4>Characters</h4>
      <div id="lil-cs-chars"></div>
      <a href="/supervisorSettings"><i class="bi bi-plus-lg"></i>New Character</a>
    </aside>
    <div>
      <div class="lil-settings-head">
        <h1><span id="lil-cs-name">${esc(supervisor || 'New character')}</span> <span class="lil-cs-group" id="lil-cs-group"></span></h1>
        <span class="lil-hero-sub" id="lil-cs-state">All changes saved</span>
        <input type="search" class="lil-search" id="lil-cs-search" placeholder="Search setting…">
        <a class="lil-btn" href="/">Cancel</a>
        <button type="button" class="lil-btn lil-btn--primary" id="lil-cs-save">Save Settings</button>
        <button type="button" class="lil-btn" id="lil-cs-apply"><i class="bi bi-people"></i>Apply to other characters</button>
      </div>
      <div id="lil-cs-body"></div>
    </div>`;
  const body = layout.querySelector('#lil-cs-body');
  const cards = [];
  sections.forEach(sec => {
    const c = card(sec.id, sec.nodes);
    c.dataset.group = groupOf(sec.id).id;
    cards.push(c);
    body.appendChild(c);
  });
  if (classBlock) {
    const c = card('class-specific-settings', [classBlock]);
    c.dataset.group = 'character';
    cards[0].after(c);
    cards.push(c);
  }
  if (saveBar) { saveBar.classList.add('lil-hidden'); layout.appendChild(saveBar); }
  form.appendChild(layout);
  document.querySelector('h3#general-settings')?.classList.add('lil-hidden');

  // Character list with the five groups under the open character.
  function renderNav(names) {
    const host = document.getElementById('lil-cs-chars');
    host.innerHTML = names.map(n => {
      const open = n === supervisor;
      return `<a href="/supervisorSettings?supervisor=${encodeURIComponent(n)}"${open ? ' class="is-open"' : ''}><i class="bi bi-people"></i>${esc(n)}</a>` +
        (open ? `<div class="lil-cs-groups">${GROUPS.map(g => `<a href="#${g.id}" data-group="${g.id}"><i class="bi ${g.icon}"></i>${g.title}</a>`).join('')}</div>` : '');
    }).join('');
    if (!supervisor) host.insertAdjacentHTML('beforeend', `<div class="lil-cs-groups">${GROUPS.map(g => `<a href="#${g.id}" data-group="${g.id}"><i class="bi ${g.icon}"></i>${g.title}</a>`).join('')}</div>`);
    show();
  }
  function show() {
    const id = (location.hash.slice(1) === 'run-settings' ? 'routes' : location.hash.slice(1)) || 'character';
    const g = GROUPS.find(x => x.id === id) || GROUPS[0];
    cards.forEach(c => c.classList.toggle('lil-hidden', c.dataset.group !== g.id && !searching));
    document.querySelectorAll('.lil-cs-groups a').forEach(a => {
      if (a.dataset.group === g.id) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
    });
    document.getElementById('lil-cs-group').textContent = g.title;
  }
  window.addEventListener('hashchange', show);
  fetch('/initial-data?skipAutoStartPrompt=true').then(r => r.json()).then(d => renderNav(d.supervisors || [])).catch(() => renderNav([]));

  // Search across all groups.
  let searching = false;
  document.getElementById('lil-cs-search').addEventListener('input', e => {
    const q = e.target.value.trim().toLowerCase();
    searching = q.length > 0;
    cards.forEach(c => {
      const labels = [...c.querySelectorAll('label')];
      let any = !q || (TITLES[c.dataset.section] || '').toLowerCase().includes(q);
      labels.forEach(l => { const hit = !q || l.textContent.toLowerCase().includes(q); l.style.display = hit ? '' : 'none'; any = any || hit; });
      c.classList.toggle('lil-hidden', searching ? !any : c.dataset.group !== ((location.hash.slice(1)) || 'character'));
    });
    if (!searching) show();
  });

  document.getElementById('lil-cs-save').addEventListener('click', () => form.requestSubmit());
  document.getElementById('lil-cs-apply').addEventListener('click', () => document.getElementById('bulkApplyOpenBtn')?.click());
  form.addEventListener('input', () => { document.getElementById('lil-cs-state').textContent = '● Unsaved changes'; });
})();
