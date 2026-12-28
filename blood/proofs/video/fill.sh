#!/usr/bin/env bash
# Fills a new profile with the made-up mailbox. See README.md. Usage: proofs/video/fill.sh FILLER FOLDER, from the folder blood.
set -eu
filler=$(readlink -f "$1"); mkdir "$2"; folder=$(readlink -f "$2")
cd "$(dirname "$0")/../.."
. proofs/video/stage.sh

until_there_is() { until [ "$(in_database "SELECT count(*) $1")" = 1 ]; do sleep 1; done; }

open_app "$filler" 1; close_app
# The licence of the tests, so that the app opens without scritto.app.
in_database "INSERT OR REPLACE INTO settings (name, value) VALUES ('licence_code', '$(grep -o 'dGVzdGVy[^"]*' scrittoapp/desk_tests.blood)')"
open_app "$filler" 1
xdotool mousemove 1200 900 click --repeat 30 5; sleep 1
xdotool mousemove 1530 1192 click 1  # "Try with demo mail"
until_there_is "FROM notes WHERE title = 'Opening day'"; close_app
# It imports from GitHub and Jira when it opens.
open_app "$filler" 1
until_there_is "FROM todos WHERE imported_label = 'SHOP-112'"; close_app
in_database "
  INSERT OR REPLACE INTO settings (name, value) VALUES ('theme', 'blood'), ('appearance', 'dark');
  UPDATE todos SET remind_at = remind_at - 7200 WHERE title = 'Water the plants';
  UPDATE todos SET from_message_id = (SELECT id FROM messages WHERE subject = 'Re: Launch of the new shop') WHERE imported_label = 'SHOP-112';
  UPDATE todo_steps SET is_done = 1 WHERE title = 'Compare the green with the bowls';
  UPDATE notes SET updated_at = updated_at - 3600 * CASE title WHEN 'Bakery by the harbour' THEN 15 WHEN 'Lisbon in May' THEN 480 WHEN 'Books to read' THEN 792 ELSE 0 END"
