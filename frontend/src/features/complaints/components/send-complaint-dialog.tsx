import { useState } from "react"
import type { FormEvent } from "react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { FormError, TextField, useChange } from "@/features/home"
import type { ComplaintCategory } from "@/features/home"

import { BeforeSending } from "./before-sending"
import { CategoryFields } from "./shared"
import type { YesNo } from "./shared"

export function SendComplaintDialog({
  answerWorkingDays,
  onClose,
}: {
  answerWorkingDays: number | null
  onClose: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [category, setCategory] = useState<ComplaintCategory | null>(null)
  const [aboutHead, setAboutHead] = useState<YesNo | null>(null)
  const [content, setContent] = useState("")
  const send = useChange({
    success: "Phòng khám đã nhận khiếu nại của bạn.",
    onDone: onClose,
  })
  const isComplete = category && aboutHead && content.trim()

  const submit = (event: FormEvent) => {
    event.preventDefault()
    send.mutate({
      method: "POST",
      path: "/api/me/complaints",
      body: {
        client_key: clientKey,
        category,
        is_about_head: aboutHead === "yes",
        content,
      },
    })
  }

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Gửi khiếu nại</DialogTitle>
          <DialogDescription>
            Đọc phần "Sau khi bạn gửi" để biết ai đọc và bao giờ có câu trả lời.
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={submit}>
          <CategoryFields
            category={category}
            aboutHead={aboutHead}
            onCategory={setCategory}
            onAboutHead={setAboutHead}
          />
          <TextField
            label="Nội dung khiếu nại"
            required
            value={content}
            onChange={setContent}
          />
          <BeforeSending
            category={category}
            isAboutHead={aboutHead === "yes"}
            hasChosen={Boolean(category && aboutHead)}
            answerWorkingDays={answerWorkingDays}
          />
          <FormError error={send.error} />
          <DialogFooter>
            <Button type="submit" disabled={send.isPending || !isComplete}>
              Gửi khiếu nại
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
