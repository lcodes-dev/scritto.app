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
  await app.press("text:The Weekly Desk");
  await app.wait(1500);
  await app.screenshot("screenshots/03-newsletter.png");
  await app.keyboard.press("escape");
  await app.keyboard.press("mod+2");
  await app.wait(300);
  await app.screenshot("screenshots/04-inbox.png");
  const conversationWithMyReply = app.texts().find((text) => text.includes(", Me"));
  if (conversationWithMyReply) {
    await app.press(`text:${conversationWithMyReply}`);
    await app.wait(1000);
    await app.screenshot("screenshots/05-conversation.png");
    await app.keyboard.press("escape");
  }
  await app.setColorScheme("dark");
  await app.wait(300);
  await app.screenshot("screenshots/06-inbox-dark.png");
  await app.press("text:Add account");
  await app.press("text:iCloud");
  await app.wait(300);
  await app.screenshot("screenshots/07-add-icloud-dark.png");
});
