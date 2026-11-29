// Helpers shared by the screens.
import { Call } from "/wails/runtime.js";

export const call = (method, ...args) => Call.ByName("main.Desktop." + method, ...args);

export function el(tag, props = {}, ...children) {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === "class") n.className = v;
    else n.setAttribute(k, v);
  }
  for (const c of children) n.append(c);
  return n;
}

// Statuses that need nothing from the user. Everything else is a warning,
// except failed and missing, which are errors.
export const GOOD = new Set(["ok", "ahead", "recovered", "unknown", "local_only", "worktree", "empty"]);
export const BAD = new Set(["failed", "missing"]);
export const tone = (st) => (GOOD.has(st) || !st ? "ok" : BAD.has(st) ? "bad" : "warn");

export function ago(ts) {
  if (!ts) return "never";
  const s = (Date.now() - new Date(ts).getTime()) / 1000;
  if (!(s >= 0)) return "";
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
}

export function size(bytes) {
  if (!bytes) return "0 B";
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (bytes >= 1024 && i < u.length - 1) { bytes /= 1024; i++; }
  return `${bytes < 10 && i > 0 ? bytes.toFixed(1) : Math.round(bytes)} ${u[i]}`;
}
