import { z } from "zod"

export const newGuidelineSchema = z
  .object({
    number: z
      .string()
      .trim()
      .regex(/^0*[1-9]\d*$/, "Enter the number only, such as 3109."),
    title: z
      .string()
      .trim()
      .min(1, "Enter the guideline's title.")
      .max(500, "At most 500 characters."),
    kind: z.enum(["treatment", "procedure"]),
    issued_on: z.iso.date("Enter the date of issue."),
    effective_on: z.union([z.literal(""), z.iso.date("Enter a valid date.")]),
    replaces: z.array(z.number()),
  })
  .refine(
    (value) => !value.effective_on || value.effective_on >= value.issued_on,
    {
      path: ["effective_on"],
      message: "This can't be before the date of issue.",
    }
  )
