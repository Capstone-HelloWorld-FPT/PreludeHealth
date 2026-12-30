import { PhoneIcon } from "lucide-react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { BackButton, FormError, useChange } from "@/features/home"

export function EmergencyPanel({
  examinationId,
  isMain,
  onDone,
}: {
  examinationId: string
  isMain: boolean
  onDone: () => void
}) {
  const transfer = useChange({ success: "Đã ghi nhận chuyển viện." })
  return (
    <div className="mt-6 space-y-4 px-3">
      <BackButton onBack={onDone} />
      <Alert variant="destructive">
        <PhoneIcon aria-hidden />
        <AlertTitle>
          <a href="tel:113" className="underline">
            Gọi 113 ngay
          </a>
        </AlertTitle>
        <AlertDescription>
          Chuyển người bệnh đến bệnh viện có đơn vị đột quỵ và không để người
          bệnh một mình. Lộ trình đang tạm dừng cho đến khi bác sĩ chính khám
          lại.
          {!isMain && " Đã báo bác sĩ chính."}
        </AlertDescription>
      </Alert>
      {transfer.isSuccess && (
        <p role="status" className="text-sm">
          Đã ghi nhận người bệnh đang nằm viện. Các lịch hẹn đã được hủy.
        </p>
      )}
      <FormError error={transfer.error} />
      <div className="flex flex-wrap justify-end gap-2">
        {!transfer.isSuccess && (
          <Button
            disabled={transfer.isPending}
            onClick={() =>
              transfer.mutate({
                method: "PUT",
                path: `/api/examinations/${examinationId}/hospital-transfer`,
              })
            }
          >
            Xác nhận đã chuyển viện
          </Button>
        )}
        <Button
          variant={transfer.isSuccess ? "default" : "outline"}
          onClick={onDone}
        >
          Xong
        </Button>
      </div>
    </div>
  )
}
