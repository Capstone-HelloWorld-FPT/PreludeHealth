import { useMutation, useQueryClient } from "@tanstack/react-query"

import { authKeys, updateProfile } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import { removeAvatar, uploadAvatar } from "../api/account"

function useSetCurrentUser() {
  const queryClient = useQueryClient()
  return (user: AuthUser) => queryClient.setQueryData(authKeys.me, user)
}

export function useUpdateProfile() {
  const setCurrentUser = useSetCurrentUser()
  return useMutation({
    mutationFn: updateProfile,
    onSuccess: ({ account }) => setCurrentUser(account),
  })
}

export function useUploadAvatar() {
  const setCurrentUser = useSetCurrentUser()
  return useMutation({
    mutationFn: uploadAvatar,
    onSuccess: ({ account }) => setCurrentUser(account),
  })
}

export function useRemoveAvatar() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: removeAvatar,
    onSuccess: () =>
      queryClient.setQueryData<AuthUser | null>(authKeys.me, (user) =>
        user ? { ...user, avatar_url: undefined } : user
      ),
  })
}
