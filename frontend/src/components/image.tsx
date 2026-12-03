import { Image as UnpicImage } from "@unpic/react/base"
import type { ImageProps as UnpicImageProps } from "@unpic/react/base"

import { imageUrl, imageWidths } from "@/lib/images"
import type { ImageFormat } from "@/lib/images"

type Operations = {
  width?: number | string
  height?: number | string
  format?: string
  quality?: number | string
}

// The format travels in options, not operations: unpic builds each srcset entry
// as { ...operations, width, format: undefined }, which drops operations.format.
type Options = { format: ImageFormat }

// Omit each member of unpic's layout union on its own, so fixed / constrained /
// fullWidth keep their own width and height requirements.
type DistributiveOmit<T, TKeys extends PropertyKey> = T extends unknown
  ? Omit<T, TKeys>
  : never

export type ImageProps = DistributiveOmit<
  UnpicImageProps<Operations, Options>,
  "transformer" | "breakpoints" | "operations" | "options" | "src"
> & {
  /** Object key in the prelude-public bucket, e.g. "site/og.png". */
  src: string
  format?: ImageFormat
}

function transformer(
  src: string | URL,
  { width }: Operations,
  options?: Options
) {
  return imageUrl(src.toString(), {
    width: Number(width) || undefined,
    format: options?.format,
  })
}

/**
 * Responsive image from the public image bucket, with a srcset built from the
 * imgproxy presets. Presets resize by width only: give the image its aspect
 * ratio through width/height (or aspectRatio) and let objectFit crop if needed.
 */
export function Image({ format = "webp", ...props }: ImageProps) {
  return (
    <UnpicImage
      {...props}
      transformer={transformer}
      breakpoints={[...imageWidths]}
      options={{ format }}
    />
  )
}
