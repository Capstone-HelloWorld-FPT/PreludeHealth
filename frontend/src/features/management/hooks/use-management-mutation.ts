import { useMutation, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"

import { ApiError } from "@/features/auth"

import { managementKeys } from "../api/management"
import { errorMessage } from "../components/shared/format"

/**
 * A mutation that refreshes every management query and reports the outcome
 * in a toast. Field errors stay with the caller, which can show them inline.
 */
export function useManagementMutation<TVariables, TResult = unknown>({
  mutationFn,
  success,
}: {
  mutationFn: (variables: TVariables) => Promise<TResult>
  success: string
}) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn,
    onSuccess: async () => {
      toast.success(success)
      await queryClient.invalidateQueries({ queryKey: managementKeys.all })
    },
    onError: (error) => {
      // Validation errors belong next to their fields, not in a toast...
      if (error instanceof ApiError && error.status === 422) return
      toast.error(errorMessage(error))
    },
  })
}
