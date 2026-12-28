import { useState } from "react"

import { AppShell } from "@/features/auth"

import { ChatSidebar } from "./chat-sidebar"
import { Conversation } from "./conversation"

export function ChatPage() {
  const [chat, setChat] = useState(0)

  return (
    <AppShell
      sidebar={(user) => (
        <ChatSidebar user={user} onNewChat={() => setChat(chat + 1)} />
      )}
    >
      <h1 className="sr-only">Trò chuyện</h1>
      <Conversation key={chat} />
    </AppShell>
  )
}
