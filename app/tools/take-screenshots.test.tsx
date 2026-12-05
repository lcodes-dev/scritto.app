// Screenshots of the main screens, drawn by a real platform. The tests are in tests/, so this only runs when asked:
//   nsh test --target linux tools/take-screenshots.test.tsx   (or --target macos)
import { open, test } from "nsh/test";

test("main screens in light and dark", async () => {
  const app = await open("../App.tsx", { width: 1100, height: 760 });
  await app.waitFor("text:Welcome to Scritto");
  await app.screenshot("screenshots/01-welcome.png");
  await app.press("text:Try with demo mail");
  await app.waitFor("text:To read");
  await app.screenshot("screenshots/02-today.png");
  await app.press("text:Your account is on hold");
  await app.wait(300);
  await app.screenshot("screenshots/03-phishing-hints.png");
  await app.keyboard.press("escape");
  await app.press("text:Issue 112: working offline, on purpose");
  await app.wait(1500);
  await app.screenshot("screenshots/04-newsletter-with-logo.png");
  await app.press("label:Reply");
  await app.waitFor("label:Message");
  await app.type("label:Message", "Loved this issue, thank you!");
  await app.wait(500);
  await app.window(app.windowIds()[1]).screenshot("screenshots/05-composer-reply.png");
  await app.press("label:Discard");
  await app.press("label:Later >> nth=1");
  await app.type("label:Type when it comes back", "fri 3pm");
  await app.wait(300);
  await app.screenshot("screenshots/06-later-picker.png");
  await app.keyboard.press("escape");
  await app.keyboard.press("mod+k");
  await app.wait(300);
  await app.screenshot("screenshots/07-command-palette.png");
  await app.keyboard.press("escape");
  await app.keyboard.press("escape");
  await app.keyboard.press("mod+2");
  await app.wait(300);
  await app.press("text:Unread");
  await app.press("label:Person");
  await app.type("label:Find a person", "an");
  await app.wait(300);
  await app.screenshot("screenshots/08-inbox-filters.png");
  await app.keyboard.press("escape");
  await app.press("text:Clear");
  const conversationWithMyReply = app.texts().find((text) => text.includes(", Me"));
  if (conversationWithMyReply) {
    await app.press(`text:${conversationWithMyReply}`);
    await app.wait(1000);
    await app.screenshot("screenshots/09-conversation.png");
    await app.keyboard.press("escape");
  }
  await app.setColorScheme("dark");
  await app.wait(300);
  await app.screenshot("screenshots/10-inbox-dark.png");
  await app.keyboard.press("mod+1");
  await app.wait(300);
  await app.screenshot("screenshots/11-today-dark.png");
  await app.press("text:Signatures");
  await app.wait(300);
  await app.screenshot("screenshots/12-addresses-dark.png");
  await app.press("text:Add account");
  await app.press("text:Outlook");
  await app.wait(300);
  await app.screenshot("screenshots/13-add-outlook-dark.png");
});
