import { z } from "zod"

const details = {
  label: z
    .string()
    .trim()
    .min(1, "Nhập tên hiển thị.")
    .max(120, "Tối đa 120 ký tự."),
  description: z.string().trim().max(255, "Tối đa 255 ký tự."),
  weight: z
    .number({ error: "Nhập số nguyên." })
    .int("Nhập số nguyên.")
    .min(-1000, "Từ -1000 đến 1000.")
    .max(1000, "Từ -1000 đến 1000."),
}

export const roleDetailsSchema = z.object(details)

export const newRoleSchema = z.object({
  name: z
    .string()
    .trim()
    .min(2, "Tối thiểu 2 ký tự.")
    .max(64, "Tối đa 64 ký tự.")
    .regex(
      /^[a-z0-9_-]+$/i,
      "Chỉ dùng chữ cái không dấu, số, dấu gạch dưới và gạch ngang."
    ),
  ...details,
})
