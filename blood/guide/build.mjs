#!/usr/bin/env node
// Builds the guide: node blood/guide/build.mjs OUT. See README.md.
import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { escaped, FIGURES, flow, sequence } from './diagrams.mjs'
import { SCREENS, SIDEBAR, WINDOW } from './content/screens.mjs'
import { MAP } from './content/map.mjs'
import window from './content/window.mjs'
import mail from './content/mail.mjs'
import writing from './content/writing.mjs'
import plan from './content/plan.mjs'
import services from './content/services.mjs'

const GUIDE = dirname(fileURLToPath(import.meta.url))
const BLOOD = dirname(GUIDE)
const REPOSITORY = 'https://github.com/lcodes-dev/scritto.app'
const MOST_LINES = 64

const GROUPS = [['The window', window], ['Mail', mail], ['Writing', writing], ['Planning', plan], ['Settings and the outside', services]]
const PARTS = GROUPS.flatMap(([, parts]) => parts)
const partNamed = (id) => PARTS.find((part) => part.id === id) ?? fail(`There is no part called ${id}.`)

function fail(why) { throw new Error(why) }

const git = (...words) => execFileSync('git', ['-C', BLOOD, ...words], { encoding: 'utf8' }).trim()
// The commit that last touched the app, so the links stay right when only the guide changes.
const COMMIT = git('log', '-1', '--format=%H', '--', '.', ':!guide')
if (git('status', '--porcelain', '--', '.', ':!guide')) console.warn('The app has changes that are not committed: line numbers may not fit the links.')

/** A line without what stands before the kind of thing it declares. */
const bare = (line) => line.trimStart().replace(/^((pub|priv|shareable|linear) )+/, '')
const indentOf = (line) => line.length - line.trimStart().length

