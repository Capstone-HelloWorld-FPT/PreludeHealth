import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"

export function AssessButton({ onClick }: { onClick: () => void }) {
  return (
    <Button variant="outline" size="sm" onClick={onClick}>
      Chỉ định lượng giá
    </Button>
  )
}

export function ScoreButton({ orderId }: { orderId: string }) {
  return (
    <Button
      variant="outline"
      size="sm"
      nativeButton={false}
      render={<Link to="/assessments/$orderId" params={{ orderId }} />}
    >
      Tự chấm
    </Button>
  )
}
