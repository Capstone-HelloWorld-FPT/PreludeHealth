import { useEffect, useEffectEvent, useState } from "react"
import { useChat } from "@ai-sdk/react"
import { useQuery } from "@tanstack/react-query"

import { Alert, AlertAction, AlertDescription } from "@/components/ui/alert"
import { Bubble, BubbleContent } from "@/components/ui/bubble"
import { Button } from "@/components/ui/button"
import { Message, MessageContent } from "@/components/ui/message"
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
} from "@/components/ui/message-scroller"
import { Trace, TraceLine, TraceTitle } from "@/components/ui/trace"
import { ApiError } from "@/features/auth"

import { availabilityQuery, chatTransport } from "../api/chat"
import { takeQuestion } from "../first-question"
import type { Availability, ChatMessage } from "../types"
import { Composer } from "./composer"
import { EmergencyNotice } from "./emergency-notice"
import { Reply } from "./reply"
import { SubjectChooser } from "./subject-chooser"

const EXAMPLES = [
  "Chống chỉ định của điện xung là gì?",
  "Phục hồi chức năng sau đột quỵ giai đoạn cấp gồm những gì?",
  "Tập vận động cho trẻ bại não thể co cứng như thế nào?",
]

const offReasons: Record<NonNullable<Availability["reason"]>, string> = {
  ai_off: "Trợ lý chưa được thiết lập.",
  not_agreed: "Bạn chưa đồng ý dùng hỏi đáp AI. Hãy bật ở phần đồng ý dữ liệu.",
  not_allowed: "Bạn không có quyền đặt câu hỏi cho trợ lý.",
}

export function Conversation() {
  const availability = useQuery(availabilityQuery).data
  const offReason = availability?.reason
    ? offReasons[availability.reason]
    : undefined
  const patients = availability?.patients ?? []
  const [aboutId, setAboutId] = useState<string | null>(null)
  const {
    messages,
    setMessages,
    sendMessage,
    regenerate,
    stop,
    status,
    error,
  } = useChat<ChatMessage>({ transport: chatTransport })
  const busy = status === "submitted" || status === "streaming"
  const blocked = error instanceof ApiError && error.status === 422
  const send = (text: string) => {
    // A blocked question would get the rest of the chat blocked too.
    if (blocked) setMessages(messages.slice(0, -1))
    void sendMessage({ text })
  }

  const sendFirstQuestion = useEffectEvent(() => {
    const question = takeQuestion()
    if (question) send(question)
  })
  useEffect(() => {
    // Not at once: in development, StrictMode unmounts first, which stops the chat.
    const timer = setTimeout(() => sendFirstQuestion())
    return () => clearTimeout(timer)
  }, [])

  return (
    <div className="flex h-svh flex-col">
      {messages.length === 0 ? (
        <Welcome isOff={offReason !== undefined} onPick={send} />
      ) : (
        <MessageScrollerProvider autoScroll={busy}>
          <MessageScroller className="flex-1">
            <MessageScrollerViewport>
              <MessageScrollerContent className="mx-auto w-full max-w-3xl p-4 md:p-6">
                {messages.map((message, index) => (
                  <MessageScrollerItem
                    key={message.id}
                    messageId={message.id}
                    scrollAnchor={message.role === "user"}
                  >
                    {message.role === "user" ? (
                      <Question message={message} />
                    ) : (
                      <div className="space-y-3">
                        {message.parts.map(
                          (part, partIndex) =>
                            part.type === "data-emergencySign" && (
                              <EmergencyNotice
                                key={partIndex}
                                symptoms={part.data.symptoms}
                                patientId={aboutId ?? undefined}
                              />
                            )
                        )}
                        <Reply
                          message={message}
                          streaming={busy && index === messages.length - 1}
                        />
                      </div>
                    )}
                  </MessageScrollerItem>
                ))}
                {status === "submitted" && (
                  <Trace role="status">
                    <TraceLine status="running">
                      <TraceTitle>Đang suy nghĩ</TraceTitle>
                    </TraceLine>
                  </Trace>
                )}
                {error && (
                  <Alert variant="destructive">
                    <AlertDescription>
                      {error instanceof TypeError
                        ? "Không kết nối được máy chủ. Bạn thử lại sau."
                        : error.message}
                    </AlertDescription>
                    {!blocked && (
                      <AlertAction>
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => void regenerate()}
                        >
                          Thử lại
                        </Button>
                      </AlertAction>
                    )}
                  </Alert>
                )}
              </MessageScrollerContent>
            </MessageScrollerViewport>
            <MessageScrollerButton />
          </MessageScroller>
        </MessageScrollerProvider>
      )}
      {patients.length > 1 && (
        <SubjectChooser
          patients={patients}
          value={aboutId}
          onChange={setAboutId}
        />
      )}
      <Composer
        busy={busy}
        disabledReason={offReason}
        onSend={send}
        onStop={() => void stop()}
      />
    </div>
  )
}

function Welcome({
  isOff,
  onPick,
}: {
  isOff: boolean
  onPick: (question: string) => void
}) {
  return (
    <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col justify-center gap-6 p-4 md:p-6">
      <div className="space-y-1">
        <h2 className="text-xl font-semibold">
          Bạn cần tra cứu gì trong hướng dẫn chuyên môn?
        </h2>
        <p className="text-sm text-muted-foreground">
          Câu trả lời dựa trên hướng dẫn chuyên môn phục hồi chức năng hiện hành
          của Bộ Y tế, kèm theo các đoạn trích liên quan.
        </p>
      </div>
      <ul className="flex flex-col items-start gap-2">
        {EXAMPLES.map((example) => (
          <li key={example}>
            <Button
              variant="outline"
              className="h-auto py-2 text-left whitespace-normal"
              disabled={isOff}
              onClick={() => onPick(example)}
            >
              {example}
            </Button>
          </li>
        ))}
      </ul>
    </div>
  )
}

function Question({ message }: { message: ChatMessage }) {
  return (
    <Message align="end">
      <MessageContent>
        <Bubble variant="muted">
          <BubbleContent className="whitespace-pre-wrap">
            {message.parts.map((part) =>
              part.type === "text" ? part.text : null
            )}
          </BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  )
}
