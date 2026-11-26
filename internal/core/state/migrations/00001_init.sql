-- +goose Up
CREATE TABLE workspaces (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  slug TEXT NOT NULL UNIQUE,
  template TEXT NOT NULL,
  template_dir TEXT NOT NULL,
  template_file TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('template', 'worktree')),
  status TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE sources (
  owner TEXT NOT NULL,
  repo TEXT NOT NULL,
  services TEXT NOT NULL,
  ref TEXT NOT NULL,
  chosen_by TEXT NOT NULL,
  location TEXT NOT NULL,
  worktree TEXT NOT NULL DEFAULT '',
  commit_sha TEXT NOT NULL,
  path TEXT NOT NULL DEFAULT '',
  owned INTEGER NOT NULL DEFAULT 0,
  repo_dir TEXT NOT NULL,
  PRIMARY KEY (owner, repo)
);

CREATE TABLE units (
  owner TEXT NOT NULL,
  name TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('service', 'resource')),
  run TEXT NOT NULL,
  engine TEXT NOT NULL,
  endpoint TEXT NOT NULL,
  host_port INTEGER,
  loopback TEXT,
  handle TEXT,
  status TEXT NOT NULL,
  shared_id TEXT,
  PRIMARY KEY (owner, name)
);

CREATE TABLE ports (
  port INTEGER PRIMARY KEY,
  owner TEXT NOT NULL,
  name TEXT NOT NULL,
  UNIQUE (owner, name)
);

CREATE TABLE resources (
  owner TEXT NOT NULL,
  name TEXT NOT NULL,
  kind TEXT NOT NULL,
  version INTEGER NOT NULL,
  isolation TEXT NOT NULL,
  server TEXT NOT NULL DEFAULT '',
  provider TEXT NOT NULL,
  details TEXT NOT NULL DEFAULT '{}',
  status TEXT NOT NULL,
  PRIMARY KEY (owner, name)
);

CREATE TABLE env_overrides (
  workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  service TEXT NOT NULL,
  key TEXT NOT NULL,
  value TEXT NOT NULL,
  PRIMARY KEY (workspace_id, service, key)
);

CREATE TABLE shared_instances (
  id TEXT PRIMARY KEY,
  template TEXT NOT NULL,
  service TEXT NOT NULL,
  ref TEXT NOT NULL,
  status TEXT NOT NULL,
  UNIQUE (template, service, ref)
);

CREATE TABLE shared_users (
  shared_id TEXT NOT NULL REFERENCES shared_instances (id) ON DELETE CASCADE,
  workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  PRIMARY KEY (shared_id, workspace_id)
);

CREATE TABLE checkouts (
  port INTEGER PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  unit TEXT NOT NULL,
  handle TEXT NOT NULL
);

CREATE TABLE plugins (
  path TEXT PRIMARY KEY,
  mod_time TEXT NOT NULL,
  size INTEGER NOT NULL,
  describe TEXT NOT NULL
);

CREATE TABLE events (
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  at TEXT NOT NULL,
  owner TEXT NOT NULL,
  type TEXT NOT NULL,
  unit TEXT NOT NULL DEFAULT '',
  message TEXT NOT NULL
);

-- +goose Down
DROP TABLE events;
DROP TABLE plugins;
DROP TABLE checkouts;
DROP TABLE shared_users;
DROP TABLE shared_instances;
DROP TABLE env_overrides;
DROP TABLE resources;
DROP TABLE ports;
DROP TABLE units;
DROP TABLE sources;
DROP TABLE workspaces;
