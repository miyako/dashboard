'use strict';
const $ = id => document.getElementById(id);
let stream, lastSample, currentState, connected = false;
let view = DashboardCharts.view('live', Date.now()), historyGeneration = 0;
const historyCache = new Map(), historyCoverage = new Map();
let maintenanceBands = [];
// Samples for a graph: the live SSE window, or the fetched history window for other ranges.
function seriesFor(state, id, kind, rateMode) {
  if (view.range === 'live') {
    const samples = state.history[id] || [];
    return rateMode ? DashboardCharts.rate(samples) : samples;
  }
  const points = historyCache.get(id) || [];
  if (view.resolution === 'raw') {
    const raw = DashboardCharts.fromRaw(points);
    return rateMode ? DashboardCharts.rate(raw) : raw;
  }
  return DashboardCharts.fromMinute(points, rateMode ? 'rate' : kind === 'counter' ? 'last' : 'mean');
}
function graphedIDs(state) {
  return Object.values(state.metrics || {}).filter(metric => DashboardCharts.hasGraph(metric)).map(metric => metric.id);
}
async function loadHistory() {
  const generation = ++historyGeneration, ids = currentState ? graphedIDs(currentState) : [];
  historyCache.clear(); historyCoverage.clear();
  $('range-note').textContent = 'Loading history...';
  const queue = [...ids];
  async function worker() {
    while (queue.length && generation === historyGeneration) {
      const id = queue.shift();
      try {
        const response = await fetch('/api/history?' + DashboardCharts.historyQuery(id, view));
        if (!response.ok) continue;
        const body = await response.json();
        if (generation !== historyGeneration) return;
        historyCache.set(id, body.points);
        maintenanceBands = body.maintenance || [];
        historyCoverage.set(id, view.resolution === 'raw' ? body.coverage.rawSince : body.coverage.minuteSince);
      } catch { /* A failed window stays empty: shown as a gap, never as zero. */ }
    }
  }
  await Promise.all([worker(), worker(), worker(), worker()]);
  if (generation !== historyGeneration) return;
  $('range-note').textContent = DashboardCharts.rangeNote(view, [...historyCoverage.values()]);
  if (currentState) render(currentState);
}
function setView(range, end) {
  view = DashboardCharts.view(range, Math.min(end, Date.now()));
  $('range').value = range;
  for (const id of ['range-earlier', 'range-later', 'range-live']) $(id).hidden = range === 'live';
  $('range-later').disabled = view.end >= Date.now() - 1000;
  if (range === 'live') {
    historyGeneration++; historyCache.clear(); historyCoverage.clear();
    $('range-note').textContent = DashboardCharts.rangeNote(view, []);
    if (currentState) render(currentState);
  } else loadHistory();
}
$('range').addEventListener('change', event => setView(event.target.value, Date.now()));
$('range-earlier').addEventListener('click', () => setView(view.range, view.end - view.windowMs / 2));
$('range-later').addEventListener('click', () => setView(view.range, view.end + view.windowMs / 2));
$('range-live').addEventListener('click', () => setView('live', Date.now()));
const cardNodes = new Map(), graphNodes = new Map();
const format = value => new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 }).format(value);
const axisFormat = value => new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 }).format(value);
const el = (tag, text, cls) => { const node = document.createElement(tag); if (text !== undefined) node.textContent = text; if (cls) node.className = cls; return node; };
const svgEl = (tag, attrs = {}, text) => {
  const node = document.createElementNS('http://www.w3.org/2000/svg', tag);
  Object.entries(attrs).forEach(([key, value]) => node.setAttribute(key, value));
  if (text !== undefined) node.textContent = text;
  return node;
};
function theme(value) {
  if (value === 'system') delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = value;
}
$('theme').addEventListener('change', event => { theme(event.target.value); try { localStorage.setItem('appearance', event.target.value); } catch { /* Storage is optional in private browsers. */ } });
try { const saved = localStorage.getItem('appearance'); if (['system', 'dark', 'light'].includes(saved)) { $('theme').value = saved; theme(saved); } } catch { /* System appearance remains available. */ }
function tabs(ids) {
  const buttons = ids.map(id => $('tab-' + id));
  function activate(button) {
    buttons.forEach(item => {
      const selected = item === button;
      item.setAttribute('aria-selected', String(selected)); item.tabIndex = selected ? 0 : -1;
      $(item.getAttribute('aria-controls')).hidden = !selected;
    });
    redrawGraphs();
  }
  buttons.forEach((button, i) => {
    button.addEventListener('click', () => activate(button));
    button.addEventListener('keydown', event => {
      // Hidden tabs (Logs without an operator session) are skipped.
      const visible = buttons.filter(item => !item.hidden), at = visible.indexOf(button);
      let index;
      if (event.key === 'ArrowRight') index = (at + 1) % visible.length;
      else if (event.key === 'ArrowLeft') index = (at + visible.length - 1) % visible.length;
      else if (event.key === 'Home') index = 0;
      else if (event.key === 'End') index = visible.length - 1;
      else return;
      event.preventDefault(); visible[index].focus(); activate(visible[index]);
    });
  });
}
tabs(['live', 'static', 'database', 'activity', 'logs']); tabs(['snapshot', 'tracking']);
function drawMetric(metric, samples = [], key = metric.id, unit = metric.unit) {
  let node = cardNodes.get(key);
  if (!node) {
    node = el('article', undefined, 'card'); node.append(el('h3'), el('p', '', 'value'), el('p', '', 'detail'));
    cardNodes.set(key, node);
  }
  node.children[0].textContent = metric.label;
  const available = metric.availability === 'available';
  node.children[1].textContent = available ? `${typeof metric.value === 'number' ? format(metric.value) : String(metric.value)}${metric.unit ? ' ' + metric.unit : ''}` : metric.availability;
  node.children[2].textContent = available ? `${metric.kind} / ${metric.id}` : metric.reason;
  if (DashboardCharts.hasGraph(metric)) {
    let graph = node.querySelector('svg');
    if (!graph) {
      graph = svgEl('svg', { viewBox: '0 0 600 205', role: 'img', class: 'chart' });
      node.append(graph);
    }
    graphNodes.set(key, { graph, samples, metric, unit });
    drawPlot(graphNodes.get(key));
  } else {
    node.querySelector('svg')?.remove(); graphNodes.delete(key);
  }
  return node;
}
function drawOverlay(group, state) {
  const key = 'overlay-' + group.id;
  let node = cardNodes.get(key);
  if (!node) {
    node = el('article', undefined, 'card');
    node.append(el('h3', group.label), el('div', undefined, 'legend'), el('p', '', 'detail'),
      svgEl('svg', { viewBox: '0 0 600 205', role: 'img', class: 'chart' }));
    cardNodes.set(key, node);
  }
  const rate = group.mirrored && $('counter-mode').value === 'rate';
  const unit = rate ? group.unit + '/s' : group.unit;
  const series = group.metrics.filter(item => group.mirrored || state.metrics[item.id]).map(item => ({
    metric: state.metrics[item.id] || { availability: 'missing', reason: 'No measurements provided' },
    label: item.label, color: group.metrics.indexOf(item),
    samples: seriesFor(state, item.id, state.metrics[item.id]?.kind || (group.mirrored ? 'counter' : 'gauge'), rate),
  }));
  node.children[1].replaceChildren(...series.map((item, i) => {
    const metric = item.metric;
    const value = metric.availability === 'available' ? `${format(metric.value)} ${group.unit}` : `${metric.availability}: ${metric.reason}`;
    return el('span', `${item.label}: ${value}`, 'series-key series-' + item.color);
  }));
  node.children[2].textContent = group.mirrored
    ? `Cache read, cache miss and disk read overlap above / disk write below the centered time axis / shared ${unit} scale. Not summed; readouts are cumulative totals.`
    : `Overlapping traces / shared ${group.unit} scale`;
  const item = { graph: node.children[3], metric: { label: group.label }, series, unit, mirrored: group.mirrored };
  graphNodes.set(key, item); drawPlot(item);
  return node;
}
let clipCounter = 0;
function drawPlot(item) {
  const { graph, samples, metric, unit, series, mirrored } = item;
  let lines = series || [{ samples, label: metric.label }];
  const integer = DashboardCharts.integerUnit(unit);
  const end = view.range === 'live' ? Date.now() : view.end, options = { windowMs: view.windowMs, gapMs: view.gapMs };
  const geometry = (mirrored ? DashboardCharts.mirror : DashboardCharts.overlay)(lines.map(item => item.samples), end, integer, options);
  const span = view.range === 'live' ? 'in the last two minutes' : `in the selected ${$('range').selectedOptions[0].textContent} range`;
  const { scale: plot, plots } = geometry;
  if (mirrored) lines = lines.map((line, i) => ({ ...line, samples: geometry.series[i] }));
  graph.setAttribute('aria-label', mirrored
    ? `${metric.label}: cache reads, cache misses and disk reads overlap above zero; disk writes below zero; centered time axis; ${plot.count} available samples, up to ${format(plot.hi)} ${unit} in either direction`
    : `${metric.label}: ${plot.count} available ${view.resolution === 'minute' && view.range !== 'live' ? 'minute buckets' : 'samples'} ${span}, ${unit || 'value'} from ${format(plot.lo)} to ${format(plot.hi)}`);
  const nodes = [svgEl('title', {}, graph.getAttribute('aria-label'))];
  const divisions = mirrored ? 4 : 3;
  for (let i = 0; i <= divisions; i++) {
    const y = 20 + i * 150 / divisions;
    nodes.push(svgEl('line', { x1: 56, x2: 580, y1: y, y2: y, class: 'gridline' }));
    const value = plot.hi - (plot.hi - plot.lo) * i / divisions;
    const tick = mirrored ? Math.abs(value) : value;
    nodes.push(svgEl('text', { x: 48, y: y + 4, 'text-anchor': 'end', class: 'axis' }, integer ? new Intl.NumberFormat(undefined, { maximumFractionDigits: 0 }).format(tick) : axisFormat(tick)));
  }
  // Data layer: clipped to the plot area so it can glide left between redraws (#17); axes stay fixed.
  const moving = [];
  lines.forEach((line, i) => {
    const color = 'series-' + (line.color ?? i);
    if (plots[i].band) moving.push(svgEl('path', { d: plots[i].band, class: 'band ' + color }));
    moving.push(svgEl('path', { d: plots[i].path, class: 'trace ' + color }));
    // Dots only where they stay legible; long ranges keep the line and band.
    if (plots[i].count > 150) return;
    for (const sample of line.samples) {
      const at = Date.parse(sample.at);
      if (at < plot.start || at > plot.end || !Number.isFinite(sample.value)) continue;
      const dot = svgEl('circle', { cx: 56 + (at - plot.start) * 524 / plot.windowMs,
        cy: 170 - (sample.value - plot.lo) * 150 / (plot.hi - plot.lo), r: 2.5, class: 'sample-dot ' + color });
      dot.append(svgEl('title', {}, `${line.label} / ${new Date(at).toLocaleTimeString()}: ${format(mirrored ? Math.abs(sample.value) : sample.value)} ${unit}`)); moving.push(dot);
    }
  });
  // Anonymous maintenance spans (history ranges only): shaded, never interpolated across.
  if (view.range !== 'live') for (const band of maintenanceBands) {
    const from = Math.max(plot.start, Date.parse(band.from)), to = Math.min(plot.end, band.to ? Date.parse(band.to) : plot.end);
    if (to <= from) continue;
    const rect = svgEl('rect', { x: 56 + (from - plot.start) * 524 / plot.windowMs, y: 20, width: Math.max(1, (to - from) * 524 / plot.windowMs), height: 150, class: 'maintenance-band' });
    rect.append(svgEl('title', {}, `Maintenance ${new Date(from).toLocaleTimeString()} – ${band.to ? new Date(to).toLocaleTimeString() : 'ongoing'}`));
    moving.unshift(rect);
  }
  const clipID = 'plot-clip-' + (++clipCounter);
  const clip = svgEl('clipPath', { id: clipID });
  clip.append(svgEl('rect', { x: 50, y: 0, width: 536, height: 205 }));
  const layer = svgEl('g', { class: 'plot-layer' });
  layer.append(...moving);
  const clipped = svgEl('g', { 'clip-path': `url(#${clipID})` });
  clipped.append(layer);
  const defs = svgEl('defs');
  defs.append(clip);
  nodes.push(defs, clipped);
  item.layer = layer; item.drawnAt = end;
  if (mirrored) {
    nodes.push(svgEl('line', { x1: 56, x2: 580, y1: 95, y2: 95, class: 'zero-axis' }),
      svgEl('text', { x: 580, y: 12, 'text-anchor': 'end', class: 'axis' }, 'Read / cache'),
      svgEl('text', { x: 580, y: 190, 'text-anchor': 'end', class: 'axis' }, 'Disk write'));
  }
  for (let i = 0; i <= 2; i++) {
    const at = plot.start + i * plot.windowMs / 2;
    nodes.push(svgEl('text', { x: 56 + i * 262, y: mirrored ? 111 : 196,
      'text-anchor': i === 0 ? 'start' : i === 2 ? 'end' : 'middle',
      class: 'axis time-axis' }, view.windowMs > 3600000 ? new Date(at).toLocaleString(undefined, { weekday: 'short', hour: '2-digit', minute: '2-digit' }) : new Date(at).toLocaleTimeString()));
  }
  if (!plot.count) nodes.push(svgEl('text', { x: 318, y: mirrored ? 57 : 96, 'text-anchor': 'middle', class: 'axis' }, 'No available samples'));
  graph.replaceChildren(...nodes);
}
// Smooth live scrolling: between the one-second redraws, shift each visible data layer by elapsed time.
// Off for history ranges and for users who prefer reduced motion; requestAnimationFrame pauses in hidden tabs.
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');
function glide() {
  if (view.range === 'live' && !reducedMotion.matches) {
    const now = Date.now();
    for (const item of graphNodes.values()) {
      if (!item.layer || !item.graph.isConnected || item.graph.closest('[hidden]')) continue;
      item.layer.setAttribute('transform', `translate(${DashboardCharts.scrollOffset(item.drawnAt, now, view.windowMs).toFixed(2)} 0)`);
    }
  }
  requestAnimationFrame(glide);
}
requestAnimationFrame(glide);
function redrawGraphs() {
  for (const item of graphNodes.values()) if (item.graph.isConnected && !item.graph.closest('[hidden]')) drawPlot(item);
  if (currentState && !$('view-activity').hidden && !$('activity-tracking').hidden) timelines(currentState);
}
function table(kind, entries, state) {
  const rows = Object.values(entries || {}).sort((a, b) => a.id.localeCompare(b.id));
  const prefix = kind === 'processes' ? 'process' : 'session', count = state.metrics[prefix + '.count'];
  $(prefix + '-count').textContent = count?.availability === 'available' ? `(${rows.length} visible)` : '(unavailable)';
  const truncated = state.metrics[prefix + '.truncated']?.value === true;
  $(prefix + '-availability').textContent = count?.availability !== 'available' ? (count?.reason || 'Enumeration unavailable') : truncated ? 'List truncated to 512 visible identities.' : 'Latest collected snapshot.';
  const nodes = rows.map(row => {
    const tr = el('tr'); const fields = [row.id, row.type, row.state];
    if (kind === 'processes') fields.push(row.cpu === undefined ? 'Unavailable' : `${(row.cpu * 100).toFixed(2)}%`);
    fields.forEach(value => { const td = el('td', value); td.title = String(value); tr.append(td); }); return tr;
  });
  if (!nodes.length) { const tr = el('tr'), td = el('td', count?.availability === 'available' ? 'No visible entries' : 'Enumeration unavailable'); td.colSpan = kind === 'processes' ? 4 : 3; tr.append(td); nodes.push(tr); }
  $(kind).replaceChildren(...nodes);
}
function timeline(prefix, samples) {
  const graph = svgEl('svg', { viewBox: '0 0 600 76', role: 'img', class: 'timeline' });
  const end = Date.now(), start = end - DashboardCharts.windowMs;
  const states = [...new Set(samples.map(s => s.state))].sort();
  graph.setAttribute('aria-label', `${prefix} state history: ${states.join(', ')}`);
  for (let i = 0; i < samples.length; i++) {
    const sample = samples[i], at = Date.parse(sample.at), next = samples[i + 1] ? Math.min(end, Date.parse(samples[i + 1].at)) : end;
    if (at > end || next < start) continue;
    // Do not extend an observed state indefinitely after sampling stops.
    const until = Math.min(next, at + 15000);
    if (until < start) continue;
    const x = 12 + (Math.max(start, at) - start) * 576 / DashboardCharts.windowMs;
    const width = Math.max(2, (until - Math.max(start, at)) * 576 / DashboardCharts.windowMs);
    const rect = svgEl('rect', { x, y: 8, width, height: 32, class: 'state-block state-' + stateColor(sample.state) });
    rect.append(svgEl('title', {}, `${new Date(at).toLocaleTimeString()}: ${sample.state}`)); graph.append(rect);
  }
  graph.append(svgEl('text', { x: 12, y: 65, class: 'axis' }, new Date(start).toLocaleTimeString()),
    svgEl('text', { x: 588, y: 65, 'text-anchor': 'end', class: 'axis' }, new Date(end).toLocaleTimeString()));
  const legend = el('div', undefined, 'legend');
  states.forEach(state => legend.append(el('span', state, 'state-key state-' + stateColor(state))));
  $(prefix + '-timeline').replaceChildren(graph, legend);
}
function stateColor(state) {
  if (state === 'unavailable' || state === 'absent') return state;
  return [...state].reduce((n, c) => n + c.charCodeAt(0), 0) % 8;
}
function timelines(state) {
  const samples = state.activity || [];
  for (const [prefix, kind] of [['process', 'processes'], ['session', 'sessions']]) {
    const select = $(prefix + '-identity'), previous = select.value;
    const ids = new Set(Object.keys(state[kind] || {}));
    for (const sample of [...samples].reverse()) for (const id of Object.keys(sample[kind].entities || {})) ids.add(id);
    const visible = [...ids].slice(0, 512);
    const options = visible.map(id => {
      const option = el('option', id + (state[kind]?.[id] ? '' : ' (not in latest visible list)')); option.value = id; return option;
    });
    select.replaceChildren(...options);
    if (visible.includes(previous)) select.value = previous;
    select.disabled = !visible.length;
    $(prefix + '-history-note').textContent = visible.length ? `${visible.length} recent identities${ids.size > 512 ? ' shown (selector capped at 512)' : ''}. Tracking uses actual collected samples.` : 'No identities available to track.';
    const history = DashboardCharts.entities(samples, kind, select.value);
    timeline(prefix, history);
    if (prefix === 'process' && select.value) {
      const latest = history.at(-1);
      const metric = { id: select.value, label: 'Selected process CPU', type: 'number', kind: 'gauge', unit: '%',
        availability: Number.isFinite(latest?.value) ? 'available' : 'missing', value: latest?.value, reason: 'CPU unavailable or identity absent from latest visible sample' };
      $('process-cpu').replaceChildren(drawMetric(metric, history, 'selected-process'));
    } else if (prefix === 'process') { $('process-cpu').replaceChildren(); graphNodes.delete('selected-process'); }
  }
}
function render(state) {
  currentState = state; connected = state.status === 'connected'; lastSample = state.sampledAt;
  $('status').textContent = state.status === 'connected' ? 'Connected to collecting instance'
    : state.status === 'maintenance' ? 'Paused for a maintenance action (sampling resumes when it ends)' : state.status;
  $('refresh').disabled = !connected;
  $('sample').textContent = state.sampledAt ? `Sample ${state.seq} / ${new Date(state.sampledAt).toLocaleTimeString()}` : 'Waiting for first sample';
  const groups = { metrics: [], 'static-metrics': [], 'database-metrics': [], 'process-trends': [], 'session-trends': [] };
  graphNodes.clear();
  const combined = new Map([...DashboardCharts.overlaps, ...DashboardCharts.mirrors].flatMap(group => group.metrics.map(item => [item.id, group])));
  for (const metric of Object.values(state.metrics || {}).sort((a, b) => a.id.localeCompare(b.id))) {
    if (combined.has(metric.id)) {
      const group = combined.get(metric.id);
      if (group.metrics.find(item => state.metrics[item.id]).id === metric.id) {
        groups[group.mirrored ? 'database-metrics' : 'metrics'].push(drawOverlay(group, state));
      }
      continue;
    }
    const group = DashboardCharts.placement(metric, state.info?.role);
    if (!group) continue;
    let unit = metric.unit;
    const rateMode = metric.kind === 'counter' && group === 'database-metrics' && $('counter-mode').value === 'rate';
    if (rateMode) unit = metric.unit ? metric.unit + '/s' : '/s';
    const samples = seriesFor(state, metric.id, metric.kind, rateMode);
    const node = drawMetric(metric, samples, metric.id, unit);
    if (unit !== metric.unit) node.children[2].textContent += ` / graph: ${unit} (latest value is total)`;
    groups[group].push(node);
  }
  const cpu = DashboardCharts.cpu(state.activity || []), latestCPU = cpu.at(-1)?.value;
  groups['process-trends'].push(drawMetric({ id: 'process.cpuSum', label: 'Visible processes: summed CPU', type: 'number', kind: 'gauge', unit: '%',
    availability: Number.isFinite(latestCPU) ? 'available' : 'missing', value: latestCPU, reason: 'One or more visible CPU values or enumeration unavailable' }, cpu));
  for (const [id, nodes] of Object.entries(groups)) $(id).replaceChildren(...(nodes.length ? nodes : [el('p', 'No measurements provided for this view.')]));
  for (const [id, node] of cardNodes) if (!node.isConnected) cardNodes.delete(id);
  $('info').replaceChildren(...Object.entries(state.info || {}).flatMap(([key, value]) => [el('dt', key), el('dd', value)]));
  $('scope').textContent = `Collecting instance: ${state.info?.role || 'unknown'} / ${state.info?.platform || 'unknown'} (not automatically server-wide)`;
  table('processes', state.processes, state); table('sessions', state.sessions, state); timelines(state);
  const outcome = DashboardCharts.refreshOutcome(state.lastAction, pendingRefresh);
  if (outcome) { pendingRefresh = null; toast(outcome.text, outcome.kind); }
}
$('counter-mode').addEventListener('change', () => { if (currentState) render(currentState); });
for (const prefix of ['process', 'session']) $(prefix + '-identity').addEventListener('change', () => timelines(currentState));
function connect() {
  if (stream) stream.close();
  stream = new EventSource('/api/events');
  stream.addEventListener('state', event => {
    try { render(JSON.parse(event.data)); $('login').hidden = true; }
    catch { $('status').textContent = 'Invalid server update'; }
  });
  stream.onerror = () => { connected = false; $('refresh').disabled = true; $('status').textContent = 'Disconnected / reconnecting'; $('login').hidden = false; };
}
async function authenticate(token) {
  const response = await fetch('/api/session', { method: 'POST', body: token });
  if (!response.ok) throw new Error('Access token rejected');
  $('token').value = ''; connect();
}
$('auth').addEventListener('submit', async event => {
  event.preventDefault();
  try { await authenticate($('token').value); } catch (error) { $('status').textContent = error.message; }
});
// Transient notifications (#17): text plus a symbol, never color alone; failures stay longer; click dismisses.
let toastTimer, pendingRefresh = null;
function toast(text, kind = 'info') {
  const node = $('toast');
  node.textContent = `${{ ok: '\u2713', fail: '\u2715', info: '\u2139' }[kind]} ${text}`;
  node.className = 'toast toast-' + kind; node.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { node.hidden = true; }, kind === 'fail' ? 8000 : 4000);
}
$('toast').addEventListener('click', () => { $('toast').hidden = true; });
$('refresh').addEventListener('click', async () => {
  $('refresh').disabled = true;
  try {
    const response = await fetch('/api/refresh', { method: 'POST', headers: { 'X-Dashboard-Action': 'refresh' } });
    if (response.status === 409) throw new Error('sampling is paused for a maintenance action');
    if (!response.ok) throw new Error((await response.text()).trim() || `HTTP ${response.status}`);
    // The outcome arrives with the matching lastAction in the stream (or collector_timeout after 10 s).
    pendingRefresh = (await response.json()).id;
  } catch (error) { pendingRefresh = null; toast(`Refresh failed: ${error.message}`, 'fail'); }
  finally { $('refresh').disabled = !connected; }
});
setInterval(() => {
  redrawGraphs();
  if (lastSample && currentState?.status !== 'maintenance' && Date.now() - Date.parse(lastSample) > 15000) { $('status').textContent = 'Stale / no recent measurements'; $('refresh').disabled = true; }
}, 1000);
let operatorTimer, operatorPending;
function operatorMessage(text) { $('operator-message').textContent = text; }
function stopOperator(text) {
  clearInterval(operatorTimer); operatorTimer = undefined; operatorPending = undefined;
  clearInterval(logState.timer); Object.assign(logState, { view: null, lines: [] }); $('tab-logs').hidden = true; $('log-viewer').hidden = true;
  $('operator').hidden = true; if (text) toast(text, 'info');
}
async function operatorCall(route, body) {
  const response = await fetch('/api/operator/' + route, { method: 'POST', headers: DashboardOperator.headers(), body: JSON.stringify(body) });
  let data = {};
  try { data = await response.json(); } catch { /* 204 and plain errors have no JSON body. */ }
  if (response.status === 401) stopOperator('Operator session ended');
  if (!response.ok) throw Object.assign(new Error(DashboardOperator.reason(data.error) || `HTTP ${response.status}`), { status: response.status, code: data.error });
  return data;
}
let operatorCatalog = [];
// Inputs come from the catalog specs the CLI publishes; nothing is hand-coded per action.
function operatorFields() {
  const entry = operatorCatalog.find(item => item.id === $('operator-action').value);
  const nodes = Object.entries(entry?.args || {}).map(([name, spec]) => {
    const label = el('label', name + ' ');
    let input;
    if (spec.type === 'integer' && spec.enum) {
      input = el('select');
      input.replaceChildren(...spec.enum.map(v => { const option = el('option', String(v)); option.value = String(v); return option; }));
    } else {
      input = el('input');
      if (spec.type === 'integer') Object.assign(input, { type: 'number', min: spec.min, max: spec.max, step: 1, value: spec.min });
      else Object.assign(input, { autocomplete: 'off', maxLength: 64 });
    }
    input.dataset.arg = name; label.append(input); return label;
  });
  $('operator-fields').replaceChildren(...nodes);
}
$('operator-action').addEventListener('change', operatorFields);
function renderOperator(status) {
  $('operator').hidden = false;
  const select = $('operator-action');
  if (select.options.length !== status.actions.length) {
    operatorCatalog = status.catalog || [];
    select.replaceChildren(...status.actions.map(id => { const option = el('option', DashboardOperator.labels[id] || id); option.value = id; return option; }));
    operatorFields();
  }
  $('operator-cadence').textContent = DashboardOperator.cadence(status);
  const diagnostics = DashboardOperator.newestFirst(status.records).find(record => record.action === 'monitor.diagnostics' && record.result);
  $('operator-diagnostics').hidden = !diagnostics;
  if (diagnostics) $('operator-diagnostics-list').replaceChildren(...DashboardOperator.diagnosticRows(diagnostics.result).flatMap(([key, value]) => [el('dt', key), el('dd', value)]));
  operatorPending = status.confirmations[0];
  $('operator-confirm').hidden = !operatorPending;
  if (operatorPending) {
    $('operator-summary').textContent = DashboardOperator.summary(operatorPending);
    $('operator-expiry').textContent = `Expires in ${DashboardOperator.secondsLeft(operatorPending.expiresAt, Date.now())} s. Confirming dispatches it to 4D; it cannot be cancelled afterwards.`;
  }
  $('operator-records').replaceChildren(...DashboardOperator.newestFirst(status.records).map(record => el('li', DashboardOperator.describe(record))));
}
async function operatorRefresh() {
  try {
    const response = await fetch('/api/operator/status');
    if (response.status === 401) { stopOperator('Operator session ended'); return; }
    if (response.ok) renderOperator(await response.json());
  } catch { /* The viewer stream reports connectivity. */ }
}
// Logs tab (operator only; docs/log-browsing-design.md). At most 2000 lines in memory, never persisted.
// The list is virtualized: fixed-height rows, so only the visible ones plus a margin are in the DOM.
const LOG_ROW = 20, LOG_OVERSCAN = 20;
const logState = { view: null, before: null, after: null, end: null, lines: [], timer: undefined, level: '', more: null };
async function logsGet(route) {
  const response = await fetch('/api/operator/logs/' + route);
  let data = {};
  try { data = await response.json(); } catch { /* error bodies are JSON; a 404 page may not be. */ }
  if (!response.ok) throw Object.assign(new Error(DashboardOperator.logReason(data.error) || `HTTP ${response.status}`), { status: response.status });
  return data;
}
function renderLogLines() {
  const box = $('log-lines'), rows = $('log-rows');
  const w = DashboardOperator.logWindow(box.scrollTop, box.clientHeight || 400, LOG_ROW, logState.lines.length, LOG_OVERSCAN);
  rows.style.paddingTop = `${w.padTop}px`; rows.style.paddingBottom = `${w.padBottom}px`;
  rows.replaceChildren(...logState.lines.slice(w.start, w.end).map(line => {
    const li = el('li', line.text);
    if (line.truncated) li.append(el('span', ' … [line truncated]', 'truncated'));
    return li;
  }));
}
let logFrame = 0;
$('log-lines').addEventListener('scroll', () => { if (!logFrame) logFrame = requestAnimationFrame(() => { logFrame = 0; renderLogLines(); }); });
function resetLogLines() { Object.assign(logState, { before: null, after: null, lines: [], more: null }); $('log-more').hidden = true; }
// anchor: 'bottom' after opening or following at the end, 'top' after a jump, 'keep' when older lines are added above.
function addLogPage(page, direction, anchor) {
  const box = $('log-lines'), stick = box.scrollTop + box.clientHeight >= box.scrollHeight - 4;
  const merged = DashboardOperator.mergeLines(logState.lines, page.lines, direction, 2000);
  logState.lines = merged.lines;
  if (direction === 'backward' || !logState.before) logState.before = page.before;
  if (direction === 'forward' || !logState.after) logState.after = page.after;
  if (direction === 'forward' && merged.evicted) logState.before = logState.lines.length ? logState.lines[0].cursor : logState.before;
  $('log-older').disabled = page.atStart === true && direction === 'backward';
  logState.more = page.limited ? { direction, cursor: direction === 'backward' ? page.before : page.after } : null;
  $('log-more').hidden = !logState.more;
  // Draw once so the padding gives the list its new height, then move, then draw the rows for that position.
  renderLogLines();
  box.scrollTop = anchor === 'bottom' || (direction === 'forward' && stick && anchor !== 'top') ? box.scrollHeight
    : anchor === 'top' ? 0 : box.scrollTop + (direction === 'backward' ? page.lines.length * LOG_ROW : 0);
  renderLogLines();
  $('log-note').textContent = DashboardOperator.logNote(page, logState.lines.length > 0);
}
function logFailure(error) {
  $('log-note').textContent = error.message;
  if (error.status === 410) { $('log-follow').checked = false; clearInterval(logState.timer); }
}
async function logLoad(direction, cursor, limit, anchor) {
  addLogPage(await logsGet('page?' + DashboardOperator.logsQuery(logState.view, cursor, direction, limit, logState.level)), direction, anchor);
}
async function openLog(file) {
  clearInterval(logState.timer); $('log-follow').checked = false;
  $('log-note').textContent = 'Waiting for 4D to approve and record this…';
  try {
    const opened = await operatorCall('logs/open', { file: file.id });
    resetLogLines();
    Object.assign(logState, { view: opened.view, end: opened.page.after, level: '' });
    $('log-results').hidden = true; $('log-matches').replaceChildren(); $('log-search-text').value = ''; searchState.more = null;
    $('log-level').value = ''; $('log-time').value = '';
    const filters = (file.filters || []).length > 0;
    $('log-filters').hidden = !filters; $('log-time-help').hidden = !filters;
    // Tab-separated logs (request, process info) can jump to a time but have no levels to filter.
    $('log-level').closest('label').hidden = !(file.filters || []).includes('level');
    $('log-title').textContent = opened.file.name; $('log-viewer').hidden = false;
    addLogPage(opened.page, 'forward', 'bottom');
    $('log-note').textContent = `Showing the last ${opened.page.lines.length} lines.`;
  } catch (error) { $('log-note').textContent = `Not opened: ${DashboardOperator.logReason(error.code) || error.message}`; }
}
$('log-older').addEventListener('click', async () => {
  if (!logState.view) return;
  try { await logLoad('backward', logState.before, 200, 'keep'); } catch (error) { logFailure(error); }
});
$('log-more').addEventListener('click', async () => {
  if (!logState.view || !logState.more) return;
  const { direction, cursor } = logState.more;
  try { await logLoad(direction, cursor, 200, 'keep'); } catch (error) { logFailure(error); }
});
// Changing the level restarts from the end of the file, so the newest matching lines come first.
$('log-level').addEventListener('change', async () => {
  if (!logState.view) return;
  clearInterval(logState.timer); $('log-follow').checked = false;
  logState.level = $('log-level').value; resetLogLines();
  try { await logLoad('backward', logState.end, 200, 'bottom'); } catch (error) { logFailure(error); }
});
$('log-jump').addEventListener('click', async () => {
  const time = $('log-time').value;
  if (!logState.view) return;
  if (!time) { $('log-note').textContent = 'Choose a date and time first.'; return; }
  clearInterval(logState.timer); $('log-follow').checked = false;
  try {
    const page = await logsGet('page?' + DashboardOperator.logsJumpQuery(logState.view, time, 200, logState.level));
    resetLogLines(); addLogPage(page, 'forward', 'top');
  } catch (error) { logFailure(error); }
});
// Search (L3): each request is approved and recorded by 4D; the text is plain, at most 128 characters.
const searchState = { text: '', insensitive: false, direction: 'backward', total: 0, more: null };
const SEARCH_CAP = 1000;
async function runSearch(from, append) {
  if (!logState.view) return;
  const body = DashboardOperator.logsSearchBody(logState.view, searchState.text, searchState.insensitive, searchState.direction, from);
  $('log-results').hidden = false;
  $('log-results-note').textContent = 'Waiting for 4D to approve and record this search…';
  try {
    const result = await operatorCall('logs/search', body);
    if (!append) { $('log-matches').replaceChildren(); searchState.total = 0; }
    for (const match of result.matches) {
      if (searchState.total >= SEARCH_CAP) break;
      const li = el('li'), button = el('button');
      button.type = 'button';
      for (const part of DashboardOperator.highlightParts(match.text, searchState.text, searchState.insensitive)) {
        button.append(part.hit ? el('mark', part.text) : document.createTextNode(part.text));
      }
      button.addEventListener('click', () => showMatch(match));
      li.append(button); $('log-matches').append(li); searchState.total += 1;
    }
    const capped = searchState.total >= SEARCH_CAP && !result.complete;
    searchState.more = result.complete || capped ? null : result.next;
    $('log-search-more').hidden = !searchState.more;
    $('log-results-note').textContent = capped ? `Showing the first ${SEARCH_CAP} matches; narrow the search.` : DashboardOperator.searchNote(result, searchState.total);
  } catch (error) {
    $('log-results-note').textContent = `Search failed: ${DashboardOperator.logReason(error.code) || error.message}`;
    if (error.status === 410) logFailure(error);
  }
}
// Opens the lines around a match; the level filter is cleared so the match is not filtered away.
async function showMatch(match) {
  clearInterval(logState.timer); $('log-follow').checked = false;
  logState.level = ''; $('log-level').value = '';
  try {
    const page = await logsGet('page?' + DashboardOperator.logsQuery(logState.view, match.cursor, 'forward', 200, ''));
    resetLogLines(); addLogPage(page, 'forward', 'top');
  } catch (error) { logFailure(error); }
}
$('log-search').addEventListener('submit', event => {
  event.preventDefault();
  const text = $('log-search-text').value;
  if (!text || text.length > 128) return;
  Object.assign(searchState, { text, insensitive: $('log-search-case').checked, direction: $('log-search-dir').value, more: null });
  runSearch(searchState.direction === 'forward' ? 'start' : 'end', false);
});
$('log-search-more').addEventListener('click', () => { if (searchState.more) runSearch(searchState.more, true); });
$('log-follow').addEventListener('change', () => {
  clearInterval(logState.timer);
  if (!$('log-follow').checked || !logState.view) return;
  logState.timer = setInterval(async () => {
    try { await logLoad('forward', logState.after, 500); }
    catch (error) { logFailure(error); }
  }, 2000);
});
async function loadLogFiles() {
  try {
    const { files } = await logsGet('files');
    $('tab-logs').hidden = false;
    $('log-files').replaceChildren(...files.map(file => {
      const li = el('li'), button = el('button', DashboardOperator.logFileLabel(file));
      button.type = 'button'; button.addEventListener('click', () => openLog(file)); li.append(button); return li;
    }));
    if (!files.length) $('log-files').replaceChildren(el('li', 'No log files of the enabled families yet.'));
  } catch (error) { if (error.status === 404) $('tab-logs').hidden = true; }
}
async function startOperator(token) {
  try {
    await operatorCall('session', { token });
    await operatorRefresh();
    loadLogFiles();
    operatorTimer = setInterval(operatorRefresh, 2000);
  } catch (error) { toast(`Operator access failed: ${error.message}`, 'fail'); }
}
$('operator-request').addEventListener('submit', async event => {
  event.preventDefault();
  try {
    const action = $('operator-action').value;
    const fields = Object.fromEntries([...$('operator-fields').querySelectorAll('[data-arg]')].map(input => [input.dataset.arg, input.value]));
    const entry = operatorCatalog.find(item => item.id === action);
    await operatorCall('request', { action, args: DashboardOperator.argsFor(action, fields, entry) });
    operatorFields(); operatorMessage('Review and confirm the action below.');
  } catch (error) { operatorMessage(`Request rejected: ${error.message}`); }
  operatorRefresh();
});
$('operator-confirm-button').addEventListener('click', async () => {
  if (!operatorPending) return;
  const { confirmation, action, args } = operatorPending;
  try { await operatorCall('confirm', { confirmation, action, args }); operatorMessage('Dispatched to 4D; waiting for its result.'); }
  catch (error) { operatorMessage(`Not dispatched: ${error.message}`); }
  operatorRefresh();
});
$('operator-withdraw').addEventListener('click', async () => {
  if (!operatorPending) return;
  try { await operatorCall('cancel', { id: operatorPending.id }); operatorMessage('Withdrawn.'); }
  catch (error) { operatorMessage(`Withdraw failed: ${error.message}`); }
  operatorRefresh();
});
$('operator-logout').addEventListener('click', async () => {
  try { await operatorCall('logout', {}); } catch { /* Ending locally is enough. */ }
  stopOperator('Operator session ended');
});
const { viewer: token, operator: operatorToken } = DashboardOperator.tokens(location.hash);
history.replaceState(null, '', location.pathname);
if (token) authenticate(token).then(() => { if (operatorToken) startOperator(operatorToken); }).catch(error => { $('status').textContent = error.message; $('login').hidden = false; });
else connect();
