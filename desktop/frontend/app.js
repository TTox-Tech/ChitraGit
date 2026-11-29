// ChitraGit Desktop page. Every call goes to the Go side (desktop/internal/gui),
// which uses the same engine as the CLI and TUI. Text from the archive is
// always set with textContent, never as HTML.
import { call, el, tone, ago, size } from "./ui.js";
import { syncScreen } from "./sync.js";
import { timeScreen, openRepo } from "./time.js";

const views = {
  async repos(info) {
    if (!info.archive) return startScreen(info);
    const [ov, rows] = await Promise.all([call("Overview"), call("Repos")]);
    return reposScreen(info, ov, rows || []);
  },
  async sync(info) {
    if (!info.archive) return startScreen(info);
    return syncScreen(() => { if (current === "sync") show("sync"); });
  },
  async time(info) {
    if (!info.archive) return startScreen(info);
    return timeScreen(() => { if (current === "time") show("time"); });
  },
  async shield() { return comingSoon("Shield"); },
};

// Health cards worth a glance, in the TUI's order. Zero counts are hidden.
const CARDS = [["failing", "Failing"], ["conflicts", "Conflicts"], ["diverged", "Diverged"], ["rewritten", "Rewritten"],
  ["dirty", "Dirty"], ["missing", "Missing"], ["rescued", "Rescued"], ["stale", "Stale"], ["never_synced", "Never synced"]];

let filter = { text: "", attention: false };

function reposScreen(info, ov, rows) {
  const nodes = [el("h1", {}, "Repos"), el("p", { class: "sub" }, `${info.repos} repos in ${info.archive}`)];
  if (ov.busy) {
    nodes.push(el("div", { class: "card notice" }, "A sync is running elsewhere (", el("code", {}, ov.busyWith || "another process"),
      "). This view refreshes on its own."));
  }
  const stats = el("div", { class: "stats" }, stat(lastRunText(ov.lastRun), "last sync"), stat(String(ov.total), "repos"),
    stat(ov.measured ? size(ov.diskTotal) : "\u2013", "on disk"));
  for (const [key, label] of CARDS) {
    const n = (ov.cards || {})[key] || 0;
    if (n > 0) stats.append(stat(String(n), label, key === "failing" || key === "missing" ? "bad" : "warn"));
  }
  nodes.push(stats);

  const search = el("input", { type: "search", placeholder: "Filter repos", "aria-label": "Filter repos" });
  search.value = filter.text;
  const attention = el("input", { type: "checkbox", id: "attention" });
  attention.checked = filter.attention;
  const body = el("tbody");
  const count = el("span", { class: "muted" });
  const render = () => {
    const q = filter.text.toLowerCase();
    const shown = rows.filter((r) => (!q || r.path.toLowerCase().includes(q)) && (!filter.attention || tone(r.status) !== "ok"));
    body.replaceChildren(...shown.map(repoRow));
    count.textContent = shown.length === rows.length ? "" : `${shown.length} of ${rows.length}`;
  };
  search.addEventListener("input", () => { filter.text = search.value; render(); });
  attention.addEventListener("change", () => { filter.attention = attention.checked; render(); });
  render();

  nodes.push(el("div", { class: "toolbar" }, search, el("label", { for: "attention" }, attention, " Needs attention"), count),
    el("table", { class: "repos" },
      el("thead", {}, el("tr", {}, el("th", {}, "Status"), el("th", {}, "Repo"), el("th", {}, "Last sync"), el("th", {}, "Note"))),
      body));
  if (rows.length === 0) nodes.push(el("div", { class: "card" }, "No repos yet. Run ", el("code", {}, "chitragit scan"), " in the archive."));
  return nodes;
}

function repoRow(r) {
  const name = el("td", { class: "path" }, r.path);
  if (r.favourite) name.prepend(el("span", { class: "badge fav", title: "Favourite" }, "\u2605"));
  if (r.rescued) name.append(el("span", { class: "badge rescued" }, "RESCUED"));
  else if (r.locked) name.append(el("span", { class: "badge" }, "locked"));
  if (r.archivedUpstream) name.append(el("span", { class: "badge" }, "archived upstream"));
  const tr = el("tr", { class: "clickable", tabindex: "0", title: "Open in Time Machine" },
    el("td", {}, el("span", { class: "pill " + tone(r.status) }, (r.status || "unknown").replace(/_/g, " "))),
    name,
    el("td", { class: "muted", title: r.lastSynced || "" }, ago(r.lastSynced)),
    el("td", { class: "reason" }, r.reason || ""));
  const open = () => { openRepo(r.path); show("time"); };
  tr.addEventListener("click", open);
  tr.addEventListener("keydown", (e) => { if (e.key === "Enter") open(); });
  return tr;
}

function stat(value, label, kind = "") {
  return el("div", { class: "stat " + kind }, el("div", { class: "value" }, value), el("div", { class: "label" }, label));
}

function lastRunText(run) {
  if (!run) return "never";
  if (run.state === "running") return "running";
  return ago(run.finished_at || run.started_at);
}

function startScreen(info) {
  const nodes = [el("h1", {}, "Welcome to ChitraGit")];
  if (info.noArchive) {
    nodes.push(el("p", { class: "sub" }, "No archive found yet."),
      el("div", { class: "card" }, "Create one from a terminal with ", el("code", {}, "chitragit init"),
        ", or start the app with ", el("code", {}, "--archive <folder>"), "."));
  } else {
    nodes.push(el("div", { class: "card problem" }, el("strong", {}, "Cannot open the archive: "), info.problem || "unknown error"));
  }
  return nodes;
}

function comingSoon(name) {
  return [el("h1", {}, name), el("div", { class: "card" }, "Coming in the next update.")];
}

let current = "repos";

async function show(name) {
  current = name;
  for (const b of document.querySelectorAll("nav button")) {
    if (b.dataset.view === name) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
  const view = document.getElementById("view");
  try {
    const info = await call("Info");
    const v = document.getElementById("version");
    v.textContent = info.version.split(" ").slice(0, 2).join(" ");
    v.title = info.version;
    view.replaceChildren(...await views[name](info));
  } catch (err) {
    view.replaceChildren(el("div", { class: "card problem" }, el("strong", {}, "Error: "), String(err.message || err)));
  }
}

for (const b of document.querySelectorAll("nav button")) {
  b.addEventListener("click", () => show(b.dataset.view));
}
show("repos");
// The archive changes under us (scheduled syncs, the CLI), so re-read it
// every 30 seconds while the window is visible.
setInterval(() => { if (!document.hidden && document.activeElement?.type !== "search") show(current); }, 30000);