/** The code from the line with `anchor` to its end, with the comment above. "^" is the start of the file. */
function snippet(file, anchor, most = MOST_LINES) {
  const lines = readFileSync(join(BLOOD, file), 'utf8').trimEnd().split('\n')
  let start = 0, end = lines.length - 1
  if (anchor !== '^') {
    start = lines.findIndex((line) => bare(line).startsWith(bare(anchor)))
    if (start < 0) fail(`${file} has no line that starts with "${anchor}".`)
    const depth = indentOf(lines[start])
    end = start
    if (file.endsWith('.py')) {
      while (end + 1 < lines.length && (!lines[end + 1].trim() || indentOf(lines[end + 1]) > depth)) end++
    } else if (!/^[^{]*\{.*\}$|^[^[({]*=\s*[^[({"]+$/.test(lines[start].trim())) {
      // The first later line that is no deeper and closes what was opened.
      while (end + 1 < lines.length) {
        end++
        if (indentOf(lines[end]) === depth && /^[}\])]/.test(lines[end]) && !lines[end].endsWith('{')) break
        if (indentOf(lines[end]) > depth && lines[start].endsWith('= "') && lines[end].trimEnd().endsWith('"')) break
      }
    }
    while (start > 0 && /^\s*(\/\/|@|#)/.test(lines[start - 1])) start--
  }
  const cut = end - start + 1 > most
  if (cut) end = start + most - 1
  while (!lines[end].trim()) end--
  return { text: lines.slice(start, end + 1).join('\n'), first: start + 1, last: end + 1, cut }
}

const WORDS = /(\/\/.*$|^\s*#.*$|\/\*.*?\*\/)|("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')|\b(fn|pub|priv|let|mut|move|if|else|match|for|in|while|return|struct|enum|const|service|layer|bundle|needs|fails|fail|try|catch|provide|scope|fork|race|defer|errdefer|loop|break|continue|is|def|import|from|static|void|shareable|linear)\b/gm
const colored = (text) => {
  let out = '', at = 0
  for (const m of text.matchAll(WORDS)) {
    out += escaped(text.slice(at, m.index)) + `<span class="${m[1] ? 'c' : m[2] ? 's' : 'k'}">${escaped(m[0])}</span>`
    at = m.index + m[0].length
  }
  return out + escaped(text.slice(at))
}

function codeBlock([file, anchor, why, most], isFirst) {
  const { text, first, last, cut } = snippet(file, anchor, most)
  const address = `${REPOSITORY}/blob/${COMMIT}/blood/${file}#L${first}-L${last}`
  const name = anchor === '^' ? '' : bare(anchor).replace(/^(const|struct|enum|service|layer|fn|def) /, '').replace(/\($/, '')
  return `<details class="code"${isFirst ? ' open' : ''}><summary><span class="file">${file}${name ? ` <b>${escaped(name)}</b>` : ''}</span><span class="why">${why}</span></summary>
<div class="bar"><a href="${address}">Lines ${first} to ${last} on GitHub</a>${cut ? '<span>goes on in the file</span>' : ''}<button type="button" class="copy">Copy</button></div>
<div class="scroll" tabindex="0" role="region" aria-label="Code of ${file}"><pre><code>${colored(text)}</code></pre></div></details>`
}

const figure = (drawing, caption) => `<figure><div class="scroll">${drawing}</div><figcaption>${caption}</figcaption></figure>`

/** The part of a picture that a hotspot covers, as a small view. */
function view(part) {
  const spots = SCREENS.flatMap((screen) => screen.spots.filter(([id]) => id === part.id).map((spot) => [screen, spot]))
  if (!spots.length) return { image: '', places: 'It can\'t be seen in the window.' }
  const [screen, [, x, y, w, h]] = spots[0]
  // Some room around it, and never taller than wide.
  const width = Math.min(Math.max(w + 40, 320), 600), height = Math.min(h + 32, width * 0.5)
  const left = Math.min(Math.max(x - 20, 0), WINDOW.width - width), top = Math.min(Math.max(y - 16, 0), WINDOW.height - height)
  const at = `${(100 * left) / (WINDOW.width - width)}% ${(100 * top) / (WINDOW.height - height)}%`
  const image = `<div class="view" role="img" aria-label="${escaped(part.name)} in the app" style="--light:url(${screen.id}-light.webp);--dark:url(${screen.id}-dark.webp);aspect-ratio:${width}/${height};max-width:${Math.round(width)}px;background-size:${(100 * WINDOW.width) / width}%;background-position:${at}"></div>`
  const names = [...new Map(spots.map(([s]) => [s.id, s.name]))].map(([id, name]) => `<a href="#screen-${id}">${name}</a>`)
  return { image, places: `Seen on ${names.join(', ')}.` }
}

function partSection(part) {
  const place = PARTS.indexOf(part)
  const [before, after] = [PARTS[(place + PARTS.length - 1) % PARTS.length], PARTS[(place + 1) % PARTS.length]]
  const { image, places } = view(part)
  const steps = part.steps ?? []
  let diagram = ''
  if (part.flow) diagram = figure(flow(part.id, part.flow, steps.flatMap((s, i) => s.a.map((a) => [a, i + 1]))), part.flow.caption)
  if (part.seq) diagram = figure(sequence(part.id, part.seq, steps), part.seq.caption)
  const own = part.figure ? figure(...FIGURES[part.figure]()) : ''
  const list = steps.length ? `<ol class="steps">${steps.map((s, i) => `<li><button type="button" data-step="${i + 1}"><span class="n">${i + 1}</span><span>${s.t}</span></button></li>`).join('')}</ol>` : ''
  return `<section class="part" id="part-${part.id}" data-part="${part.id}" aria-labelledby="title-${part.id}" hidden>
<div class="head"><div><h2 id="title-${part.id}" tabindex="-1">${part.title}</h2><p class="lede">${part.lede}</p><p class="where">${places}</p></div>${image}</div>
<h3>How it works</h3>
${diagram ? `<div class="works">${diagram}${list}</div>` : ''}${own}
<div class="two"><div><h3>How it was built</h3>${part.built.map((p) => `<p>${p}</p>`).join('')}</div>
<div><h3>Tradeoffs</h3>${part.trade.map(([chose, over, so]) => `<div class="trade"><p><b>${chose}</b><br><span>instead of ${over}</span></p><p>${so}</p></div>`).join('')}</div></div>
<h3>Code to read</h3>
${part.code.map((c, i) => codeBlock(c, i === 0)).join('\n')}
${part.limits ? `<div class="limits"><h3>Good to know</h3><ul>${part.limits.map((l) => `<li>${l}</li>`).join('')}</ul></div>` : ''}
<nav class="next" aria-label="Other parts"><a href="#${before.id}"><span>Before</span>${before.name}</a><a href="#app">Back to the app</a><a href="#${after.id}"><span>Next</span>${after.name}</a></nav>
</section>`
}

const box = ([x, y, w, h]) => `left:${(100 * x) / WINDOW.width}%;top:${(100 * y) / WINDOW.height}%;width:${(100 * w) / WINDOW.width}%;height:${(100 * h) / WINDOW.height}%`

function screenView(screen, isFirst) {
  const image = (look) => `<img class="${look}" src="${screen.id}-${look}.webp" width="2560" height="1720" alt="Scritto for Linux: ${escaped(screen.name)}" loading="${isFirst ? 'eager' : 'lazy'}">`
  const doors = screen.sidebar ? SIDEBAR.filter(([to]) => to !== screen.id).map(([to, name, ...at]) => `<a class="door" href="#screen-${to}" aria-label="Go to ${name}" style="${box(at)}"></a>`).join('') : ''
  const spots = screen.spots.map(([id, ...at]) => `<a class="spot" href="#${partNamed(id).id}" style="${box(at)}"><span>${partNamed(id).name}</span></a>`).join('')
  const names = [...new Set(screen.spots.map(([id]) => id))]
  return `<div class="screen" id="screen-${screen.id}"${isFirst ? '' : ' hidden'}><div class="shot">${image('light')}${image('dark')}${doors}${spots}</div>
<p class="names">${names.map((id) => `<a href="#${id}">${partNamed(id).name}</a>`).join('')}</p></div>`
}

const onScreens = new Set(SCREENS.flatMap((s) => s.spots.map(([id]) => id)))
const onMap = new Set(Object.values(MAP.nodes).map((n) => n[4]))
for (const part of PARTS) if (!onScreens.has(part.id) && !onMap.has(part.id)) fail(`Nothing opens ${part.id}.`)
for (const id of onMap) partNamed(id)

const fill = {
  css: readFileSync(join(GUIDE, 'page.css'), 'utf8'),
  js: readFileSync(join(GUIDE, 'page.js'), 'utf8'),
  tabs: SCREENS.map((s, i) => `<a href="#screen-${s.id}"${i ? '' : ' aria-current="true"'}>${s.name}</a>`).join('') + '<a href="#screen-map">Under the window</a>',
  screens: SCREENS.map((s, i) => screenView(s, i === 0)).join('\n'),
  map: figure(flow('map', MAP, MAP.arrows.map((a) => [a]), (id) => id), MAP.caption),
  parts: PARTS.map(partSection).join('\n'),
  index: GROUPS.map(([name, parts]) => `<div><h3>${name}</h3><ul>${parts.map((p) => `<li><a href="#${p.id}">${p.title}</a></li>`).join('')}</ul></div>`).join(''),
  count: String(PARTS.length),
  commit: `<a href="${REPOSITORY}/tree/${COMMIT}/blood">${COMMIT.slice(0, 7)}</a>`,
}
const page = readFileSync(join(GUIDE, 'page.html'), 'utf8').replace(/\{\{(\w+)\}\}/g, (_, name) => fill[name] ?? fail(`Nothing fills {{${name}}}.`))

const out = process.argv[2] ?? fail('Say where to put the guide: build.mjs OUT')
mkdirSync(out, { recursive: true })
writeFileSync(join(out, 'index.html'), page)
for (const { id } of SCREENS) for (const look of ['light', 'dark']) {
  const name = `${id}-${look}.webp`
  if (!existsSync(join(GUIDE, 'pictures', name))) fail(`The picture ${name} is missing.`)
  cpSync(join(GUIDE, 'pictures', name), join(out, name))
}
console.log(`${PARTS.length} parts, ${Math.round(page.length / 1024)} KB, code at ${COMMIT.slice(0, 7)}: ${out}/index.html`)
