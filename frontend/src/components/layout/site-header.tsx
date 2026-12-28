import { useEffect, useRef, useState } from "react"
import { Link } from "@tanstack/react-router"
import { Globe, Menu, Search, UserRound, X } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Wordmark } from "@/components/layout/wordmark"
import { useCurrentUser } from "@/features/auth"
import { cn } from "@/lib/utils"

type MenuLink = { label: string; href: string; text?: string }
type MenuColumn = { heading: string; links: Array<MenuLink> }
type MenuItem = { label: string; columns: Array<MenuColumn> }

const conditions = [
  "Đột quỵ",
  "Thay khớp gối",
  "Gãy cổ xương đùi",
  "Đau thắt lưng",
  "Chấn thương tủy sống",
  "Bệnh Parkinson",
]

const menus: Array<MenuItem> = [
  {
    label: "Lộ trình chăm sóc",
    columns: [
      {
        heading: "Tình trạng bệnh",
        links: conditions.map((label) => ({ label, href: "#conditions" })),
      },
      {
        heading: "Khám phá",
        links: [
          {
            label: "Theo dõi lộ trình đột quỵ",
            href: "#pathway",
            text: "Bảy giai đoạn hồi phục",
          },
          {
            label: "Đặt câu hỏi",
            href: "#readers",
            text: "Câu trả lời rõ ràng, nhanh chóng",
          },
        ],
      },
    ],
  },
  {
    label: "Tài nguyên dành cho",
    columns: [
      {
        heading: "Tài nguyên dành cho",
        links: [
          {
            label: "Người bệnh",
            href: "#readers",
            text: "Quá trình hồi phục, bằng lời dễ hiểu",
          },
          {
            label: "Người nhà",
            href: "#readers",
            text: "Cách hỗ trợ tại nhà",
          },
          {
            label: "Bác sĩ",
            href: "#readers",
            text: "Kiến thức hướng dẫn chuyên môn, nhanh chóng",
          },
          {
            label: "Sinh viên",
            href: "#readers",
            text: "Cách các khái niệm chăm sóc kết nối với nhau",
          },
        ],
      },
    ],
  },
]

