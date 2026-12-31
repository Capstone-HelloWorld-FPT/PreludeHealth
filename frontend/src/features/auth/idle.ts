// When the person last used the app, shared by every tab. The API keeps its own
// time and refuses a locked session, so changing this one opens nothing.
const KEY = "prelude-last-input"
const CHANGED = "prelude-idle-changed"
const LOCKED = 0
const MINUTE = 60 * 1000

function lastInput() {
  const saved = localStorage.getItem(KEY)
  return saved === null ? Date.now() : Number(saved)
}

function save(time: number) {
  localStorage.setItem(KEY, String(time))
  window.dispatchEvent(new Event(CHANGED))
}

/** Signing in and unlocking start the wait over. */
export const startCounting = () => save(Date.now())

/** The API says the session is locked. */
export const lock = () => save(LOCKED)

/** Whether nobody is there, so what the page asks for by itself mustn't keep the session open. */
export const isAway = () => Date.now() - lastInput() > 1.5 * MINUTE

/** `minutes` is null for whoever has no idle lock. */
export function isLocked(minutes: number | null) {
  const last = lastInput()
  return (
    last === LOCKED ||
    (minutes !== null && Date.now() - last >= minutes * MINUTE)
  )
}

/** Input after the time is up doesn't count, such as when the computer wakes up. */
export function noteInput(minutes: number | null) {
  if (Date.now() - lastInput() > 5000 && !isLocked(minutes)) startCounting()
}

export function onIdleChange(notify: () => void) {
  // Such as a session from before this existed.
  if (localStorage.getItem(KEY) === null) save(Date.now())
  const timer = setInterval(notify, 5000)
  const events = [CHANGED, "storage", "focus"]
  for (const event of events) window.addEventListener(event, notify)
  return () => {
    clearInterval(timer)
    for (const event of events) window.removeEventListener(event, notify)
  }
}
