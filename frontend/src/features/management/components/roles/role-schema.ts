import { z } from "zod"

const details = {
  label: z
    .string()
    .trim()
    .min(1, "Enter a display name.")
    .max(120, "At most 120 characters."),
  description: z.string().trim().max(255, "At most 255 characters."),
  weight: z
    .number({ error: "Enter a whole number." })
    .int("Enter a whole number.")
    .min(-1000, "Between -1000 and 1000.")
    .max(1000, "Between -1000 and 1000."),
}

export const roleDetailsSchema = z.object(details)

export const newRoleSchema = z.object({
  name: z
    .string()
    .trim()
    .min(2, "At least 2 characters.")
    .max(64, "At most 64 characters.")
    .regex(
      /^[a-z0-9_-]+$/i,
      "Use only letters, numbers, underscores and hyphens."
    ),
  ...details,
})
