import { useState } from "react"
import type { FormEvent } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import {
  FormError,
  TextField,
  useChange,
  ScrollingDialog,
} from "@/features/home"
import type { ComplaintCategory } from "@/features/home"

import {
  AnswerWishFields,
  answerNotes,
  isWishComplete,
  noWish,
  wishBody,
} from "./answer-wish"
import { BeforeSending } from "./before-sending"
import { CategoryFields } from "./shared"
import type { YesNo } from "./shared"

export function SendComplaintDialog({
  answerWorkingDays,
  knownPhone,
  onClose,
}: {
  answerWorkingDays: number | null
  knownPhone?: string | null
  onClose: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [category, setCategory] = useState<ComplaintCategory | null>(null)
  const [aboutHead, setAboutHead] = useState<YesNo | null>(null)
  const [content, setContent] = useState("")
  const [wish, setWish] = useState(noWish)
  const send = useChange({
    success: "Phòng khám đã nhận khiếu nại của bạn.",
    onDone: onClose,
  })
  const isComplete =
    category && aboutHead && content.trim() && isWishComplete(wish, knownPhone)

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
        ...wishBody(wish, knownPhone),
      },
    })
  }

  return (
    <ScrollingDialog
      title="Gửi khiếu nại"
      description={
        'Đọc phần "Sau khi bạn gửi" để biết ai nhận và bao giờ có câu trả lời.'
      }
      onClose={onClose}
    >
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
        <AnswerWishFields
          wish={wish}
          onChange={setWish}
          knownPhone={knownPhone}
          notes={
            aboutHead === "yes" ? answerNotes.aboutHead : answerNotes.sender
          }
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
    </ScrollingDialog>
  )
}
