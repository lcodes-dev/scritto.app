// Draws the diagrams as SVG while the guide is built: flows of boxes, conversations between programs, and four figures
// of their own. Colours come from the page's CSS, so they follow light and dark; the arrows' tip is
// in page.html.

const NODE = { width: 166, height: 62 }
const CELL = { width: 212, height: 112 }
const EDGE = 8

export const escaped = (text) => text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

const svg = (width, height, label, body) =>
  `<svg viewBox="0 0 ${width} ${height}" style="max-width:${width}px;min-width:${Math.min(width, Math.round(width * 0.8))}px" role="img" aria-label="${escaped(label)}">${body}</svg>`

const box = (x, y, title, sub, kind) =>
  `<rect x="${x}" y="${y}" width="${NODE.width}" height="${NODE.height}" rx="${kind === 'person' ? 31 : 10}"/>` +
  `<text class="title" x="${x + NODE.width / 2}" y="${y + (sub ? 27 : 36)}">${escaped(title)}</text>` +
  (sub ? `<text class="sub" x="${x + NODE.width / 2}" y="${y + 45}">${escaped(sub)}</text>` : '')

const badge = (x, y, number) => `<circle cx="${x}" cy="${y}" r="10"/><text class="number" x="${x}" y="${y + 4}">${number}</text>`

function checkText(where, title, sub) {
  if (title.length > 26 || (sub ?? '').length > 30) throw new Error(`${where}: too long for a box: ${title} / ${sub}`)
}

const plain = (html) => html.replace(/<[^>]+>/g, '')

/** The points an arrow goes through. `route`: "h" leaves sideways, "v" up or down, "z" sideways at both ends. */
function route(from, to, kind, shift) {
  const [ax, ay, bx, by] = [from.x + NODE.width / 2, from.y + NODE.height / 2, to.x + NODE.width / 2, to.y + NODE.height / 2]
  const right = Math.sign(bx - ax), down = Math.sign(by - ay)
  const [w, h] = [NODE.width / 2, NODE.height / 2]
  if (ay === by) return [[ax + right * w, ay + shift], [bx - right * w, by + shift]]
  if (ax === bx) return [[ax + shift, ay + down * h], [bx + shift, by - down * h]]
  if (kind === 'z') {
    const middle = (ax + right * w + bx - right * w) / 2
    return [[ax + right * w, ay], [middle, ay], [middle, by], [bx - right * w, by]]
  }
  if (kind === 'v') return [[ax + shift, ay + down * h], [ax + shift, by], [bx - right * w, by]]
  return [[ax + right * w, ay + shift], [bx, ay + shift], [bx, by - down * h]]
}

const crosses = ([ax, ay], [bx, by], node) =>
  Math.max(ax, bx) > node.x + 1 && Math.min(ax, bx) < node.x + NODE.width - 1 && Math.max(ay, by) > node.y + 1 && Math.min(ay, by) < node.y + NODE.height - 1

/** The middle of the longest stretch, where the number goes. */
function middleOf(points) {
  let best = 0, at = [0, 0]
  for (let i = 1; i < points.length; i++) {
    const [[ax, ay], [bx, by]] = [points[i - 1], points[i]]
    const length = Math.abs(ax - bx) + Math.abs(ay - by)
    if (length > best) [best, at] = [length, [(ax + bx) / 2, (ay + by) / 2]]
  }
  return at
}

/** Boxes in a grid with arrows. `arrows` is a list of [arrow, number]; numberless ones are drawn plain. With `linkOf`, each box
 *  is a link to what that gives for its last field. */
