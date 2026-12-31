import { useId, useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { termsQueries } from "@/features/auth"
import type { TermsVersion } from "@/features/auth"
import {
  FormError,
  Group,
  Labelled,
  Loaded,
  RequiredNote,
  TextField,
  addDays,
  clinicToday,
  formatBirthDate,
  useChange,
} from "@/features/home"

import { clinicQueries } from "../api/clinic"

const states: Record<TermsVersion["state"], string> = {
  upcoming: "Sắp áp dụng",
  in_force: "Đang áp dụng",
  past: "Bản cũ",
}

/** The versions of the terms of use. A published one can't be changed: the next one corrects it. */
export function TermsVersions() {
  const terms = useQuery(termsQueries.all())
  const [isOpen, setIsOpen] = useState(false)
  return (
    <>
      <Group
        title="Điều khoản sử dụng"
        actions={
          <>
            <Button
              size="sm"
              variant="ghost"
              nativeButton={false}
              render={<a href="/terms" target="_blank" rel="noreferrer" />}
            >
              Xem các phiên bản
            </Button>
            {terms.data && (
              <Button size="sm" variant="ghost" onClick={() => setIsOpen(true)}>
                Công bố bản mới
              </Button>
            )}
          </>
        }
      >
        <Loaded query={terms}>
          {(versions) => (
            <ul className="divide-y text-sm">
              {versions.map((it) => (
                <li
                  key={it.version}
                  className="flex justify-between gap-6 px-3 py-2"
                >
                  <span>
                    Phiên bản {it.version}, từ{" "}
                    {formatBirthDate(it.effective_on)}
                  </span>
                  <span className="shrink-0 text-muted-foreground">
                    {states[it.state]}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </Loaded>
      </Group>
      {isOpen && terms.data && (
        <PublishDialog
          latest={terms.data[0]}
          onClose={() => setIsOpen(false)}
        />
      )}
    </>
  )
}

function PublishDialog({
  latest,
  onClose,
}: {
  latest: TermsVersion
  onClose: () => void
}) {
  const id = useId()
  const queryClient = useQueryClient()
  const settings = useQuery(clinicQueries.settings())
  const notice = settings.data?.find(({ key }) => key === "terms_notice_days")
  const days = typeof notice?.value === "number" ? notice.value : null
  const [clientKey] = useState(() => crypto.randomUUID())
  const [content, setContent] = useState(latest.content)
  const [changes, setChanges] = useState("")
  const [day, setDay] = useState("")
  const publish = useChange({
    success: "Đã công bố và báo cho người dùng.",
    onDone: () => {
      void queryClient.invalidateQueries({
        queryKey: termsQueries.all().queryKey,
      })
      onClose()
    },
  })

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">
            Công bố phiên bản {latest.version + 1}
          </DialogTitle>
          <DialogDescription>
            Người bệnh và người nhà được báo ngay trong ứng dụng và qua email.
            Từ ngày áp dụng, ứng dụng hỏi họ đồng ý lại. Bản đã công bố không
            sửa hay xóa được.
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            publish.mutate({
              method: "POST",
              path: "/api/terms",
              body: {
                client_key: clientKey,
                content,
                changes,
                effective_on: day,
              },
            })
          }}
        >
          <TextField
            label="Toàn văn"
            hint="Cách các đoạn bằng một dòng trống. Đoạn có nhiều dòng thì dòng đầu là tiêu đề."
            required
            value={content}
            onChange={setContent}
          />
          <TextField
            label="Nội dung thay đổi"
            hint="Người dùng đọc phần này khi được hỏi đồng ý lại."
            required
            value={changes}
            onChange={setChanges}
          />
          <Labelled
            label="Ngày áp dụng"
            htmlFor={`${id}-day`}
            hint={
              days === null
                ? "Cần lưu “Báo trước khi đổi điều khoản” ở phần Cài đặt kỹ thuật trước khi công bố."
                : `Phải báo trước ít nhất ${days} ngày.`
            }
          >
            <Input
              id={`${id}-day`}
              type="date"
              required
              min={days === null ? undefined : addDays(clinicToday(), days)}
              value={day}
              onChange={(event) => setDay(event.target.value)}
            />
          </Labelled>
          <FormError error={publish.error} />
          <RequiredNote />
          <DialogFooter>
            <Button type="submit" disabled={publish.isPending}>
              Công bố
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
