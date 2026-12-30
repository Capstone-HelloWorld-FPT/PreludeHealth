import { Fact } from "@/features/home"
import type { AnsweringRole, ComplaintCategory } from "@/features/home"

import { answererOf, receiverOf } from "./complaint-words"

export function Receivers({
  category,
  isAboutHead,
  role,
  answeredBy,
}: {
  category: ComplaintCategory
  isAboutHead: boolean
  role?: AnsweringRole
  answeredBy?: string | null
}) {
  return (
    <dl className="space-y-3">
      {!isAboutHead && (
        <Fact label="Người nhận khiếu nại">{receiverOf(category)}</Fact>
      )}
      <Fact label="Người trả lời">
        {answeredBy || answererOf(category, isAboutHead, role)}
      </Fact>
    </dl>
  )
}
