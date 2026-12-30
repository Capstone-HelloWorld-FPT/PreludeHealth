import { useId, useState } from "react"
import type { SyntheticEvent } from "react"

type Field = HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement

function mark(field: Element, errorId: string, isWrong: boolean) {
  const others = (field.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .filter((id) => id && id !== errorId)
  const describedBy = (isWrong ? [...others, errorId] : others).join(" ")
  if (describedBy) field.setAttribute("aria-describedby", describedBy)
  else field.removeAttribute("aria-describedby")
  if (isWrong) field.setAttribute("aria-invalid", "true")
  else field.removeAttribute("aria-invalid")
}

/** Marks a field red from when the form is checked until it is right. */
export function useFieldCheck(error?: string) {
  const errorId = useId()
  const [isWrong, setIsWrong] = useState(false)

  function recheck(event: SyntheticEvent) {
    if (!isWrong) return
    const fields = [
      ...event.currentTarget.querySelectorAll<Field>("input, select, textarea"),
    ]
    if (!fields.every((field) => !field.willValidate || field.validity.valid))
      return
    fields.forEach((field) => mark(field, errorId, false))
    setIsWrong(false)
  }

  return {
    isWrong,
    errorId: isWrong ? errorId : undefined,
    error: isWrong ? error : undefined,
    events: error
      ? {
          onInvalidCapture: (event: SyntheticEvent) => {
            mark(event.target as Element, errorId, true)
            setIsWrong(true)
          },
          onChange: recheck,
        }
      : {},
  }
}

/** Marks every wrong field and goes to the first. True when nothing is wrong. */
export function checkFields(fields: Iterable<Element | RadioNodeList | null>) {
  const wrong = [...fields]
    .flatMap((field) =>
      field instanceof RadioNodeList ? [...field] : (field ?? [])
    )
    .filter((field): field is Field => !(field as Field).checkValidity())
  const first = wrong.at(0)
  first?.focus({ preventScroll: true })
  const shown = first?.closest("[data-field]") ?? first
  if (shown && "scrollIntoView" in shown)
    shown.scrollIntoView({ block: "center" })
  return !first
}
