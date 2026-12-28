import { screen } from "@testing-library/react"
import { expect, it } from "vitest"

import { AlertDialog, AlertDialogContent } from "@/components/ui/alert-dialog"
import { Dialog, DialogContent } from "@/components/ui/dialog"
import { Sheet, SheetContent } from "@/components/ui/sheet"
import { renderWithClient } from "@/test/render"

// Chrome redraws a blurred backdrop on every scrolled frame, which made these
// lag. Re-adding a component with the shadcn CLI would bring the blur back.
it.each([
  [
    "dialog-overlay",
    <Dialog open>
      <DialogContent>Text</DialogContent>
    </Dialog>,
  ],
  [
    "alert-dialog-overlay",
    <AlertDialog open>
      <AlertDialogContent>Text</AlertDialogContent>
    </AlertDialog>,
  ],
  [
    "sheet-overlay",
    <Sheet open>
      <SheetContent>Text</SheetContent>
    </Sheet>,
  ],
])("%s doesn't blur the page", (slot, overlay) => {
  renderWithClient(overlay)

  expect(screen.getByText("Text")).toBeInTheDocument()
  const backdrop = document.querySelector(`[data-slot="${slot}"]`)
  expect(backdrop).toBeInTheDocument()
  expect(backdrop?.className).not.toContain("backdrop-blur")
})
