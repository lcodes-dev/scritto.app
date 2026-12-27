const all = (selector, root = document) => [...root.querySelectorAll(selector)]
const calm = matchMedia('(prefers-reduced-motion: reduce)')
const scrollTo = (element) => element.scrollIntoView({ behavior: calm.matches ? 'auto' : 'smooth', block: 'start' })

/** Shows a page of the app, or the map. */
function showScreen(id) {
  for (const screen of all('.screen')) screen.hidden = screen.id !== id
  for (const tab of all('.tabs a')) {
    if (tab.hash === `#${id}`) {
      tab.setAttribute('aria-current', 'true')
      const tabs = tab.parentElement
      tabs.scrollLeft = tab.offsetLeft - tabs.offsetLeft - (tabs.clientWidth - tab.offsetWidth) / 2
    } else tab.removeAttribute('aria-current')
  }
}

function showPart(id) {
  for (const part of all('.part')) part.hidden = part.dataset.part !== id
  for (const link of all('.spot, .names a')) link.classList.toggle('is-open', link.hash === `#${id}`)
}

/** Goes where the address says: a page of the app, a part of it, or the top. */
function follow(isFirst) {
  const name = location.hash.slice(1)
  if (name.startsWith('screen-') && document.getElementById(name)) {
    showScreen(name)
    showPart('')
    const app = document.getElementById('app')
    if (isFirst || app.getBoundingClientRect().top < 0) scrollTo(app)
    return
  }
  const part = document.getElementById(`part-${name}`)
  if (!part) {
    if (name === 'app') scrollTo(document.getElementById('app'))
    return
  }
  showPart(name)
  if (!document.querySelector(`.screen:not([hidden]) a[href="#${name}"]`)) {
    showScreen(document.querySelector(`.screen a[href="#${name}"]`).closest('.screen').id)
  }
  part.querySelector('h2').focus({ preventScroll: true })
  scrollTo(part)
}
addEventListener('hashchange', () => follow(false))
if (location.hash) follow(true)

// The same link again changes no address, but should still lead there.
document.addEventListener('click', (event) => {
  const link = event.target.closest('a[href^="#"]')
  if (link && link.getAttribute('href') === location.hash) follow(false)
})

/** Lights the arrows of one step and the boxes they join, or none. */
function light(part, step) {
  const drawing = part.querySelector('.works svg')
  if (!drawing) return
  drawing.classList.toggle('has-lit', Boolean(step) && all(`[data-step="${step}"]`, drawing).length > 0)
  for (const arrow of all('.arrow', drawing)) arrow.classList.toggle('is-lit', arrow.dataset.step === step)
  for (const box of all('.box', drawing)) box.classList.toggle('is-lit', !box.dataset.steps || box.dataset.steps.split(' ').includes(step))
  for (const button of all('.steps button', part)) button.classList.toggle('is-lit', button.dataset.step === step)
}

for (const part of all('.part')) {
  let kept = ''
  const stepOf = (event) => event.target.closest('[data-step]')?.dataset.step ?? ''
  const works = part.querySelector('.works')
  works?.addEventListener('pointerover', (event) => { if (event.pointerType === 'mouse') light(part, stepOf(event) || kept) })
  works?.addEventListener('pointerleave', () => light(part, kept))
  works?.addEventListener('click', (event) => {
    const step = stepOf(event)
    kept = step === kept ? '' : step
    light(part, kept)
  })
}

for (const button of all('.copy')) {
  button.addEventListener('click', async () => {
    const code = button.closest('.code').querySelector('code')
    try {
      await navigator.clipboard.writeText(code.textContent)
      button.textContent = 'Copied'
    } catch {
      getSelection().selectAllChildren(code)
      button.textContent = 'Selected'
    }
    setTimeout(() => { button.textContent = 'Copy' }, 1600)
  })
}
