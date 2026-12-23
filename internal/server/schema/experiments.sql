CREATE TABLE IF NOT EXISTS studies (id TEXT PRIMARY KEY,data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS journal (study TEXT,run TEXT,rev INTEGER,data TEXT NOT NULL,patch TEXT NOT NULL, PRIMARY KEY(study,run,rev));
CREATE TABLE IF NOT EXISTS latest (study TEXT,run TEXT,data TEXT NOT NULL,PRIMARY KEY(study,run));
CREATE TABLE IF NOT EXISTS outputs (id TEXT PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS git_checks(project TEXT PRIMARY KEY, baseline TEXT, data TEXT);
CREATE TABLE IF NOT EXISTS research_review(
      study TEXT,run TEXT, version INTEGER NOT NULL, analyzed INTEGER NOT NULL, included TEXT NOT NULL,
      PRIMARY KEY(study,run));
CREATE TABLE IF NOT EXISTS research_events(
      seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL,study TEXT,run TEXT,rev INTEGER,
      state TEXT, created INTEGER, seen INTEGER DEFAULT 0, UNIQUE(study,run,rev));
CREATE TABLE IF NOT EXISTS push_config(id INTEGER PRIMARY KEY, data TEXT);
CREATE TABLE IF NOT EXISTS push_devices(endpoint TEXT PRIMARY KEY,data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS push_queue(
      event TEXT REFERENCES research_events(id) ON DELETE CASCADE,
      endpoint TEXT REFERENCES push_devices(endpoint) ON DELETE CASCADE,
      attempts INTEGER DEFAULT 0, due INTEGER NOT NULL, PRIMARY KEY(event,endpoint));
CREATE INDEX IF NOT EXISTS push_due ON push_queue(due);
CREATE TABLE IF NOT EXISTS desk_items(id TEXT PRIMARY KEY, kind TEXT NOT NULL, project TEXT, data TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS desk_project ON desk_items(kind,project);
CREATE TABLE IF NOT EXISTS exploration_history(
    id TEXT REFERENCES desk_items(id),rev INTEGER NOT NULL,data TEXT NOT NULL,
    PRIMARY KEY(id,rev));
CREATE UNIQUE INDEX IF NOT EXISTS proposal_study ON desk_items(json_extract(data,'$.study')) WHERE kind='proposal';
