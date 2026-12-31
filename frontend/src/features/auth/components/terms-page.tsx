import { Link } from "@tanstack/react-router"

const sections = [
  {
    title: "Tài khoản",
    text: "Người bệnh nhận tài khoản từ phòng khám. Người nhà tự đăng ký bằng mã mời của người bệnh. Mỗi người dùng tài khoản của chính mình và không đưa mật khẩu, mã xác minh hay mã mời cho người không liên quan.",
  },
  {
    title: "Thông tin trong ứng dụng",
    text: "Ứng dụng không thay thế việc khám và chỉ định của bác sĩ. Khi có dấu hiệu nguy hiểm, hãy gọi 113 hoặc đến cơ sở y tế gần nhất.",
  },
  {
    title: "Dữ liệu sức khỏe",
    text: "Đồng ý điều khoản này không có nghĩa là đồng ý cho dùng dữ liệu sức khỏe vào mục đích khác. Phòng khám hỏi riêng từng mục đích.",
  },
  {
    title: "Khi không đồng ý",
    text: "Bạn vẫn được khám và điều trị như bình thường mà không cần dùng ứng dụng.",
  },
]

// shortcut: a provisional text with a fixed version, the same as auth.TermsVersion in the backend; BE-45 publishes the
// clinic's own versions.
export function TermsPage() {
  return (
    <main className="mx-auto max-w-2xl space-y-6 px-6 py-12">
      <Link to="/" className="text-sm underline underline-offset-4">
        Prelude Health
      </Link>
      <header className="space-y-2">
        <h1 className="text-2xl font-bold tracking-tight">
          Điều khoản sử dụng
        </h1>
        <p className="text-sm text-muted-foreground">
          Phiên bản 1 (bản tạm). Phòng khám sẽ công bố bản chính thức sau.
        </p>
      </header>
      {sections.map(({ title, text }) => (
        <section key={title} className="space-y-1">
          <h2 className="font-medium">{title}</h2>
          <p className="text-sm leading-relaxed">{text}</p>
        </section>
      ))}
    </main>
  )
}