export function flow(where, { nodes, caption }, arrows, linkOf) {
  const placed = {}
  for (const [id, [column, row, title, sub, kind]] of Object.entries(nodes)) {
    checkText(where, title, sub)
    placed[id] = { x: EDGE + column * CELL.width, y: EDGE + row * CELL.height, title, sub, kind }
  }
  const all = Object.values(placed)
  const width = Math.max(...all.map((n) => n.x)) + NODE.width + EDGE
  const height = Math.max(...all.map((n) => n.y)) + NODE.height + EDGE

  const parsed = arrows.map(([text, number]) => {
    const [, from, to, kind] = text.match(/^(\w+)>(\w+)(?::(\w))?$/)
    if (!placed[from] || !placed[to]) throw new Error(`${where}: no box for ${text}`)
    return { text, from, to, kind, number, pair: [from, to].sort().join() }
  })
  const badges = []
  const numbers = []
  const lines = parsed.map((arrow) => {
    const same = parsed.filter((other) => other.pair === arrow.pair)
    const shift = (same.indexOf(arrow) - (same.length - 1) / 2) * 24
    const points = route(placed[arrow.from], placed[arrow.to], arrow.kind, shift)
    for (const [id, node] of Object.entries(placed)) {
      if (id !== arrow.from && id !== arrow.to && points.some((p, i) => i && crosses(points[i - 1], p, node))) throw new Error(`${where}: ${arrow.text} crosses ${id}`)
    }
    const path = `<path d="M${points.map((p) => p.join(' ')).join('L')}" marker-end="url(#tip)"/>`
    if (!arrow.number) return `<g class="arrow">${path}</g>`
    const [x, y] = middleOf(points)
    if (badges.some(([bx, by]) => Math.hypot(bx - x, by - y) < 20)) throw new Error(`${where}: the number of ${arrow.text} is on another one`)
    badges.push([x, y])
    numbers.push(`<g class="arrow" data-step="${arrow.number}">${badge(x, y, arrow.number)}</g>`)
    return `<g class="arrow" data-step="${arrow.number}">${path}</g>`
  })
  const boxes = Object.entries(placed).map(([id, n]) => {
    const steps = [...new Set(parsed.filter((a) => a.number && (a.from === id || a.to === id)).map((a) => a.number))].join(' ')
    const drawn = `<g class="box ${n.kind && !linkOf ? n.kind : 'mine'}" data-steps="${steps}">${box(n.x, n.y, n.title, n.sub, n.kind)}</g>`
    return linkOf ? `<a href="#${linkOf(n.kind)}">${drawn}</a>` : drawn
  })
  return svg(width, height, plain(caption), [...lines, ...numbers, ...boxes].join(''))
}

/** Programs side by side, with what they say to each other from top to bottom. */
export function sequence(where, { actors, caption }, steps) {
  const gap = actors.length > 3 ? 208 : 268
  const x = Object.fromEntries(actors.map(([id], i) => [id, EDGE + NODE.width / 2 + i * gap]))
  const width = EDGE * 2 + NODE.width + (actors.length - 1) * gap
  const top = EDGE + NODE.height, height = top + 24 + steps.length * 46
  let body = actors.map(([id]) => `<path class="life" d="M${x[id]} ${top}V${height - 4}"/>`).join('')
  body += actors.map(([id, title, sub, kind]) => {
    checkText(where, title, sub)
    return `<g class="box ${kind ?? 'mine'}">${box(x[id] - NODE.width / 2, EDGE, title, sub, kind)}</g>`
  }).join('')
  steps.forEach((step, i) => {
    const [from, to] = step.a[0].split('>')
    const y = top + 42 + i * 46, side = Math.sign(x[to] - x[from])
    const start = x[from] + side * 10, middle = (x[from] + x[to]) / 2
    if (step.l.length * 6.4 > Math.abs(x[to] - x[from]) - 20) throw new Error(`${where}: too long for its arrow: ${step.l}`)
    body += `<g class="arrow" data-step="${i + 1}"><path d="M${start} ${y}H${x[to] - side * 2}" marker-end="url(#tip)"/>${badge(x[from], y, i + 1)}<text class="said" x="${middle}" y="${y - 7}">${escaped(step.l)}</text></g>`
  })
  return svg(width, height, plain(caption), body)
}

const label = (x, y, text, className = 'sub', anchor = 'middle') => `<text class="${className}" x="${x}" y="${y}" text-anchor="${anchor}" style="text-anchor:${anchor}">${escaped(text)}</text>`

// The rule of `Color.within` in emailpage/recolor.blood.
const lightness = (c) => (Math.max(...c) + Math.min(...c)) / 510
function within(c, least, most) {
  const own = lightness(c), wanted = Math.min(Math.max(own, least), most)
  if (own === wanted) return c
  const toward = wanted > own ? 255 : 0, amount = Math.abs(wanted - own) / Math.abs(toward / 255 - own)
  return c.map((v) => Math.floor(Math.min(Math.max(v + (toward - v) * amount + 0.5, 0), 255)))
}

function colours() {
  const samples = [[16, 42, 110], [200, 30, 40], [34, 160, 90], [250, 225, 140]]
  const css = (c) => `rgb(${c.join()})`
  const at = (l) => 190 + l * 480
  let body = ''
  const rows = [['In the email', null], ['In a light theme', [0.12, 0.5]], ['In a dark theme', [0.6, 0.9]]]
  rows.forEach(([name, range], i) => {
    const y = 44 + i * 96
    body += label(16, y + 5, name, 'title', 'start')
    body += `<path class="life" d="M${at(0)} ${y}H${at(1)}"/>`
    if (range) body += `<rect class="band" x="${at(range[0])}" y="${y - 40}" width="${at(range[1]) - at(range[0])}" height="80" rx="16"/>`
    samples.forEach((c, lane) => {
      const shown = range ? within(c, ...range) : c
      body += `<circle class="swatch" cx="${at(lightness(shown))}" cy="${y + lane * 18 - 27}" r="8" style="fill:${css(shown)}"/>`
    })
  })
  body += label(at(0), 298, 'black') + label(at(1), 298, 'white') + label(at(0.31), 298, 'readable on light') + label(at(0.75), 298, 'readable on dark')
  const caption = 'Four coloured texts, placed by lightness. A colour outside the range is moved to its edge and keeps its hue.'
  return [svg(700, 312, caption, body), caption]
}

