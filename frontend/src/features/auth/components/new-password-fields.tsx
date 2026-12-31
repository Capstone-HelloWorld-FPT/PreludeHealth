import { useId, useState } from "react"

import { Field, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

/** A new password typed twice. `check` says what is wrong with it, if anything. */
export function useNewPassword() {
  const [password, setPassword] = useState("")
  const [repeated, setRepeated] = useState("")
  const [isMismatch, setMismatch] = useState(false)

  return {
    password,
    repeated,
    setPassword,
    setRepeated,
    isMismatch,
    check: () => {
      setMismatch(password !== repeated)
      return password === repeated
    },
  }
}

export function NewPasswordFields({
  value,
}: {
  value: ReturnType<typeof useNewPassword>
}) {
  const id = useId()
  return (
    <>
      <Field>
        <FieldLabel htmlFor={`${id}-new`}>
          Mật khẩu mới (ít nhất 8 ký tự)
        </FieldLabel>
        <Input
          id={`${id}-new`}
          type="password"
          autoComplete="new-password"
          required
          minLength={8}
          maxLength={128}
          value={value.password}
          onChange={(event) => value.setPassword(event.target.value)}
        />
      </Field>
      <Field>
        <FieldLabel htmlFor={`${id}-repeated`}>Xác nhận mật khẩu</FieldLabel>
        <Input
          id={`${id}-repeated`}
          type="password"
          autoComplete="new-password"
          required
          value={value.repeated}
          onChange={(event) => value.setRepeated(event.target.value)}
        />
      </Field>
    </>
  )
}
