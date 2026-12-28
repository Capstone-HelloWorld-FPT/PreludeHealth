import { Wordmark } from "@/components/layout/wordmark"

const footerColumns = [
  {
    heading: "Lộ trình chăm sóc",
    links: [
      ["Đột quỵ", "#pathway"],
      ["Tất cả tình trạng", "#conditions"],
      ["Đặt câu hỏi", "#readers"],
    ],
  },
  {
    heading: "Tài nguyên dành cho",
    links: [
      ["Người bệnh", "#readers"],
      ["Người nhà", "#readers"],
      ["Bác sĩ", "#readers"],
      ["Sinh viên", "#readers"],
    ],
  },
]

export function SiteFooter() {
  return (
    <footer id="about" className="scroll-mt-20 border-t border-rule bg-white">
      <div className="grid gap-10 px-6 py-14 sm:px-10 lg:grid-cols-12">
        <div className="lg:col-span-4">
          <Wordmark />
          <p className="mt-4 text-sm text-graphite">
            Giải đáp phục hồi chức năng, dễ hiểu cho bạn.
          </p>
        </div>
        {footerColumns.map((column) => (
          <nav
            key={column.heading}
            aria-label={column.heading}
            className="lg:col-span-2"
          >
            <h2 className="text-sm text-graphite">{column.heading}</h2>
            <ul className="mt-4 space-y-2.5 text-sm">
              {column.links.map(([label, href]) => (
                <li key={label}>
                  <a href={href} className="underline-offset-4 hover:underline">
                    {label}
                  </a>
                </li>
              ))}
            </ul>
          </nav>
        ))}
      </div>
      <div className="border-t border-rule">
        <div className="flex flex-col gap-3 px-6 py-6 text-sm text-graphite sm:flex-row sm:justify-between sm:px-10">
          <p>
            Thông tin tham khảo chung, không thay thế cho đội ngũ điều trị của
            bạn.
          </p>
          <p className="shrink-0">© 2026 Prelude</p>
        </div>
      </div>
    </footer>
  )
}
