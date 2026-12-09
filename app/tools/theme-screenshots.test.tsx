// The main screens in every theme, light and dark, for checking the look across themes:
//   mkdir -p screenshots/themes && nsh test --target macos tools/theme-screenshots.test.tsx
// (--filter Paper for Paper alone, light and dark.)
import { open, test } from "nsh/test";

const THEMES = ["Paper", "Night", "Sage", "Harbour", "Clay", "Lilac"];

async function takeScreenshots(themes: string[]) {
  const app = await open("../App.tsx", { width: 1280, height: 860 });
  await app.waitFor("label:Licence key");
  await app.type(
    "label:Licence key",
    "dGVzdGVyQHNjcml0dG8uYXBw.gAmM9M5oQ8wab7nEChcrU4xOlyj9CtP2pS5pdQTO_IWxUhHKQsIGzwujVFz_VUcS07KNTxbDL6NKw2M_y-mnCA",
  );
  await app.press("label:Use this key");
  await app.press("text:Try with demo mail");
  await app.waitFor("text:To read");
  await app.wait(500);
  const dir = "screenshots/themes";
  for (const theme of themes) {
    for (const appearance of theme === "Night" ? ["Dark"] : ["Light", "Dark"]) {
      await app.press("text:Settings");
      await app.wait(200);
      await app.press(`label:${theme} theme`);
      await app.press(`label:${appearance} appearance`);
      await app.wait(300);
      const name = `${theme.toLowerCase()}-${appearance.toLowerCase()}`;
      await app.screenshot(`${dir}/${name}-settings.png`);
      for (const [shortcut, page] of [
        ["mod+1", "today"],
        ["mod+2", "inbox"],
        ["mod+3", "todo"],
        ["mod+4", "calendar"],
      ]) {
        await app.keyboard.press(shortcut);
        await app.wait(400);
        await app.screenshot(`${dir}/${name}-${page}.png`);
      }
      await app.press("label:Notes");
      await app.press("label:Call with Kiko");
      await app.wait(500);
      await app.screenshot(`${dir}/${name}-notes.png`);
      await app.keyboard.press("mod+2");
      await app.wait(300);
      await app.press("text:Anna Ferri >> nth=0");
      await app.wait(800);
      await app.screenshot(`${dir}/${name}-conversation.png`);
      await app.keyboard.press("escape");
    }
  }
}

test("main screens in every theme", () => takeScreenshots(THEMES), 600_000);
test("main screens in Paper", () => takeScreenshots(["Paper"]), 120_000);
