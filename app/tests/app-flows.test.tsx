// The app's flows on the demo mailbox, as a user takes them.
import { expect, open, test } from "nsh/test";

const openOnADesktop = () => open("../App.tsx", { platform: "linux", width: 1100, height: 760 });

// Opens debug builds only: it is signed with the test key.
const TEST_LICENCE_CODE =
  "dGVzdGVyQHNjcml0dG8uYXBw.gAmM9M5oQ8wab7nEChcrU4xOlyj9CtP2pS5pdQTO_IWxUhHKQsIGzwujVFz_VUcS07KNTxbDL6NKw2M_y-mnCA";

// The tests share one throwaway profile: the first to open types the licence
// code and adds the demo mail.
async function openWithDemoMail() {
  const app = await openOnADesktop();
  if (app.shows("label:Licence key")) {
    await app.type("label:Licence key", TEST_LICENCE_CODE);
    await app.press("label:Use this key");
  }
  if (app.shows("text:Try with demo mail")) await app.press("text:Try with demo mail");
  return app;
}

test("Scritto starts with the free trial or a right licence, and links to buying one", async () => {
  const app = await openOnADesktop();
  await app.waitFor("label:Start the free trial");
  await app.type("label:Licence key", "not.a-code");
  await app.press("label:Use this key");
  await app.waitFor("text:This licence key isn't right. Please copy it again from your email.");
  await app.press("label:Buy a licence");
  expect(app.openedUrls()).toEqual(["https://scritto.app/buy"]);
});

test("Today lists what needs you and new senders, and a conversation opens over it and closes with Esc", async () => {
  const app = await openWithDemoMail();
  await app.waitFor("text:Up next");
  await app.waitFor("text:New senders");
  await app.press("text:Anna Ferri >> nth=0");
  await app.waitFor("label:Reply to Anna Ferri…");
  await app.keyboard.press("escape");
  await app.waitFor("label:Reply to Anna Ferri…", { state: "gone" });
});

test("searching the inbox, then archiving a conversation and undoing it", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "weekly desk");
  await app.waitFor("text:Search");
  await app.press("text:The Weekly Desk");
  await app.press("label:Done");
  await app.waitFor("text:Archived");
  await app.press("text:Undo");
  await app.waitFor("text:Undone: archived");
});

test("adding an account shows what went wrong when the server can't be reached", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Settings");
  await app.press("text:Add account");
  await app.press("text:Other mail account");
  await app.type("label:Email address", "me@example.com");
  await app.type("label:Password", "secret");
  await app.type("label:IMAP server", "127.0.0.1");
  await app.type("label:IMAP port", "1");
  await app.type("label:SMTP server", "127.0.0.1");
  await app.press("label:Add account");
  await app.waitFor("text:Couldn't reach 127.0.0.1.");
});

test("a typed time puts a conversation off, and Later lists it until it is brought back", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "weekly desk");
  await app.press("text:The Weekly Desk");
  await app.press("label:Later");
  await app.type("label:Type when it comes back", "tomorrow 8am");
  await app.keyboard.press("enter");
  await app.waitFor("text:Later: Tomorrow, 08:00");
  await app.keyboard.press("mod+6");
  await app.press("text:The Weekly Desk");
  await app.press("label:Bring back");
  await app.waitFor("text:Back in the inbox");
});

test("an email pretending to be a bank warns, and its sender can be blocked from the command palette", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "account on hold");
  await app.press("text:PayPal");
  await app.waitFor("text:This email may not be from who it says");
  await app.keyboard.press("mod+k");
  await app.press("text:Block service@paypal-accounts.example");
  await app.waitFor("text:Blocked");
  await app.waitFor("text:PayPal", { state: "gone" });
});

test("a to-do typed in the command palette is added for the day and time it names", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+k");
  for (const key of "call home tomorrow at 10") {
    await app.keyboard.press(key === " " ? "space" : key);
  }
  await app.waitFor("text:Tomorrow, 10:00");
  await app.keyboard.press("enter");
  await app.waitFor("label:Search or add", { state: "gone" });
  await app.keyboard.press("mod+3");
  await app.waitFor("text:call home");
}, 60000);

test("the command palette reads days typed in Italian and shows more found mail on request", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+k");
  for (const key of "chiamare Anna domani alle 15") {
    await app.keyboard.press(key === " " ? "space" : key === key.toLowerCase() ? key : `shift+${key.toLowerCase()}`);
  }
  await app.waitFor("text:Tomorrow, 15:00");
  await app.waitFor("text:See more");
  await app.press("text:See more");
  await app.waitFor("label:Search or add");
}, 60000);

