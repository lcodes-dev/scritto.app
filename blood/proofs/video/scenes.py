# Run by take.py. Nora's Tuesday morning, from the overview to a new theme.

mark("overview")
wait(1.7)
move(560, 357, 0.9, after=0.25)
move(560, 303, 0.4, after=0.2)

mark("senders")
click(430, 195, 0.6, after=0.9)  # Hana Kimura
click(1045, 305, 0.8, after=0.9)  # Allow
click(968, 287, 0.6, after=1.1)  # Block

mark("mail")
click(70, 116, 0.7, after=0.45)  # Overview
click(430, 195, after=0.7)  # Maya's email
wheel(5)
wait(0.5)
drag(334, 415, 597, 0.9)  # "Please send me the final price list by Friday"
click(1115, 27, 0.7, after=0.45)  # Add
click(960, 129, 0.5, after=0.6)  # To-do
key("Return")
wait(1.3)

mark("reply")
move(700, 560, 0.4, after=0)
wheel(6)
wait(0.3)
click(1063, 577, 0.5, after=0.8)  # Reply
write("Hi Maya, the 26th is perfect!\nThe price list is on its way.", 22)
wait(0.35)
click(1070, 635, 0.6, after=1.5)  # Send

mark("capture")
key("k", with_control=True)
wait(0.25)
write("Visit Hana's bakery Thursday 15:00", 19)
wait(0.6)
key("Tab")  # An event instead of a to-do
wait(0.45)
key("Return")
wait(0.35)

mark("calendar")
click(70, 218, 0.6, after=0.6)
move(858, 520, 0.8, after=1.3)

mark("work")
click(70, 184, 0.7, after=0.4)  # To-do
move(640, 420, 0.5, after=0)
wheel(18, 0.04)
wait(0.5)
mark("work items")
click(520, 420, 0.5, after=1.0)  # The pull request
wheel(4)
wait(0.9)

mark("search")
key("k", with_control=True)
wait(0.25)
write("lisbon", 11)
wait(0.9)
click(500, 376, 0.6, after=1.3)  # Leo's email
mark("found")

mark("settings")
click(70, 613, 0.6, after=0.4)
move(710, 350, 0.4, after=0)
wheel(70, 0.01)
wait(0.8)

mark("themes")
click(980, 284, 0.5, after=0.55)  # Sage
click(450, 413, 0.5, after=0.55)  # Harbour
click(710, 413, 0.35, after=0.55)  # Clay
click(980, 413, 0.35, after=0.55)  # Lilac
click(710, 284, 0.45, after=0.6)  # Night
click(70, 116, 0.7, after=1.6)  # Overview
