package main

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Epistemic Foundry — Local Control Surface</title>
<style>
body{font-family:system-ui,sans-serif;background:#0d1117;color:#e6edf3;margin:0;padding:24px;line-height:1.5}
.wrap{max-width:860px;margin:0 auto}
header{display:flex;justify-content:space-between;align-items:center;border-bottom:1px solid #30363d;padding-bottom:16px;margin-bottom:24px}
.badge{padding:4px 10px;border-radius:999px;font-size:.8rem;font-weight:600;background:#1f6feb;color:#fff}
.badge.ro{background:#9e6a03}
.card{background:#161b22;border:1px solid #30363d;border-radius:8px;padding:16px;margin-bottom:16px}
button{background:#238636;color:#fff;border:0;border-radius:6px;padding:10px 16px;font-size:.95rem;font-weight:600;cursor:pointer}
button:disabled{background:#30363d;color:#8b949e;cursor:not-allowed}
pre{background:#010409;border:1px solid #30363d;border-radius:6px;padding:12px;overflow-x:auto;font-size:.85rem}
</style>
</head>
<body>
<div class="wrap">
<header><strong>Epistemic Foundry — Deterministic Frontier Engine</strong><span id="b" class="badge">INIT</span></header>
<div class="card"><button id="r" onclick="run()">Run Frontier Harvest</button><p id="m" aria-live="polite"></p></div>
<div class="card"><strong>Engine Telemetry</strong><pre id="o">Loading...</pre></div>
</div>
<script>
async function load(){
  const d=await(await fetch('/api/status'+location.search)).json();
  const b=document.getElementById('b'),r=document.getElementById('r');
  if(d.read_only){b.textContent='READ-ONLY';b.className='badge ro';r.disabled=true;}
  else{b.textContent='LOCAL';b.className='badge';r.disabled=false;}
  document.getElementById('o').textContent=JSON.stringify(d,null,2);
}
async function run(){
  const m=document.getElementById('m');m.textContent='Running...';
  const res=await fetch('/api/trigger',{method:'POST'});
  m.textContent=res.ok?'Done.':'Blocked ('+res.status+')';load();
}
load();
</script>
</body>
</html>`