test("a reply opened in its own window, and undoing its Send brings the window back", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "weekly desk");
  await app.press("text:The Weekly Desk");
  await app.press("label:Reply to The Weekly Desk…");
  await app.press("label:Open in a window");
  await app.waitFor("label:Message");
  await app.type("label:Message", "Thanks for this issue!");
  await app.press("label:Send >> nth=1");
  await app.waitFor("text:Sending");
  await app.press("text:Undo");
  await app.waitFor("label:Message");
  await app.press("label:Discard");
  await app.waitFor("label:Message", { state: "gone" });
});

test("a quick reply moves to its own window and back with what was written", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "weekly desk");
  await app.press("text:The Weekly Desk");
  await app.press("label:Reply to The Weekly Desk…");
  await app.type("label:Reply", "Thanks for this issue!");
  await app.press("label:Open in a window");
  await app.waitFor("label:Message");
  await app.waitFor("text:Thanks for this issue!");
  await app.waitFor("label:Show the signature and quoted text");
  await app.press("label:Back to quick reply");
  await app.waitFor("label:Message", { state: "gone" });
  await app.waitFor("text:Thanks for this issue!");
  await app.waitFor("label:Show the signature and quoted text");
  await app.press("label:Send");
  await app.waitFor("text:Sending");
});

test("a reply typed under the conversation is sent from there", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "weekly desk");
  await app.press("text:The Weekly Desk");
  await app.press("label:Reply to The Weekly Desk…");
  await app.type("label:Reply", "Thanks for this issue!");
  await app.press("label:Send");
  await app.waitFor("text:Sending");
});

test("pressing the names in an email shows everyone's address, and the rest of the header folds it", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "weekly desk");
  await app.press("text:The Weekly Desk");
  await app.press("label:Show the addresses >> nth=0");
  await app.waitFor("text:The Weekly Desk <letters@weeklydesk.example>");
  await app.press("label:Hide the addresses >> nth=0");
  await app.waitFor("text:The Weekly Desk <letters@weeklydesk.example>", { state: "gone" });
});

// Follows the test that blocks the bank's sender.
test("a blocked sender is listed under Settings until they are unblocked", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Settings");
  await app.press("text:Blocked");
  await app.waitFor("text:One sender");
  await app.press("label:Unblock");
  await app.waitFor("text:Nobody blocked.");
});

test("a sender address gets a new signature", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Settings");
  await app.press("text:Sender addresses and signatures");
  await app.clear("label:Signature for lorenzo@example.com");
  await app.type("label:Signature for lorenzo@example.com", "Lorenzo, Scritto");
  await app.press("label:Save");
  await app.waitFor("label:Save", { state: "gone" });
});

test("a typed to-do gets its day and list, and ticking it off can be undone", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+3");
  await app.type("label:Add a to-do", "Book the train tomorrow #Travel");
  await app.waitFor("text:New list: Travel");
  await app.keyboard.press("enter");
  await app.waitFor("label:Travel, 1");
  await app.press("label:Book the train >> nth=0");
  await app.waitFor("text:Done");
  await app.press("text:Undo");
  await app.waitFor("text:Undone: done");
});

test("a to-do made from an email shows under its subject, ticks off there, opens linked to the email, and goes back to it", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "weekly desk");
  await app.press("text:The Weekly Desk");
  await app.press("label:Add");
  await app.press("label:To-do, with a day");
  await app.press("text:Tomorrow");
  await app.press("label:Issue 112: working offline, on purpose");
  await app.waitFor("label:Issue 112: working offline, on purpose, done");
  await app.press("label:Issue 112: working offline, on purpose, done");
  await app.press("label:Issue 112: working offline, on purpose, Tomorrow");
  await app.waitFor("label:Mail The Weekly Desk");
  await app.press("label:Back to Issue 112: working offline, on purpose");
  await app.waitFor("label:Reply to The Weekly Desk…");
});

test("an imported issue is linked to an email, shows on both sides, and is unlinked", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "account on hold");
  await app.press("text:PayPal");
  await app.press("label:Add");
  await app.press("label:Link an issue, from your connections");
  await app.type("label:Find an issue", "safari");
  await app.press("label:Safari: payment page stays blank, GitHub kiko-shop#231");
  await app.press("label:Safari: payment page stays blank, GitHub kiko-shop#231");
  await app.waitFor("label:Mail PayPal");
  await app.press("label:Unlink from this email");
  await app.waitFor("label:Unlink from this email", { state: "gone" });
});

