import { render, screen } from "@testing-library/react"
import { expect, test } from "vitest"

import { PageMarkdown } from "./page-markdown"

test("keeps merged table cells and comparison signs, and drops what could run", () => {
  const { container } = render(
    <PageMarkdown>
      {
        '# BẠI NÃO\n\nGóc < 200 và > 700\n\n<table><tr><td colspan="2" onclick="alert(1)">Phim</td></tr></table>\n\n<script>alert(1)</script><img src="https://example.test/x.png">'
      }
    </PageMarkdown>
  )

  expect(screen.getByRole("heading", { name: "BẠI NÃO" })).toBeInTheDocument()
  expect(screen.getByText("Góc < 200 và > 700")).toBeInTheDocument()
  const cell = screen.getByText("Phim")
  expect(cell).toHaveAttribute("colspan", "2")
  expect(cell).not.toHaveAttribute("onclick")
  expect(container.querySelector("script, img")).toBeNull()
})
