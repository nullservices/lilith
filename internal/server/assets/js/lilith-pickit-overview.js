// Pickit "What gets picked up": per-character coverage of valuables, rules by
// category in plain words, and a "Will the bot pick up…" checker.
(() => {
  'use strict';
  const $ = id => document.getElementById(id);
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
  const host = $('lil-pk-overview');
  if (!host) return;
  const KEEP = {always: 'Rule matches', after_identify: 'Conditions match after identification', max_quantity: 'Quantity limit allows it', none: 'Not picked up'};
  const ORIGIN = {mine: 'Mine', assistant: 'Assistant', preset: 'Preset'};
  let data = null, filter = 'all', search = '', character = new URLSearchParams(location.search).get('character') || '';

  // Tabs.
  document.querySelectorAll('[data-pk-tab]').forEach(b => b.addEventListener('click', () => {
    document.querySelectorAll('[data-pk-tab]').forEach(x => x.classList.toggle('is-active', x === b));
    ['quick', 'overview', 'builder'].forEach(t => { const el = $('lil-pk-' + t); if (el) el.classList.toggle('lil-hidden', b.dataset.pkTab !== t); });
    if (b.dataset.pkTab === 'overview') load(); // reflect rules saved in Quick setup
  }));

  // Character picker.
  const sel = $('lil-pk-character');
  fetch('/initial-data?skipAutoStartPrompt=true').then(r => r.json()).then(d => {
    (d.supervisors || []).forEach(n => sel.add(new Option(n, n)));
    if (character) sel.value = character;
    load();
  }).catch(load);
  sel.addEventListener('change', () => { character = sel.value; load(); });

  function load() {
    if (!character) { host.innerHTML = '<p class="lil-hero-sub">Choose a character to see its rules.</p>'; return; }
    host.innerHTML = '<p class="lil-hero-sub">Loading…</p>';
    fetch('/api/pickit/overview?character=' + encodeURIComponent(character)).then(r => r.json()).then(d => {
      if (d.error) throw new Error(d.error);
      data = d; render();
    }).catch(e => { host.innerHTML = `<p class="lil-hero-sub">Error: ${esc(e.message)} <button type="button" class="lil-btn" id="lil-pk-retry">Retry</button></p>`; $('lil-pk-retry').onclick = load; });
  }

  function render() {
    const items = data.checklist.items;
    const covered = items.filter(i => i.covered && i.keep === 'keep');
    const conditional = items.filter(i => i.covered && i.keep !== 'keep');
    const uncovered = items.filter(i => !i.covered);
    const card = i => `<div class="lil-pk-card is-${i.covered ? (i.keep === 'keep' ? 'covered' : 'conditional') : 'uncovered'}"><strong>${esc(i.label)}</strong>
      <span>${i.covered ? (i.keep === 'keep' ? 'Will pick up and keep' : 'Kept if conditions match') : 'Will not pick up'}</span>
      ${i.file ? `<small>${esc(i.file)}, line ${i.line}</small>` : ''}</div>`;
    let html = `<section class="lil-panel">
      <div class="lil-panel-head"><h2>Valuables covered: ${data.checklist.covered} of ${data.checklist.total}</h2>
        <span class="lil-hero-sub" title="Coverage uses sample items; named unique and set items are checked as unidentified bases.">ⓘ Does not account for inventory or quests.</span></div>
      <div class="lil-dh-counters"><span class="lil-chip pk-uncovered">Not picked up: ${uncovered.length}</span><span class="lil-chip pk-conditional">Conditional: ${conditional.length}</span><span class="lil-chip pk-covered">Picked up: ${covered.length}</span></div>
      <div class="lil-pk-cards">${[...uncovered, ...conditional, ...covered].map(card).join('')}</div>
    </section>
    <section class="lil-panel">
      <div class="lil-panel-head"><h2>Will the bot pick up…</h2></div>
      <div class="lil-toolbar">
        <label><span>Item</span><input type="text" id="lil-pk-base" placeholder="e.g. BerRune, Shako, Monarch"></label>
        <label><span>Quality</span><select id="lil-pk-quality"><option value="normal">Normal</option><option value="lowquality">Low quality</option><option value="superior">Superior</option><option value="magic">Magic</option><option value="rare">Rare</option><option value="set">Set</option><option value="unique">Unique</option><option value="crafted">Crafted</option></select></label>
        <label><span>Ethereal</span><select id="lil-pk-eth"><option value="">not</option><option value="1">ethereal</option></select></label>
        <label><span>&nbsp;</span><button type="button" class="lil-btn lil-btn--primary" id="lil-pk-check">Check</button></label>
      </div>
      <div id="lil-pk-result" style="margin-top:10px"></div>
    </section>
    <section class="lil-panel">
      <div class="lil-panel-head"><h2>All rules <span class="count">(${data.ruleCount})</span></h2>
        <div class="lil-panel-tools"><input type="search" id="lil-pk-search" placeholder="Search rule text" value="${esc(search)}" style="height:32px;margin:0;width:220px">
        ${['all', 'mine', 'assistant', 'preset'].map(o => `<button type="button" class="lil-btn${filter === o ? ' is-active' : ''}" data-origin="${o}">${o === 'all' ? 'All' : ORIGIN[o]}</button>`).join('')}</div></div>`;
    const q = search.trim().toLowerCase();
    const matches = r => (filter === 'all' || r.origin === filter) && (!q || (r.raw + ' ' + r.explain + ' ' + r.file).toLowerCase().includes(q));
    data.categories.forEach(c => {
      const rules = c.rules.filter(matches);
      if ((filter !== 'all' || q) && !rules.length) return;
      if (c.id === 'gold_consumables' && !rules.length) {
        html += `<div class="lil-pk-cat"><strong>Gold and consumables</strong> <a href="/supervisorSettings?supervisor=${encodeURIComponent(character)}#items">Set by character settings, not rules</a></div>`;
        return;
      }
      html += `<details class="lil-pk-cat"${q ? ' open' : ''}><summary><strong>${esc(c.label)}</strong>
        <span class="lil-pk-badge is-${c.state}">${esc(c.summary)}</span><span class="lil-hero-sub">Rules: ${c.rules.length}</span></summary>
        ${rules.length ? `<table class="lil-runs-table"><thead><tr><th>What</th><th>Kept if</th><th>Origin</th><th>Line</th></tr></thead><tbody>${rules.map(r => `<tr>
          <td>${esc(r.explain)}<details><summary class="lil-hero-sub">Show rule</summary><code>${esc(r.raw)}</code></details></td>
          <td>${esc(KEEP[r.keepCondition] || r.keepCondition)}</td><td>${esc(ORIGIN[r.origin] || r.origin)}</td><td>${esc(r.file)}:${r.line}</td></tr>`).join('')}</tbody></table>` : '<p class="lil-hero-sub">No rules.</p>'}
      </details>`;
    });
    host.innerHTML = html + '</section>';
    $('lil-pk-search').addEventListener('input', e => { search = e.target.value; const pos = e.target.selectionStart; render(); const el = $('lil-pk-search'); el.focus(); el.setSelectionRange(pos, pos); });
    host.querySelectorAll('[data-origin]').forEach(b => b.onclick = () => { filter = b.dataset.origin; render(); });
    $('lil-pk-check').onclick = check;
  }

  async function check() {
    const base = $('lil-pk-base').value.trim();
    if (!base) return;
    const res = await fetch('/api/pickit/check', {method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({character, base, quality: $('lil-pk-quality').value, ethereal: $('lil-pk-eth').value === '1'})}).then(r => r.json());
    const tone = !res.pickUp ? 'uncovered' : res.keep === 'keep' ? 'covered' : 'conditional';
    $('lil-pk-result').innerHTML = `<p class="lil-pk-verdict is-${tone}">${esc(res.verdict || res.error || '')}</p>
      ${res.explain ? `<p class="lil-hero-sub">The rule matches because: ${esc(res.explain)}</p>` : ''}
      ${res.keepIf ? `<p class="lil-hero-sub">Kept if: ${esc(res.keepIf)}</p>` : ''}
      ${res.reason ? `<p class="lil-hero-sub">${esc(res.reason)}</p>` : ''}
      ${res.ruleFile ? `<p class="lil-hero-sub">Rule: ${esc(res.ruleFile)}, line ${res.ruleLine}</p>` : ''}`;
  }
})();
