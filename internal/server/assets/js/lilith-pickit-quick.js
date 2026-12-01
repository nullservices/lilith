// Pickit "Quick setup": tick item types x qualities to pick up. Saves to the
// character's lilith-quick.nip and reloads the rules. Also points the builder
// at the selected character's pickit folder automatically.
(() => {
  'use strict';
  const $ = id => document.getElementById(id);
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
  const host = $('lil-pk-quick');
  const sel = $('lil-pk-character');
  if (!host || !sel) return;
  const QLABEL = {magic: 'Magic', rare: 'Rare', set: 'Set', unique: 'Unique'};
  const PRESETS = {
    leveling: {label: 'Leveling', hint: 'Rare and better jewelry, charms and gear; set and unique everything.',
      keys: d => d.categories.flatMap(c => d.qualities.filter(q => q !== 'magic' || ['rings', 'amulets', 'jewels', 'smallcharms', 'grandcharms'].includes(c.id)).map(q => c.id + ':' + q))},
    valuables: {label: 'Valuables only', hint: 'Set and unique items, rare jewelry and charms.',
      keys: d => d.categories.flatMap(c => ['set', 'unique'].map(q => c.id + ':' + q)).concat(['rings', 'amulets', 'jewels', 'smallcharms', 'grandcharms'].map(id => id + ':rare'))},
    uniques: {label: 'Uniques and sets', hint: 'Only set and unique items.', keys: d => d.categories.flatMap(c => ['set', 'unique'].map(q => c.id + ':' + q))},
    none: {label: 'Clear', hint: 'Untick everything.', keys: () => []},
  };
  let data = null, selected = new Set(), saved = '', character = '';

  const toast = (m, bad) => (window.Lilith && Lilith.toast) ? Lilith.toast(m, bad ? 7000 : 4000) : alert(m);

  // Builder: use the character's pickit folder (no folder dialog needed).
  function pointBuilder() {
    if (!character) return;
    fetch('/api/pickit/folder?character=' + encodeURIComponent(character)).then(r => r.json()).then(d => {
      if (!d.folder) return;
      try { localStorage.setItem('pickitPath', d.folder); } catch (e) {}
      try { currentPickitPath = d.folder; if (typeof loadCharacterFiles === 'function') loadCharacterFiles(); } catch (e) {}
      const p = $('pickitPath'); if (p) p.value = d.folder;
    }).catch(() => {});
  }

  function load() {
    character = sel.value;
    if (!character) { host.innerHTML = '<p class="lil-hero-sub">Choose a character at the top right to set up what it picks up.</p>'; return; }
    pointBuilder();
    host.innerHTML = '<p class="lil-hero-sub">Loading…</p>';
    fetch('/api/pickit/quick?character=' + encodeURIComponent(character)).then(r => r.json()).then(d => {
      if (d.error) throw new Error(d.error);
      data = d; selected = new Set(d.selected || []); saved = key(); render();
    }).catch(e => { host.innerHTML = `<p class="lil-hero-sub">Error: ${esc(e.message)}</p>`; });
  }
  const key = () => [...selected].sort().join(',');
  const dirty = () => key() !== saved;

  function render() {
    const groups = [];
    data.categories.forEach(c => { let g = groups.find(x => x.name === c.group); if (!g) groups.push(g = {name: c.group, rows: []}); g.rows.push(c); });
    const cell = (c, q) => `<td><label class="lil-qk-cell"><input type="checkbox" data-k="${c.id}:${q}" ${selected.has(c.id + ':' + q) ? 'checked' : ''}><span></span></label></td>`;
    host.innerHTML = `
      <div class="lil-qk">
        <div class="lil-qk-intro">
          <p>Tick what <b>${esc(character)}</b> should pick up. Changes apply immediately when you save, even while the bot is running.</p>
          <div class="lil-qk-presets">Start from: ${Object.entries(PRESETS).map(([k, p]) => `<button type="button" class="lil-btn" data-preset="${k}" title="${esc(p.hint)}">${esc(p.label)}</button>`).join('')}</div>
        </div>
        <div class="lil-qk-always">
          <span class="lil-qk-pill">Always picked up</span> Runes, gems, runewords, Wirt's Leg and quest items are always picked up and stashed. They aren't affected by this grid.
        </div>
        <table class="lil-qk-grid">
          <thead><tr><th></th>${data.qualities.map(q => `<th><button type="button" class="lil-qk-col q-${q}" data-col="${q}" title="Tick or untick the whole column">${QLABEL[q]}</button></th>`).join('')}</tr></thead>
          ${groups.map(g => `<tbody><tr class="lil-qk-group"><th colspan="${data.qualities.length + 1}">${esc(g.name)}</th></tr>
            ${g.rows.map(c => `<tr><th><button type="button" class="lil-qk-row" data-row="${c.id}" title="Tick or untick the whole row">${esc(c.label)}</button></th>${data.qualities.map(q => cell(c, q)).join('')}</tr>`).join('')}</tbody>`).join('')}
        </table>
        <div class="lil-qk-foot">
          <span class="lil-qk-count" id="lil-qk-count"></span>
          <button type="button" class="lil-btn" id="lil-qk-revert">Undo changes</button>
          <button type="button" class="lil-btn lil-btn--primary" id="lil-qk-save">Save</button>
        </div>
        <details class="lil-qk-more">
          <summary>How this works</summary>
          <p>Your choices are saved as rules in <code>${esc(data.folder)}\\${esc(data.file)}</code>. Your other rule files
          ${data.otherFiles.length ? '(' + data.otherFiles.map(esc).join(', ') + ')' : ''} still apply as well, so unticking a box here
          does not stop an item another file asks for. To see everything the bot keeps, open <b>What gets picked up</b>. For a specific item
          or stat requirements (for example "4-socket polearms" or "rings with 10+ FCR"), use the <b>Advanced builder</b>.</p>
        </details>
      </div>`;
    updateFoot();
  }
  function updateFoot() {
    const c = $('lil-qk-count');
    if (c) c.textContent = `${selected.size} item type${selected.size === 1 ? '' : 's'} selected${dirty() ? ' · unsaved changes' : ''}`;
    const s = $('lil-qk-save'); if (s) s.disabled = !dirty();
    const r = $('lil-qk-revert'); if (r) r.disabled = !dirty();
  }
  function toggleMany(keys) {
    const allOn = keys.every(k => selected.has(k));
    keys.forEach(k => allOn ? selected.delete(k) : selected.add(k));
    host.querySelectorAll('input[data-k]').forEach(i => { i.checked = selected.has(i.dataset.k); });
    updateFoot();
  }

  host.addEventListener('change', e => {
    const k = e.target.dataset && e.target.dataset.k;
    if (!k) return;
    e.target.checked ? selected.add(k) : selected.delete(k);
    updateFoot();
  });
  host.addEventListener('click', e => {
    const b = e.target.closest('button');
    if (!b || !data) return;
    if (b.dataset.col) toggleMany(data.categories.map(c => c.id + ':' + b.dataset.col));
    else if (b.dataset.row) toggleMany(data.qualities.map(q => b.dataset.row + ':' + q));
    else if (b.dataset.preset) { selected = new Set(PRESETS[b.dataset.preset].keys(data)); render(); }
    else if (b.id === 'lil-qk-revert') { load(); }
    else if (b.id === 'lil-qk-save') {
      b.disabled = true; b.textContent = 'Saving…';
      fetch('/api/pickit/quick', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({character, selected: [...selected]})})
        .then(r => r.json()).then(d => {
          if (d.error) throw new Error(d.error);
          saved = key();
          toast(d.reloaded ? `Saved ${d.rules} rule${d.rules === 1 ? '' : 's'} and applied them.` : `Saved ${d.rules} rules. Use Tools → Reload configuration to apply them.`);
          b.textContent = 'Save'; updateFoot();
        }).catch(err => { toast('Could not save: ' + err.message, true); b.textContent = 'Save'; b.disabled = false; });
    }
  });
  window.addEventListener('beforeunload', e => { if (data && dirty()) { e.preventDefault(); e.returnValue = ''; } });

  sel.addEventListener('change', load);
  // The overview script fills the character list; wait for it.
  const wait = setInterval(() => { if (sel.options.length > 1 || sel.value) { clearInterval(wait); if (!sel.value && sel.options.length === 2) sel.selectedIndex = 1, sel.dispatchEvent(new Event('change')); else load(); } }, 200);
  setTimeout(() => { clearInterval(wait); if (!data) load(); }, 4000);
})();
