"use strict";
const $ = (s) => document.querySelector(s),
  esc = (v) =>
    String(v ?? "—").replace(
      /[&<>"']/g,
      (k) =>
        ({
          "&": "&amp;",
          "<": "&lt;",
          ">": "&gt;",
          '"': "&quot;",
          "'": "&#39;",
        })[k],
    );
const views = {
  overview: "Overview",
  connections: "Connections",
  schemas: "Databases & schemas",
  tables: "Collections & tables",
  query: "Query console",
  advisor: "Performance advisor",
  slow: "Slow queries",
  indexes: "Indexes",
  replication: "Replication & HA",
  security: "Users & security",
  favorites: "Favorites",
  audit: "Audit log",
  settings: "Settings & about",
};
const groups = {
  overview: "Workspace",
  schemas: "Explore",
  advisor: "Observe",
  security: "Manage",
};
const paths = [
  "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  "M6 4v6m5-6v6M3 10h11v2a5 5 0 0 1-10 0zM9 17v4h10V8",
  "M3 6C3 1 21 1 21 6S3 11 3 6V18C3 23 21 23 21 18V6M3 12C3 17 21 17 21 12",
  "M3 4h18v16H3zM3 10h18M3 15h18M10 10v10",
  "M4 6l6 6-6 6M13 18h7",
  "M2 12h5l3-8 4 16 3-8h5",
  "M12 3a9 9 0 1 1-.01 0M12 7v5l4 2",
  "M4 5h16M4 12h16M4 19h16M8 3v4M15 10v4M11 17v4",
  "M3 4h8v6H3zM13 14h8v6h-8zM7 10v7h6M11 7h6v7",
  "M12 2l9 4v5q0 7-9 11Q3 18 3 11V6zM8 12l3 3 5-6",
  "M5 3h14v18l-7-5-7 5z",
  "M5 3h14v18H5zM9 8h6M9 12h6M9 16h4",
  "M3 6h18M3 12h18M3 18h18M8 4v4m8 2v4m-6 2v4",
];
let state,
  reports = {},
  previousReports = {},
  current,
  object,
  view,
  filter,
  pending = 0,
  result,
  lastRead,
  busy = false,
  refreshID = 0;
const pill = (v) => `<span class="pill">${esc(v)}</span>`,
  box = (title, html) =>
    `<article class="box"><h2>${esc(title)}</h2>${html}</article>`,
  empty = (s) => `<div class="empty">${esc(s)}</div>`;
function link(v, text, t = "", o = "", f = "") {
  return `<a href="#${v}/${encodeURIComponent(t)}/${encodeURIComponent(o)}/${encodeURIComponent(f)}">${esc(text)}</a>`;
}
const button = (action, label, value = "", cls = "") =>
  `<button class="${cls}" data-act="${action}" data-key="${esc(value)}">${esc(label)}</button>`;
function table(cols, rows, msg = "No matching records yet.") {
  return rows.length
    ? `<div class="scroll" role="region" aria-label="${esc(cols[0])} results" tabindex="0"><table><thead><tr>${cols.map((c) => `<th scope="col">${esc(c)}</th>`).join("")}</tr></thead><tbody>${rows.map((r) => `<tr>${r.map((c) => `<td>${c ?? "—"}</td>`).join("")}</tr>`).join("")}</tbody></table></div>`
    : empty(msg);
}
const opts = (values, v) =>
  values
    .map(
      ([id, name]) =>
        `<option value="${esc(id)}"${id === v ? " selected" : ""}>${esc(name)}</option>`,
    )
    .join("");
const date = (t) => new Date(t * 1000).toLocaleString(),
  bytes = (n) =>
    n == null || n < 0
      ? "Unknown"
      : n > 1048576
        ? (n / 1048576).toFixed(1) + " MiB"
        : (n / 1024).toFixed(1) + " KiB";
const admin = () => state.Role === "admin",
  operator = () => state.Role !== "viewer",
  audit = () => [...(state.Audit || [])].reverse();
function message(v, bad = false) {
  $("#notice").textContent = v;
  $("#notice").className = bad ? "error" : "";
}
function signout() {
  $("aside").classList.remove("open");
  pending++;
  state = null;
  reports = {};
  previousReports = {};
  lastRead = result = null;
  refreshID++;
  $("#shell").hidden = true;
  $("#signin").hidden = false;
  $("#page").replaceChildren();
  $("#login").reset();
  $("dialog").close();
  if ($("#localAuth").hidden) $("#sso").focus(); else $("#login input").focus();
}
async function api(Action, data = {}) {
  if (!navigator.onLine) throw Error("Browser offline. Reconnect and refresh to check the latest data.");
  const res = await fetch("/api", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-SchemaAtlas": "1",
      "X-CSRF": state?.CSRF || "",
    },
    body: JSON.stringify({ Action, ...data }),
  });
  const obj = await res.json().catch(() => { throw Error("Unexpected server response. Check the gateway and retry."); });
  if (res.status === 401 && Action !== "login") signout();
  if (!res.ok) throw Error(obj.error || "Service unavailable");
  return obj;
}
function objects(t) {
  return reports[t.ID]?.Objects || [];
}
const rowsAll = () =>
  state.Targets.flatMap((t) => objects(t).map((o) => ({ t, o })));
