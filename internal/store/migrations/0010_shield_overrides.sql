-- Schema v10 (CG-42.9): per-repo KodeKavach Shield decisions made with
-- `chitragit shield allow` or `shield deny`. They win over the `[shield]`
-- lists in the config. An allowed repo is trusted: synced without Shield's
-- checks. A denied one is held: fetched, but no branch moves and no file
-- changes. Each change is in the ledger.

CREATE TABLE IF NOT EXISTS shield_overrides (
    repo_id  TEXT PRIMARY KEY REFERENCES repos(id) ON DELETE CASCADE,
    decision TEXT NOT NULL,   -- allow | deny
    reason   TEXT NOT NULL,   -- the user's words, '' when none
    at       TEXT NOT NULL
);
