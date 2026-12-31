import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"

import { acceptTerms, formatTermsDay, termsQueries } from "../api/terms"
import type { TermsVersion } from "../api/terms"
import { useLogout } from "../hooks/use-auth"
import { AcceptTerms } from "./accept-terms"
import { FormProblem, problemOf } from "./form-problem"
import { Changes } from "./terms-page"

/** Covers the page until they accept the terms in force. The API refuses everything else meanwhile. */
export function NewTerms() {
  const { data: terms } = useQuery(termsQueries.toAccept())
  return (
    <AlertDialog open={Boolean(terms)}>
      <AlertDialogContent className="top-0 left-0 h-svh max-w-none! translate-none place-content-center overflow-y-auto rounded-none bg-background">
        {terms && <AcceptForm key={terms.version} terms={terms} />}
      </AlertDialogContent>
    </AlertDialog>
  )
}

function AcceptForm({ terms }: { terms: TermsVersion }) {
  const queryClient = useQueryClient()
  const logout = useLogout()
  const [isAccepted, setIsAccepted] = useState(false)
  const accept = useMutation({
    mutationFn: () => acceptTerms(terms.version),
    // Whatever loaded meanwhile was refused; and after a refusal here, another version is in force.
    onSettled: () => queryClient.invalidateQueries(),
  })

  return (
    <form
      className="w-full max-w-lg space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        accept.mutate()
      }}
    >
      <AlertDialogTitle>Điều khoản sử dụng</AlertDialogTitle>
      <AlertDialogDescription>
        Phiên bản {terms.version} áp dụng từ{" "}
        {formatTermsDay(terms.effective_on)}. Hãy đọc và đồng ý để tiếp tục dùng
        ứng dụng. Nếu không đồng ý, bạn vẫn được khám và điều trị như bình
        thường.
      </AlertDialogDescription>
      <Changes>{terms.changes}</Changes>
      <AcceptTerms checked={isAccepted} onChange={setIsAccepted} />
      <FormProblem>{problemOf(accept.error ?? logout.error)}</FormProblem>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={!isAccepted || accept.isPending}>
          Đồng ý và tiếp tục
        </Button>
        <Button
          type="button"
          variant="ghost"
          disabled={logout.isPending}
          onClick={() => logout.mutate()}
        >
          Đăng xuất
        </Button>
      </div>
    </form>
  )
}
