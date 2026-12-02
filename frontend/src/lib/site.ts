// Site-wide facts used by page metadata. The origin is the production domain,
// so canonical URLs and share images resolve the same from every environment.
export const site = {
  name: "Prelude",
  origin: "https://prelude.quanphung.dev",
  locale: "en_US",
  themeColor: "#ffffff",
} as const

/** Absolute URL on the production origin, for canonical links and share cards. */
export function absoluteUrl(path = "/") {
  return new URL(path, site.origin).toString()
}
