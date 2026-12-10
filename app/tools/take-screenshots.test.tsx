// Screenshots of the main screens, drawn by a real platform. The tests are in tests/, so this only runs when asked,
// with tools/act-as-claude-code.sh running beside it:
//   tools/act-as-claude-code.sh & nsh test --target linux tools/take-screenshots.test.tsx   (or --target macos)
import { open, test } from "nsh/test";

test("main screens in light and dark", async () => {
  const app = await open("../App.tsx", { width: 1280, height: 860 });
  await app.waitFor("label:Licence key");
  await app.type("label:Licence key", "SCRT.WRNG-0000");
  await app.press("label:Use this key");
  await app.waitFor("text:This licence key isn't right. Please copy it again from your email.");
  await app.screenshot("screenshots/00-licence.png");
  await app.clear("label:Licence key");
  await app.type(
    "label:Licence key",
    "dGVzdGVyQHNjcml0dG8uYXBw.gAmM9M5oQ8wab7nEChcrU4xOlyj9CtP2pS5pdQTO_IWxUhHKQsIGzwujVFz_VUcS07KNTxbDL6NKw2M_y-mnCA",
  );
  await app.press("label:Use this key");
  await app.press("text:Try with demo mail");
  await app.waitFor("text:To read");
  await app.wait(500);
  await app.screenshot("screenshots/01-today.png");

  await app.keyboard.press("mod+2");
  await app.wait(500);
  await app.screenshot("screenshots/02-inbox.png");

  await app.keyboard.press("mod+3");
  await app.press("text:Answer Anna about the launch date");
  await app.wait(500);
  await app.screenshot("screenshots/03-todo.png");
  await app.press("label:Today · 11:30");
  await app.wait(300);
  await app.screenshot("screenshots/04-todo-when-chip.png");
  await app.keyboard.press("escape");

  const texts = app.texts();
  const emailGroup = texts.indexOf("Email · replying ticks this off");
  const subject = texts.slice(emailGroup + 1).find((text) => text.length > 3);
  await app.press(`text:${subject}`);
  await app.wait(1000);
  await app.screenshot("screenshots/05-conversation-linked.png");
  await app.press("label:Add");
  await app.wait(300);
  await app.screenshot("screenshots/06-conversation-add.png");
  await app.press("label:Link an issue, from your connections");
  await app.type("label:Find an issue", "safari");
  await app.wait(300);
  await app.screenshot("screenshots/06-conversation-link-issue.png");
  await app.press("label:Safari: payment page stays blank, GitHub kiko-shop#231");
  await app.wait(500);
  await app.screenshot("screenshots/06-conversation-linked-issues.png");
  await app.keyboard.press("escape");

  await app.keyboard.press("mod+3");
  await app.press("text:Safari: payment page stays blank");
  await app.wait(500);
  await app.screenshot("screenshots/06-issue-linked-to-email.png");
  await app.keyboard.press("escape");

  await app.keyboard.press("mod+1");
  await app.press("label:Tick off Renew the domain");
  await app.wait(300);
  await app.screenshot("screenshots/07-done-toast.png");
  await app.keyboard.press("mod+3");
  await app.press("label:Answer Anna about the launch date >> nth=0");
  await app.wait(300);
  await app.screenshot("screenshots/08-done-from-email-offers-reply.png");
  await app.keyboard.press("mod+1");
  await app.wait(500);
  await app.screenshot("screenshots/09-today-finished-to-reply.png");

  for (const [name, typed] of [
    ["quick-capture-italian", "chiamare Anna domani alle 15"],
    ["quick-capture-in-three-days", "send Marta the invoice in 3 days"],
    ["quick-capture-next-month", "rinnovare il dominio il mese prossimo"],
    ["quick-capture-german", "Anna anrufen am Freitag um 9 Uhr"],
  ]) {
    await app.keyboard.press("mod+k");
    for (const key of typed) {
      await app.keyboard.press(key === " " ? "space" : key === key.toLowerCase() ? key : `shift+${key.toLowerCase()}`);
    }
    await app.wait(600);
    await app.screenshot(`screenshots/09-${name}.png`);
    if (name === "quick-capture-italian") {
      await app.press("text:See more");
      await app.wait(400);
      await app.screenshot("screenshots/09-quick-capture-see-more.png");
    }
    await app.keyboard.press("escape");
  }

  await app.keyboard.press("mod+4");
  await app.wait(500);
  await app.screenshot("screenshots/10-calendar-week.png");
  await app.press("label:View");
  await app.wait(300);
  await app.screenshot("screenshots/11-calendar-view-menu.png");
  await app.keyboard.press("escape");

  await app.press("label:Notes");
  await app.press("label:Call with Kiko");
  await app.wait(800);
  await app.screenshot("screenshots/12-notes.png");

  await app.press("label:Connections");
  await app.wait(300);
  await app.screenshot("screenshots/13-connections.png");

  await app.press("label:Claude Code and Codex, off");
  await app.press("label:On this computer");
  await app.waitFor("text:● Running");
  await app.press("label:Same for every account");
  for (const permission of ["Read", "Drafts", "To-dos, notes"]) {
    await app.press(`label:${permission} for lorenzo@example.com`);
  }
  await app.press("label:Read to-dos and notes");
  await app.waitFor("text:Review", { timeout: 30_000 });
  await app.press("label:Setup command for Claude Code");
  await app.wait(500);
  await app.screenshot("screenshots/16-claude-code-and-codex.png");
  await app.scroll("text:What they can do", 600);
  await app.wait(300);
  await app.screenshot("screenshots/17-claude-code-and-codex-activity.png");
  await app.press("text:Review");
  await app.wait(1000);
  await app.screenshot("screenshots/18-conversation-reply-draft.png");
  await app.keyboard.press("escape");

  await app.press("text:Settings");
  await app.wait(300);
  await app.screenshot("screenshots/14-settings.png");
  await app.scroll("text:Appearance", 700);
  await app.wait(300);
  await app.screenshot("screenshots/14-settings-filtering.png");
  await app.press("text:Blocked senders");
  await app.wait(300);
  await app.screenshot("screenshots/15-blocked-senders.png");

  await app.setColorScheme("dark");
  for (const [shortcut, name] of [
    ["mod+1", "today"],
    ["mod+2", "inbox"],
    ["mod+3", "todo"],
    ["mod+4", "calendar"],
  ]) {
    await app.keyboard.press(shortcut);
    await app.wait(400);
    await app.screenshot(`screenshots/20-${name}-dark.png`);
  }
}, 120_000);
