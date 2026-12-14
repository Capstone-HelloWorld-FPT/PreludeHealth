//! Guideline library management inside Prelude Studio (CRUD decrees, open shared drafts,
//! and manage revisions without leaving the desktop app).

use gpui_kit::assets::IconName;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::input::{Input, InputState};
use gpui_kit::component::{Disableable, Icon, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::{DocTab, StudioApp};
use crate::drafts::{self, Guideline, RevisionStatus, SaveGuideline};
use crate::theme::{DANGER, GRAPHITE, INK, PAPER, RULE, SPARK, WARNING, hex};
use crate::ui::{self, BadgeVariant};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub(super) enum LibraryFilter {
    All,
    NeedsChanges,
    Drafting,
    InReview,
    Published,
}

impl LibraryFilter {
    const ALL: [Self; 5] = [
        Self::All,
        Self::NeedsChanges,
        Self::Drafting,
        Self::InReview,
        Self::Published,
    ];

    fn label(self) -> &'static str {
        match self {
            Self::All => "Tất cả",
            Self::NeedsChanges => "Cần sửa lại",
            Self::Drafting => "Đang soạn",
            Self::InReview => "Chờ duyệt",
            Self::Published => "Đã phát hành",
        }
    }

    fn matches(self, g: &Guideline) -> bool {
        match self {
            Self::All => true,
            Self::NeedsChanges => g
                .draft
                .as_ref()
                .is_some_and(|d| d.status == RevisionStatus::Draft && d.has_review_note),
            Self::Drafting => g
                .draft
                .as_ref()
                .is_some_and(|d| d.status == RevisionStatus::Draft && !d.has_review_note),
            Self::InReview => g.draft.as_ref().is_some_and(|d| {
                matches!(
                    d.status,
                    RevisionStatus::InReview | RevisionStatus::Approved
                )
            }),
            Self::Published => g.published,
        }
    }
}

/// Form state for creating or editing a guideline decree directly in Prelude Studio.
pub(super) struct GuidelineForm {
    pub editing_id: Option<i64>,
    pub open: bool,
    pub saving: bool,
    pub kind: &'static str,
    pub number_input: Entity<InputState>,
    pub title_input: Entity<InputState>,
    pub issued_input: Entity<InputState>,
    pub effective_input: Entity<InputState>,
}

impl GuidelineForm {
    pub fn new(window: &mut Window, cx: &mut Context<StudioApp>) -> Self {
        Self {
            editing_id: None,
            open: false,
            saving: false,
            kind: "treatment",
            number_input: cx.new(|cx| InputState::new(window, cx).placeholder("VD: 3109/QĐ-BYT")),
            title_input: cx.new(|cx| {
                InputState::new(window, cx).placeholder("Tên hướng dẫn chẩn đoán, điều trị…")
            }),
            issued_input: cx.new(|cx| InputState::new(window, cx).placeholder("YYYY-MM-DD")),
            effective_input: cx.new(|cx| {
                InputState::new(window, cx).placeholder("YYYY-MM-DD (để trống = ngày ban hành)")
            }),
        }
    }
}

impl StudioApp {
    pub(super) fn open_new_guideline_form(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        self.doc_tab = DocTab::Library;
        self.guideline_form.editing_id = None;
        self.guideline_form.kind = "treatment";
        self.guideline_form.open = true;
        self.guideline_form
            .number_input
            .update(cx, |s, cx| s.set_value("", window, cx));
        self.guideline_form
            .title_input
            .update(cx, |s, cx| s.set_value("", window, cx));
        self.guideline_form
            .issued_input
            .update(cx, |s, cx| s.set_value("", window, cx));
        self.guideline_form
            .effective_input
            .update(cx, |s, cx| s.set_value("", window, cx));
        cx.notify();
    }

    fn open_edit_guideline_form(
        &mut self,
        guideline: &Guideline,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        self.guideline_form.editing_id = Some(guideline.id);
        self.guideline_form.kind = if guideline.kind == "procedure" {
            "procedure"
        } else {
            "treatment"
        };
        self.guideline_form.open = true;
        let num = guideline.document_number.clone();
        let title = guideline.title.clone();
        let issued = guideline.issued_on.clone();
        let effective = guideline.effective_on.clone();
        self.guideline_form
            .number_input
            .update(cx, |s, cx| s.set_value(num, window, cx));
        self.guideline_form
            .title_input
            .update(cx, |s, cx| s.set_value(title, window, cx));
        self.guideline_form
            .issued_input
            .update(cx, |s, cx| s.set_value(issued, window, cx));
        self.guideline_form
            .effective_input
            .update(cx, |s, cx| s.set_value(effective, window, cx));
        cx.notify();
    }

