// ChitraGit Desktop page. Every call goes to the Go side (desktop/internal/gui),
// which uses the same engine as the CLI and TUI. Text from the archive is
// always set with textContent, never as HTML.
import { Call } from "/wails/runtime.js";

const call = (method, ...args) => Call.ByName("main.Desktop." + method, ...args);

function el(tag, props = {}, ...children) {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === "class") n.className = v;
    else n.setAttribute(k, v);
  }
  for (const c of children) n.append(c);
  return n;
}

const views = {
  async repos(info) {
    if (!info.archive) return startScreen(info);
    return [
      el("h1", {}, "Repos"),
      el("p", { class: "sub" }, `${info.repos} repos in ${info.archive}`),
      el("div", { class: "card" }, "The repo list comes in the next update."),
    ];
  },
  async sync() { return comingSoon("Sync"); },
  async time() { return comingSoon("Time Machine"); },
  async shield() { return comingSoon("Shield"); },
};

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

async function show(name) {
  for (const b of document.querySelectorAll("nav button")) {
    if (b.dataset.view === name) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
  const view = document.getElementById("view");
  try {
    const info = await call("Info");
    document.getElementById("version").textContent = info.version;
    view.replaceChildren(...await views[name](info));
  } catch (err) {
    view.replaceChildren(el("div", { class: "card problem" }, el("strong", {}, "Error: "), String(err.message || err)));
  }
}

for (const b of document.querySelectorAll("nav button")) {
  b.addEventListener("click", () => show(b.dataset.view));
}
show("repos");
