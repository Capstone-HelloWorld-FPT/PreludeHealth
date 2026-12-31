import { queryOptions } from "@tanstack/react-query"
import type { QueryClient } from "@tanstack/react-query"

import {
  ApiError,
  apiFetch,
  apiFetchImage,
  setAccessToken,
  withSessionLock,
} from "./client"
import { startCounting } from "../idle"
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
  idleLock: ["auth", "idle-lock"] as const,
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
      // Such as while the API is being deployed: a guard would take "no user" for signed out.
      retry: 3,
    }),
  /** Asked again every minute, which also tells the API that the person is still reading. */
  idleLock: () =>
    queryOptions({
      queryKey: authKeys.idleLock,
      queryFn: () =>
        apiFetch<{ minutes: number | null }>("/api/auth/idle-lock"),
      refetchInterval: ({ state }) =>
        state.data?.minutes === null ? false : 60 * 1000,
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
    reader.onerror = () => reject(new Error("Không đọc được hình ảnh."))
    reader.readAsDataURL(image)
  })
}

function startSession(path: string, payload: unknown) {
  return withSessionLock(async () => {
    const session = await apiFetch<Session>(
      path,
      { method: "POST", body: JSON.stringify(payload) },
      { authenticated: false }
    )
    setAccessToken(session.access_token)
    startCounting()
    return session
  })
}

/** Drops a check for a session that began before signing in: its "no user" would come late and sign the person out. */
export async function signedIn(queryClient: QueryClient, user: AuthUser) {
  await queryClient.cancelQueries({ queryKey: authKeys.me })
  queryClient.setQueryData(authKeys.me, user)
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

/** Answers the same whether or not the email has an account. */
export const forgotPassword = (email: string) =>
  apiFetch<void>(
    "/api/auth/password-resets",
    { method: "POST", body: JSON.stringify({ email }) },
    { authenticated: false }
  )

export const resetPassword = (payload: {
  email: string
  code: string
  password: string
}) =>
  apiFetch<void>(
    "/api/auth/password-resets/confirmation",
    { method: "POST", body: JSON.stringify(payload) },
    { authenticated: false }
  )

/** Ends every session, this one too. */
export const changePassword = (payload: {
  current_password: string
  new_password: string
}) =>
  apiFetch<void>("/api/auth/password", {
    method: "PUT",
    body: JSON.stringify(payload),
  })

export const activateAccount = (payload: {
  token: string
  password: string
  accepts_terms: boolean
}) =>
  apiFetch<void>(
    "/api/auth/activation",
    { method: "POST", body: JSON.stringify(payload) },
    { authenticated: false }
  )

export const confirmEmailChange = (payload: {
  token: string
  password: string
}) =>
  apiFetch<void>(
    "/api/auth/email-changes/confirmation",
    { method: "POST", body: JSON.stringify(payload) },
    { authenticated: false }
  )

export async function updateProfile(payload: ProfilePayload) {
  return apiFetch<{ account: AuthUser }>("/api/profile", {
    method: "PATCH",
    body: JSON.stringify(payload),
  })
}

export const unlockSession = (password: string) =>
  apiFetch<void>("/api/auth/session/unlock", {
    method: "POST",
    body: JSON.stringify({ password }),
  })

export function logoutUser() {
  return withSessionLock(async () => {
    await apiFetch<void>(
      "/api/auth/session",
      { method: "DELETE" },
      { authenticated: false }
    )
    setAccessToken(null)
  })
}
