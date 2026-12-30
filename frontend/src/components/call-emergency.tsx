import { PhoneIcon } from "lucide-react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"

/** The application never calls anybody itself. */
export function CallEmergency() {
  return (
    <Alert variant="destructive">
      <PhoneIcon aria-hidden />
      <AlertTitle>
        <a href="tel:113" className="underline">
          Gọi 113 ngay
        </a>
      </AlertTitle>
      <AlertDescription>
        Đây có thể là tình huống khẩn cấp. Bạn cũng có thể gọi 115. Đừng chờ
        phòng khám trả lời.
      </AlertDescription>
    </Alert>
  )
}
