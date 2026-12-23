CREATE TABLE IF NOT EXISTS items(id TEXT PRIMARY KEY,data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS documents(id TEXT PRIMARY KEY,digest TEXT UNIQUE, pdf BLOB NOT NULL);
CREATE VIRTUAL TABLE IF NOT EXISTS pages USING fts5(id UNINDEXED,page UNINDEXED,body,original UNINDEXED,tokenize='trigram');
CREATE TABLE IF NOT EXISTS watches(query TEXT PRIMARY KEY,checked INTEGER,results TEXT,error TEXT);
-- Each PDF is inserted in page order in a single transaction. Older libraries
-- can rebuild these bounds from the text index without re-extracting PDFs.
CREATE TABLE IF NOT EXISTS page_ranges(id TEXT PRIMARY KEY, first_row INTEGER UNIQUE, last_row INTEGER);
DELETE FROM page_ranges WHERE id NOT IN (SELECT id FROM items);
INSERT OR REPLACE INTO page_ranges
  SELECT id,min(rowid),max(rowid) FROM pages
  WHERE EXISTS (SELECT id FROM documents EXCEPT SELECT id FROM page_ranges)
  GROUP BY id;
