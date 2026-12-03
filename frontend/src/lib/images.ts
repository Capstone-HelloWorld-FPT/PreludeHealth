// Public images live in the prelude-public bucket and are served by the shared
// imgproxy at img.quanphung.dev. It runs in presets-only mode with no signing, so
// a URL may only name one of these widths (as the preset `w<width>`); a Cloudflare
// rule blocks every other shape of URL. Add a width to IMGPROXY_PRESETS on the
// imgproxy-public service before adding it here.
export const imageWidths = [320, 640, 960, 1280, 1920] as const
const largestWidth = imageWidths[imageWidths.length - 1]

export type ImageFormat = "webp" | "avif" | "png" | "jpg"

const imageOrigin = "https://img.quanphung.dev"
const bucket = "prelude-public"

/**
 * URL of a public image, resized to the smallest preset at least `width` wide
 * (imgproxy never enlarges, so a smaller original keeps its own size).
 * `key` is the object key in the bucket, e.g. "site/og.png".
 */
export function imageUrl(
  key: string,
  {
    width = largestWidth,
    format = "webp",
  }: { width?: number; format?: ImageFormat } = {}
) {
  const preset =
    imageWidths.find((presetWidth) => presetWidth >= width) ?? largestWidth
  return `${imageOrigin}/_/w${preset}/plain/s3://${bucket}/${encodeURI(key)}@${format}`
}
