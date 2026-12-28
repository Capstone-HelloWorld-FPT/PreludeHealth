import { ChevronRight } from "lucide-react"

const readers = [
  {
    title: "Dành cho người bệnh",
    text: "Hiểu rõ quá trình phục hồi chức năng bằng lời dễ hiểu.",
    tools: [
      "Đặt câu hỏi theo cách của bạn",
      "Theo dõi lộ trình chăm sóc",
      "Đánh dấu giai đoạn đã hoàn thành",
    ],
    link: { label: "Xem các lộ trình chăm sóc", href: "#conditions" },
  },
  {
    title: "Dành cho người nhà",
    text: "Biết cách hỗ trợ quá trình hồi phục tại nhà.",
    tools: [
      "Thuật ngữ được giải thích đơn giản",
      "Mục tiêu và cách hỗ trợ",
      "Nguồn dẫn đằng sau mỗi câu trả lời",
    ],
    link: { label: "Xem lộ trình đột quỵ", href: "#pathway" },
  },
  {
    title: "Dành cho bác sĩ",
    text: "Tra cứu hướng dẫn chuyên môn và lần vết từng câu trả lời.",
    tools: [
      "Tìm kiếm bằng ngôn ngữ tự nhiên",
      "Chuỗi bằng chứng",
      "So sánh lượng giá và mục tiêu",
    ],
    link: { label: "Xem các lộ trình chăm sóc", href: "#conditions" },
  },
  {
    title: "Dành cho sinh viên",
    text: "Thấy rõ cách các khái niệm phục hồi chức năng kết nối với nhau.",
    tools: [
      "Tra cứu khái niệm",
      "Trực quan hóa lộ trình",
      "Bằng chứng cho từng giai đoạn",
    ],
    link: { label: "Xem lộ trình đột quỵ", href: "#pathway" },
  },
]

/** Four ruled cells, edge to edge, like the feature row above. */
export function ReaderCells() {
  return (
    <ul className="grid gap-px border-t border-rule bg-rule md:grid-cols-2">
      {readers.map((reader) => (
        <li
          key={reader.title}
          className="flex flex-col bg-background px-6 py-12 sm:px-10 sm:py-14"
        >
          <h3 className="text-2xl tracking-[-0.02em]">{reader.title}</h3>
          <p className="mt-2 text-lg text-graphite">{reader.text}</p>
          <ul className="mt-8 space-y-3">
            {reader.tools.map((tool) => (
              <li key={tool} className="flex items-center gap-3 text-[17px]">
                <span aria-hidden className="size-3 shrink-0 bg-cite" />
                {tool}
              </li>
            ))}
          </ul>
          <a
            href={reader.link.href}
            className="group mt-auto inline-flex w-fit items-center gap-1 pt-10 underline-offset-4 hover:underline"
          >
            {reader.link.label}
            <ChevronRight
              aria-hidden
              className="size-4 transition-transform group-hover:translate-x-0.5 motion-reduce:transition-none"
            />
          </a>
        </li>
      ))}
    </ul>
  )
}
