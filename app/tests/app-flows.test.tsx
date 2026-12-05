// The app's flows on the demo mailbox, as a user takes them.
import { open, test } from "nsh/test";

const openOnADesktop = () => open("../App.tsx", { platform: "linux", width: 1100, height: 760 });

// The tests share one throwaway profile: the first to open adds the demo mail.
async function openWithDemoMail() {
  const app = await openOnADesktop();
  if (app.shows("text:Try with demo mail")) await app.press("text:Try with demo mail");
  return app;
}

test("Today lists new mail to read, and a conversation opens over it and closes with Esc", async () => {
  const app = await openWithDemoMail();
  await app.waitFor("text:To read");
  await app.press("text:The Weekly Desk");
  await app.waitFor("label:Done");
  await app.keyboard.press("escape");
  await app.waitFor("label:Done", { state: "gone" });
});

test("searching the inbox, then archiving a conversation and undoing it", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Search all mail", "weekly desk");
  await app.waitFor("text:Search");
  await app.press("text:The Weekly Desk");
  await app.press("label:Done");
  await app.waitFor("text:Archived");
  await app.press("text:Undo");
  await app.waitFor("text:Undone: archived");
});

test("adding an account shows what went wrong when the server can't be reached", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Add account");
  await app.press("text:Other mail account");
  await app.type("label:Email address", "me@example.com");
  await app.type("label:Password", "secret");
  await app.type("label:IMAP server", "127.0.0.1");
  await app.type("label:Port", "1");
  await app.press("label:Add account >> nth=1");
  await app.waitFor("text:Couldn't reach 127.0.0.1.");
});