export function SiteHeader() {
  const [openMenu, setOpenMenu] = useState<string | null>(null)
  const [mobileOpen, setMobileOpen] = useState(false)
  const headerRef = useRef<HTMLElement>(null)
  const { data: user } = useCurrentUser()
  const active = menus.find((menu) => menu.label === openMenu)

  useEffect(() => {
    if (!openMenu && !mobileOpen) return
    const close = () => {
      setOpenMenu(null)
      setMobileOpen(false)
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") close()
    }
    const onPointerDown = (event: PointerEvent) => {
      if (!headerRef.current?.contains(event.target as Node)) close()
    }
    document.addEventListener("keydown", onKeyDown)
    document.addEventListener("pointerdown", onPointerDown)
    return () => {
      document.removeEventListener("keydown", onKeyDown)
      document.removeEventListener("pointerdown", onPointerDown)
    }
  }, [openMenu, mobileOpen])

  const closeAll = () => {
    setOpenMenu(null)
    setMobileOpen(false)
  }

  return (
    <>
      <header ref={headerRef} className="sticky top-0 z-50 bg-white">
        <div className="border-b border-rule">
          <div className="mx-auto flex h-[68px] max-w-[1200px] items-center gap-6 border-x border-rule px-6 sm:px-10">
            <Wordmark onClick={closeAll} />

            <nav
              aria-label="Điều hướng chính"
              className="ml-auto hidden lg:block"
            >
              <ul className="flex items-center gap-7 text-[15px]">
                {menus.map((menu) => {
                  const isOpen = openMenu === menu.label
                  return (
                    <li key={menu.label}>
                      <button
                        type="button"
                        aria-expanded={isOpen}
                        aria-controls="mega-menu"
                        onClick={() => setOpenMenu(isOpen ? null : menu.label)}
                        className={cn(
                          "rounded-sm py-1 underline-offset-[6px] hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
                          isOpen && "text-cite underline"
                        )}
                      >
                        {menu.label}
                      </button>
                    </li>
                  )
                })}
                <li>
                  <a
                    href="#about"
                    onClick={closeAll}
                    className="rounded-sm py-1 underline-offset-[6px] hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                  >
                    Giới thiệu
                  </a>
                </li>
              </ul>
            </nav>

            <div className="ml-auto flex items-center gap-1 lg:ml-2">
              <Button
                nativeButton={false}
                render={<a href="#readers" onClick={closeAll} />}
                className="mr-2 hidden h-10 rounded-full bg-cite px-5 text-[15px] font-normal text-white hover:bg-cite/90 sm:inline-flex"
              >
                Đặt câu hỏi
              </Button>
              <IconButton label="Tìm kiếm">
                <Search />
              </IconButton>
              <IconButton label="Ngôn ngữ: Tiếng Việt">
                <Globe />
              </IconButton>
              {user ? (
                <Button
                  nativeButton={false}
                  render={<Link to="/home" onClick={closeAll} />}
                  variant="outline"
                  className="ml-1 h-9 rounded-full px-4 text-sm font-normal"
                >
                  Trang chủ
                </Button>
              ) : (
                <Link
                  to="/login"
                  onClick={closeAll}
                  aria-label="Đăng nhập"
                  title="Đăng nhập"
                  className="grid size-10 place-items-center rounded-full text-ink hover:bg-secondary focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&_svg]:size-[19px] [&_svg]:stroke-[1.6]"
                >
                  <UserRound />
                </Link>
              )}
              <IconButton
                label={mobileOpen ? "Đóng menu" : "Mở menu"}
                className="lg:hidden"
                aria-expanded={mobileOpen}
                aria-controls="mobile-menu"
                onClick={() => setMobileOpen(!mobileOpen)}
              >
                {mobileOpen ? <X /> : <Menu />}
              </IconButton>
            </div>
          </div>
        </div>

        {active && (
          <div
            id="mega-menu"
            className="absolute inset-x-0 top-full hidden border-b border-rule bg-white motion-safe:animate-in motion-safe:duration-200 motion-safe:fade-in motion-safe:slide-in-from-top-1 lg:block"
          >
            <div className="mx-auto grid max-w-[1200px] grid-cols-[repeat(3,minmax(0,17rem))] gap-x-16 border-x border-rule px-10 py-10">
              {active.columns.map((column) => (
                <MenuColumnLinks
                  key={column.heading}
                  column={column}
                  onNavigate={closeAll}
                />
              ))}
            </div>
          </div>
        )}

        {mobileOpen && (
          <nav
            id="mobile-menu"
            aria-label="Điều hướng chính"
            className="absolute inset-x-0 top-full max-h-[calc(100svh-68px)] overflow-y-auto border-b border-rule bg-white px-5 py-6 lg:hidden"
          >
            {menus.map((menu) => (
              <section
                key={menu.label}
                className="border-b border-rule py-5 first:pt-0"
              >
                <h2 className="text-lg tracking-tight">{menu.label}</h2>
                <div className="mt-4 grid gap-6 sm:grid-cols-2">
                  {menu.columns.map((column) => (
                    <MenuColumnLinks
                      key={column.heading}
                      column={column}
                      onNavigate={closeAll}
                    />
                  ))}
                </div>
              </section>
            ))}
            <a
              href="#about"
              onClick={closeAll}
              className="mt-5 block text-lg tracking-tight"
            >
              Giới thiệu
            </a>
          </nav>
        )}
      </header>

      {/* Dims the page under an open menu, as on publisher sites. */}
      {(active || mobileOpen) && (
        <div
          aria-hidden
          onClick={closeAll}
          className={cn(
            "fixed inset-0 z-40 bg-ink/30 motion-safe:animate-in motion-safe:fade-in",
            !mobileOpen && "hidden lg:block"
          )}
        />
      )}
    </>
  )
}

function MenuColumnLinks({
  column,
  onNavigate,
}: {
  column: MenuColumn
  onNavigate: () => void
}) {
  return (
    <div>
      <p className="text-sm text-graphite">{column.heading}</p>
      <ul className="mt-4 space-y-4">
        {column.links.map((link) => (
          <li key={link.label}>
            <a
              href={link.href}
              onClick={onNavigate}
              className="rounded-sm text-sm text-cite hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
            >
              {link.label}
            </a>
            {link.text && (
              <p className="mt-1 text-[13px] leading-snug text-graphite">
                {link.text}
              </p>
            )}
          </li>
        ))}
      </ul>
    </div>
  )
}

function IconButton({
  label,
  className,
  ...props
}: React.ComponentProps<"button"> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={cn(
        "grid size-10 place-items-center rounded-full text-ink hover:bg-secondary focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&_svg]:size-[19px] [&_svg]:stroke-[1.6]",
        className
      )}
      {...props}
    />
  )
}
