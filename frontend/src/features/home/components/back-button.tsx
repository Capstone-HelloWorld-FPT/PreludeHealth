import { Link } from "@tanstack/react-router"
import { ArrowLeftIcon } from "lucide-react"

import { Button } from "@/components/ui/button"

export function BackButton({ onBack }: { onBack: () => void }) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      className="-ml-3 self-start"
      onClick={onBack}
    >
      <ArrowLeftIcon aria-hidden />
      Quay lại
    </Button>
  )
}

export function BackLink({
  to,
  label,
}: {
  to: "/home" | "/patients"
  label: string
}) {
  return (
    <Button
      variant="ghost"
      size="sm"
      nativeButton={false}
      render={<Link to={to} />}
    >
      <ArrowLeftIcon aria-hidden />
      {label}
    </Button>
  )
}
