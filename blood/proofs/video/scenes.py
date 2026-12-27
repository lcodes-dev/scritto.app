# Run by take.py. Nora's Tuesday morning: the overview, GitHub, Jira, a conversation with all that belongs to it, search and themes.

mark("overview")
wait(1.2)
move(560, 480, 0.8, after=0.1)
act("Scroll the overview")
wheel(18, 0.035)
wait(0.5)
wheel(-18, 0.03)
wait(0.4)

mark("github")
click(430, 519, 0.5, after=1.0, does="Open a pull request")
move(700, 420, 0.4, after=0)
wheel(8, 0.04)
wait(0.3)
click(640, 571, 0.4, after=0.3)
act("Type a comment")
write("Tested on my phone. Merging.", 20)
click(985, 571, 0.5, after=1.0, does="Send the comment to GitHub")
click(1115, 27, 0.6, after=0.6)
click(1137, 235, 0.5, after=1.5, does="Merge the pull request")

mark("jira")
click(430, 510, 0.6, after=1.5, does="Open a Jira issue")
click(1125, 27, 0.7, after=1.4, does="Complete it in Jira")

mark("thread")
click(430, 303, 0.7, after=1.2, does="Open the conversation")
move(560, 189, 0.6, after=0.2)
click(812, 157, 0.7, after=1.3, does="Tick off a to-do")

mark("note")
click(640, 189, 0.6, after=1.2, does="Open the linked note")
click(345, 551, 0.6, after=0.8, does="Tick off a line of the note")

mark("todos")
click(70, 184, 0.7, after=0.7, does="Open the to-dos")
move(640, 420, 0.5, after=0)
act("Scroll the to-dos")
wheel(18, 0.035)
wait(0.6)

mark("search")
key("k", with_control=True)
wait(0.2)
act("Search 20,000 emails")
write("lisbon", 12)
wait(1.2)
click(500, 376, 0.6, after=1.3, does="Open an email from the search")
mark("found")

mark("settings")
click(70, 613, 0.6, after=0.4)
move(710, 350, 0.4, after=0)
wheel(70, 0.01)
wait(0.8)

mark("themes")
for x, y, theme in [
    (417, 260, "Paper"), (612, 260, "Night"), (807, 260, "Sage"), (1002, 260, "Harbour"),
    (612, 405, "Lilac"), (417, 405, "Clay"), (807, 405, "Blood light"), (1002, 405, "Blood dark"),
]:
    click(x, y, 0.25, after=0.35, does=theme)
click(70, 116, 0.6, after=1.6, does="Open the overview again")
