package app

import "testing/fstest"

var Assets = fstest.MapFS{
	"index.html": &fstest.MapFile{Data: []byte(`<!doctype html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Moon</title>
<style>
:root{color-scheme:dark;font-family:Segoe UI,Arial,sans-serif;background:#101319;color:#edf1f8}*{box-sizing:border-box}body{margin:0;min-height:100vh;background:radial-gradient(ellipse at 80% 0,#232d44 0,transparent 48%),#101319}.shell{max-width:1080px;margin:0 auto;padding:56px 32px}.top{display:flex;align-items:center;gap:16px;margin-bottom:48px}.moon{width:46px;height:46px;border-radius:50%;background:#d7dded;box-shadow:0 0 36px #9cb8ff66}.brand{font-size:25px;font-weight:650;letter-spacing:.04em}.caption{color:#9da8bc;margin-top:5px}.hero{font-size:38px;margin:0 0 12px}.lead{color:#aab4c5;margin:0 0 30px}.panel{background:#191e28;border:1px solid #303848;border-radius:16px;padding:24px}.controls{display:flex;gap:12px;align-items:center}.controls label{color:#aab4c5}.controls input{width:100px;background:#11151c;border:1px solid #394356;border-radius:8px;color:#fff;padding:12px;font:inherit;text-transform:uppercase}.controls button{border:0;border-radius:8px;background:#91aef6;color:#111725;padding:12px 20px;font-family:inherit;font-size:15px;font-weight:600;cursor:pointer}.controls button:disabled{opacity:.55;cursor:wait}.controls .cancel{background:#343b49;color:#edf1f8}.status{min-height:24px;margin:20px 0 10px;color:#c0cad9}.error{color:#ff9e9e}.progress{height:6px;background:#10151d;border-radius:6px;overflow:hidden}.progress div{width:0;height:100%;background:#91aef6;transition:width .15s}.summary{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:12px;margin-top:22px}.stat{background:#11151c;border-radius:10px;padding:15px}.stat span{display:block;color:#93a0b5;font-size:12px;margin-bottom:8px}.stat strong{font-size:17px;font-weight:600}.runs{margin-top:24px;overflow:auto}.runs h2{font-size:16px}.runs table{width:100%;border-collapse:collapse;text-align:left;font-size:13px}.runs th,.runs td{padding:10px;border-bottom:1px solid #303848}.runs th{color:#93a0b5;font-weight:500}.hint{color:#78859a;font-size:12px;margin-top:20px}@media(max-width:600px){.shell{padding:32px 18px}.hero{font-size:30px}.controls{align-items:flex-start;flex-wrap:wrap}}
</style>
</head>
<body>
<main class="shell">
<header class="top"><div class="moon"></div><div><div class="brand">MOON</div><div class="caption">NTFS disk space analyzer</div></div></header>
<h1 class="hero">See what fills your drive.</h1>
<p class="lead">Read NTFS metadata directly. Run Moon as administrator to scan.</p>
<section class="panel">
<div class="controls"><label for="drive">NTFS volume</label><select id="drive" aria-label="NTFS volume"><option>Loading volumes...</option></select><button id="scan">Scan volume</button><button id="cancel" class="cancel" hidden>Cancel</button></div>
<p id="status" class="status" role="status">Ready</p>
<div class="progress"><div id="progress-bar"></div></div>
<div id="summary" class="summary"></div>
<div id="runs" class="runs"></div>
<p class="hint">Live-volume metadata can change during inspection. Unallocated MFT slots are excluded from file sizes.</p>
</section>
</main>
<script>
const button=document.getElementById('scan'),cancelButton=document.getElementById('cancel'),drive=document.getElementById('drive'),status=document.getElementById('status'),summary=document.getElementById('summary'),runs=document.getElementById('runs'),progressBar=document.getElementById('progress-bar');
const formatBytes=value=>{const units=['B','KB','MB','GB','TB'];let size=Number(value),index=0;while(size>=1024&&index<units.length-1){size/=1024;index++}return size.toFixed(index===0?0:2)+' '+units[index]};
const formatRate=value=>Number(value).toLocaleString(undefined,{maximumFractionDigits:0});
function stat(label,value){const item=document.createElement('div');item.className='stat';const name=document.createElement('span');name.textContent=label;const data=document.createElement('strong');data.textContent=value;item.append(name,data);return item}
function showProgress(value){const percent=value.totalRecords?Math.min(100,value.recordsRead*100/value.totalRecords):0;progressBar.style.width=percent.toFixed(1)+'%';status.className='status';status.textContent='Reading '+Number(value.recordsRead).toLocaleString()+' / '+Number(value.totalRecords).toLocaleString()+' records · '+Number(value.recordsInUse).toLocaleString()+' active · '+Number(value.parseErrors).toLocaleString()+' errors'}
window.runtime.EventsOn('scan-progress',showProgress);
async function loadVolumes(){try{const volumes=await window.go.app.Application.ListVolumes();drive.replaceChildren();for(const volume of volumes){const option=document.createElement('option');option.value=volume;option.textContent=volume;drive.append(option)}if(!volumes.length){const option=document.createElement('option');option.textContent='No NTFS volumes found';drive.append(option);button.disabled=true;status.textContent='No mounted NTFS volumes found.'}}catch(error){drive.replaceChildren();const option=document.createElement('option');option.textContent='Could not list volumes';drive.append(option);button.disabled=true;status.className='status error';status.textContent=String(error)}}
loadVolumes();
button.addEventListener('click',async()=>{button.disabled=true;cancelButton.hidden=false;status.className='status';status.textContent='Opening volume...';summary.replaceChildren();runs.replaceChildren();progressBar.style.width='0';try{const result=await window.go.app.Application.ScanVolume(drive.value),info=result.volume,metrics=result.metrics;summary.append(stat('Volume',info.drive),stat('Serial',info.serial),stat('Volume size',formatBytes(info.volumeSize)),stat('Cluster size',formatBytes(info.clusterSize)),stat('MFT record size',formatBytes(info.recordSize)),stat('MFT slots',Number(info.recordCount).toLocaleString()),stat('Active records',Number(metrics.recordsInUse).toLocaleString()),stat('Parse errors',Number(metrics.parseErrors).toLocaleString()),stat('Elapsed', (Number(metrics.duration)/1e9).toFixed(2)+' s'),stat('Records / sec',formatRate(metrics.recordsPerSecond)),stat('Read throughput',Number(metrics.readMBPerSecond).toFixed(1)+' MB/s'),stat('Bytes read',formatBytes(metrics.bytesRead)),stat('Peak working set',formatBytes(metrics.peakRssBytes)),stat('Allocations / record',Number(metrics.allocationsPerRecord).toFixed(2)));const title=document.createElement('h2');title.textContent='MFT extents ('+info.mftExtents.length+')';const table=document.createElement('table');table.innerHTML='<thead><tr><th>File offset</th><th>Disk offset</th><th>Length</th></tr></thead>';const body=document.createElement('tbody');for(const extent of info.mftExtents){const row=document.createElement('tr');for(const value of [formatBytes(extent.fileOffset),formatBytes(extent.diskOffset),formatBytes(extent.length)]){const cell=document.createElement('td');cell.textContent=value;row.append(cell)}body.append(row)}table.append(body);runs.append(title,table);status.textContent='Scan complete';progressBar.style.width='100%';}catch(error){status.className='status error';status.textContent=String(error)}finally{button.disabled=false;cancelButton.hidden=true}});
cancelButton.addEventListener('click',()=>window.go.app.Application.CancelScan());
</script>
</body>
</html>`)},
}
