package server

// itemFilterEditorHTMLv2 is the structured loot-filter drill-down menu:
// category tabs, searchable per-category item lists from lilith's pickit
// catalog, per-item enable toggle + stat-threshold conditions. It round-trips
// the filter as JSON through /api/itemfilter (Go handles YAML<->JSON).
const itemFilterEditorHTMLv2 = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Item Filter — Lilith</title>
<style>
:root{--bg:#14110c;--panel:#1e1a12;--panel2:#241f16;--line:#2e2820;--gold:#c9a227;--txt:#e8e0cf;--sub:#9a8f78;--err:#e0506a;--warn:#d9a53a;--ok:#5cc98a}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--txt);font:14px/1.5 system-ui,Segoe UI,sans-serif}
header{padding:12px 18px;border-bottom:1px solid var(--line);display:flex;gap:12px;align-items:center;flex-wrap:wrap}
h1{font-size:16px;margin:0;color:var(--gold);font-weight:600}a{color:var(--gold);text-decoration:none}
.muted{color:var(--sub)}
input,button,select{background:var(--panel);color:var(--txt);border:1px solid var(--line);border-radius:6px;padding:7px 9px;font:inherit}
button{cursor:pointer}button.primary{background:var(--gold);color:#201a0c;border-color:var(--gold);font-weight:600}
.tabs{display:flex;gap:6px;padding:10px 18px;border-bottom:1px solid var(--line);flex-wrap:wrap}
.tab{padding:6px 14px;border:1px solid var(--line);border-radius:999px;background:var(--panel);cursor:pointer;color:var(--sub)}
.tab.on{background:var(--gold);color:#201a0c;border-color:var(--gold);font-weight:600}
.tab .cnt{opacity:.7;font-size:12px;margin-left:4px}
.bar{display:flex;gap:10px;align-items:center;padding:10px 18px;flex-wrap:wrap}
#report{padding:0 18px 8px}#report .e{color:var(--err)}#report .w{color:var(--warn)}#report .o{color:var(--ok)}
.list{padding:0 18px 24px;max-width:1100px}
.item{border:1px solid var(--line);border-radius:8px;margin:6px 0;background:var(--panel)}
.item .hd{display:flex;align-items:center;gap:10px;padding:9px 12px}
.item .nm{flex:1}.item .ty{color:var(--sub);font-size:12px}
.sw{position:relative;width:38px;height:22px;flex:none}
.sw input{display:none}.sw span{position:absolute;inset:0;background:var(--line);border-radius:999px;transition:.15s}
.sw span:before{content:"";position:absolute;width:16px;height:16px;left:3px;top:3px;background:#0c0a07;border-radius:50%;transition:.15s}
.sw input:checked+span{background:var(--gold)}.sw input:checked+span:before{transform:translateX(16px);background:#201a0c}
.conds{padding:4px 12px 12px;border-top:1px solid var(--line);background:var(--panel2);border-radius:0 0 8px 8px}
.cond{display:flex;gap:8px;align-items:center;margin:4px 0}.cond select{flex:1;max-width:320px}.cond input{width:90px}
.cond .rm{color:var(--err);cursor:pointer;border:none;background:none;font-size:16px}
.add{color:var(--gold);cursor:pointer;background:none;border:1px dashed var(--line);border-radius:6px;padding:4px 10px;font-size:12px}
.grphd{margin:16px 0 4px;color:var(--gold);font-size:13px;font-weight:600;text-transform:uppercase;letter-spacing:.04em;border-bottom:1px solid var(--line);padding-bottom:4px}
.grphd .gn{color:var(--sub);font-weight:400;text-transform:none}
.item .tier{color:var(--sub);font-size:11px;border:1px solid var(--line);border-radius:999px;padding:1px 7px}
</style></head>
<body>
<header>
  <h1>Item Filter</h1>
  <span class="muted">Per-character loot filter</span>
  <span style="flex:1"></span>
  <label class="muted">Character</label>
  <select id="sup" style="min-width:160px;max-width:220px"></select>
  <button class="primary" id="save">Compile &amp; Apply</button>
  <a href="/" style="margin-left:8px">&larr; Dashboard</a>
</header>
<div class="tabs" id="tabs"></div>
<div class="bar">
  <input id="search" placeholder="Search items..." style="flex:1;max-width:320px">
  <select id="groupby"><option value="type">Group: Item type</option><option value="tier">Group: Tier</option><option value="none">Group: None</option></select>
  <label class="muted"><input type="checkbox" id="enabledOnly"> enabled only</label>
  <span id="count" class="muted"></span>
</div>
<div id="report"></div>
<div class="list" id="list"></div>
<script>
var $=function(id){return document.getElementById(id);};
var CATS=[
 {ui:"Uniques",cat:"Uniques",sect:"uniques"},
 {ui:"Sets",cat:"Sets",sect:"sets"},
 {ui:"Rares",cat:"Bases",sect:"rares"},
 {ui:"Magic",cat:"Bases",sect:"magic"},
 {ui:"Runes",cat:"Runes",sect:"runes"},
 {ui:"Gems",cat:"Gems",sect:"gems"},
 {ui:"Bases",cat:"Bases",sect:"bases"}
];
var META={name:1,codes:1,quality:1,min_tier:1,max_tier:1,silent:1,notify:1};
var state={active:0,filter:{},catalog:{}};
var params=new URLSearchParams(location.search);
var preSel=params.get("supervisor")||(function(){try{return localStorage.getItem("lilith.selected")||"";}catch(e){return "";}})();
function populateChars(){
 fetch("/initial-data?skipAutoStartPrompt=true").then(function(r){return r.json();}).then(function(d){
  var names=(d&&d.supervisors)||(d&&d.Status?Object.keys(d.Status):[])||[];
  $("sup").innerHTML=names.map(function(n){return "<option"+(n===preSel?" selected":"")+">"+esc(n)+"</option>";}).join("");
  if(!$("sup").value&&names.length)$("sup").value=names[0];
  renderTabs();
  if($("sup").value)loadChar(); else renderList();
 }).catch(function(){renderTabs();renderList();});
}

function esc(s){return String(s==null?"":s).replace(/[&<>"]/g,function(c){return{"&":"&amp;","<":"&lt;",">":"&gt;","\"":"&quot;"}[c];});}
function sect(){return CATS[state.active].sect;}
function tierLabel(l){l=l||0;if(!l)return "Other";if(l>=58)return "Elite";if(l>=30)return "Exceptional";return "Normal";}
function groupKey(gb,it){return gb==="tier"?tierLabel(it.itemLevel):(it.type||"other");}
function sortGroups(gb,keys){
 if(gb==="tier"){var o=["Normal","Exceptional","Elite","Other"];return keys.sort(function(a,b){return o.indexOf(a)-o.indexOf(b);});}
 return keys.sort();
}

function renderTabs(){
 $("tabs").innerHTML=CATS.map(function(c,i){
  var n=state.filter[c.sect]?Object.keys(state.filter[c.sect]).length:0;
  return "<div class=\"tab"+(i===state.active?" on":"")+"\" data-i=\""+i+"\">"+c.ui+(n?"<span class=\"cnt\">"+n+"</span>":"")+"</div>";
 }).join("");
 [].forEach.call($("tabs").children,function(el){el.onclick=function(){state.active=+el.dataset.i;renderList();renderTabs();};});
}

function catalog(cb){
 var cat=CATS[state.active].cat;
 if(state.catalog[cat]){cb(state.catalog[cat]);return;}
 fetch("/api/pickit/items?category="+encodeURIComponent(cat)).then(function(r){return r.json();}).then(function(items){
  state.catalog[cat]=items||[];cb(state.catalog[cat]);
 }).catch(function(){state.catalog[cat]=[];cb([]);});
}

function renderList(){
 var s=sect(); state.filter[s]=state.filter[s]||{};
 var q=$("search").value.toLowerCase(), eo=$("enabledOnly").checked;
 catalog(function(items){
  var rows=items.filter(function(it){
   if(q && (it.name||"").toLowerCase().indexOf(q)<0 && (it.nipName||"").toLowerCase().indexOf(q)<0)return false;
   if(eo && !state.filter[s][it.name])return false;
   return true;
  });
  $("count").textContent=rows.length+" of "+items.length;
  var gb=$("groupby").value, html="";
  if(gb==="none"){
   html=rows.map(function(it){return itemRow(it,s);}).join("");
  }else{
   var groups={};
   rows.forEach(function(it){var k=groupKey(gb,it);(groups[k]=groups[k]||[]).push(it);});
   sortGroups(gb,Object.keys(groups)).forEach(function(k){
    html+="<div class=\"grphd\">"+esc(k)+" <span class=\"gn\">("+groups[k].length+")</span></div>";
    html+=groups[k].map(function(it){return itemRow(it,s);}).join("");
   });
  }
  $("list").innerHTML=html || "<div class=\"muted\" style=\"padding:20px 0\">No items.</div>";
  wire(items,s);
 });
}

function itemRow(it,s){
 var on=!!state.filter[s][it.name];
 var h="<div class=\"item\" data-nm=\""+esc(it.name)+"\"><div class=\"hd\">"+
  "<label class=\"sw\"><input type=\"checkbox\" class=\"tg\" "+(on?"checked":"")+"><span></span></label>"+
  "<div class=\"nm\">"+esc(it.name)+"</div>"+
  (it.itemLevel?"<span class=\"tier\">"+esc(tierLabel(it.itemLevel))+" "+it.itemLevel+"</span>":"")+
  "<div class=\"ty\">"+esc(it.type||"")+"</div></div>";
 if(on)h+=condBlock(it,s);
 return h+"</div>";
}
function condBlock(it,s){
 var o=state.filter[s][it.name]||{stats:{}};
 var stats=it.availableStats||[];
 var opts="<option value=\"\">+ stat condition</option>"+stats.map(function(st){return "<option value=\""+esc(st.id)+"\">"+esc(st.name||st.id)+"</option>";}).join("");
 var cur=Object.keys(o.stats||{}).map(function(k){
  var label=k;stats.forEach(function(st){if(st.id===k)label=st.name||k;});
  return "<div class=\"cond\"><select disabled><option>"+esc(label)+"</option></select><input type=\"number\" class=\"cv\" data-k=\""+esc(k)+"\" value=\""+esc(o.stats[k])+"\"> min <button class=\"rm\" data-k=\""+esc(k)+"\">&times;</button></div>";
 }).join("");
 return "<div class=\"conds\">"+cur+"<div class=\"cond\"><select class=\"addsel\">"+opts+"</select><input type=\"number\" class=\"addval\" placeholder=\"min\"><button class=\"add\">add</button></div></div>";
}

function wire(items,s){
 [].forEach.call($("list").querySelectorAll(".item"),function(el){
  var nm=el.dataset.nm, it=null;items.forEach(function(x){if(x.name===nm)it=x;});
  el.querySelector(".tg").onchange=function(e){
   if(e.target.checked)state.filter[s][nm]={stats:{}}; else delete state.filter[s][nm];
   renderList();renderTabs();
  };
  var add=el.querySelector(".add");
  if(add)add.onclick=function(){
   var k=el.querySelector(".addsel").value, v=el.querySelector(".addval").value;
   if(!k)return; state.filter[s][nm].stats[k]=(v===""?1:Number(v)); renderList();
  };
  [].forEach.call(el.querySelectorAll(".cv"),function(inp){inp.onchange=function(){state.filter[s][nm].stats[inp.dataset.k]=Number(inp.value);};});
  [].forEach.call(el.querySelectorAll(".rm"),function(b){b.onclick=function(){delete state.filter[s][nm].stats[b.dataset.k];renderList();};});
 });
}

function loadChar(){
 var sup=$("sup").value.trim(); if(!sup)return;
 fetch("/api/itemfilter?supervisor="+encodeURIComponent(sup)).then(function(r){return r.json();}).then(function(d){
  if(d.error){$("report").innerHTML="<div class=\"e\">"+esc(d.error)+"</div>";return;}
  state.filter={};
  var f=d.filter||{};
  Object.keys(f).forEach(function(s){
   state.filter[s]={};
   (f[s]||[]).forEach(function(e){
    if(!e.name)return;
    var stats={};
    Object.keys(e).forEach(function(k){if(!META[k]&&e[k]&&typeof e[k]==="object"&&("min" in e[k]))stats[k]=e[k].min;});
    state.filter[s][e.name]={stats:stats};
   });
  });
  $("report").innerHTML="<div class=\"muted\">Loaded "+esc(sup)+". Toggle items, then Compile &amp; Apply.</div>";
  renderTabs();renderList();
 }).catch(function(e){$("report").innerHTML="<div class=\"e\">"+esc(e)+"</div>";});
}

function save(){
 var sup=$("sup").value.trim(); if(!sup){$("report").innerHTML="<div class=\"e\">Enter a character.</div>";return;}
 var filter={};
 Object.keys(state.filter).forEach(function(s){
  var arr=[];
  Object.keys(state.filter[s]).forEach(function(nm){
   var e={name:nm}, st=state.filter[s][nm].stats||{};
   Object.keys(st).forEach(function(k){if(st[k]!==""&&st[k]!=null)e[k]={min:Number(st[k])};});
   arr.push(e);
  });
  if(arr.length)filter[s]=arr;
 });
 fetch("/api/itemfilter",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({supervisor:sup,filter:filter})})
 .then(function(r){return r.json();}).then(function(d){
  if(d.error){$("report").innerHTML="<div class=\"e\">&#10007; "+esc(d.error)+"</div>";return;}
  var h="<div class=\"o\">&#10003; Applied: "+d.rules+" rules compiled to "+esc(sup)+" pickit.</div>";
  var todo=d.todo||{},tk=Object.keys(todo);
  if(tk.length)h+="<div class=\"w\">&#9888; "+tk.map(function(k){return k+":"+todo[k];}).join(", ")+" entries need manual translation.</div>";
  $("report").innerHTML=h;
 }).catch(function(e){$("report").innerHTML="<div class=\"e\">"+esc(e)+"</div>";});
}

$("sup").onchange=loadChar;$("save").onclick=save;
$("search").oninput=renderList;$("enabledOnly").onchange=renderList;$("groupby").onchange=renderList;
populateChars();
</script>
</body></html>`
