import { queryOptions } from "@tanstack/react-query"

import { ApiError, apiFetch } from "./client"
import type {
  AuthUser,
  CompleteProfilePayload,
  LoginPayload,
  RegisterPayload,
  VerifyEmailPayload,
} from "../types"

export const authKeys = {
  me: ["auth", "me"] as const,
}

export const authQueries = {
  me: () =>
    queryOptions({
      queryKey: authKeys.me,
      queryFn: async (): Promise<AuthUser | null> => {
        try {
          const data = await apiFetch<{ account: AuthUser }>("/api/auth/me")
          return data.account
        } catch (error) {
          if (error instanceof ApiError && error.status === 401) {
            return null
          }
          throw error
        }
      },
      retry: false,
    }),
}

export async function registerUser(payload: RegisterPayload) {
  return apiFetch<{ email: string; message: string }>(
    "/api/auth/register",
    {
      method: "POST",
      body: JSON.stringify(payload),
    },
    { retryOnUnauthorized: false }
  )
}

export async function loginUser(payload: LoginPayload) {
  return apiFetch<{ account: AuthUser }>(
    "/api/auth/login",
    {
      method: "POST",
      body: JSON.stringify(payload),
    },
    { retryOnUnauthorized: false }
  )
}

export async function verifyEmailOtp(payload: VerifyEmailPayload) {
  return apiFetch<{ account: AuthUser }>(
    "/api/auth/verify-email",
    {
      method: "POST",
      body: JSON.stringify(payload),
    },
    { retryOnUnauthorized: false }
  )
}

export async function resendEmailOtp(email: string) {
  return apiFetch<{ message: string }>(
    "/api/auth/verify-email/resend",
    {
      method: "POST",
      body: JSON.stringify({ email }),
    },
    { retryOnUnauthorized: false }
  )
}

export async function completeProfile(payload: CompleteProfilePayload) {
  return apiFetch<{ account: AuthUser }>("/api/auth/complete-profile", {
    method: "POST",
    body: JSON.stringify(payload),
  })
}

export async function logoutUser() {
  return apiFetch<void>(
    "/api/auth/logout",
    { method: "POST" },
    { retryOnUnauthorized: false }
  )
}
