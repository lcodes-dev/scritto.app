// The app's flows on the demo mailbox, as a user takes them.
import { open, test } from "nsh/test";

const openOnADesktop = () => open("./App.tsx", { platform: "linux", width: 1100, height: 760 });

test("Today lists new mail to read, and an email opens over it and closes with Esc", async () => {
  const app = await openOnADesktop();
  await app.waitFor("text:To read");
  await app.press("text:The Weekly Desk");
  await app.waitFor("label:Done");
  await app.keyboard.press("escape");
  await app.waitFor("label:Done", { state: "gone" });
});

test("searching the inbox, then archiving an email and undoing it", async () => {
  const app = await openOnADesktop();
  await app.keyboard.press("mod+2");
  await app.type("label:Search all mail", "weekly desk");
  await app.waitFor("text:Search");
  await app.press("text:The Weekly Desk");
  await app.press("label:Done");
  await app.waitFor("text:Archived");
  await app.press("text:Undo");
  await app.waitFor("text:Undone: archived");
});
