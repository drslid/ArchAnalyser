-- migration 1
CREATE TABLE users (
  id TEXT PRIMARY KEY,
  email TEXT NOT NULL UNIQUE COLLATE NOCASE,
  name TEXT NOT NULL DEFAULT '',
  role TEXT NOT NULL,
  password_hash TEXT NOT NULL DEFAULT '',
  totp_secret TEXT NOT NULL DEFAULT '',
  totp_enabled INTEGER NOT NULL DEFAULT 0,
  lang TEXT NOT NULL DEFAULT '',
  theme TEXT NOT NULL DEFAULT '',
  disabled INTEGER NOT NULL DEFAULT 0,
  failed_logins INTEGER NOT NULL DEFAULT 0,
  locked_until TEXT NOT NULL DEFAULT '',
  notify_scans INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  last_login TEXT NOT NULL DEFAULT ''
);
CREATE TABLE sessions (
  id_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  mfa_ok INTEGER NOT NULL DEFAULT 0,
  csrf TEXT NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT ''
);
CREATE TABLE tokens (
  hash TEXT PRIMARY KEY,
  kind TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL
);
CREATE TABLE api_keys (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  prefix TEXT NOT NULL,
  hash TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL,
  last_used TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE spaces (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE space_members (
  space_id TEXT NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  PRIMARY KEY (space_id, user_id)
);
CREATE TABLE connections (
  id TEXT PRIMARY KEY,
  space_id TEXT NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  method TEXT NOT NULL,
  account_id TEXT NOT NULL DEFAULT '',
  role_arn TEXT NOT NULL DEFAULT '',
  external_id TEXT NOT NULL DEFAULT '',
  profile TEXT NOT NULL DEFAULT '',
  access_key_id TEXT NOT NULL DEFAULT '',
  secret_key TEXT NOT NULL DEFAULT '',
  regions TEXT NOT NULL DEFAULT 'all',
  created_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  last_check TEXT NOT NULL DEFAULT '',
  last_status TEXT NOT NULL DEFAULT ''
);
CREATE TABLE projects (
  id TEXT PRIMARY KEY,
  space_id TEXT NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
  connection_id TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  tags TEXT NOT NULL DEFAULT '[]',
  scope TEXT NOT NULL DEFAULT '{}',
  created_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE favorites (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  PRIMARY KEY (user_id, project_id)
);
CREATE TABLE scans (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  connection_id TEXT NOT NULL,
  status TEXT NOT NULL,
  progress TEXT NOT NULL DEFAULT '{}',
  started_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  started_at TEXT NOT NULL DEFAULT '',
  finished_at TEXT NOT NULL DEFAULT '',
  error TEXT NOT NULL DEFAULT '',
  summary TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX scans_project ON scans(project_id, created_at);
CREATE TABLE layouts (
  project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  view_key TEXT NOT NULL,
  data TEXT NOT NULL,
  updated_by TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL,
  PRIMARY KEY (project_id, view_key)
);
CREATE TABLE shares (
  id TEXT PRIMARY KEY,
  hash TEXT NOT NULL UNIQUE,
  scan_id TEXT NOT NULL REFERENCES scans(id) ON DELETE CASCADE,
  view TEXT NOT NULL DEFAULT '{}',
  lang TEXT NOT NULL DEFAULT 'en',
  created_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  revoked INTEGER NOT NULL DEFAULT 0,
  views INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE audit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  at TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL,
  target TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT '',
  ip TEXT NOT NULL DEFAULT ''
);
CREATE INDEX audit_at ON audit(at);
CREATE TABLE settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE ai_usage (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  at TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT '',
  provider TEXT NOT NULL,
  model TEXT NOT NULL,
  input_tokens INTEGER NOT NULL DEFAULT 0,
  output_tokens INTEGER NOT NULL DEFAULT 0,
  purpose TEXT NOT NULL DEFAULT ''
);
-- migration 2
ALTER TABLE spaces ADD COLUMN conventions TEXT NOT NULL DEFAULT '{}';
ALTER TABLE projects ADD COLUMN env TEXT NOT NULL DEFAULT '';
-- migration 3
ALTER TABLE connections ADD COLUMN last_detail TEXT NOT NULL DEFAULT '';
-- migration 4
ALTER TABLE connections ADD COLUMN parent_id TEXT NOT NULL DEFAULT '';
ALTER TABLE connections ADD COLUMN org_external_id TEXT NOT NULL DEFAULT '';
-- migration 5
ALTER TABLE users ADD COLUMN last_web TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN last_api TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN last_mcp TEXT NOT NULL DEFAULT '';
-- migration 6
CREATE TABLE schedules (
  project_id TEXT PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
  freq TEXT NOT NULL,
  weekday INTEGER NOT NULL DEFAULT 1,
  hour INTEGER NOT NULL DEFAULT 6,
  tz TEXT NOT NULL DEFAULT 'UTC',
  recipients TEXT NOT NULL DEFAULT '[]',
  only_changes INTEGER NOT NULL DEFAULT 1,
  created_by TEXT NOT NULL,
  next_at TEXT NOT NULL,
  last_at TEXT NOT NULL DEFAULT '',
  last_scan TEXT NOT NULL DEFAULT ''
);
CREATE INDEX schedules_next ON schedules(next_at);
ALTER TABLE scans ADD COLUMN origin TEXT NOT NULL DEFAULT '';
-- migration 7
ALTER TABLE connections ADD COLUMN costs INTEGER NOT NULL DEFAULT 0;
CREATE TABLE cost_reports (
  project_id TEXT PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
  fetched_at TEXT NOT NULL,
  data TEXT NOT NULL
);
-- migration 8
ALTER TABLE projects ADD COLUMN adr_seq INTEGER NOT NULL DEFAULT 0;
CREATE TABLE adrs (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  number INTEGER NOT NULL,
  title TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed', 'accepted', 'rejected', 'deprecated', 'superseded')),
  decided_on TEXT NOT NULL DEFAULT '',
  context TEXT NOT NULL DEFAULT '',
  decision TEXT NOT NULL DEFAULT '',
  consequences TEXT NOT NULL DEFAULT '',
  superseded_by TEXT REFERENCES adrs(id) ON DELETE SET NULL,
  resource_ids TEXT NOT NULL DEFAULT '[]',
  created_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (project_id, number)
);
CREATE INDEX adrs_project ON adrs(project_id, number);

-- migration 9
ALTER TABLE users ADD COLUMN totp_last_step INTEGER NOT NULL DEFAULT 0;
