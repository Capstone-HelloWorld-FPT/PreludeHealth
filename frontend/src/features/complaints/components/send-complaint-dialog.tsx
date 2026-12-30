import { useState } from "react"
import type { FormEvent } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { cn } from "@/lib/utils"
import {
  RequiredNote,
  FormError,
  TextField,
  useChange,
  ScrollingDialog,
  checkFields,
  popupFields,
} from "@/features/home"
import type { ComplaintCategory } from "@/features/home"

import { AnswerWishFields, answerNotes, noWish, wishBody } from "./answer-wish"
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
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!checkFields(event.currentTarget.elements)) return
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
      <form
        className={cn("space-y-4", popupFields)}
        noValidate
        onSubmit={submit}
      >
        <CategoryFields
          category={category}
          aboutHead={aboutHead}
          onCategory={setCategory}
          onAboutHead={setAboutHead}
        />
        <TextField
          label="Nội dung khiếu nại"
          required
          error="Hãy nhập nội dung khiếu nại."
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
        <RequiredNote />
        <DialogFooter>
          <Button type="submit" disabled={send.isPending}>
            Gửi khiếu nại
          </Button>
        </DialogFooter>
      </form>
    </ScrollingDialog>
  )
}
