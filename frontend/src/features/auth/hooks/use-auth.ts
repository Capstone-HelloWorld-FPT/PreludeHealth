import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { authKeys, authQueries, logoutUser } from "../api/auth"

export function useCurrentUser() {
  return useQuery(authQueries.me())
}

export function useLogout() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: logoutUser,
    onSuccess: () => {
      queryClient.setQueryData(authKeys.me, null)
    },
  })
}
