export function RequiredNote() {
  return (
    <p data-required-note className="px-1 text-xs text-muted-foreground">
      Dấu <span className="text-destructive">*</span> đỏ nghĩa là ô bắt buộc
      điền.
    </p>
  )
}