async function refresh() {
  const id = ++refreshID;
  message("Refreshing inventory…");
  const next = await api("state");
  if (id !== refreshID) return;
  state = next;
  const cache = {};
  await Promise.all(
    state.Targets.map(async (t) => {
      if (t.Disabled) {
        cache[t.ID] = { error: "Disabled by administrator" };
        return;
      }
      try {
        cache[t.ID] = {
          ...(await api("discover", { Target: t.ID })),
          at: Date.now(),
        };
      } catch (e) {
        cache[t.ID] = { error: e.message };
      }
    }),
  );
  if (id !== refreshID) return;
  previousReports = reports;
  reports = cache;
  render();
}
function startState() {
  $("#signin").hidden = true;
  $("#shell").hidden = false;
  $("nav").innerHTML = Object.entries(views)
    .map(
      ([v, n], i) =>
        `${groups[v] ? `<small>${groups[v]}</small>` : ""}<a href="#${v}" data-view="${v}"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="${paths[i]}"/></svg>${n}</a>`,
    )
    .join("");
  $("footer").innerHTML =
    `<small>SchemaAtlas v${esc(state.Version)}<br>Read-only database access</small>`;
  $("#banner").textContent = state.Demo
    ? "Synthetic demo · Isolated sample databases. All measurements on this page refer to the lab."
    : "";
  return refresh();
}
function allSlow() {
  const groups = new Map();
  for (const e of audit().filter(
    (e) =>
      e.Action === "read" && e.Result === "Completed" && e.MS >= state.Slow,
  )) {
    const k = e.Target + e.Fingerprint;
    if (!groups.has(k)) groups.set(k, { ...e, times: [] });
    groups.get(k).times.push(e.MS);
  }
  return [...groups.values()];
}
// Keep one successful observation for comparison. Never persist inventory in a browser.
function observedFindings() {
  const list = [];
  for (const t of state.Targets) {
    if (t.Disabled || !reports[t.ID] || reports[t.ID].error) continue;
    const report = reports[t.ID], m = report.Metrics || {};
    function review(key, title, evidence, risk, change, verify, o, confidence = "Medium") {
      list.push({
        id: t.ID + "/" + key + (o ? "/" + o.Name : ""), t, o: o?.Name,
        title, severity: "Review", evidence, risk, confidence, change, verify,
        rollback: "Diagnostic only. Keep the prior configuration and restore it if a separately approved change regresses this measure.",
      });
    }
    if (m.LockWaits > 0)
      review("waits","Sessions waiting for locks",m.LockWaits + " visible sessions waiting on a lock.",
        "Blocked reads can exceed the query deadline.","Review transaction duration with the database owner before intervening.",
        "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'");
    if (m.MaxConnections > 0 && m.Connections >= .85 * m.MaxConnections)
      review("capacity","Connection capacity pressure",m.Connections + " of " + m.MaxConnections + " server connection slots observed.",
        "New clients may be refused. This is server utilization, not client pool saturation.",
        "Compare active and idle sessions before changing the pool size.",
        "SELECT count(*), current_setting('max_connections') FROM pg_stat_activity WHERE backend_type = 'client backend'");
    const prev = previousReports[t.ID];
    if (report.Backup === "Overdue" || report.Backup === "Failed")
      review("backup","Backup needs attention","Reported backup status " + report.Backup,
        "Recovery objectives may be missed.","Review the backup job and restore a disposable copy.",
        "Compare the latest successful recovery point with the approved schedule.");
    for (const obj of objects(t)) {
      const old = prev?.Objects?.find(x => x.Name === obj.Name && x.Database === obj.Database);
      if (old && old.Bytes > 0 && obj.Bytes >= old.Bytes * 1.25 && obj.Bytes - old.Bytes >= 1048576)
        review("growth","Storage growth since refresh",old.Bytes + " to " + obj.Bytes + " bytes between inventory samples.",
          "Capacity projections need a longer time window.","Compare size changes with planned imports and index builds.",
          "Refresh inventory and check the reported byte count.",obj);
      if (old && old.Fields?.length && obj.Fields?.length && JSON.stringify(old.Fields) !== JSON.stringify(obj.Fields))
        review("schema","Observed fields changed","The field list for " + obj.Name + " changed between refreshes.",
          "Sampling or permissions may alter the observed fields.","Compare with the expected schema and migration log before taking action.",
          "Repeat discovery using the same reader identity.",obj,"Low");
      if (t.Type === "postgres" && m.StatsAgeDays >= 30 && obj.Count >= 1000) {
        const unused = (obj.Indexes || []).filter(i => i.Scans === 0 && i.Valid && !i.Unique && !i.Partial && !i.Expression);
        if (unused.length) review("unused","Index usage needs review",unused.map(i=>i.Name).join(", ") + " reported zero scans. Database statistics age is " + m.StatsAgeDays + " days.",
          "The index may be recent or used by infrequent reports. Statistics age is not index age.",
          "Check creation time, constraints and a full workload cycle. Do not drop automatically.",
          "SELECT indexrelname, idx_scan FROM pg_stat_user_indexes",obj,"Low");
      }
    }
    const reads = audit().filter(e => e.Target === t.ID && ["read","export","explain"].includes(e.Action));
    const tooLarge = reads.find(e => e.Result === "Request Entity Too Large" || e.Result === "Content Too Large");
    if (tooLarge) review("oversize","Result exceeded a safety limit",tooLarge.Action + " rejected at " + date(tooLarge.At),
      "Large responses increase memory and transfer costs.","Reduce the page size or use a more selective read.",
      "Repeat the bounded read and confirm a successful audit entry.");
    const latest = new Map();
    for (const e of reads) if (e.Fingerprint && e.Result === "Completed" && !latest.has(e.Fingerprint)) latest.set(e.Fingerprint,e);
    for (const e of latest.values()) {
      if (t.Type !== "postgres" || !/\bSort\b/.test(e.Plan || "") || !/Seq Scan/.test(e.Plan) || !e.Field) continue;
      const obj = objects(t).find(x=>x.Name === e.Object);
      if (obj && !obj.Indexes?.some(i=>i.Keys?.[0] === e.Field))
        review("sort","Sort after sequential scan",e.Plan,
          "The portal also orders by physical row position. A sort alone does not justify an index.",
          "Compare the filtered row count and sort costs with the application workload.",
          "Run Explain with a representative read and compare plan nodes.",obj,"Low");
    }
  }
  return list;
}
function findings() {
  const f = observedFindings();
  for (const t of state.Targets) {
    if (t.Disabled) continue;
    if (!t.TLS)
      f.push({
        t,
        id: t.ID + "/tls",
        severity: "Medium",
        title: "Transport encryption off",
        evidence: `${t.Type} is configured with TLS disabled.`,
        risk: "Traffic can be observed on the database network. A missing CA can interrupt access.",
        change:
          "Install a trusted server certificate and CA, then set TLS: true for this connection.",
        rollback:
          "Restore the earlier settings through Helm after isolating the service.",
        verify: "Run Test connection and check Users & security.",
        confidence: "High",
      });
    if (reports[t.ID]?.error)
      f.push({
        t,
        id: t.ID + "/health",
        severity: "High",
        title: "Inventory unavailable",
        evidence: reports[t.ID].error,
        risk: "New health observations cannot be collected.",
        change:
          "Inspect the Secret reference, database grants, TLS trust and DNS.",
        rollback: "Restore the previous Secret version or service endpoint.",
        verify: "Run Test connection and refresh inventory.",
        confidence: "High",
      });
  }
  for (const q of allSlow()) {
    const t = state.Targets.find((t) => t.ID === q.Target);
    if (!t) continue;
    f.push({
      t,
      o: q.Object,
      id: t.ID + "/" + q.Fingerprint,
      severity: "Review",
      title: "Slow portal read",
      evidence: `${q.times.length} reads ≥ ${state.Slow} ms. Latest ${q.MS} ms including connection setup. Fingerprint ${q.Fingerprint}.`,
      risk: "Users wait longer for results. A new index could increase write costs.",
      change:
        "Compare query plans and connection latency before adding any index.",
      rollback: "Diagnostic only. No database change.",
      verify: t.Spec.Example.replace("{object}", q.Object),
      confidence: "Medium",
    });
  }
  const seen = new Set();
  for (const e of audit()) {
    if (
      !e.Field ||
      !e.Plan ||
      !["read", "explain"].includes(e.Action) ||
      !/(COLLSCAN|Seq Scan)/.test(e.Plan)
    )
      continue;
    const t = state.Targets.find((t) => t.ID === e.Target);
    if (!t) continue;
    const obj = objects(t).find((o) => o.Name === e.Object);
    const name = `idx_${e.Object}_${e.Field}`.slice(0, 60),
      id = t.ID + "/scan/" + e.Object + "/" + e.Field;
    if (!obj || seen.has(id) || !/^[a-zA-Z_][a-zA-Z_0-9]*$/.test(e.Field))
      continue;
    seen.add(id);
    const pg = t.Type === "postgres";
    const existing = obj.Indexes?.some((i) =>
      pg
        ? i.Keys?.[0] === e.Field
        : String(i.Keys).includes("{" + e.Field + " "),
    );
    const verify = pg
      ? `EXPLAIN SELECT * FROM public."${e.Object}" WHERE "${e.Field}" = '<representative value>';`
      : `db.getCollection("${e.Object}").find({"${e.Field}": "<representative value>"}).explain("executionStats")`;
    f.push({
      t,
      id,
      o: e.Object,
      title: existing ? "Planner chose a scan" : "Review an unindexed filter",
      severity: "Review",
      confidence: "Medium",
      evidence: `${e.Plan} · ${e.Field} equality filter · ${obj.Count < 0 ? "unknown" : obj.Count} rows or documents · ${date(e.At)}. ${existing ? "A candidate index exists." : "No matching leading key was reported."}`,
      risk: "A full scan can be optimal for small tables. Additional indexes consume storage and increase write costs. Check selectivity on representative data first.",
      change: existing
        ? "Compare index and scan costs before changing anything."
        : pg
          ? `CREATE INDEX CONCURRENTLY "${name}" ON public."${e.Object}" ("${e.Field}");`
          : `db.getCollection("${e.Object}").createIndex({"${e.Field}":1},{name:"${name}"})`,
      rollback: existing
        ? "No change required."
        : pg
          ? `Only if this review created it, DROP INDEX CONCURRENTLY public."${name}";`
          : `Only if this review created it, db.getCollection("${e.Object}").dropIndex("${name}")`,
      verify,
    });
  }
  for (const { t, o } of rowsAll()) {
    const keys = new Map();
    for (const i of o.Indexes || []) {
      if (
        !Array.isArray(i.Keys) ||
        !i.Keys.length ||
        i.Expression ||
        i.Partial ||
        i.Unique
      )
        continue;
      const key = JSON.stringify(i.Keys);
      if (keys.has(key))
        f.push({
          t,
          o: o.Name,
          id: t.ID + "/duplicate/" + o.Name + "/" + i.Name,
          severity: "Review",
          title: "Overlapping index keys",
          evidence: `${i.Name} and ${keys.get(key)} have the same visible key list ${key}.`,
          risk: "These indexes may differ in ordering or dependencies. Removing either could slow queries.",
          change:
            "Compare both index definitions and observation windows. Do not drop automatically.",
          rollback: "Save the original definition before any reviewed change.",
          verify:
            "SELECT indexname, indexdef FROM pg_indexes WHERE schemaname = current_schema();",
          confidence: "Medium",
        });
      keys.set(key, i.Name);
    }
  }
  for (const t of state.Targets) {
    const lag = (reports[t.ID]?.Members || []).filter((m) => m.Lag > 10000);
    if (lag.length)
      f.push({
        t,
        id: t.ID + "/lag",
        severity: "High",
        title: "Replica lag exceeds 10 seconds",
        confidence: "High",
        evidence: lag.map((m) => m.Name + " · " + m.Lag + " ms").join(", "),
        risk: "Secondary reads can see delayed changes.",
        change:
          "Investigate storage capacity, replication traffic and slow members. Keep critical reads on the primary.",
        rollback: "Restore the previous read preference after lag stabilizes.",
        verify: "rs.status().members.map(m=>[m.name,m.optimeDate])",
      });
  }
  return f;
}
function overview() {
  const targets = state.Targets,
    all = rowsAll(),
    ok = targets.filter((t) => reports[t.ID]?.at),
    measured = all.filter((x) => x.o.Bytes >= 0),
    active = targets.filter((t) => reports[t.ID]?.Metrics?.Active != null),
    f = findings();
  const lag = targets
    .flatMap((t) => reports[t.ID]?.Members || [])
    .map((m) => m.Lag)
    .filter(Number.isFinite);
  const kpis = [
    [
      "Healthy connections",
      `${ok.length} / ${targets.length}`,
      "connections",
      "Responded to discovery",
    ],
    [
      "Databases",
      new Set(all.map(({ t, o }) => t.ID + o.Database)).size,
      "schemas",
      "Visible on approved targets",
    ],
    [
      "Active queries",
      active.length
        ? active.reduce((n, t) => n + reports[t.ID].Metrics.Active, 0)
        : "Unknown",
      "connections",
      `Reporting connections · ${active.length}`,
      "active",
    ],
    [
      "Slow reads",
      allSlow().reduce((n, q) => n + q.times.length, 0),
      "slow",
      `Portal reads ≥ ${state.Slow} ms`,
    ],
    [
      "Storage",
      measured.length
        ? bytes(measured.reduce((n, r) => n + r.o.Bytes, 0))
        : "Unknown",
      "schemas",
      `${measured.length} objects reporting bytes`,
      "storage",
    ],
    [
      "Replication lag",
      lag.length ? Math.max(...lag) + " ms" : "Unknown",
      "replication",
      lag.length
        ? "Largest reported secondary delay"
        : "No measured lag available",
    ],
    [
      "Backup status",
      "Unknown",
      "replication",
      "No verified backup feed",
      "backups",
    ],
    [
      "Advisor findings",
      f.filter((q) => !decision(q)).length,
      "advisor",
      `${f.filter((q) => q.severity === "High" && !decision(q)).length} high priority`,
      "open",
    ],
  ];
  const grid = kpis
    .map(
      ([title, n, v, def, filter]) =>
        `<a class="card" href="#${v}///${filter || ""}"><div class="row"><span>${title}</span><span aria-hidden="true">↗</span></div><strong>${esc(n)}</strong><small>${esc(def)}</small></a>`,
    )
    .join("");
  return (
    `<div class="grid">${grid}</div>` +
    box("Database inventory", targetList(targets, false)) +
    `<div class="split">${box(
      "Advisor by severity",
      ["High", "Medium", "Review"]
        .map((s) => {
          const n = f.filter((q) => q.severity === s && !decision(q)).length;
          return `<div class="row">${link("advisor", s, "", "", s)}<b>${n}</b></div><progress value="${n}" max="${Math.max(1, f.length)}"></progress>`;
        })
        .join(""),
    )}${box(
      "Latest activity",
      audit()
        .slice(0, 4)
        .map(
          (e) =>
            `<p>${link("audit", e.Action, e.Target)} · ${esc(e.Target || e.User)}<small>${date(e.At)} · ${esc(e.Result)}</small></p>`,
        )
        .join("") || empty("No activity yet."),
    )}</div>`
  );
}
function targetList(list, controls) {
  return table(
    [
      "Connection",
      "Engine",
      "Environment",
      "Health",
      "Active queries",
      "Last sync",
      "Explore",
    ],
    list.map((t) => {
      const r = reports[t.ID] || {};
      return [
        link("connections", t.ID, t.ID),
        esc(t.Type),
        esc(t.Environment),
        r.error
          ? `<span class="error">${esc(r.error)}</span>`
          : pill("Healthy"),
        esc(r.Metrics?.Active ?? "Unknown"),
        r.at ? new Date(r.at).toLocaleTimeString() : "—",
        controls
          ? t.Disabled
            ? "Enable before testing"
            : button("test", "Test", t.ID)
          : link("schemas", "Browse", t.ID),
      ];
    }),
    "No reporting connections. Configure an approved target or refresh inventory.",
  );
}
function connections() {
  const list = state.Targets.filter(
    (t) =>
      (!current || t === current) &&
      (filter !== "active" || reports[t.ID]?.Metrics?.Active != null),
  );
  return (
    box("Connection health", targetList(list, true)) +
    list
      .map((t) =>
        box(
          t.ID,
          `<p>${esc(t.Type)} · ${esc(t.Database)} · ${esc(t.Environment)}</p>${t.Spec.Capabilities.map(pill).join("")}${t.Public ? '<p role="note">Public endpoint · TLS and address restrictions apply. Prefer a private link.</p>' : ""}<p>Credential reference ${t.Ready ? "mounted" : "missing"}${admin() ? ` · ${esc(t.Ref)} · ${esc(t.Host)}` : ""}. TLS ${t.TLS ? "on" : "off"}. Read-only. ${t.Timeout} ms · ${t.Rows} rows.</p>${admin() ? (t.Catalog ? button("add", "Add connection", t.ID) : `<div class="actions">${button("label", "Edit label", t.ID)}${button(t.Disabled ? "enable" : "disable", t.Disabled ? "Enable" : "Disable", t.ID)}</div>`) : "<small>Only administrators can change this connection.</small>"}`,
        ),
      )
      .join("") +
    box(
      "Add or change a target",
      "<p>For safety, an administrator registers each host and Secret in the Helm connections list. Set availableToAdd to true for a staged connection. Refresh here and select Add connection after review. Credentials cannot be entered in the browser.</p>",
    )
  );
}
function inventory() {
  const list = rowsAll().filter(
    ({ t, o }) =>
      (!current || current === t) &&
      (!object || o.Name === object) &&
      (filter !== "storage" || o.Bytes >= 0),
  );
  return (
    box(
      "Visible objects",
      table(
        [
          "Database",
          "Object",
          "Engine",
          "Kind",
          "Rows / docs",
          "Storage",
          "Indexes",
          "Owner",
        ],
        list.map(({ t, o }) => [
          link("schemas", o.Database, t.ID),
          link("tables", o.Name, t.ID, o.Name),
          esc(t.Type),
          o.Kind,
          o.Count < 0 ? "Unknown" : o.Count,
          bytes(o.Bytes),
          link("indexes", String(o.Indexes?.length || 0), t.ID, o.Name),
          esc(o.Owner || "Unknown"),
        ]),
        "No visible objects in this scope.",
      ),
    ) +
    "<small>SQL counts are engine estimates. MongoDB counts come from collection statistics. Cache size is not inferred from a sample.</small>"
  );
}
function pick() {
  return `<div class="actions"><label>Object<select id="object">${opts(
    rowsAll().map(({ t, o }) => [t.ID + "/" + o.Name, t.ID + " / " + o.Name]),
    current.ID + "/" + object,
  )}</select></label>${button("favorite", state.Preferences.Favorites?.[current.ID + "/" + object] ? "★ Remove favorite" : "☆ Add favorite", current.ID + "/" + object)}${link(view === "query" ? "tables" : "query", view === "query" ? "Browse rows" : "Open console", current.ID, object)}</div>`;
}
function queryPage() {
  if (!current || !object) return inventory();
  const o = objects(current).find((o) => o.Name === object);
  if (!o)
    return (
      empty(
        "Object unavailable. Refresh inventory or select another connection.",
      ) + inventory()
    );
  const sample = current.Spec.Example.replace("{object}", object);
  const editor =
    view === "query"
      ? `<label>Read statement<textarea rows="3" spellcheck="false" id="sql">${esc(state.Preferences.Saved?.[current.ID + "/" + object] || sample)}</textarea></label><pre id="syntax" aria-label="Syntax preview"></pre><p>${esc(current.Spec.Help)} Writes, scripts and transaction controls are blocked.</p>`
      : `<p>${esc((o.Fields || []).join("   ·   "))}</p>${link("indexes", "Inspect indexes", current.ID, object)}`;
  return (
    box(
      view === "query" ? "Bounded read" : o.Kind + " details",
      pick() +
        editor +
        `<div class="actions"><label>Find in sample<input id="search" type="search" placeholder="Filter visible fields"></label><label>Rows<input id="limit" type="number" min="1" max="${current.Rows}" value="${Math.min(10, current.Rows)}"></label><label>Timeout (ms)<input id="timeout" type="number" min="1" max="${current.Timeout}" value="${current.Timeout}"></label></div><div class="actions">${button("run", view === "query" ? "Run read" : "Filter rows", "", "primary")}${view === "query" ? (current.Spec.Capabilities.includes("explain") ? button("explain", "Explain") : "<small>This engine has no query planner.</small>") + button("save", "Save template") : ""}${operator() ? button("export", "Export filtered JSON") : "<small>Export requires operator or admin.</small>"}</div><small>Search, sort and export cover the bounded sample of up to ${current.Rows} rows. Sensitive fields are masked. A new request may see changed data.</small>`,
    ) +
    `<div id="output"></div>` +
    (view === "query"
      ? box(
          "Recent query history",
          auditTable(
            audit()
              .filter(
                (e) =>
                  e.Target === current.ID &&
                  e.Object === object &&
                  ["read", "explain"].includes(e.Action),
              )
              .slice(0, 8),
          ),
        )
      : "")
  );
}
function decision(f) {
  const d = state.Decisions?.[f.id];
  return d && (!d.Until || d.Until > Date.now() / 1000) ? d : null;
}
function reviewSummary(f, d) {
  if (!d) return "Open · Manual review only";
  if (d.Status !== "reviewed") return esc(d.Status + " · " + d.Reason);
  const samples = audit().filter(e => e.Action === "read" && e.Result === "Completed" &&
    e.Target + "/" + e.Fingerprint === f.id && e.At > d.ReviewedAt);
  const label = "External change recorded · " + d.Reason;
  if (!d.Samples) return esc(label);
  const base = " · Before " + d.BaselineMS + " ms (" + d.Samples + " reads)";
  if (!samples.length) return esc(label + base + " · Awaiting comparable reads");
  const mean = Math.round(samples.reduce((a, e) => a + e.MS, 0) / samples.length);
  return esc(label + base + " · After " + mean + " ms (" + samples.length + " reads) · Observed means, including connection time.");
}
function advisor() {
  const list = findings().filter(
    (f) =>
      (!current || f.t === current) &&
      (!object || f.o === object) &&
      (!filter ||
        (filter === "open"
          ? !decision(f)
          : filter === f.severity && !decision(f))),
  );
  return (
    `<div class="actions">${link("advisor", "All findings")} ${link("advisor", "Open", "", "", "open")} ${link("slow", "Slow reads")}</div>` +
    (list
      .map((f) => {
        const d = decision(f);
        return box(
          f.title,
          `<div class="row">${link(f.o ? "query" : "connections", f.t.ID + (f.o ? " / " + f.o : ""), f.t.ID, f.o)} ${pill(f.severity)} ${pill(f.confidence + " confidence")}</div><dl>${[
            ["Evidence", f.evidence],
            ["Impact & risk", f.risk],
            ["DBA review", f.change],
            ["Rollback", f.rollback],
            ["Verify", f.verify],
          ]
            .map(([k, v]) => `<dt>${k}</dt><dd>${esc(v)}</dd>`)
            .join(
              "",
            )}</dl><p>${reviewSummary(f, d)}</p><div class="actions">${button("copy", "Copy guidance", f.id)}${operator() ? (d ? button("reopen", "Reopen", f.id) : button("dismiss", "Dismiss", f.id) + button("snooze", "Snooze 24h", f.id) + button("reviewed", "Record external change", f.id)) : "<small>Only operators and administrators can change review status.</small>"}</div>`,
        );
      })
      .join("") ||
      empty(
        "No findings in this scope. Missing telemetry does not prove good health.",
      ))
  );
}
function auditTable(list) {
  return table(
    [
      "Time",
      "User",
      "Action",
      "Connection",
      "Object",
      "Result",
      "Duration",
      "Rows",
    ],
    list.map((e) => [
      date(e.At),
      esc(e.User),
      esc(e.Action),
      e.Target ? link("connections", e.Target, e.Target) : "—",
      e.Object && e.Target ? link("tables", e.Object, e.Target, e.Object) : "—",
      esc(e.Result),
      e.MS ? e.MS + " ms" : "—",
      e.Fingerprint ? e.Rows : "—",
    ]),
  );
}
function extra() {
  const targets = state.Targets.filter((t) => !current || current === t),
    scope = rowsAll().filter(
      (x) => targets.includes(x.t) && (!object || object === x.o.Name),
    );
  switch (view) {
    case "slow":
      return box(
        "Fingerprints",
        `<p>Portal reads at or above ${state.Slow} ms including driver setup. Durations in milliseconds. Server-side scan counts are unavailable.</p>` +
          table(
            [
              "Fingerprint",
              "Object",
              "Count",
              "Median",
              "p95",
              "Last rows",
              "Last seen",
              "Investigate",
            ],
            allSlow()
              .filter((q) => !current || q.Target === current.ID)
              .map((q) => {
                const n = q.times.sort((a, b) => a - b),
                  half = n.length / 2;
                return [
                  esc(q.Fingerprint),
                  link("query", q.Object, q.Target, q.Object),
                  n.length,
                  (n[Math.ceil(half) - 1] + n[Math.floor(half)]) / 2,
                  n[Math.ceil(n.length * 0.95) - 1],
                  q.Rows,
                  date(q.At),
                  link("advisor", "Advisor", q.Target, q.Object),
                ];
              }),
            "No slow reads recorded in the visible audit window.",
          ),
      );
    case "indexes":
      return (
        box(
          "Index inventory",
          table(
            ["Object", "Name", "Definition", "Storage", "Scans", "Status"],
            scope.flatMap(({ o, t }) =>
              (o.Indexes || []).map((i) => [
                link("tables", o.Name, t.ID, o.Name),
                esc(i.Name),
                esc(i.Keys),
                bytes(i.Bytes),
                esc(i.Scans ?? "Unknown"),
                i.Valid == null ? "Unknown" : i.Valid ? "Valid" : "Invalid",
              ]),
            ),
            "No indexes reported.",
          ),
        ) + inventory()
      );
    case "replication":
      return (
        box(
          "Member discovery",
          table(
            ["Connection", "Member", "Role", "Lag", "Last backup"],
            targets.flatMap((t) =>
              (reports[t.ID]?.Members || [{}]).map((m) => [
                link("connections", t.ID, t.ID),
                esc(m.Name || "Unknown"),
                esc(m.Role || "Unknown") +
                  (m.Healthy === false ? " · Unhealthy" : ""),
                Number.isFinite(m.Lag) ? m.Lag + " ms" : "Unknown",
                esc(reports[t.ID]?.Backup || "Unknown"),
              ]),
            ),
          ),
        ) +
        "<p>MongoDB reads use the primary. Membership comes from topology discovery. Lag uses member operation timestamps when available. Successful restore points require independent evidence.</p>"
      );
    case "security":
      return (
        box(
          "Access and transport",
          `<p>Signed in as ${esc(state.User)} · ${esc(state.Role)}. Session expires ${date(state.Expires)}. Portal TLS ${state.Secure ? "enabled" : "disabled"}. Database writes are disabled for all roles.</p>` +
            table(
              [
                "Connection",
                "TLS",
                "Credential",
                "Database identity",
                "Actions",
              ],
              targets.map((t) => [
                link("connections", t.ID, t.ID),
                t.TLS ? (reports[t.ID]?.at ? "Verified on connection" : "Configured · unverified") : "Off · review",
                t.Ready ? "Mounted" : "Missing",
                esc(reports[t.ID]?.Users?.[0]?.Name || "Not reported"),
                link("advisor", "Review", t.ID),
              ]),
            ),
        ) +
        box(
          "Recent security events",
          auditTable(
            audit()
              .filter(
                (e) =>
                  ["login", "logout", "disable", "enable", "label"].includes(
                    e.Action,
                  ) || e.Result === "Forbidden",
              )
              .slice(0, 12),
          ),
        )
      );
    case "favorites":
      return (
        box(
          "Favorite objects",
          table(
            ["Object", "Actions"],
            Object.keys(state.Preferences.Favorites || {}).map((k) => [
              link("tables", k, ...k.split("/")),
              button("favorite", "Remove", k),
            ]),
            "Star an object in Collections & tables.",
          ),
        ) +
        box(
          "Saved query templates",
          table(
            ["Object", "Template", "Actions"],
            Object.entries(state.Preferences.Saved || {}).map(([k, v]) => [
              link("query", k, ...k.split("/")),
              esc(v),
              button("forget", "Remove", k),
            ]),
            "Save a safe template from the query console.",
          ),
        )
      );
    case "audit":
      return box(
        "Activity history",
        `<div class="actions"><label>Filter history<input type="search" id="history" placeholder="User, action, result"></label>${operator() ? button("exportaudit", "Export audit JSON") : "<small>Viewers see only their own events. Export requires operator access.</small>"}</div><div id="auditRows">${auditTable(audit().filter((e) => !current || current.ID === e.Target))}</div>`,
      );
    case "settings":
      return (
        box(
          "SchemaAtlas " + state.Version,
          `<p>Unified Database Portal · Independent software. No affiliation with any database vendor.</p><p>${state.Shared ? "Shared PostgreSQL metadata" : "Single-instance file metadata"} · last ${state.Retention} events, up to ${state.Days} days. Sensitive column names and nested values are masked. Only reviewed templates may be saved. Limits are configured through Helm.</p>${button("theme", "Switch theme")} ${link("connections", "Connection limits")}`,
        ) +
        box(
          "Adapter coverage",
          table(
            ["Engine", "Build status", "Current observation"],
            [
              ...Object.keys(state.Adapters),
              "sql server",
              "oracle",
              "sqlite",
              "cassandra",
              "scylladb",
              "elasticsearch",
              "opensearch",
              "clickhouse",
              "dynamodb",
              "bigquery",
              "snowflake",
              "cosmos db",
            ].map((x) => [
              x,
              Object.hasOwn(state.Adapters,x)
                ? "Implemented · see certification report"
                : "Planned",
              state.Targets.filter((t) => t.Type === x && reports[t.ID]?.at)
                .map((t) => link("schemas", t.ID, t.ID))
                .join(" ") || "No live observation",
            ]),
          ),
        )
      );
  }
}
function render() {
  if (!state) return;
  pending++;
  lastRead = result = null;
  const [v, id, o, f] = location.hash
    .slice(1)
    .split("/")
    .map((k) => {
      try {
        return decodeURIComponent(k);
      } catch {
        return "";
      }
    });
  view = Object.hasOwn(views, v) ? v : "overview";
  current = state.Targets.find((t) => t.ID === id);
  object = o;
  filter = f;
  if (["query", "tables"].includes(view) && (!current || !object)) {
    const first = rowsAll().find(({ t }) => !current || current === t);
    if (first) {
      current = first.t;
      object = first.o.Name;
    }
  }
  document.documentElement.dataset.theme = state.Preferences.Theme || "light";
  document.querySelectorAll("nav a").forEach((a) => {
    if (a.dataset.view === view) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  });
  $("#trail").innerHTML =
    link("overview", "Workspace") +
    " / " +
    link(view, views[view]) +
    (current ? " / " + link("connections", current.ID, current.ID) : "") +
    (object ? " / " + esc(object) : "");
  $("#tools").innerHTML =
    `<span>${esc(state.User)} · ${esc(state.Role)}</span>${button("refresh", "Refresh")}${button("theme", state.Preferences.Theme === "dark" ? "Light" : "Dark")}${button("logout", "Sign out")}`;
  const age = state.Targets.map((t) => reports[t.ID]?.at).filter(Boolean);
  $("#title").innerHTML =
    `<div><h1>${views[view]}</h1><p id="fresh">${age.length ? "Inventory as of " + new Date(Math.min(...age)).toLocaleTimeString() : "No current inventory"} · Read-only</p></div>` +
    ([
      "connections",
      "schemas",
      "tables",
      "query",
      "advisor",
      "slow",
      "indexes",
      "replication",
      "security",
      "audit",
    ].includes(view)
      ? `<select id="target" aria-label="Filter by connection">${opts([["", "All connections"], ...state.Targets.map((t) => [t.ID, t.ID + " · " + t.Type])], current?.ID || "")}</select>`
      : "");
  message("");
  $("#page").innerHTML = (
    {
      overview,
      connections,
      schemas: inventory,
      tables: queryPage,
      query: queryPage,
      advisor,
    }[view] || extra
  )();
  if ($("#sql")) syntax();
  if (view === "tables" && $("#output")) read("read").catch(showError);
}
function syntax() {
  $("#syntax").innerHTML = esc($("#sql").value).replace(
    /\b(select|from|where|scan|match)\b/gi,
    "<mark>$1</mark>",
  );
}
function showError(e) {
  if (state) message(e.message, true);
}
function output(json = false) {
  const keys = [...new Set((result.Rows || []).flatMap((r) => Object.keys(r)))];
  $("#output").innerHTML = box(
    "Result",
    `<p>${esc(result.Plan || "")} ${result.Rows?.length ?? 0} rows · offset ${lastRead.Offset}</p>` +
      (result.Rows?.length
        ? (json
            ? `<pre>${esc(JSON.stringify(result.Rows, null, 2))}</pre>`
            : table(
                keys,
                result.Rows.map((row) => keys.map((k) => esc(row[k]))),
              )) +
          `<div class="actions">${lastRead.Offset ? button("prev", "Previous") : ""}${result.More ? button("next", "Next") : ""}${button(json ? "grid" : "json", json ? "Grid" : "JSON")}<label>Sort sample<select id="sort">${opts([["", "Default"], ...keys.map((k) => [k, k])], lastRead.Sort)}</select></label>${button("direction", lastRead.Desc ? "Descending" : "Ascending")}</div>`
        : result.Plan
          ? ""
          : empty("No matching rows.")),
  );
}
function download(data) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }),
  );
  a.download = "schema-atlas-" + view + ".json";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
}
async function read(action, override) {
  const Read = override || {
    Object: object,
    Query: $("#sql")?.value || "",
    Search: $("#search").value,
    Limit: Number($("#limit").value),
    Timeout: Number($("#timeout").value),
    Offset: 0,
    Sort: lastRead?.Sort || "",
    Desc: lastRead?.Desc || false,
  };
  const turn = ++pending;
  message("Reading…");
  if (action !== "export") $("#output").replaceChildren();
  const data = await api(action, { Target: current.ID, Read });
  if (turn !== pending) return;
  message("");
  if (action === "export") {
    download(data.Rows);
    message("Exported " + data.Rows.length + " filtered rows.");
    return;
  }
  result = data;
  lastRead = Read;
  output();
}
function ask(title, text, label) {
  const d = $("dialog"),
    i = $("dialog input");
  $("dialog h2").textContent = title;
  $("dialog p").textContent = text;
  $("dialog span").textContent = label;
  i.value = "";
  i.hidden = !label;
  i.required = !!label;
  return new Promise((resolve) => {
    d.onclose = () => resolve(d.returnValue === "yes" ? i.value.trim() : null);
    $("#decision").onsubmit = (e) => {
      e.preventDefault();
      d.close("yes");
    };
    $("#dismiss").onclick = () => d.close("no");
    d.returnValue = "";
    d.showModal();
  });
}
async function action(cmd, key) {
  message("");
  const Target = current?.ID,
    Key = key;
  let data = { Target, Key };
  switch (cmd) {
    case "refresh":
      return refresh();
    case "logout":
      await api("logout");
      signout();
      return;
    case "run":
      return read("read");
    case "export":
    case "explain":
      return read(cmd);
    case "next":
    case "prev":
      return read("read", {
        ...lastRead,
        Offset: Math.max(
          0,
          lastRead.Offset + (cmd === "next" ? 1 : -1) * lastRead.Limit,
        ),
      });
    case "json":
    case "grid":
      return output(cmd === "json");
    case "direction":
      return read("read", {
        ...lastRead,
        Desc: !lastRead.Desc,
        Offset: 0,
        Sort: lastRead.Sort || Object.keys(result.Rows[0])[0],
      });
    case "test":
      if (state.Targets.find((t) => t.ID === key)?.Disabled) {
        message("Enable this connection before testing.", true);
        return;
      }
      const diagnostic = await api(cmd, { Target: key, Key: "details" });
      message("Connection verified · " + key + " · " + diagnostic.LatencyMS + " ms · " + (diagnostic.TLS ? "TLS verified" : "Demo transport") + " · Server version " + diagnostic.ServerVersion);
      return;
    case "favorite":
      data.Value = state.Preferences.Favorites?.[key] ? "remove" : "add";
      break;
    case "theme":
      data.Value = state.Preferences.Theme === "dark" ? "light" : "dark";
      break;
    case "save":
      data = {
        Target,
        Key: Target + "/" + object,
        Value: $("#sql").value,
        Read: { Object: object },
      };
      break;
    case "add":
    case "label":
    case "enable":
    case "disable": {
      const val = await ask(
        cmd + " · " + key,
        "This updates the shared portal configuration. The database is unchanged.",
        cmd === "label" ? "Environment" : "",
      );
      if (val === null) return;
      await api(cmd, { Target: key, Value: val });
      return refresh();
    }
    case "dismiss":
    case "reviewed":
    case "snooze":
    case "reopen": {
      const val = await ask(
        cmd + " finding",
        cmd === "reviewed" ? "Record work already performed by your DBA. This portal never applies database changes. Enter a non-sensitive note." : "Enter a short, non-sensitive reason. Other users can see this decision.",
        "Reason",
      );
      if (!val) return;
      data.Target = key.split("/")[0];
      data.Value = val;
      break;
    }
    case "copy": {
      const f = findings().find((f) => f.id === key);
      await navigator.clipboard.writeText(
        [f.change, f.verify, f.rollback].join("\n"),
      );
      message("Guidance copied.");
      return;
    }
    case "exportaudit": {
      const list = await api(cmd);
      download(filterAudit(list || []));
      return;
    }
  }
  await api(cmd, data);
  state = await api("state");
  render();
  message("Saved.");
}
function filterAudit(rows) {
  const q = $("#history").value.toLowerCase();
  return rows.filter(
    (e) =>
      (!current || e.Target === current.ID) &&
      JSON.stringify(e).toLowerCase().includes(q),
  );
}
$("#login").onsubmit = async (e) => {
  e.preventDefault();
  const form = e.currentTarget,
    b = form.querySelector("button");
  b.disabled = true;
  $("#loginError").textContent = "";
  try {
    await api("login", {
      User: form.elements.user.value,
      Password: form.elements.password.value,
      OTP: form.elements.otp.value,
    });
    form.reset();
    state = await api("session");
    await startState();
  } catch (e) {
    $("#loginError").textContent = e.message;
    form.elements.password.value = "";
    form.elements.otp.value = "";
  } finally {
    b.disabled = false;
  }
};
document.addEventListener("click", async (e) => {
  if (e.target.closest("nav a")) $("aside").classList.remove("open");
  const b = e.target.closest("[data-act]");
  if (!b || busy) return;
  busy = true;
  b.disabled = true;
  try {
    await action(b.dataset.act, b.dataset.key);
  } catch (e) {
    showError(e);
  } finally {
    busy = false;
    b.disabled = false;
  }
});
$("#menu").onclick = () => {
  $("aside").classList.toggle("open");
  if ($("aside").classList.contains("open")) $("nav a").focus();
};
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") $("aside").classList.remove("open");
});
document.addEventListener("change", (e) => {
  if (e.target.id === "object" || e.target.id === "target")
    location.hash = view + "/" + e.target.value;
  if (e.target.id === "sort")
    read("read", { ...lastRead, Sort: e.target.value, Offset: 0 }).catch(
      showError,
    );
});
document.addEventListener("input", (e) => {
  if (e.target.id === "sql") syntax();
  if (e.target.id === "history")
    $("#auditRows").innerHTML = auditTable(filterAudit(audit()));
});
window.addEventListener("hashchange", () => {
  if (state) {
    render();
    $("#content").focus();
    window.scrollTo(0, 0);
  }
});
setInterval(() => {
  if (!state) return;
  if (Date.now() >= state.Expires * 1000) {
    signout();
    $("#loginError").textContent = "Session expired. Sign in again.";
    return;
  }
  if (
    $("#fresh") &&
    Object.values(reports).some((r) => Date.now() - r.at > 60000)
  )
    $("#fresh").textContent =
      "Inventory is over one minute old. Refresh to update.";
}, 1000);
fetch("/auth/options").then(r => {
  if (!r.ok) throw Error();
  return r.json();
}).then(opts => {
  $("#sso").hidden = !opts.sso;
  $("#localAuth").hidden = !opts.local;
  $("#otpField").hidden = !(opts.totp || opts.otpOptional);
  $("#login input[name=otp]").required = opts.local && opts.totp;
  return api("bootstrap");
})
  .then((v) => {
    if (!v) return signout();
    state = v;
    return startState();
  })
  .catch(() => { signout(); $("#loginError").textContent = "Sign-in service unavailable. Refresh to retry."; });
