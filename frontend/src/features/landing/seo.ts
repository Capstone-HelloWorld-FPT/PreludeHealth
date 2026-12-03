import { imageUrl } from "@/lib/images"
import { absoluteUrl, site } from "@/lib/site"

const title = "Prelude | Rehabilitation answers and care pathways"
const description =
  "Ask questions about rehabilitation and get clear answers grounded in clinical guidelines. Follow care pathways for stroke, knee replacement and more."
// The share card is 1200×630; the w1280 preset keeps it at that size. PNG, since
// not every link-preview crawler reads WebP.
const image = {
  url: imageUrl("site/og.png", { width: 1200, format: "png" }),
  width: "1200",
  height: "630",
  alt: "Prelude helps you understand your recovery.",
}
const conditions = [
  "Stroke",
  "Knee replacement",
  "Hip fracture",
  "Low back pain",
  "Spinal cord injury",
  "Parkinson's disease",
]

// Structured data: who publishes the site, the site itself, and what this page covers.
const structuredData = {
  "@context": "https://schema.org",
  "@graph": [
    {
      "@type": "Organization",
      "@id": absoluteUrl("/#organization"),
      name: site.name,
      url: absoluteUrl("/"),
      logo: imageUrl("site/logo.png", { width: 512, format: "png" }),
    },
    {
      "@type": "WebSite",
      "@id": absoluteUrl("/#website"),
      name: site.name,
      url: absoluteUrl("/"),
      inLanguage: "en",
      publisher: { "@id": absoluteUrl("/#organization") },
    },
    {
      "@type": "MedicalWebPage",
      "@id": absoluteUrl("/#webpage"),
      url: absoluteUrl("/"),
      name: title,
      description,
      inLanguage: "en",
      isPartOf: { "@id": absoluteUrl("/#website") },
      primaryImageOfPage: image.url,
      about: conditions.map((name) => ({ "@type": "MedicalCondition", name })),
      audience: ["Patient", "Caregiver", "Clinician", "MedicalStudent"].map(
        (audienceType) => ({ "@type": "MedicalAudience", audienceType })
      ),
    },
  ],
}

/** Head tags for the landing route. */
export function landingHead() {
  const url = absoluteUrl("/")
  return {
    meta: [
      { title },
      { name: "description", content: description },
      {
        name: "robots",
        content: "index, follow, max-image-preview:large",
      },
      { property: "og:type", content: "website" },
      { property: "og:site_name", content: site.name },
      { property: "og:locale", content: site.locale },
      { property: "og:url", content: url },
      { property: "og:title", content: title },
      { property: "og:description", content: description },
      { property: "og:image", content: image.url },
      { property: "og:image:width", content: image.width },
      { property: "og:image:height", content: image.height },
      { property: "og:image:alt", content: image.alt },
      { name: "twitter:card", content: "summary_large_image" },
      { name: "twitter:url", content: url },
      { name: "twitter:title", content: title },
      { name: "twitter:description", content: description },
      { name: "twitter:image", content: image.url },
      { name: "twitter:image:alt", content: image.alt },
    ],
    links: [{ rel: "canonical", href: url }],
    scripts: [
      {
        type: "application/ld+json",
        children: JSON.stringify(structuredData),
      },
    ],
  }
}
