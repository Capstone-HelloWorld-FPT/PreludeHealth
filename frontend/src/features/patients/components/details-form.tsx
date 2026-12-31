import { useId, useState } from "react"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  Choice,
  FormError,
  Labelled,
  ageOf,
  clinicToday,
  useChange,
} from "@/features/home"

import type { Patient } from "../api/patients"

type ContactKind = NonNullable<Patient["contact_kind"]>

const contactKinds: Record<ContactKind, string> = {
  relative: "Người nhà, tạm ký thay",
  volunteer: "Người giúp, chỉ liên lạc",
}

/** Registers a patient, or corrects the details of one. */
export function DetailsForm({
  patient,
  onDone,
}: {
  patient?: Patient
  onDone: (patient: Patient) => void
}) {
  const id = useId()
  // The same key when it is sent again, so nobody is registered twice.
  const [clientKey] = useState(() => crypto.randomUUID())
  const [form, setForm] = useState({
    first_name: patient?.first_name ?? "",
    middle_name: patient?.middle_name ?? "",
    last_name: patient?.last_name ?? "",
    date_of_birth: patient?.date_of_birth ?? "",
    biological_sex: patient?.biological_sex ?? "",
    phone: patient?.phone ?? "",
    contact_name: patient?.contact_name ?? "",
    account_email: "",
  })
  const [hasContact, setHasContact] = useState(Boolean(patient?.contact_name))
  const [contactKind, setContactKind] = useState<ContactKind>(
    patient?.contact_kind ?? "relative"
  )
  const [usesApp, setUsesApp] = useState(patient?.uses_app ?? false)
  const save = useChange<{ patient: Patient }>({
    success: patient ? "Đã lưu." : "Đã đăng ký người bệnh.",
    onDone: (answer) => onDone(answer.patient),
  })

  const isMinor = form.date_of_birth !== "" && ageOf(form.date_of_birth) < 18
  const maker = patient?.decision_maker
  const isSignedByRelative = hasContact && contactKind === "relative"
  const mayConsentToApp =
    maker?.kind === "representative"
      ? maker.may_consent_to_data
      : (maker?.may_consent_to_data ?? !isMinor) && !isSignedByRelative
  const mayUseApp = mayConsentToApp || Boolean(patient?.uses_app)
  const field = (name: keyof typeof form) => ({
    id: `${id}-${name}`,
    value: form[name],
    onChange: (event: { target: { value: string } }) =>
      setForm({ ...form, [name]: event.target.value }),
  })
  const label = (name: keyof typeof form) => `${id}-${name}`

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        const body = {
          ...form,
          middle_name: form.middle_name || null,
          phone: form.phone || null,
          contact_name: hasContact ? form.contact_name : null,
          contact_kind: contactKind,
          uses_app: usesApp && mayUseApp,
          account_email: (usesApp && mayUseApp && form.account_email) || null,
        }
        save.mutate(
          patient
            ? { method: "PUT", path: `/api/patients/${patient.id}`, body }
            : {
                method: "POST",
                path: "/api/patients",
                body: { ...body, client_key: clientKey },
              }
        )
      }}
    >
      <div className="grid gap-4 sm:grid-cols-3">
        <Labelled label="Họ" htmlFor={label("last_name")}>
          <Input {...field("last_name")} required maxLength={100} />
        </Labelled>
        <Labelled label="Tên đệm" htmlFor={label("middle_name")}>
          <Input {...field("middle_name")} maxLength={100} />
        </Labelled>
        <Labelled label="Tên" htmlFor={label("first_name")}>
          <Input {...field("first_name")} required maxLength={100} />
        </Labelled>
        <Labelled label="Ngày sinh" htmlFor={label("date_of_birth")}>
          <Input
            {...field("date_of_birth")}
            type="date"
            required
            min="1900-01-01"
            max={clinicToday()}
          />
        </Labelled>
        <Labelled label="Giới tính" htmlFor={label("biological_sex")}>
          <NativeSelect
            {...field("biological_sex")}
            required
            className="w-full"
          >
            <NativeSelectOption value="" disabled>
              Chọn
            </NativeSelectOption>
            <NativeSelectOption value="female">Nữ</NativeSelectOption>
            <NativeSelectOption value="male">Nam</NativeSelectOption>
            <NativeSelectOption value="intersex">
              Liên giới tính
            </NativeSelectOption>
          </NativeSelect>
        </Labelled>
        <Labelled label="Số điện thoại" htmlFor={label("phone")}>
          <Input {...field("phone")} type="tel" maxLength={20} />
        </Labelled>
      </div>

      <div className="space-y-3">
        <Tick checked={hasContact} onChange={setHasContact}>
          Có người đi cùng
        </Tick>
        {hasContact && (
          <>
            <Labelled label="Tên người đi cùng" htmlFor={label("contact_name")}>
              <Input {...field("contact_name")} required maxLength={200} />
            </Labelled>
            <Choice
              label="Vai trò"
              options={contactKinds}
              value={contactKind}
              onChange={setContactKind}
            />
          </>
        )}
        {isMinor && !isSignedByRelative && maker?.kind !== "representative" && (
          <p className="px-1 text-sm text-muted-foreground">
            Chưa có người nhà ký thay: Trưởng khoa quyết định việc điều trị, lễ
            tân liên hệ cha mẹ.
          </p>
        )}
        <Tick
          checked={usesApp && mayUseApp}
          disabled={!mayUseApp}
          onChange={setUsesApp}
        >
          Đồng ý dùng ứng dụng
        </Tick>
        {!mayUseApp && (
          <p className="px-1 text-sm text-muted-foreground">
            Chỉ người bệnh tự quyết được hoặc người đại diện theo pháp luật mới
            đồng ý được.
          </p>
        )}
        {usesApp && mayUseApp && !patient?.has_account && (
          <Labelled
            label="Email tài khoản (không bắt buộc)"
            htmlFor={label("account_email")}
            hint="Email chưa có tài khoản sẽ nhận đường dẫn kích hoạt. Hãy đọc lại email cho người bệnh kiểm tra trước khi lưu."
          >
            <Input {...field("account_email")} type="email" maxLength={255} />
          </Labelled>
        )}
      </div>

      <FormError error={save.error} />
      <DialogFooter>
        <Button type="submit" disabled={save.isPending}>
          {patient ? "Lưu" : "Đăng ký"}
        </Button>
      </DialogFooter>
    </form>
  )
}

function Tick({
  checked,
  disabled,
  onChange,
  children,
}: {
  checked: boolean
  disabled?: boolean
  onChange: (isTicked: boolean) => void
  children: string
}) {
  return (
    <label className="flex cursor-pointer items-center gap-3 px-1 text-sm">
      <Checkbox
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
      />
      {children}
    </label>
  )
}
