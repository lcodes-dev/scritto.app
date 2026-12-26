// Opens the pages the Go app makes for the samples in Chromium, and writes for each a picture and the place of
// every piece of text, picture and coloured box. Usage: node measure.cjs PAGES_FOLDER OUT_FOLDER
const { chromium } = require('playwright');
const fs = require('fs');
const path = require('path');

const [pages, out] = process.argv.slice(2);
const widths = [700, 380];

// The Go page cuts off what a sender made wider than the page. Ours makes it as wide as its place, so for the
// comparison Chromium has to do the same.
function keepOnPage() {
  const root = document.getElementById('scritto-email');
  // What an element asks for, which its computed style only tells while it isn't shown.
  root.style.display = 'none';
  const asked = [...root.querySelectorAll('*')].map((element) => {
    const style = getComputedStyle(element);
    return { element, isTable: style.display === 'table', width: style.width, most: style.maxWidth, least: style.minWidth };
  });
  root.style.display = '';
  const isWide = (value) => value.endsWith('px') && parseFloat(value) > innerWidth;
  for (const { element, isTable, width, most, least } of asked) {
    const isPicture = element.tagName === 'IMG';
    if (isWide(width)) {
      if (isPicture || isWide(most)) element.style.setProperty('max-width', '100%', 'important');
      if (!isPicture) element.style.setProperty('width', isTable ? '100%' : 'auto', 'important');
    }
    if (isWide(least)) element.style.setProperty('min-width', '0', 'important');
  }
}

function measure() {
  const root = document.getElementById('scritto-email');
  const round = (value) => Math.round(value * 100) / 100;
  const place = (rect) => ({ x: round(rect.left), y: round(rect.top), w: round(rect.width), h: round(rect.height) });
  const texts = [], pictures = [], boxes = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode;
    if (node.parentElement.closest('style')) continue;
    // What is in a folded quote still has a place, but isn't shown.
    const parent = node.parentElement;
    if (!parent.checkVisibility() || (parent.tagName === 'DETAILS' && !parent.open)) continue;
    // One piece for each line the text is on.
    let piece = null;
    const range = document.createRange();
    const finish = () => { if (piece && piece.text.trim()) texts.push(piece); piece = null; };
    for (let index = 0; index < node.data.length; ) {
      const size = node.data.codePointAt(index) > 0xffff ? 2 : 1;
      range.setStart(node, index);
      range.setEnd(node, index + size);
      const rects = range.getClientRects();
      const rect = rects[rects.length - 1];
      const letters = node.data.slice(index, index + size);
      index += size;
      if (!rect || (rect.width === 0 && !letters.trim())) continue;
      if (piece && Math.abs(rect.top - piece.y) > 1) finish();
      if (!piece) {
        const style = getComputedStyle(node.parentElement);
        piece = { text: '', ...place(rect), color: style.color, weight: style.fontWeight, italic: style.fontStyle === 'italic', size: parseFloat(style.fontSize) };
      }
      piece.text += letters;
      if (letters.trim()) piece.w = round(rect.right - piece.x);
    }
    finish();
  }
  for (const element of root.querySelectorAll('*')) {
    if (!element.checkVisibility()) continue;
    const rect = element.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) continue;
    if (element.tagName === 'IMG') pictures.push({ alt: element.alt, ...place(rect) });
    const style = getComputedStyle(element);
    const borders = ['Top', 'Right', 'Bottom', 'Left'].map((side) => style['border' + side + 'Style'] === 'none' ? 0 : parseFloat(style['border' + side + 'Width']));
    const filled = style.backgroundColor !== 'rgba(0, 0, 0, 0)' && style.backgroundColor !== 'transparent';
    if (element.tagName !== 'IMG' && (filled || borders.some((width) => width > 0))) {
      boxes.push({ tag: element.tagName.toLowerCase(), ...place(rect), background: filled ? style.backgroundColor : '', borders, borderStyle: style.borderTopStyle, borderColor: style.borderTopWidth !== '0px' ? style.borderTopColor : style.borderBottomWidth !== '0px' ? style.borderBottomColor : style.borderLeftColor });
    }
  }
  return { height: Math.ceil(root.getBoundingClientRect().bottom), texts, pictures, boxes };
}

(async () => {
  const browser = await chromium.launch();
  const files = fs.readdirSync(pages).filter((file) => file.endsWith('.html')).sort();
  await Promise.all(widths.map(async (width) => {
    const context = await browser.newContext({ viewport: { width, height: 800 }, deviceScaleFactor: 2 });
    const page = await context.newPage();
    for (const file of files) {
      const name = `${path.basename(file, '.html')}-${width}`;
      await page.goto('file://' + path.resolve(pages, file));
      await page.evaluate(keepOnPage);
      // Quotes are measured folded and open.
      for (const open of [false, true]) {
        const quotes = await page.evaluate((open) => {
          const all = [...document.querySelectorAll('details.scritto-quote')];
          for (const quote of all) quote.open = open;
          return all.length;
        }, open);
        if (open && quotes === 0) continue;
        const shown = open ? name + '-open' : name;
        const places = await page.evaluate(measure);
        await page.setViewportSize({ width, height: Math.max(places.height, 10) });
        fs.writeFileSync(path.join(out, shown + '.json'), JSON.stringify(places, null, 1));
        await page.screenshot({ path: path.join(out, shown + '.png') });
      }
    }
  }));
  await browser.close();
})();