function meanings() {
  const groups = [['Newsletters', 150, 80, [[-34, -14], [-8, 26], [28, -22], [36, 16], [-30, 20]]], ['Notifications', 420, 70, [[-36, 6], [4, -26], [30, 18], [-6, 24], [38, -10]]], ['From people', 300, 205, [[-40, 2], [0, -24], [36, 4], [-12, 22], [22, 22]]]]
  const mail = [215, 125]
  let body = groups.map(([, x, y], i) => `<path class="${i ? 'life' : 'near'}" d="M${mail.join(' ')}L${x} ${y}"/>`).join('')
  for (const [name, x, y, dots] of groups) {
    body += dots.map(([dx, dy]) => `<circle class="example" cx="${x + dx}" cy="${y + dy}" r="5"/>`).join('') + `<circle class="average" cx="${x}" cy="${y}" r="9"/>`
    body += label(x + 58, y + 5, name, 'title', 'start')
  }
  body += `<circle class="new" cx="${mail[0]}" cy="${mail[1]}" r="8"/>` + label(mail[0] + 14, mail[1] + 18, 'new email', 'sub', 'start')
  const caption = 'A sketch of the idea in two dimensions instead of 384. Small dots are examples, large ones their averages. The new email is closest to the newsletters.'
  return [svg(600, 250, caption, body), caption]
}

function paragraphs() {
  const rows = [['Hi Anna,', 3, 3], ['The B2B area needs two more weeks', 7, 12], ['Does 18 January work for you?', 9, 9]]
  let body = label(16, 22, 'Paragraphs before', 'title', 'start') + label(396, 22, 'After typing "s"', 'title', 'start')
  rows.forEach(([text, before, after], i) => {
    const y = 40 + i * 50, changed = before !== after
    for (const [x, stamp, isNew] of [[8, before, false], [388, after, changed]]) {
      body += `<g class="box ${isNew ? 'changed' : 'mine'}"><rect x="${x}" y="${y}" width="330" height="38" rx="9"/>${label(x + 14, y + 24, isNew ? text : text.replace('weeks', 'week'), 'line', 'start')}${label(x + 316, y + 24, `stamp ${stamp}`, 'sub', 'end')}</g>`
    }
    body += `<g class="arrow"><path d="M342 ${y + 19}H384" marker-end="url(#tip)"/></g>`
    body += label(730, y + 24, changed ? 'laid out again' : 'kept', changed ? 'title' : 'sub', 'start')
  })
  const caption = 'Only the paragraph with a new stamp is laid out. The old one goes into the undo step, so nothing has to be worked out backwards.'
  return [svg(840, 200, caption, body), caption]
}

function sending() {
  const at = (s) => 20 + s * 44
  const rows = [
    [0, 10, 'Waits', 'Undo brings the draft back'], [10, 13.5, 'Being sent', 'no way back'], [13.5, 18, 'Sent', 'copy kept'],
  ]
  let body = rows.map(([from, to, title, sub], i) => `<g class="box ${['mine', 'changed', 'store'][i]}"><rect x="${at(from) + 2}" y="54" width="${at(to) - at(from) - 4}" height="58" rx="10"/>${label((at(from) + at(to)) / 2, 80, title, 'title')}${label((at(from) + at(to)) / 2, 98, sub)}</g>`).join('')
  body += `<path class="life" d="M${at(0)} 134H${at(18)}"/>`
  for (const [s, text, anchor] of [[0, 'Send is pressed', 'start'], [10, '10 s: the draft is claimed', 'middle'], [13.5, 'the server took it', 'start']]) body += `<path class="tick" d="M${at(s)} 128v12"/>${label(at(s), 158, text, 'sub', anchor)}`
  body += `<g class="arrow"><path d="M${at(11.7)} 50C${at(11.4)} 10 ${at(7)} 10 ${at(6)} 26"/></g>` + label(at(5.9), 40, 'the app stops here: "This may have been sent"', 'line', 'end')
  const caption = 'The life of an email after Send. The only moment of doubt is the short one in the middle, and the app says so instead of guessing.'
  return [svg(830, 176, caption, body), caption]
}

export const FIGURES = { colours, meanings, paragraphs, sending }
