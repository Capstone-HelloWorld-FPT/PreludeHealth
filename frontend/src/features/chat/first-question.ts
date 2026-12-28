// In memory only: a question may be about someone's health, and the URL and the
// browser's history would both keep it.
let waiting: string | null = null

/** Has the chat send this question as soon as it opens. */
export function askWhenOpened(question: string) {
  waiting = question
}

export function takeQuestion() {
  const question = waiting
  waiting = null
  return question
}