    fn submit_guideline_form(&mut self, cx: &mut Context<Self>) {
        if self.guideline_form.saving {
            return;
        }
        let number = self
            .guideline_form
            .number_input
            .read(cx)
            .value()
            .trim()
            .to_owned();
        let title = self
            .guideline_form
            .title_input
            .read(cx)
            .value()
            .trim()
            .to_owned();
        let issued = self
            .guideline_form
            .issued_input
            .read(cx)
            .value()
            .trim()
            .to_owned();
        let effective_raw = self
            .guideline_form
            .effective_input
            .read(cx)
            .value()
            .trim()
            .to_owned();
        if number.is_empty() || title.is_empty() || issued.is_empty() {
            self.error_message = Some(
                "Vui lòng nhập đầy đủ Số quyết định, Tiêu đề và Ngày ban hành (YYYY-MM-DD)."
                    .to_owned(),
            );
            cx.notify();
            return;
        }

        let editing_id = self.guideline_form.editing_id;
        let (replaces, amends) = editing_id
            .and_then(|id| self.library.iter().find(|g| g.id == id))
            .map_or_else(
                || (Vec::new(), Vec::new()),
                |g| (g.replaces.clone(), g.amends.clone()),
            );

        let payload = SaveGuideline {
            document_number: number,
            title,
            kind: self.guideline_form.kind.to_owned(),
            issued_on: issued,
            effective_on: (!effective_raw.is_empty()).then_some(effective_raw),
            replaces,
            amends,
        };

        self.guideline_form.saving = true;
        self.error_message = None;
        cx.notify();

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move {
                    match editing_id {
                        Some(id) => drafts::update_guideline(id, &payload),
                        None => drafts::create_guideline(&payload).map(|_| ()),
                    }
                })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.guideline_form.saving = false;
                match result {
                    Ok(()) => {
                        app.guideline_form.open = false;
                        app.guideline_form.editing_id = None;
                        app.status_message = Some(if editing_id.is_some() {
                            "Đã cập nhật quyết định.".to_owned()
                        } else {
                            "Đã thêm quyết định mới vào thư viện.".to_owned()
                        });
                        app.load_library(cx);
                    }
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn delete_guideline(&mut self, id: i64, cx: &mut Context<Self>) {
        if self.sending {
            return;
        }
        self.sending = true;
        self.error_message = None;
        cx.notify();

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::delete_guideline(id) })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.sending = false;
                match result {
                    Ok(()) => {
                        app.status_message = Some("Đã xóa quyết định khỏi thư viện.".to_owned());
                        app.load_library(cx);
                    }
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn render_library_tab(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let mut sorted: Vec<&Guideline> = self
            .library
            .iter()
            .filter(|g| self.library_filter.matches(g))
            .collect();
        sorted.sort_by_key(|g| match g.draft.as_ref() {
            Some(d) if d.status == RevisionStatus::Draft && d.has_review_note => 0,
            Some(d) if d.status == RevisionStatus::Draft => 1,
            Some(d) if d.status == RevisionStatus::InReview => 2,
            Some(_) => 3,
            None if g.published => 4,
            None => 5,
        });
        let rows: Vec<_> = sorted
            .into_iter()
            .map(|g| self.render_guideline_row(g, cx).into_any_element())
            .collect();
        let filter_buttons: Vec<_> = LibraryFilter::ALL
            .into_iter()
            .map(|filter| {
                let count = self.library.iter().filter(|g| filter.matches(g)).count();
                let active = self.library_filter == filter;
                ui::small_button(SharedString::from(format!("lib-filter-{filter:?}")))
                    .when(active, |b| b.primary())
                    .when(!active, |b| b.outline())
                    .label(format!("{} ({count})", filter.label()))
                    .on_click(cx.listener(move |this, _, _, cx| {
                        this.library_filter = filter;
                        this.confirm_delete_guideline = None;
                        cx.notify();
                    }))
                    .into_any_element()
            })
            .collect();

        v_flex()
            .size_full()
            .bg(hex(PAPER))
            .border_l_1()
            .border_color(hex(RULE))
            .id("library-scroll")
            .overflow_y_scroll()
            .child(
                v_flex()
                    .w_full()
                    .max_w(px(1080.))
                    .mx_auto()
                    .p_6()
                    .gap_4()
                    .child(
                        h_flex()
                            .w_full()
                            .items_start()
                            .gap_3()
                            .child(
                                v_flex()
                                    .flex_1()
                                    .min_w_0()
                                    .gap_0p5()
                                    .child(
                                        div()
                                            .text_base()
                                            .font_weight(FontWeight::SEMIBOLD)
                                            .text_color(hex(INK))
                                            .child(format!(
                                                "Thư viện quyết định Bộ Y tế ({})",
                                                self.library.len()
                                            )),
                                    )
                                    .child(
                                        div()
                                            .text_xs()
                                            .text_color(hex(GRAPHITE))
                                            .child("Bản nháp chung tự động lưu mọi thay đổi lên máy chủ để nhiều người cùng biên tập. Cổng Web chỉ dùng để kiểm duyệt và xuất bản."),
                                    ),
                            )
                            .child(
                                h_flex()
                                    .flex_shrink_0()
                                    .gap_2()
                                    .child(
                                        ui::small_button("refresh-library")
                                            .ghost()
                                            .icon(Icon::new(IconName::RefreshCw))
                                            .label("Tải lại")
                                            .on_click(cx.listener(|this, _, _, cx| {
                                                this.load_library(cx);
                                            })),
                                    )
                                    .child(
                                        ui::small_button("new-guideline")
                                            .primary()
                                            .icon(Icon::new(IconName::Plus))
                                            .label("Thêm quyết định")
                                            .on_click(cx.listener(|this, _, window, cx| {
                                                this.open_new_guideline_form(window, cx);
                                            })),
                                    ),
                            ),
                    )
                    .child(h_flex().w_full().flex_wrap().gap_1p5().children(filter_buttons))
                    .when(self.guideline_form.open, |el| {
                        el.child(self.render_guideline_form(cx))
                    })
                    .when(rows.is_empty(), |el| {
                        el.child(ui::alert(
                            "library-empty",
                            "Không có quyết định nào trong mục lọc này.",
                            IconName::BookOpen,
                            false,
                        ))
                    })
                    .when(!rows.is_empty(), |el| {
                        el.child(v_flex().w_full().gap_2().children(rows))
                    }),
            )
    }

    fn render_guideline_form(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let is_edit = self.guideline_form.editing_id.is_some();
        let kind = self.guideline_form.kind;
        let saving = self.guideline_form.saving;

        v_flex()
            .w_full()
            .p_4()
            .gap_3()
            .rounded(px(8.))
            .border_1()
            .border_color(hex(RULE))
            .bg(hex(PAPER))
            .child(
                div()
                    .text_sm()
                    .font_weight(FontWeight::SEMIBOLD)
                    .text_color(hex(INK))
                    .child(if is_edit {
                        "Chỉnh sửa thông tin quyết định"
                    } else {
                        "Thêm quyết định Bộ Y tế mới"
                    }),
            )
            .child(
                h_flex()
                    .w_full()
                    .flex_wrap()
                    .gap_3()
                    .child(
                        v_flex()
                            .w(px(180.))
                            .flex_shrink_0()
                            .gap_1()
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(hex(GRAPHITE))
                                    .child("Số quyết định"),
                            )
                            .child(Input::new(&self.guideline_form.number_input)),
                    )
                    .child(
                        v_flex()
                            .flex_1()
                            .min_w(px(220.))
                            .gap_1()
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(hex(GRAPHITE))
                                    .child("Tên quyết định / hướng dẫn"),
                            )
                            .child(Input::new(&self.guideline_form.title_input)),
                    ),
            )
            .child(
                h_flex()
                    .w_full()
                    .flex_wrap()
                    .gap_3()
                    .child(
                        v_flex()
                            .w(px(160.))
                            .flex_shrink_0()
                            .gap_1()
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(hex(GRAPHITE))
                                    .child("Ngày ban hành"),
                            )
                            .child(Input::new(&self.guideline_form.issued_input)),
                    )
                    .child(
                        v_flex()
                            .w(px(180.))
                            .flex_shrink_0()
                            .gap_1()
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(hex(GRAPHITE))
                                    .child("Ngày hiệu lực"),
                            )
                            .child(Input::new(&self.guideline_form.effective_input)),
                    )
                    .child(
                        v_flex()
                            .gap_1()
                            .child(
                                div()
                                    .text_xs()
                                    .text_color(hex(GRAPHITE))
                                    .child("Loại hướng dẫn"),
                            )
                            .child(
                                h_flex()
                                    .flex_wrap()
                                    .gap_1()
                                    .child(
                                        ui::small_button("kind-treatment")
                                            .when(kind == "treatment", |b| b.primary())
                                            .when(kind != "treatment", |b| b.outline())
                                            .label("Chẩn đoán & điều trị")
                                            .on_click(cx.listener(|this, _, _, cx| {
                                                this.guideline_form.kind = "treatment";
                                                cx.notify();
                                            })),
                                    )
                                    .child(
                                        ui::small_button("kind-procedure")
                                            .when(kind == "procedure", |b| b.primary())
                                            .when(kind != "procedure", |b| b.outline())
                                            .label("Quy trình kỹ thuật")
                                            .on_click(cx.listener(|this, _, _, cx| {
                                                this.guideline_form.kind = "procedure";
                                                cx.notify();
                                            })),
                                    ),
                            ),
                    ),
            )
            .child(
                h_flex()
                    .justify_end()
                    .gap_2()
                    .child(
                        ui::small_button("cancel-guideline-form")
                            .ghost()
                            .label("Hủy")
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.guideline_form.open = false;
                                cx.notify();
                            })),
                    )
                    .child(
                        ui::small_button("save-guideline-form")
                            .primary()
                            .icon(Icon::new(IconName::Check))
                            .label(if saving {
                                "Đang lưu…"
                            } else {
                                "Lưu quyết định"
                            })
                            .disabled(saving)
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.submit_guideline_form(cx);
                            })),
                    ),
            )
    }

    fn render_guideline_row(&self, g: &Guideline, cx: &mut Context<Self>) -> impl IntoElement {
        let g_clone = g.clone();
        let id = g.id;
        let can_delete = g.draft.is_none() && !g.published;
        let kind_label = if g.kind == "procedure" {
            "Kỹ thuật"
        } else {
            "Điều trị"
        };

        h_flex()
            .w_full()
            .p_3()
            .gap_3()
            .rounded(px(8.))
            .border_1()
            .border_color(hex(RULE))
            .bg(hex(PAPER))
            .child(
                v_flex()
                    .flex_1()
                    .min_w_0()
                    .gap_0p5()
                    .child(
                        h_flex()
                            .gap_2()
                            .child(
                                div()
                                    .text_sm()
                                    .font_weight(FontWeight::SEMIBOLD)
                                    .text_color(hex(INK))
                                    .child(g.document_number.clone()),
                            )
                            .child(ui::badge(kind_label, BadgeVariant::Secondary))
                            .when(g.published, |el| {
                                el.child(
                                    div()
                                        .text_xs()
                                        .text_color(hex(SPARK))
                                        .child("● Đã phát hành"),
                                )
                            })
                            .when_some(g.draft.as_ref(), |el, d| {
                                let (text, color) = match d.status {
                                    RevisionStatus::Draft if d.has_review_note => {
                                        ("Cần sửa lại", DANGER)
                                    }
                                    RevisionStatus::Draft => ("Đang soạn nháp", GRAPHITE),
                                    RevisionStatus::InReview => ("Chờ duyệt trên Web", WARNING),
                                    RevisionStatus::Approved => ("Đã duyệt · Chờ xuất bản", SPARK),
                                    _ => ("Khác", GRAPHITE),
                                };
                                el.child(
                                    div()
                                        .text_xs()
                                        .font_weight(FontWeight::MEDIUM)
                                        .text_color(hex(color))
                                        .child(format!("· {text}")),
                                )
                            }),
                    )
                    .child(
                        div()
                            .text_xs()
                            .text_color(hex(INK))
                            .truncate()
                            .child(g.title.clone()),
                    )
                    .child(div().text_xs().text_color(hex(GRAPHITE)).child(format!(
                        "Ban hành {} · Hiệu lực {}",
                        g.issued_on, g.effective_on
                    ))),
            )
            .child(
                h_flex()
                    .flex_shrink_0()
                    .gap_1()
                    .when_some(g.draft.as_ref(), |el, d| {
                        let rev_id = d.revision_id;
                        let label = match d.status {
                            RevisionStatus::Draft => {
                                format!("Mở nháp ({}/{})", d.approved, d.blocks)
                            }
                            RevisionStatus::InReview => "Xem bản chờ duyệt".to_owned(),
                            _ => "Xem bản đã duyệt".to_owned(),
                        };
                        el.child(
                            ui::small_button(SharedString::from(format!("open-rev-{rev_id}")))
                                .outline()
                                .label(label)
                                .on_click(cx.listener(move |this, _, window, cx| {
                                    this.leave_document(window, cx, move |app, _, cx| {
                                        app.open_draft(rev_id, cx);
                                    });
                                })),
                        )
                    })
                    .when(
                        g.draft.is_none() && g.published_revision_id.is_none(),
                        |el| {
                            el.child(
                                ui::small_button(SharedString::from(format!("create-draft-{id}")))
                                    .primary()
                                    .icon(Icon::new(IconName::FileUp))
                                    .label("Tạo bản nháp chung")
                                    .disabled(self.sending || self.file_dialog_open)
                                    .on_click(cx.listener(move |this, _, window, cx| {
                                        this.leave_document(window, cx, move |app, window, cx| {
                                            app.create_shared_draft_with_pdf(id, window, cx);
                                        });
                                    })),
                            )
                        },
                    )
                    .when_some(
                        g.draft
                            .is_none()
                            .then_some(g.published_revision_id)
                            .flatten(),
                        |el, pub_rev_id| {
                            el.child(
                                ui::small_button(SharedString::from(format!(
                                    "fork-rev-{pub_rev_id}"
                                )))
                                .outline()
                                .icon(Icon::new(IconName::Copy))
                                .label("Tạo bản sửa đổi")
                                .disabled(self.sending)
                                .on_click(cx.listener(
                                    move |this, _, window, cx| {
                                        this.leave_document(window, cx, move |app, _, cx| {
                                            app.clone_and_open_revision(pub_rev_id, cx);
                                        });
                                    },
                                )),
                            )
                            .child(
                                ui::small_button(SharedString::from(format!(
                                    "upload-new-pdf-{id}"
                                )))
                                .ghost()
                                .icon(Icon::new(IconName::FileUp))
                                .label("Tải PDF mới")
                                .disabled(self.sending || self.file_dialog_open)
                                .on_click(cx.listener(
                                    move |this, _, window, cx| {
                                        this.leave_document(window, cx, move |app, window, cx| {
                                            app.create_shared_draft_with_pdf(id, window, cx);
                                        });
                                    },
                                )),
                            )
                        },
                    )
                    .child(
                        ui::small_button(SharedString::from(format!("edit-g-{id}")))
                            .ghost()
                            .icon(Icon::new(IconName::Pencil))
                            .label("Sửa")
                            .on_click(cx.listener(move |this, _, window, cx| {
                                this.open_edit_guideline_form(&g_clone, window, cx);
                            })),
                    )
                    .when(
                        can_delete && self.confirm_delete_guideline != Some(id),
                        |el| {
                            el.child(
                                ui::small_button(SharedString::from(format!("del-g-{id}")))
                                    .ghost()
                                    .icon(Icon::new(IconName::Trash))
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        this.confirm_delete_guideline = Some(id);
                                        cx.notify();
                                    })),
                            )
                        },
                    )
                    .when(
                        can_delete && self.confirm_delete_guideline == Some(id),
                        |el| {
                            el.child(
                                ui::small_button(SharedString::from(format!("confirm-del-g-{id}")))
                                    .danger()
                                    .label("Xác nhận xóa")
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        this.confirm_delete_guideline = None;
                                        this.delete_guideline(id, cx);
                                    })),
                            )
                            .child(
                                ui::small_button(SharedString::from(format!("cancel-del-g-{id}")))
                                    .ghost()
                                    .label("Hủy")
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.confirm_delete_guideline = None;
                                        cx.notify();
                                    })),
                            )
                        },
                    ),
            )
    }
}
