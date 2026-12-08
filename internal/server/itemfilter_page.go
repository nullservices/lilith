package server

import "net/http"

// itemFilterEditorPage serves the item-filter menu: a per-character
// editor for the category drill-down (uniques/sets/rares/magic/runes/gems/bases)
// that compiles and applies the filter through /api/itemfilter. Self-contained
// so it needs no embedded template.
func (s *HttpServer) itemFilterEditorPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(itemFilterEditorHTML))
}

const itemFilterEditorHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Item Filter — Lilith</title>
<style>
:root{--bg:#14110c;--panel:#1e1a12;--line:#2e2820;--gold:#c9a227;--txt:#e8e0cf;--sub:#9a8f78;--err:#e0506a;--warn:#d9a53a;--ok:#5cc98a}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--txt);font:14px/1.5 system-ui,Segoe UI,sans-serif}
header{padding:14px 18px;border-bottom:1px solid var(--line);display:flex;gap:12px;align-items:center;flex-wrap:wrap}
h1{font-size:16px;margin:0;color:var(--gold);font-weight:600}
a{color:var(--gold)}
.wrap{display:grid;grid-template-columns:260px 1fr;gap:16px;padding:16px;max-width:1200px}
@media(max-width:800px){.wrap{grid-template-columns:1fr}}
select,input,button,textarea{background:var(--panel);color:var(--txt);border:1px solid var(--line);border-radius:6px;padding:7px 9px;font:inherit}
button{cursor:pointer}button.primary{background:var(--gold);color:#201a0c;border-color:var(--gold);font-weight:600}
textarea{width:100%;min-height:62vh;font-family:ui-monospace,Consolas,monospace;font-size:12.5px;white-space:pre}
.card{background:var(--panel);border:1px solid var(--line);border-radius:8px;padding:12px}
.cat{display:flex;justify-content:space-between;padding:5px 0;border-bottom:1px solid var(--line);cursor:pointer}
.cat b{color:var(--gold)}.muted{color:var(--sub)}
#report div{margin:2px 0}.e{color:var(--err)}.w{color:var(--warn)}.o{color:var(--ok)}
.row{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
</style></head>
<body>
<header>
  <h1>Item Filter</h1>
  <span class="muted">loot drill-down — compiles to this character's pickit</span>
  <span style="flex:1"></span>
  <a href="/">&larr; Dashboard</a>
</header>
<div class="wrap">
  <div class="card">
    <div class="row" style="margin-bottom:10px">
      <label>Character</label>
      <input id="sup" placeholder="supervisor name" style="flex:1">
      <button id="load">Load</button>
    </div>
    <div id="overview" class="muted">Load a character to see its filter categories.</div>
    <hr style="border-color:var(--line);margin:12px 0">
    <div id="report"></div>
  </div>
  <div class="card">
    <div class="row" style="margin-bottom:8px">
      <b class="muted">itemfilter.yaml</b>
      <span style="flex:1"></span>
      <button class="primary" id="apply">Compile &amp; Apply</button>
    </div>
    <textarea id="yaml" spellcheck="false" placeholder="# Paste or edit a itemfilter here, e.g.
uniques:
  - name: Shako
  - name: Crown of Ages
    all_of:
      - all_resist: {min: 20}
      - item_numsockets: {min: 1}
rares:
  - name: Rare FCR Amulet
    codes: [amu]
    item_fastercastrate: {min: 10}
    at_least: {count: 2, of: [ {all_resist: {min: 15}}, {maxhp: {min: 50}} ]}
"></textarea>
  </div>
</div>
<script>
const $=id=>document.getElementById(id);
const params=new URLSearchParams(location.search);
if(params.get('supervisor'))$('sup').value=params.get('supervisor');

function overview(y){
  // Lightweight top-level category + entry-count view (no full YAML parse).
  const lines=y.split('\n'); let cats={},cur=null;
  for(const ln of lines){
    const m=ln.match(/^([a-z_]+):\s*$/);
    if(m){cur=m[1];cats[cur]=0;continue;}
    if(cur && /^\s+-\s/.test(ln))cats[cur]++;
  }
  const keys=Object.keys(cats);
  if(!keys.length){$('overview').innerHTML='<span class="muted">No categories detected.</span>';return;}
  $('overview').innerHTML=keys.map(k=>'<div class="cat"><b>'+k+'</b><span class="muted">'+cats[k]+' entries</span></div>').join('');
}

function load(){
  const s=$('sup').value.trim(); if(!s)return;
  fetch('/api/itemfilter?supervisor='+encodeURIComponent(s)).then(r=>r.json()).then(d=>{
    if(d.error){$('report').innerHTML='<div class="e">'+d.error+'</div>';return;}
    $('yaml').value=d.yaml||'';
    overview($('yaml').value);
    $('report').innerHTML='<div class="muted">Loaded. Edit and Compile &amp; Apply.</div>';
  }).catch(e=>$('report').innerHTML='<div class="e">'+e+'</div>');
}

function apply(){
  const s=$('sup').value.trim(); if(!s){$('report').innerHTML='<div class="e">Enter a character.</div>';return;}
  overview($('yaml').value);
  fetch('/api/itemfilter',{method:'POST',headers:{'Content-Type':'application/json'},
    body:JSON.stringify({supervisor:s,yaml:$('yaml').value})}).then(r=>r.json()).then(d=>{
    if(d.error){$('report').innerHTML='<div class="e">✗ '+d.error+'</div>';return;}
    let h='<div class="o">✓ Applied: '+d.rules+' rules compiled to pickit.</div>';
    const todo=d.todo||{}; const tk=Object.keys(todo);
    if(tk.length)h+='<div class="w">⚠ '+tk.map(k=>k+':'+todo[k]).join(', ')+' entries need manual translation (no NIP equivalent).</div>';
    if((d.warnings||[]).length)h+='<div class="w muted">dropped: '+[...new Set(d.warnings)].slice(0,8).join(', ')+'</div>';
    $('report').innerHTML=h;
  }).catch(e=>$('report').innerHTML='<div class="e">'+e+'</div>');
}

$('load').onclick=load; $('apply').onclick=apply; $('yaml').oninput=()=>overview($('yaml').value);
if($('sup').value)load();
</script>
</body></html>`
