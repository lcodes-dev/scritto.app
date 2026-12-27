# Run by take.py. Nora's Tuesday morning: a pull request, an issue, a Jira issue, an email with all that belongs to it, a note and a to-do.
# The rows are pressed at their left, where the pointer is beside the text of the page that opens.

mark("github")
wait(0.2)
click(345, 519, after=1.2, does="Open a pull request")
scroll(400, 2.2)
wait(0.5)
key("Escape", after=0)

mark("issue")
click(345, 466, after=1.2, does="Open a GitHub issue")
scroll(200, 1.4)
wait(0.5)
key("Escape", after=0)

mark("jira")
click(345, 573, after=1.3, does="Open a Jira issue")
scroll(230, 1.5)
wait(0.6)
key("Escape", after=0)

mark("thread")
click(290, 303, after=1.4, does="Open the conversation")
scroll(520, 2.1)
wait(0.8)
scroll(-560, 1.0)

mark("note")
click(640, 189, after=1.7, does="Open the linked note")

mark("todos")
click(70, 184, after=0.6, does="Open the to-dos")
click(420, 300, after=2.0, does="Open a to-do")
