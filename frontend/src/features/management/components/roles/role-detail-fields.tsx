import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"

import { FormFieldError } from "../shared/form"

type FieldApi<T> = {
  name: string
  state: { value: T; meta: { errors: Array<unknown> } }
  handleChange: (value: T) => void
  handleBlur: () => void
}

export function DisplayNameField({ field }: { field: FieldApi<string> }) {
  return (
    <Field>
      <FieldLabel htmlFor={field.name}>Display name</FieldLabel>
      <Input
        id={field.name}
        value={field.state.value}
        onBlur={field.handleBlur}
        onChange={(event) => field.handleChange(event.target.value)}
        aria-invalid={field.state.meta.errors.length > 0}
      />
      <FormFieldError errors={field.state.meta.errors} />
    </Field>
  )
}

export function DescriptionField({ field }: { field: FieldApi<string> }) {
  return (
    <Field>
      <FieldLabel htmlFor={field.name}>
        Description{" "}
        <span className="font-normal text-muted-foreground">(optional)</span>
      </FieldLabel>
      <Textarea
        id={field.name}
        rows={2}
        value={field.state.value}
        onBlur={field.handleBlur}
        onChange={(event) => field.handleChange(event.target.value)}
        aria-invalid={field.state.meta.errors.length > 0}
      />
      <FormFieldError errors={field.state.meta.errors} />
    </Field>
  )
}

export function WeightField({ field }: { field: FieldApi<number> }) {
  return (
    <Field>
      <FieldLabel htmlFor={field.name}>Priority</FieldLabel>
      <Input
        id={field.name}
        type="number"
        step={1}
        value={Number.isNaN(field.state.value) ? "" : field.state.value}
        onBlur={field.handleBlur}
        onChange={(event) => field.handleChange(event.target.valueAsNumber)}
        aria-invalid={field.state.meta.errors.length > 0}
      />
      <FieldDescription>
        When two roles conflict, the one with the higher priority wins.
      </FieldDescription>
      <FormFieldError errors={field.state.meta.errors} />
    </Field>
  )
}
