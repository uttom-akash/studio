/*
 * Copyright 2026 Google LLC
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

/* AX Studio: Grafana dashboards, in a frame.

   Local addition (distributed-agent). When the Studio server is started with AX_STUDIO_GRAFANA, the Cluster page
   shows that Grafana's machines dashboard and every task gets a Metrics tab with the task dashboard. Studio only
   builds the address: what the dashboards show is up to Grafana. Without the setting none of this is on screen.

   Grafana has to allow it: allow_embedding = true, and a way to read without signing in inside the frame (anonymous
   viewers, or a proxy that signs you in). */

/** The address of a dashboard, without Grafana's own menus. vars become dashboard variables (var-name=value); from is
    where its time range starts (a time in milliseconds, or Grafana's "now-1h"). The address stays the same from one
    refresh to the next, so the frame isn't loaded again. */
function liveGrafanaSrc(uid, vars, from, kiosk) {
  const g = LIVE.grafana;
  if (!g || !g.url || !uid) return '';
  const q = [];
  if (kiosk !== false) q.push('kiosk');
  q.push('theme=' + (typeof resolvedTheme === 'function' ? resolvedTheme() : 'light'), 'from=' + encodeURIComponent(from || 'now-1h'), 'to=now', 'refresh=30s');
  for (const k of Object.keys(vars || {})) if (vars[k]) q.push('var-' + encodeURIComponent(k) + '=' + encodeURIComponent(vars[k]));
  return `${g.url}/d/${encodeURIComponent(uid)}?${q.join('&')}`;
}
/** A dashboard in a frame, with a link that opens it in Grafana itself. The frame can run Grafana's own scripts and
    nothing else: it can't move Studio's page to another address. */
function liveGrafanaHTML(id, title, uid, vars, from) {
  const src = liveGrafanaSrc(uid, vars, from);
  if (!src) return '';
  return `<div class="graf"><iframe id="${id}" class="graf-frame" title="${esc(title)}" src="${esc(src)}" loading="lazy" referrerpolicy="no-referrer" sandbox="allow-scripts allow-same-origin allow-forms allow-popups"></iframe>
    <p class="xsmall muted graf-foot">From Grafana at <span class="mono">${esc(LIVE.grafana.url)}</span>. <a href="${esc(liveGrafanaSrc(uid, vars, from, false))}" target="_blank" rel="noopener noreferrer">Open in Grafana</a></p></div>`;
}
/** The Cluster page's card: how busy each machine really is. */
function liveMachineMetricsHTML() {
  if (!LIVE.grafana) return '';
  return `<section class="card card-pad" id="live-machine-metrics" style="margin-top:16px"><h2 class="panel-title">Machine use</h2>
    ${liveGrafanaHTML('graf-machines', 'Machine use, from Grafana', LIVE.grafana.machines, {}, 'now-1h')}</section>`;
}
/** A task's Metrics tab: the task dashboard, told which task this is and where it runs, from when it was created. */
function liveTaskMetricsHTML(name, t) {
  const place = (LIVE.places || {})[name] || {};
  const made = t.created ? Date.parse(t.created) : NaN;
  const vars = { task: name, atespace: LIVE.atespace, session: t.session, machine: place.machine };
  return `<h2 id="live-metrics-h" class="sr-only">Metrics</h2>${liveGrafanaHTML('graf-task', `Metrics of ${name}, from Grafana`, LIVE.grafana.task, vars, isNaN(made) ? 'now-1h' : String(made))}`;
}
