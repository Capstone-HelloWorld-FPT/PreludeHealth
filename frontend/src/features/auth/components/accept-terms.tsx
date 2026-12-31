import { Checkbox } from "@/components/ui/checkbox"

/** The terms open in another tab, so nothing typed is lost. */
export function AcceptTerms({
  checked,
  onChange,
}: {
  checked: boolean
  onChange: (isAccepted: boolean) => void
}) {
  return (
    <label className="flex cursor-pointer items-center gap-3 text-sm">
      <Checkbox checked={checked} onCheckedChange={onChange} />
      <span>
        Tôi đồng ý với{" "}
        <a
          href="/terms"
          target="_blank"
          rel="noreferrer"
          className="underline underline-offset-4"
        >
          điều khoản sử dụng
        </a>
      </span>
    </label>
  )
}