test("the calendar shows the week's events, opens one, and switches to the month", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+4");
  await app.press("text:Call with Kiko");
  await app.waitFor("label:Place");
  await app.press("label:Close");
  await app.press("label:Month view");
  await app.waitFor("text:Call with Kiko");
  await app.press("label:Calendars");
  await app.press("label:Add a calendar");
  await app.waitFor("text:Google Calendar");
});

test("newsletters wait in their bundle, where one can be unsubscribed from", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+1");
  await app.press("label:Open Newsletters");
  await app.press("text:Linear");
  await app.waitFor("text:In Newsletters");
  await app.press("label:Unsubscribe");
  await app.waitFor("text:Unsubscribed from Linear");
  await app.waitFor("text:In Newsletters · Unsubscribed");
});

test("a rule reads like a sentence and runs on the inbox when added", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Settings");
  await app.press("text:Rules");
  await app.type("label:Words the email contains", "invoice");
  await app.press("label:Part of the email: Sender");
  await app.press("text:Subject");
  await app.press("label:Add rule");
  await app.waitFor("text:When the subject contains “invoice”");
  await app.waitFor("text:Archive it");
});

test("Claude Code and Codex are switched on from Settings, with what each account allows", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Settings");
  await app.press("label:Draft replies with your coding agent, Off");
  await app.press("label:On this computer");
  await app.waitFor("text:● Running");
  expect(app.accessibility("label:Drafts for lorenzo@example.com")?.checked).toBe("false");
  await app.press("label:Drafts for lorenzo@example.com");
  await app.waitUntil(() => app.accessibility("label:Drafts for lorenzo@example.com")?.checked === "true");
  expect(app.accessibility("label:Send for lorenzo@example.com")?.disabled).toBe(true);
  await app.press("label:Setup command for Codex");
  await app.waitFor("text:Run it in any terminal, then ask: “Draft a reply to Marco about the Q4 budget”");
  await app.press("label:Disconnect");
  await app.waitFor("text:● Running", { state: "gone" });
});

test("the theme, light or dark and app icon chosen in Settings are kept for the next start", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Settings");
  expect(app.accessibility("label:Paper theme")?.selected).toBe(true);
  await app.press("label:Sage theme");
  await app.press("label:Dark appearance");
  expect(app.accessibility("label:Paper app icon")?.selected).toBe(true);
  await app.press("label:Plum app icon");
  const reopened = await openWithDemoMail();
  await reopened.press("text:Settings");
  expect(reopened.accessibility("label:Sage theme")?.selected).toBe(true);
  expect(reopened.accessibility("label:Dark appearance")?.selected).toBe(true);
  expect(reopened.accessibility("label:Paper theme")?.selected).toBe(false);
  expect(reopened.accessibility("label:Plum app icon")?.selected).toBe(true);
});

test("a checklist item typed in a note shows up in To-do, linked to the note", async () => {
  const app = await openWithDemoMail();
  await app.press("label:Notes");
  await app.press("label:New note");
  await app.type("label:Note", "Launch party");
  await app.keyboard.press("enter");
  await app.type("label:Note", "[ ] Book the terrace");
  await app.wait(800);
  await app.press("label:To-do");
  await app.press("text:Book the terrace");
  await app.waitFor("label:From note Launch party");
});

test("a note about an email is started from the email and links back to it", async () => {
  const app = await openWithDemoMail();
  await app.keyboard.press("mod+2");
  await app.type("label:Filter by words", "account on hold");
  await app.press("text:PayPal");
  await app.press("label:Add");
  await app.press("label:Note, quotes what you selected");
  await app.waitFor("label:Your account is on hold");
  await app.waitFor("label:Delete");
});

test("Connections lists the services to import from, and Jira asks for its site", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Settings");
  await app.press("text:Add a connection");
  await app.waitFor("text:Issues assigned to you that aren't done");
  await app.press("label:Connect Jira");
  await app.waitFor("label:Jira site");
  await app.waitFor("label:Jira token");
});

// Runs last: the other tests use the Studio account's mail.
test("an archived account keeps its mail by year, out of the inbox", async () => {
  const app = await openWithDemoMail();
  await app.press("text:Settings");
  await app.press("label:More for hello@studio.example");
  await app.press("text:Archive this account…");
  await app.press("label:Archive");
  await app.waitFor("text:Account archived");
  await app.press("label:More for hello@studio.example");
  await app.press("text:Open its mail");
  await app.waitFor("text:2026");
  await app.waitFor("label:Export as mbox");
});
