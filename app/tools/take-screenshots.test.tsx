// Screenshots of the main screens, drawn by a real platform. Skipped in the normal test run.
//   SCRITTO_SCREENSHOTS=1 nsh test --target linux tools/take-screenshots.test.tsx   (or --target macos)
import { open, test } from "nsh/test";
import process from "process";

const testWhenAsked = process.env.SCRITTO_SCREENSHOTS ? test : test.skip;

testWhenAsked("main screens in light and dark", async () => {
  const app = await open("../App.tsx", { width: 1100, height: 760 });
  await app.waitFor("text:To read");
  await app.screenshot("screenshots/01-today.png");
  await app.press("text:The Weekly Desk");
  await app.wait(1500);
  await app.screenshot("screenshots/02-newsletter.png");
  await app.keyboard.press("escape");
  await app.keyboard.press("mod+2");
  await app.wait(300);
  await app.screenshot("screenshots/03-inbox.png");
  await app.setColorScheme("dark");
  await app.wait(300);
  await app.screenshot("screenshots/04-inbox-dark.png");
});
