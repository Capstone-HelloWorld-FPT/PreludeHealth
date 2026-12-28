import { queryOptions } from "@tanstack/react-query"

import { ApiError, apiFetch, apiFetchImage, setAccessToken } from "./client"
import type {
  AuthUser,
  LoginPayload,
  ProfilePayload,
  RegisterPayload,
  Session,
  VerifyEmailPayload,
} from "../types"

export const authKeys = {
  me: ["auth", "me"] as const,
  avatar: (url: string | undefined) => ["auth", "avatar", url] as const,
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
  /** The image as a data URL: an <img> can't send the access token itself. */
  avatar: (url: string | undefined) =>
    queryOptions({
      queryKey: authKeys.avatar(url),
      queryFn: async () => toDataUrl(await apiFetchImage(url ?? "")),
      enabled: url !== undefined,
      // Each new photo has its own URL...
      staleTime: Infinity,
      retry: false,
    }),
}

function toDataUrl(image: Blob) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result as string)
    reader.onerror = () => reject(new Error("The image could not be read."))
    reader.readAsDataURL(image)
  })
}

async function startSession(path: string, payload: unknown) {
  const session = await apiFetch<Session>(
    path,
    { method: "POST", body: JSON.stringify(payload) },
    { authenticated: false }
  )
  setAccessToken(session.access_token)
  return session
}

export const registerUser = (payload: RegisterPayload) =>
  startSession("/api/auth/register", payload)

export const loginUser = (payload: LoginPayload) =>
  startSession("/api/auth/session", payload)

export async function verifyEmailOtp(payload: VerifyEmailPayload) {
  return apiFetch<void>(
    "/api/auth/verify-email",
    { method: "POST", body: JSON.stringify(payload) },
    { authenticated: false }
  )
}

export async function resendEmailOtp(email: string) {
  return apiFetch<void>(
    "/api/auth/verify-email/resend",
    { method: "POST", body: JSON.stringify({ email }) },
    { authenticated: false }
  )
}

export async function updateProfile(payload: ProfilePayload) {
  return apiFetch<{ account: AuthUser }>("/api/profile", {
    method: "PATCH",
    body: JSON.stringify(payload),
  })
}

export async function logoutUser() {
  await apiFetch<void>(
    "/api/auth/session",
    { method: "DELETE" },
    { authenticated: false }
  )
  setAccessToken(null)
}
