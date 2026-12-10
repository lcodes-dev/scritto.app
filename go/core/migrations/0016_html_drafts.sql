-- A reply written with styling (bold, lists, links) also goes out as HTML.
-- Empty for a draft that is plain text only.
ALTER TABLE drafts ADD COLUMN body_html TEXT NOT NULL DEFAULT '';
