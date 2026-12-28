import {
  hashKey,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"

import { authKeys, authQueries, logoutUser } from "../api/auth"

export function useCurrentUser() {
  return useQuery(authQueries.me())
}

export function useLogout() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: logoutUser,
    onSuccess: () => {
      // The next person on this computer must not see what this one loaded.
      queryClient.removeQueries({
        predicate: ({ queryKey }) => hashKey(queryKey) !== hashKey(authKeys.me),
      })
      queryClient.setQueryData(authKeys.me, null)
    },
  })
}
