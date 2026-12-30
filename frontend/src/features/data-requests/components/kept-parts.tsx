import type { DataRequest } from "@/features/home"

type Details = NonNullable<DataRequest["details"]>

export function KeptParts({
  kept,
  erased = [],
}: {
  kept: Details["kept"]
  erased?: Details["erased"]
}) {
  if (kept.length === 0) return null

  return (
    <section className="space-y-2">
      <h3 className="text-sm font-medium">Dữ liệu phòng khám vẫn phải giữ</h3>
      <ul className="divide-y rounded-lg border">
        {kept.map((part) => (
          <li key={part.code} className="space-y-1 px-3 py-2 text-sm">
            <p className="font-medium">{part.name}</p>
            <p>{part.reason}</p>
            <p className="text-xs text-muted-foreground">{part.basis}</p>
          </li>
        ))}
      </ul>
      {erased.includes("avatar") && (
        <p className="text-sm">Đã xóa ảnh đại diện.</p>
      )}
    </section>
  )
}
