import type { ReactNode } from "react"

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

import { BackButton } from "./back-button"

export function ScrollingDialog({
  title,
  description,
  onBack,
  onClose,
  footer,
  children,
}: {
  title: string
  description?: ReactNode
  onBack?: () => void
  onClose: () => void
  footer?: ReactNode
  children: ReactNode
}) {
  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="flex flex-col overflow-hidden sm:max-w-xl">
        <DialogHeader className="pr-8">
          {onBack && <BackButton onBack={onBack} />}
          <DialogTitle className="text-lg">{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        <div
          role="region"
          aria-label="Nội dung cửa sổ"
          tabIndex={0}
          className="-m-1 -mr-2 grid min-h-0 flex-1 scrollbar-thin grid-cols-1 content-start gap-6 overflow-y-auto overscroll-contain rounded-md p-1 pr-3 outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
        >
          {children}
        </div>
        {footer}
      </DialogContent>
    </Dialog>
  )
}
