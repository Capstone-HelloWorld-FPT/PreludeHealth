import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { PlusIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from "@/components/ui/input-group"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import { Textarea } from "@/components/ui/textarea"

import { createGuideline } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { FormFieldError, submitErrors } from "../shared/form"
import { newGuidelineSchema } from "./guideline-schema"
import type { Guideline, GuidelineKind } from "../../types"

const DECREE_SUFFIX = "/QĐ-BYT"

const EMPTY_GUIDELINE = {
  number: "",
  title: "",
  kind: "treatment" as GuidelineKind,
  issued_on: "",
  effective_on: "",
  replaces: [] as Array<number>,
}

export function CreateGuidelineDialog({
  guidelines,
}: {
  guidelines: Array<Guideline>
}) {
  const [open, setOpen] = useState(false)
  const create = useManagementMutation({
    mutationFn: createGuideline,
    success: "Guideline added",
  })

  const form = useForm({
    defaultValues: EMPTY_GUIDELINE,
    validators: {
      onSubmit: newGuidelineSchema,
      onSubmitAsync: async ({ value }) => {
        const { number, effective_on, ...rest } = value
        const errors = await submitErrors(
          create.mutateAsync({
            ...rest,
            document_number: `${number.trim()}${DECREE_SUFFIX}`,
            effective_on: effective_on || null,
          })
        )
        if (!errors) return undefined
        const { document_number, ...fields } = errors.fields as Record<
          string,
          string
        >
        return {
          ...errors,
          fields: document_number
            ? { ...fields, number: document_number }
            : fields,
        }
      },
    },
    onSubmit: () => {
      form.reset()
      setOpen(false)
    },
  })

  const replaceable = guidelines.filter((item) => item.validity !== "replaced")

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) form.reset()
      }}
    >
      <DialogTrigger render={<Button size="sm" />}>
        <PlusIcon aria-hidden />
        Add guideline
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Add guideline</DialogTitle>
          <DialogDescription>
            Copy these from the first page of the Ministry of Health decree.
          </DialogDescription>
        </DialogHeader>

        <form
          id="create-guideline"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            event.stopPropagation()
            void form.handleSubmit()
          }}
        >
          <FieldGroup>
            <form.Field name="number">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>Decree number</FieldLabel>
                  <InputGroup>
                    <InputGroupInput
                      id={field.name}
                      inputMode="numeric"
                      placeholder="3109"
                      autoComplete="off"
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      // Digits only, so typing or pasting "3109/QĐ-BYT" works too...
                      onChange={(event) =>
                        field.handleChange(
                          event.target.value.split("/")[0].replace(/\D/g, "")
                        )
                      }
                      aria-invalid={field.state.meta.errors.length > 0}
                    />
                    <InputGroupAddon align="inline-end">
                      <InputGroupText>{DECREE_SUFFIX}</InputGroupText>
                    </InputGroupAddon>
                  </InputGroup>
                  <FormFieldError errors={field.state.meta.errors} />
                </Field>
              )}
            </form.Field>

            <form.Field name="title">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>Title</FieldLabel>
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
              )}
            </form.Field>

            <form.Field name="kind">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>Type</FieldLabel>
                  <NativeSelect
                    id={field.name}
                    className="w-full"
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(event) =>
                      field.handleChange(event.target.value as GuidelineKind)
                    }
                  >
                    <NativeSelectOption value="treatment">
                      Diagnosis and treatment
                    </NativeSelectOption>
                    <NativeSelectOption value="procedure">
                      Technical procedures
                    </NativeSelectOption>
                  </NativeSelect>
                </Field>
              )}
            </form.Field>

            <div className="grid items-start gap-4 sm:grid-cols-2">
              <form.Field name="issued_on">
                {(field) => (
                  <Field>
                    <FieldLabel htmlFor={field.name}>Issued on</FieldLabel>
                    <Input
                      id={field.name}
                      type="date"
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      onChange={(event) =>
                        field.handleChange(event.target.value)
                      }
                      aria-invalid={field.state.meta.errors.length > 0}
                    />
                    <FormFieldError errors={field.state.meta.errors} />
                  </Field>
                )}
              </form.Field>
              <form.Field name="effective_on">
                {(field) => (
                  <Field>
                    <FieldLabel htmlFor={field.name}>
                      Effective on{" "}
                      <span className="font-normal text-muted-foreground">
                        (if later)
                      </span>
                    </FieldLabel>
                    <Input
                      id={field.name}
                      type="date"
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      onChange={(event) =>
                        field.handleChange(event.target.value)
                      }
                      aria-invalid={field.state.meta.errors.length > 0}
                    />
                    <FormFieldError errors={field.state.meta.errors} />
                  </Field>
                )}
              </form.Field>
            </div>

            {replaceable.length > 0 && (
              <form.Field name="replaces">
                {(field) => (
                  <fieldset className="flex flex-col gap-2">
                    <legend className="mb-2 text-sm font-medium">
                      Replaces{" "}
                      <span className="font-normal text-muted-foreground">
                        (optional)
                      </span>
                    </legend>
                    <div className="flex max-h-36 flex-col gap-2 overflow-y-auto">
                      {replaceable.map((item) => (
                        <label
                          key={item.id}
                          className="flex items-start gap-2 text-sm"
                        >
                          <Checkbox
                            className="mt-0.5"
                            checked={field.state.value.includes(item.id)}
                            onCheckedChange={(checked) =>
                              field.handleChange(
                                checked
                                  ? [...field.state.value, item.id]
                                  : field.state.value.filter(
                                      (id) => id !== item.id
                                    )
                              )
                            }
                          />
                          <span className="min-w-0">
                            {item.document_number} ({item.issued_on.slice(0, 4)}
                            ) · {item.title}
                          </span>
                        </label>
                      ))}
                    </div>
                    <FormFieldError errors={field.state.meta.errors} />
                  </fieldset>
                )}
              </form.Field>
            )}
          </FieldGroup>
        </form>

        <DialogFooter>
          <form.Subscribe selector={(state) => state.isSubmitting}>
            {(isSubmitting) => (
              <Button
                type="submit"
                form="create-guideline"
                disabled={isSubmitting}
              >
                {isSubmitting ? "Adding…" : "Add guideline"}
              </Button>
            )}
          </form.Subscribe>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
