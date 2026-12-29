import { toast } from "sonner"

import { apiError, authFetch } from "@/features/auth"

/** Opens a file of the API in a new tab. A plain link can't: only `authFetch` sends the token. */
export async function openFile(path: string, fragment = "") {
  // Opened before the download: browsers block tabs that open long after the click.
  const tab = window.open("", "_blank")
  try {
    const response = await authFetch(path)
    if (!response.ok) throw await apiError(response)
    const url = URL.createObjectURL(await response.blob())
    if (tab) tab.location.href = `${url}${fragment}`
    // The tab has its own copy by then, and the file may be 64 MB.
    setTimeout(() => URL.revokeObjectURL(url), 60_000)
  } catch (error) {
    tab?.close()
    toast.error(error instanceof Error ? error.message : "Không mở được tệp.")
  }
}
