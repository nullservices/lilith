// Lilith settings layout: regroups the global settings form into a sidebar,
// a search/save header and a grid of cards. Inputs stay inside the same form,
// so saving posts exactly the same fields.
(() => {
  'use strict';
  if (document.body.dataset.page !== 'settings') return;
  const form = document.querySelector('.notification form, main form');
  if (!form) return;
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));

  const icons = {
    'Game & Files': 'bi-display', 'Interface': 'bi-globe2', 'Diagnostics': 'bi-journal-text', 'Discord': 'bi-bell',
    'Telegram': 'bi-bell', 'ngrok Tunnel': 'bi-link-45deg', 'Ping Monitor': 'bi-reception-4', 'Auto Start': 'bi-play-fill',
  };
  const rename = t => ({'debug': 'Diagnostics', 'discord integration': 'Discord', 'telegram integration': 'Telegram',
    'ngrok tunnel': 'ngrok Tunnel', 'ping monitor': 'Ping Monitor', 'auto start': 'Auto Start'}[t.trim().toLowerCase()] || t.trim());

  // Split the form into sections at each <h4>.
  // Upstream nests every section inside one wrapper fieldset: flatten any
  // container that holds <h4> headings so each heading starts a card.
  const flatten = list => list.flatMap(n => (n.nodeType === 1 && n.querySelector && n.querySelector(':scope > h4')) ? flatten([...n.childNodes]) : [n]);
  const nodes = flatten([...form.childNodes]);
  const submitSet = nodes.find(n => n.nodeType === 1 && n.querySelector && n.querySelector('input[type="submit"]'));
  const sections = [{title: 'Game & Files', nodes: []}];
  for (const n of nodes) {
    if (n === submitSet) continue;
    if (n.nodeType === 1 && n.tagName === 'H4') { sections.push({title: rename(n.textContent), nodes: []}); n.remove(); continue; }
    sections[sections.length - 1].nodes.push(n);
  }

  const card = sec => {
    const el = document.createElement('section');
    el.className = 'lil-panel lil-card';
    el.dataset.title = sec.title.toLowerCase();
    el.innerHTML = `<div class="lil-panel-head"><h3><i class="bi ${icons[sec.title] || 'bi-sliders'}"></i>${esc(sec.title)}</h3></div>`;
    sec.nodes.forEach(n => el.appendChild(n));
    return el;
  };
  const interfaceCard = card({title: 'Interface', nodes: []});
  interfaceCard.insertAdjacentHTML('beforeend', '<label class="lil-row">Language <select disabled><option>English</option></select></label>');

  const layout = document.createElement('div');
  layout.className = 'lil-settings';
  layout.innerHTML = `
    <aside class="lil-panel lil-settings-nav">
      <a href="/"><i class="bi bi-arrow-left"></i>Overview</a>
      <h4>General</h4>
      <a href="/config" aria-current="page"><i class="bi bi-gear"></i>General Settings</a>
      <h4>Characters</h4>
      <div id="lil-settings-chars"></div>
      <a href="/supervisorSettings"><i class="bi bi-plus-lg"></i>New Character</a>
    </aside>
    <div>
      <div class="lil-settings-head">
        <h1>Settings</h1><span class="lil-hero-sub" id="lil-settings-state">No changes</span>
        <input type="search" class="lil-search" id="lil-settings-search" placeholder="Search setting…">
        <a class="lil-btn" href="/">Cancel</a>
        <button type="button" class="lil-btn lil-btn--primary" id="lil-settings-save">Save Settings</button>
      </div>
      <div class="lil-cards" id="lil-cards"></div>
    </div>`;
  const cards = layout.querySelector('#lil-cards');
  cards.appendChild(interfaceCard);
  sections.forEach(sec => { if (sec.nodes.some(n => n.nodeType === 1)) cards.appendChild(card(sec)); });
  if (submitSet) { submitSet.style.display = 'none'; layout.appendChild(submitSet); }
  // Drop the now-empty wrappers the sections were moved out of.
  [...form.children].forEach(el => { if (el !== layout && el !== submitSet && !el.querySelector('input,select,textarea,button')) el.remove(); });
  form.appendChild(layout);
  document.querySelector('.notification > h2')?.remove();

  layout.querySelector('#lil-settings-save').addEventListener('click', () => form.requestSubmit());
  form.addEventListener('input', () => { document.getElementById('lil-settings-state').textContent = 'Unsaved changes'; });
  layout.querySelector('#lil-settings-search').addEventListener('input', e => {
    const q = e.target.value.trim().toLowerCase();
    cards.querySelectorAll('.lil-card').forEach(c => {
      const labels = [...c.querySelectorAll('label')];
      let any = !q || c.dataset.title.includes(q);
      labels.forEach(l => {
        const hit = !q || l.textContent.toLowerCase().includes(q) || c.dataset.title.includes(q);
        l.style.display = hit ? '' : 'none';
        any = any || hit;
      });
      c.style.display = any ? '' : 'none';
    });
  });

  fetch('/initial-data?skipAutoStartPrompt=true').then(r => r.json()).then(d => {
    document.getElementById('lil-settings-chars').innerHTML = (d.supervisors || []).map(n =>
      `<a href="/supervisorSettings?supervisor=${encodeURIComponent(n)}"><i class="bi bi-people"></i>${esc(n)}</a>`).join('');
  }).catch(() => {});
})();
