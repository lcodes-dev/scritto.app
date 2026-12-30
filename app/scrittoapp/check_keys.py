#!/usr/bin/env python3
"""Presses keys in the real window, without a screen, and looks in the database for what they did.

    check_keys.py APP PROFILE

APP is the built scrittoapp. PROFILE has a licence and the mail of the demo build, and is copied for each check. These are the Go app's
tests of its window: letterkeys_test.go, row_letters_test.go and typing_kept_test.go in go/screens, on the branch `go`.
"""
import shutil, sqlite3, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

HERE = Path(__file__).resolve().parent.parent
DRAFTS = "SELECT count(*) FROM drafts"
ROW, NEW_NOTE, NOTE_FIELD = "800,620", "1250,32", "900,300"


def conversations_in(mailbox):
    return f"SELECT count(DISTINCT conversation_id) FROM messages WHERE mailbox = '{mailbox}'"


# Selects most of the text of an email and opens Add. What is made of it gets a short title, and keeps all of the text.
ADD_SELECTED = f"--key ctrl+2 --click {ROW} --drag 372,231,455,318 --click 1194,28"
SHORT_TITLE = "Hi Lorenzo, Could you have a look at the draft before…"
SELECTED = "Hi Lorenzo, Could you have a look at the draft before Monday? Nothing urgent. See you soon"


def made_from_selected(table):
    return f"SELECT max(title || ' = ' || replace(replace(passage, char(10), ' '), '  ', ' ')) FROM {table} JOIN linked_passages ON item_id = {table}.id WHERE title LIKE 'Hi Lorenzo%'"


# What is checked, the steps, what is asked of the database, and the answer: a number is how much more than before.
CHECKS = [
    ("C starts an email", "--key c", DRAFTS, 1),
    ("but not in the field of the notes", "--key ctrl+5 --click 700,102 --key c", DRAFTS, 0),
    ("nor in the one of the inbox", "--key ctrl+2 --click 600,96 --key c", DRAFTS, 0),
    ("nor after a letter there that offers filters", "--key ctrl+2 --click 600,96 --key a --key c", DRAFTS, 0),
    ("nor after one in the field of an open conversation", f"--key ctrl+2 --click {ROW} --click 600,26 --key t --key c", DRAFTS, 0),
    ("Escape closes a dialog, and then C starts an email", f"--key ctrl+2 --click {ROW} --click 1111,394 --key escape --key c", DRAFTS, 1),
    ("and it closes a menu", f"--key ctrl+2 --click {ROW} --click 1246,28 --key escape --key c", DRAFTS, 1),
    ("E does nothing without a row under the pointer", "--key ctrl+2 --key e", conversations_in("inbox"), 0),
    ("E archives the row under the pointer", f"--key ctrl+2 --hover {ROW} --key e", conversations_in("inbox"), -1),
    ("and then the one that comes there", f"--key ctrl+2 --hover {ROW} --key e --key e", conversations_in("inbox"), -2),
    ("Ctrl+Z takes back one", f"--key ctrl+2 --hover {ROW} --key e --key e --key ctrl+z", conversations_in("inbox"), -1),
    ("and then the other", f"--key ctrl+2 --hover {ROW} --key e --key e --key ctrl+z --key ctrl+z", conversations_in("inbox"), 0),
    ("D deletes", f"--key ctrl+2 --hover {ROW} --key d", conversations_in("trash"), 1),
    ("S marks as spam", f"--key ctrl+2 --hover {ROW} --key s", conversations_in("spam"), 1),
    ("a reply box below the edge comes up and takes what is typed", ["--size", "1200,500", "--key", "ctrl+2", "--click", "700,467", "--click", "1070,497", "--type", "Hello there", "--click", "1082,209"],
     "SELECT count(*) FROM drafts WHERE body LIKE 'Hello there%'", 1),
    ("a note keeps what is typed after it was saved", ["--key", "ctrl+5", "--click", NEW_NOTE, "--click", NOTE_FIELD, "--type", "Plans for Monday", "--wait", "1", "--type", " and Tuesday"],
     "SELECT title FROM notes ORDER BY created_at DESC, id DESC LIMIT 1", "Plans for Monday and Tuesday"),
    ("and so does a to-do", ["--key", "ctrl+3", "--click", "700,195", "--click", "436,296", "--type", "Ask about", "--wait", "1", "--type", " the card", "--wait", "1"],
     "SELECT notes FROM todos WHERE title = 'Send the Q3 report'", "Ask about the card"),
    ("a to-do from selected text gets a short title", f"{ADD_SELECTED} --click 1120,130 --click 1015,222", made_from_selected("todos"), f"{SHORT_TITLE} = {SELECTED}"),
    ("so does a reminder", f"{ADD_SELECTED} --click 1120,196 --click 1015,133", made_from_selected("todos"), f"{SHORT_TITLE} = {SELECTED}"),
    ("and an event", f"{ADD_SELECTED} --click 1120,162 --click 1062,215 --click 1224,340", made_from_selected("events"), f"{SHORT_TITLE} = {SELECTED}"),
]


def check(app, profile, name, steps, question, answer):
    with tempfile.TemporaryDirectory() as folder:
        copy = Path(folder) / "profile"
        shutil.copytree(profile, copy)

        def ask():
            with sqlite3.connect(copy / "scritto.sqlite") as database:
                return database.execute(question).fetchone()[0]

        before = ask()
        steps = steps if isinstance(steps, list) else steps.split()
        subprocess.run([app, "--profile", copy, "--key-file", copy / "key", "--size", "1280,860", *steps, "--picture", Path(folder) / "picture.png"], cwd=HERE, check=True, timeout=60)
        now = ask()
        expected = before + answer if isinstance(answer, int) else answer
        return now == expected, f"{'ok   ' if now == expected else 'WRONG'} {name}{'' if now == expected else f': {now!r} instead of {expected!r}'}"


app, profile = str(Path(sys.argv[1]).resolve()), sys.argv[2]
with ThreadPoolExecutor(4) as workers:
    results = list(workers.map(lambda one: check(app, profile, *one), CHECKS))
print("\n".join(line for _, line in results))
sys.exit(not all(is_right for is_right, _ in results))
