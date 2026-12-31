import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"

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
import {
  FormError,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  RequiredNote,
  TextField,
  homeQueries,
  useChange,
} from "@/features/home"
import type { ClinicProfile } from "@/features/home"

const maxHospitals = 10

const labels = {
  name: "Tên phòng khám",
  license_no: "Số giấy phép hoạt động",
  scope: "Phạm vi hoạt động chuyên môn",
  phone: "Điện thoại",
  duty_phone: "Điện thoại trực",
}

/** Who the clinic is. Patients see the phone numbers when they report feeling unwell. */
export function ClinicInfo() {
  const clinic = useQuery(homeQueries.clinic())
  const [isOpen, setIsOpen] = useState(false)
  return (
    <>
      <Group
        title="Thông tin phòng khám"
        actions={
          clinic.data !== undefined && (
            <Button size="sm" variant="ghost" onClick={() => setIsOpen(true)}>
              {clinic.data ? "Sửa thông tin" : "Nhập thông tin"}
            </Button>
          )
        }
      >
        <Loaded query={clinic}>
          {(saved) =>
            saved ? (
              <dl className="divide-y text-sm">
                {(Object.keys(labels) as Array<keyof typeof labels>).map(
                  (field) => (
                    <Row key={field} label={labels[field]}>
                      {saved[field]}
                    </Row>
                  )
                )}
                <Row label="Bệnh viện gần">
                  {saved.nearby_hospitals
                    .map((it) =>
                      [it.name, it.phone, it.address].filter(Boolean).join(", ")
                    )
                    .join("\n") || "Chưa có"}
                </Row>
              </dl>
            ) : (
              <GroupNote>
                Chưa nhập thông tin. Người bệnh chưa thấy điện thoại trực và
                bệnh viện gần khi báo không ổn.
              </GroupNote>
            )
          }
        </Loaded>
      </Group>
      {isOpen && (
        <ClinicDialog
          saved={clinic.data ?? null}
          onClose={() => setIsOpen(false)}
        />
      )}
    </>
  )
}

function Row({ label, children }: { label: string; children: string }) {
  return (
    <div className="flex justify-between gap-6 px-3 py-2">
      <dt className="shrink-0">{label}</dt>
      <dd className="min-w-0 text-right break-words whitespace-pre-line text-muted-foreground">
        {children}
      </dd>
    </div>
  )
}

function ClinicDialog({
  saved,
  onClose,
}: {
  saved: ClinicProfile | null
  onClose: () => void
}) {
  const id = useId()
  const [form, setForm] = useState<ClinicProfile>(
    saved ?? {
      name: "",
      license_no: "",
      scope: "",
      phone: "",
      duty_phone: "",
      nearby_hospitals: [],
    }
  )
  const save = useChange({ success: "Đã lưu thông tin.", onDone: onClose })
  const hospitals = form.nearby_hospitals
  const setHospitals = (nearby_hospitals: ClinicProfile["nearby_hospitals"]) =>
    setForm({ ...form, nearby_hospitals })
  const line = (field: "name" | "license_no", maxLength: number) => (
    <Labelled label={labels[field]} htmlFor={`${id}-${field}`}>
      <Input
        id={`${id}-${field}`}
        required
        maxLength={maxLength}
        value={form[field]}
        onChange={(event) => setForm({ ...form, [field]: event.target.value })}
      />
    </Labelled>
  )

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Thông tin phòng khám</DialogTitle>
          <DialogDescription>
            Mọi người đăng nhập đều xem được. Người bệnh thấy điện thoại trực và
            bệnh viện gần khi báo không ổn.
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            save.mutate({ method: "PUT", path: "/api/clinic", body: form })
          }}
        >
          {line("name", 200)}
          {line("license_no", 100)}
          <TextField
            label={labels.scope}
            required
            value={form.scope}
            onChange={(scope) => setForm({ ...form, scope })}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            {(["phone", "duty_phone"] as const).map((field) => (
              <Labelled
                key={field}
                label={labels[field]}
                htmlFor={`${id}-${field}`}
              >
                <PhoneInput
                  id={`${id}-${field}`}
                  value={form[field]}
                  onChange={(phone) => setForm({ ...form, [field]: phone })}
                />
              </Labelled>
            ))}
          </div>
          {hospitals.map((hospital, at) => {
            const change = (part: Partial<typeof hospital>) =>
              setHospitals(
                hospitals.map((it, i) => (i === at ? { ...it, ...part } : it))
              )
            return (
              <fieldset key={at} className="space-y-3 rounded-lg border p-3">
                <legend className="px-1 text-sm">Bệnh viện {at + 1}</legend>
                <Labelled label="Tên bệnh viện" htmlFor={`${id}-${at}-name`}>
                  <Input
                    id={`${id}-${at}-name`}
                    required
                    maxLength={200}
                    value={hospital.name}
                    onChange={(event) => change({ name: event.target.value })}
                  />
                </Labelled>
                <Labelled
                  label="Điện thoại bệnh viện"
                  htmlFor={`${id}-${at}-phone`}
                >
                  <PhoneInput
                    id={`${id}-${at}-phone`}
                    value={hospital.phone}
                    onChange={(phone) => change({ phone })}
                  />
                </Labelled>
                <Labelled
                  label="Địa chỉ (không bắt buộc)"
                  htmlFor={`${id}-${at}-address`}
                >
                  <Input
                    id={`${id}-${at}-address`}
                    maxLength={300}
                    value={hospital.address ?? ""}
                    onChange={(event) =>
                      change({ address: event.target.value })
                    }
                  />
                </Labelled>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={`Xóa bệnh viện ${at + 1}`}
                  onClick={() =>
                    setHospitals(hospitals.filter((_, i) => i !== at))
                  }
                >
                  Xóa
                </Button>
              </fieldset>
            )
          })}
          {hospitals.length < maxHospitals && (
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                setHospitals([...hospitals, { name: "", phone: "" }])
              }
            >
              <PlusIcon aria-hidden />
              Thêm bệnh viện gần
            </Button>
          )}
          <FormError error={save.error} />
          <RequiredNote />
          <DialogFooter>
            <Button type="submit" disabled={save.isPending}>
              Lưu
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function PhoneInput({
  id,
  value,
  onChange,
}: {
  id: string
  value: string
  onChange: (value: string) => void
}) {
  return (
    <Input
      id={id}
      type="tel"
      required
      maxLength={30}
      pattern="\+?([\s.\(\)\-]*[0-9]){8,15}[\s.]*"
      title="Số điện thoại gồm 8 đến 15 chữ số"
      value={value}
      onChange={(event) => onChange(event.target.value)}
    />
  )
}
