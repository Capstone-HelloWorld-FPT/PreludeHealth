// Site-wide facts used by page metadata. Builds use the production domain for
// canonical URLs and share images; the dev server points them at itself so
// share previews (e.g. in devtools) load the local images.
export const site = {
  name: "Prelude",
  origin: import.meta.env.DEV
    ? "http://localhost:3000"
    : "https://prelude.quanphung.dev",
  locale: "en_US",
  themeColor: "#ffffff",
} as const

/** Absolute URL on the production origin, for canonical links and share cards. */
export function absoluteUrl(path = "/") {
  return new URL(path, site.origin).toString()
}
