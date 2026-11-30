// Time Machine screen: a repo's snapshots and ref moves, and what changed
// between two snapshots (or a snapshot and now). It is `chitragit history`
// and `chitragit diff`, and it changes nothing.
import { call, el, ago } from "./ui.js";

const state = { repo: "", from: 0, to: 0, diff: null };

// openRepo is called by the Repos screen when a row is clicked.
export function openRepo(path) {
  if (state.repo !== path) Object.assign(state, { repo: path, from: 0, to: 0, diff: null });
}

export async function timeScreen(rerender) {
  const rows = (await call("Repos")) || [];
  if (!state.repo && rows.length) state.repo = rows[0].path;
  const nodes = [el("h1", {}, "Time Machine"),
    el("p", { class: "sub" }, "Every sync records the repo's refs before and after, so any earlier state can be looked at and restored.")];
  nodes.push(repoPicker(rows, rerender));
  if (!state.repo) return nodes.concat(el("div", { class: "card" }, "No repos yet."));

  const h = await call("History", state.repo);
  const snaps = h.entries.filter((e) => e.kind === "snapshot");
  if (!state.from && snaps.length) {
    const pre = snaps.find((e) => e.snapshot_kind === "pre");
    state.from = (pre || snaps[0]).snapshot;
  }
  nodes.push(compareBar(h, rerender));
  if (state.diff) nodes.push(diffCard(state.diff));
  nodes.push(timeline(h, rerender));
  return nodes;
}

function repoPicker(rows, rerender) {
  const sel = el("select", { "aria-label": "Repo" }, ...rows.map((r) => {
    const o = el("option", { value: r.path }, r.path);
    if (r.path === state.repo) o.selected = true;
    return o;
  }));
  sel.addEventListener("change", () => { openRepo(sel.value); rerender(); });
  return el("div", { class: "toolbar" }, el("label", {}, "Repo "), sel);
}

const label = (id) => (id ? `snapshot ${id}` : "now");

function compareBar(h, rerender) {
  const go = el("button", { class: "btn primary", type: "button" }, "Show changes");
  go.disabled = !state.from;
  go.addEventListener("click", async () => {
    go.disabled = true;
    try {
      state.diff = await call("Diff", h.repoId, state.from, state.to);
    } catch (err) {
      state.diff = { error: String(err.message || err) };
    }
    rerender();
  });
  return el("div", { class: "card row" },
    el("span", {}, "Compare ", el("strong", {}, label(state.from)), " with ", el("strong", {}, label(state.to))),
    el("span", { class: "actions" }, state.to ? button("Compare with now", () => { state.to = 0; state.diff = null; rerender(); }) : "", go));
}

const plural = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;
const short = (sha) => (sha || "").slice(0, 10);
const KIND_TONE = { added: "ok", forward: "ok", deleted: "warn", back: "warn", rewritten: "warn", moved: "warn" };

function diffCard(d) {
  if (d.error) return el("div", { class: "card problem" }, el("strong", {}, "Cannot compare: "), d.error);
  const card = el("div", { class: "card" },
    el("strong", {}, `${label(d.from)} → ${label(d.to)}`),
    el("p", { class: "muted" }, `${plural(d.changes.length, "ref")} changed · ${plural(d.new_commits, "new commit")} · ${plural(d.removed_commits, "commit")} no branch reaches (snapshots keep them)`));
  if (!d.changes.length) {
    card.append(el("p", {}, "No differences."));
    return card;
  }
  card.append(el("table", { class: "repos" },
    el("thead", {}, el("tr", {}, el("th", {}, "Change"), el("th", {}, "Ref"), el("th", {}, "From"), el("th", {}, "To"), el("th", {}, "Commits"))),
    el("tbody", {}, ...d.changes.map((c) => el("tr", {},
      el("td", {}, el("span", { class: "pill " + (KIND_TONE[c.kind] || "warn") }, c.kind)),
      el("td", { class: "path" }, c.ref),
      el("td", { class: "mono muted" }, short(c.from)),
      el("td", { class: "mono" }, short(c.to)),
      el("td", { class: "muted" }, [c.new_commits ? `+${c.new_commits}` : "", c.dropped_commits ? `-${c.dropped_commits}` : ""].filter(Boolean).join(" ")))))));
  return card;
}

function timeline(h, rerender) {
  const rows = h.entries.map((e) => {
    let what = e.message || "";
    if (e.kind === "snapshot") what = `snapshot ${e.snapshot} (${e.snapshot_kind})`;
    else if (e.ref) what = `${e.ref}  ${short(e.old)}${e.old && e.new ? " → " : ""}${short(e.new)}${e.commits ? `  ${plural(e.commits, "commit")}` : ""}`;
    const actions = el("td", { class: "actions-cell" });
    if (e.kind === "snapshot") {
      actions.append(button("From", () => { state.from = e.snapshot; state.diff = null; rerender(); }, state.from === e.snapshot ? "on" : ""),
        button("To", () => { state.to = e.snapshot; state.diff = null; rerender(); }, state.to === e.snapshot ? "on" : ""));
    }
    return el("tr", { class: e.kind === "snapshot" ? "snap" : "" },
      el("td", { class: "muted", title: e.at }, ago(e.at)),
      el("td", {}, e.kind),
      el("td", { class: "mono" }, what),
      actions);
  });
  if (!rows.length) return el("div", { class: "card" }, "No history yet. It starts with the first sync.");
  return el("table", { class: "repos timeline" },
    el("thead", {}, el("tr", {}, el("th", {}, "When"), el("th", {}, "What"), el("th", {}, "Detail"), el("th", {}, ""))),
    el("tbody", {}, ...rows));
}

function button(text, onClick, kind = "") {
  const b = el("button", { class: "btn small " + kind, type: "button" }, text);
  b.addEventListener("click", onClick);
  return b;
}
