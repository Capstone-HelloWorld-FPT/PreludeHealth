import type { ToldVia } from "./types"

export type ToldNews = "answer" | "date" | "plan" | "receipt"

const words: Record<ToldNews, { seen: string; done: string }> = {
  answer: { seen: "đọc được câu trả lời", done: "đã trả lời" },
  date: { seen: "xem được ngày mới", done: "đã báo ngày mới" },
  plan: { seen: "đọc được cách xử lý", done: "đã báo cách xử lý" },
  receipt: { seen: "xem được là phòng khám đã nhận", done: "đã báo" },
}

const byHand = {
  phone: {
    act: "Bạn tự gọi cho {person}. Hệ thống không tự gọi",
    way: "qua điện thoại",
  },
  paper: {
    act: "Phòng khám tự in, ký và gửi thư. Hệ thống không tự gửi thư",
    way: "bằng văn bản",
  },
}

export function toldNote(
  via: ToldVia,
  news: ToldNews,
  person: string,
  isShownInApp: boolean
) {
  const { seen, done } = words[news]
  if (via === "app") {
    const subject = person[0].toUpperCase() + person.slice(1)
    return `${subject} nhận thông báo và ${seen} ngay trong ứng dụng. Bạn không cần làm gì thêm.`
  }
  const { way } = byHand[via]
  const act = byHand[via].act.replace("{person}", person)
  return isShownInApp
    ? `${act}; ${person} vẫn nhận thông báo và ${seen} trong ứng dụng.`
    : `${act}, chỉ lưu lại là ${done} ${way}.`
}
