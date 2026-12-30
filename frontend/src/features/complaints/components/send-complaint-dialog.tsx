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

import { CategoryFields } from "./shared"
import type { YesNo } from "./shared"

export function SendComplaintDialog({ onClose }: { onClose: () => void }) {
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
            Sau khi gửi, bạn thấy ngay hạn phòng khám phải trả lời.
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
          <p className="text-muted-foreground">
            Gửi ở đây không làm mất quyền khiếu nại của bạn tới cơ quan khác
            theo quy định của pháp luật.
          </p>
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
