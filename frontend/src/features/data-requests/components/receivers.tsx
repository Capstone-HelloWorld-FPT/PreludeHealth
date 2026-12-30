import { Fact } from "@/features/home"
import type { DataRequestAbout, DataRequestHandlerRole } from "@/features/home"

import { answererOf, receiverOf } from "./data-request-words"

export function Receivers({
  about,
  handler,
  answeredBy,
}: {
  about: DataRequestAbout
  handler?: DataRequestHandlerRole
  answeredBy?: string | null
}) {
  return (
    <dl className="space-y-3">
      <Fact label="Người nhận yêu cầu">{receiverOf(about, handler)}</Fact>
      <Fact label="Người trả lời">
        {answeredBy || answererOf(about, handler)}
      </Fact>
    </dl>
  )
}
