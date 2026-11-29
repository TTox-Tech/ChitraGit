// Sync screen: start a sync, watch it, pause or stop it, and resume or
// discard one that was interrupted. The run itself is the engine's, the
// same as `chitragit sync` and the TUI: every repo is recorded as soon as
// it finishes, so stopping never loses work already done.
import { Events } from "/wails/runtime.js";
import { call, el, tone, ago } from "./ui.js";

// state outlives the screen, so leaving and coming back keeps the log.
const state = { running: false, paused: false, scanned: null, planned: 0, done: 0, active: new Map(), log: [], result: null };
let rerender = () => {};
let pending = null;
// redraw at most four times a second; a big archive sends many events.
function redraw() {
  if (pending) return;
  pending = setTimeout(() => { pending = null; rerender(); }, 250);
}

Events.On("sync:progress", (ev) => {
  const p = ev.data || {};
  if (p.scanned != null) state.scanned = p.scanned;
  if (p.planned != null) state.planned = p.planned;
  if (p.repo) {
    const r = p.repo;
    if (r.kind === "finished") {
      state.active.delete(r.path);
      state.done++;
      state.log.unshift(r);
    } else {
      state.active.set(r.path, r.phase || "starting");
    }
  }
  redraw();
});

Events.On("sync:done", (ev) => {
  state.running = false;
  state.paused = false;
  state.active.clear();
  state.result = ev.data || {};
  redraw();
});

function reset() {
  Object.assign(state, { running: true, paused: false, scanned: null, planned: 0, done: 0, result: null, log: [] });
  state.active = new Map();
}

async function start(onInterrupted = "") {
  reset();
  try {
    await call("StartSync", [], onInterrupted);
  } catch (err) {
    state.running = false;
    state.result = { error: String(err.message || err) };
  }
  redraw();
}

export async function syncScreen(onChange) {
  rerender = onChange;
  const live = await call("SyncState");
  state.running = live.running;
  state.paused = live.paused;
  const nodes = [el("h1", {}, "Sync"), el("p", { class: "sub" }, "Fetch and fast-forward every repo, safely. Local work is never overwritten.")];

  if (state.running) {
    nodes.push(runningCard());
  } else {
    if (state.result) nodes.push(resultCard(state.result));
    const run = await call("Interrupted");
    if (run) nodes.push(interruptedCard(run));
    else nodes.push(el("div", { class: "actions" }, button("Sync all repos", () => start(), "primary")));
  }
  if (state.log.length) nodes.push(logTable());
  return nodes;
}

function runningCard() {
  const total = state.planned || 0;
  const pct = total ? Math.round((state.done / total) * 100) : 0;
  const fill = el("div", { class: "fill" });
  fill.style.width = pct + "%"; // CSSOM, which the page's CSP allows
  const bar = el("div", { class: "bar", role: "progressbar", "aria-valuemin": "0", "aria-valuemax": String(total), "aria-valuenow": String(state.done) }, fill);
  const title = state.paused ? "Paused" : total ? `Syncing ${state.done} of ${total}` : state.scanned != null ? "Planning" : "Scanning";
  const active = [...state.active.entries()].slice(0, 6).map(([path, phase]) => el("li", {}, el("span", { class: "muted" }, phase + " "), path));
  return el("div", { class: "card" },
    el("div", { class: "row" }, el("strong", {}, title),
      el("span", { class: "actions" },
        button(state.paused ? "Resume" : "Pause", async () => { await call("PauseSync", !state.paused); state.paused = !state.paused; redraw(); }),
        button("Stop", async () => { await call("StopSync"); }))),
    bar,
    active.length ? el("ul", { class: "active" }, ...active) : el("span", {}),
    el("p", { class: "muted small" }, "Pause and Stop wait for repos already running to finish their current step."));
}

function resultCard(r) {
  if (r.error) return el("div", { class: "card problem" }, el("strong", {}, "Sync failed: "), r.error);
  const c = r.counts || {};
  const parts = ["updated", "unchanged", "skipped", "failed"].map((k) => `${c[k] || 0} ${k}`).join(" · ");
  const head = r.stopped || r.interrupted ? "Stopped. Repos already synced keep their results; you can resume." : "Sync finished";
  const card = el("div", { class: "card " + ((c.failed || 0) > 0 ? "notice" : "") }, el("strong", {}, head), el("p", { class: "muted" }, `${parts} in ${Math.round(r.seconds || 0)}s`));
  for (const w of r.warnings || []) card.append(el("p", { class: "warn-text" }, w));
  return card;
}

function interruptedCard(run) {
  return el("div", { class: "card notice" },
    el("strong", {}, "The last sync did not finish"),
    el("p", { class: "muted" }, `Started ${ago(run.StartedAt)}, ${run.Pending} of ${run.Total} repos were still to do.`),
    el("div", { class: "actions" },
      button("Resume it", () => start("resume"), "primary"),
      button("Start fresh", () => start("fresh")),
      button("Discard", async () => { await call("Discard", run.RunID); redraw(); })),
    el("p", { class: "muted small" }, "Discard only forgets the unfinished run. Repos it already synced keep their results."));
}

function logTable() {
  const rows = state.log.slice(0, 200).map((r) => el("tr", {},
    el("td", {}, el("span", { class: "pill " + tone(r.status) }, (r.status || r.outcome || "").replace(/_/g, " "))),
    el("td", { class: "path" }, r.path),
    el("td", { class: "muted" }, (r.outcome || "").toLowerCase()),
    el("td", { class: "reason" }, r.reason || "")));
  return el("table", { class: "repos" },
    el("thead", {}, el("tr", {}, el("th", {}, "Status"), el("th", {}, "Repo"), el("th", {}, "Result"), el("th", {}, "Note"))),
    el("tbody", {}, ...rows));
}

function button(label, onClick, kind = "") {
  const b = el("button", { class: "btn " + kind, type: "button" }, label);
  b.addEventListener("click", async () => {
    b.disabled = true;
    try { await onClick(); } finally { b.disabled = false; }
  });
  return b;
}

// Closing the window during a sync asks first; the Go side keeps the
// window open until the user answers.
Events.On("app:close-requested", () => {
  if (document.getElementById("close-dialog")) return;
  const dlg = el("dialog", { id: "close-dialog", class: "card" },
    el("strong", {}, "A sync is running"),
    el("p", {}, "Stop it safely and quit? Repos in the middle of a step finish it first, and the run can be resumed next time."),
    el("div", { class: "actions" },
      button("Keep syncing", () => dlg.close(), "primary"),
      button("Stop and quit", () => call("StopAndQuit"))));
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
});
