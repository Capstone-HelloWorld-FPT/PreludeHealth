use std::collections::{HashMap, HashSet};
use std::fs;
use std::ops::Range;
use std::path::PathBuf;
use std::sync::mpsc;
use std::time::Duration;

use gpui_kit::component::input::{InputState, TextareaState};
use gpui_kit::component::{h_flex, h_resizable, resizable_panel, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use crate::drafts::{BlockChange, BlockStatus, Guideline};
use crate::models::{
    EngineKind, EnvironmentInfo, ParseResult, QaIssue, RenderedPage, ReviewBlock,
    build_markdown_from_blocks,
};
use crate::qa::run_clinical_qa;
use crate::theme::{self, INK, PAPER, hex};
use crate::worker;

use account::Account;
use drafts::{LinkedDraft, PendingImport};
use library::GuidelineForm;

mod account;
mod chrome;
mod document;
mod drafts;
mod gate;
mod guard;
mod library;
mod outline;
mod pdf_pane;
mod sidebar;

const DEMO_MARKDOWN: &str = r#"# PHỤC HỒI CHỨC NĂNG BÀN CHÂN KHOÈO BẨM SINH

## I. ĐẠI CƯƠNG

Mở một PDF hướng dẫn của Bộ Y tế rồi bấm **Trích xuất**. Khung bố cục hiện trên trang PDF, còn tab **Markdown** chia nội dung thành từng khối: bấm một khối để thấy vị trí của nó trên PDF, rồi sửa, duyệt hoặc bỏ qua ngay tại chỗ.

## II. BẢNG MẪU

| Phim | Bình thường | Bàn chân khoèo |
| --- | --- | --- |
| 1. Góc sên-gót | 250 - 500 | 150 - 00 |
| 2. Góc chày-gót | 400 đến 150 | > 700 |

> Tab **Kiểm tra** cảnh báo các lỗi hay gặp khi trích xuất, như ký hiệu độ `°` bị đọc thành số `0` trong bảng trên.
"#;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum DocTab {
    Library,
    Markdown,
    Outline,
    Qa,
}

/// One child of the Markdown review scroller: a page divider or a block
/// (an index into `DocumentState::blocks`). Scroll handles address children by
/// position, so this list is the single source of that order.
#[derive(Debug, Clone, Copy)]
enum TraceRow {
    Page(u32),
    Block(usize),
}

/// All state tied to the currently open PDF and its extracted blocks.
/// Reset as one unit when opening another document.
struct DocumentState {
    pdf_path: Option<PathBuf>,
    file_name: Option<String>,
    current_page: u32,
    total_pages: u32,
    rendered_page: Option<RenderedPage>,
    rendering_page: bool,

    draft: Option<LinkedDraft>,
    pending_import: Option<PendingImport>,
    saving_blocks: HashSet<String>,
    /// The block being edited, when someone else saved it first.
    conflicted_block_id: Option<String>,

    blocks: Vec<ReviewBlock>,
    /// What extracted `blocks`; the engine chosen for the next run may differ.
    blocks_engine: EngineKind,
    markdown: String,
    selected_block_id: Option<String>,
    hovered_block_id: Option<String>,
    editing_block_id: Option<String>,

    qa_issues: Vec<QaIssue>,
    block_qa_issues: HashMap<String, Vec<QaIssue>>,
    trace_rows: Vec<TraceRow>,
    blocks_page_count: usize,
}

impl DocumentState {
    fn empty() -> Self {
        Self {
            pdf_path: None,
            file_name: None,
            current_page: 1,
            total_pages: 0,
            rendered_page: None,
            rendering_page: false,
            draft: None,
            pending_import: None,
            saving_blocks: HashSet::new(),
            conflicted_block_id: None,
            blocks: Vec::new(),
            blocks_engine: EngineKind::PaddleOcrVl18,
            markdown: String::new(),
            selected_block_id: None,
            hovered_block_id: None,
            editing_block_id: None,
            qa_issues: Vec::new(),
            block_qa_issues: HashMap::new(),
            trace_rows: Vec::new(),
            blocks_page_count: 0,
        }
    }

    fn demo() -> Self {
        let mut doc = Self::empty();
        doc.markdown = DEMO_MARKDOWN.to_owned();
        doc.qa_issues = run_clinical_qa(DEMO_MARKDOWN);
        doc
    }

    fn for_pdf(path: PathBuf) -> Self {
        let name = path
            .file_name()
            .and_then(|n| n.to_str())
            .unwrap_or("document.pdf")
            .to_owned();
        let mut doc = Self::empty();
        doc.pdf_path = Some(path);
        doc.file_name = Some(name);
        doc
    }
}

pub struct StudioApp {
    account: Account,
    env: Option<EnvironmentInfo>,
    library: Vec<Guideline>,
    doc: DocumentState,

    zoom: f32,
    show_overlay: bool,
    page_sync: bool,

    engine: EngineKind,
    use_layout_deform: bool,
    start_page: u32,
    end_page: u32,
    /// The two fields of the range popover, bound to `start_page` and `end_page`.
    start_input: Entity<InputState>,
    end_input: Entity<InputState>,

    parsing: bool,
    setting_up: bool,
    /// Sending a document, or opening a shared one.
    sending: bool,
    /// A file dialog is open: a second click must not open another one.
    file_dialog_open: bool,
    setup_step: Option<String>,
    status_message: Option<String>,
    error_message: Option<String>,

    sidebar_collapsed: bool,
    doc_tab: DocTab,
    guideline_form: GuidelineForm,
    library_filter: library::LibraryFilter,
    confirm_delete_guideline: Option<i64>,
    confirm_discard_draft: bool,
    trace_list: ListState,
    block_editor: Entity<TextareaState>,
    /// Where the shortcuts land when nothing else has the keyboard.
    focus: FocusHandle,
}

impl StudioApp {
    fn new(window: &mut Window, cx: &mut Context<Self>) -> Self {
        let block_editor = cx.new(|cx| TextareaState::new(window, cx));
        let start_input = cx.new(|cx| InputState::new(window, cx));
        let end_input = cx.new(|cx| InputState::new(window, cx));
        let guideline_form = GuidelineForm::new(window, cx);
        for input in [&start_input, &end_input] {
            cx.subscribe_in(input, window, Self::on_range_input)
                .detach();
        }
        cx.subscribe_in(&block_editor, window, Self::on_editor_input)
            .detach();
        let focus = cx.focus_handle();
        focus.focus(window, cx);

        let trace_list = ListState::new(0, ListAlignment::Top, px(300.));
        let this_scroll = cx.entity().downgrade();
        trace_list.set_scroll_handler(move |event, _, cx| {
            // Use `visible_range` from the event instead of querying `trace_list`,
            // which is mutably borrowed for the duration of this callback.
            let visible = event.visible_range.clone();
            let _ = this_scroll.update(cx, |app, cx| {
                app.sync_pdf_to_markdown(visible, cx);
            });
        });

        let mut app = Self {
            account: Account::Restoring,
            env: None,
            library: Vec::new(),
            doc: DocumentState::demo(),
            zoom: 1.0,
            show_overlay: true,
            page_sync: true,
            engine: EngineKind::PaddleOcrVl18,
            use_layout_deform: false,
            start_page: 1,
            end_page: 10,
            start_input,
            end_input,
            parsing: false,
            setting_up: false,
            sending: false,
            file_dialog_open: false,
            setup_step: None,
            status_message: Some("Đang kiểm tra môi trường PaddleOCR-VL 1.8…".to_owned()),
            error_message: None,
            sidebar_collapsed: false,
            doc_tab: DocTab::Library,
            guideline_form,
            library_filter: library::LibraryFilter::All,
            confirm_delete_guideline: None,
            confirm_discard_draft: false,
            trace_list,
            block_editor,
            focus,
        };

        cx.spawn(async move |this, cx| {
            let info = cx
                .background_executor()
                .spawn(async move { worker::check_environment(None) })
                .await;
            let needs_setup = info.paddle_version.is_none() || !info.models_ready;
            let _ = this.update(cx, |app, cx| {
                let device = if info.llama_ready {
                    "Vulkan"
                } else {
                    "Chưa sẵn sàng"
                };
                app.env = Some(info);
                if needs_setup {
                    app.start_auto_setup(cx);
                } else if app.doc.pdf_path.is_none() {
                    app.status_message = Some(format!(
                        "PaddleOCR-VL 1.8 ({device}) đã sẵn sàng. Mở file PDF để bắt đầu."
                    ));
                }
                cx.notify();
            });
        })
        .detach();

        // Gentle background auto-sync every 15s while a shared draft is open.
        cx.spawn(async move |this, cx| {
            loop {
                cx.background_executor()
                    .timer(Duration::from_secs(15))
                    .await;
                let keep_going = this.update(cx, |app, cx| {
                    if app.doc.draft.is_some()
                        && !app.sending
                        && !app.parsing
                        && app.doc.editing_block_id.is_none()
                    {
                        app.sync_shared_draft(true, cx);
                    }
                });
                if keep_going.is_err() {
                    break;
                }
            }
        })
        .detach();

        app.restore_account(cx);
        app
    }

    fn busy(&self) -> bool {
        self.parsing || self.setting_up || self.sending
    }

    fn start_auto_setup(&mut self, cx: &mut Context<Self>) {
        if self.setting_up {
            return;
        }
        self.setting_up = true;
        self.error_message = None;
        self.setup_step = Some("Đang tải Python 3.12 & cài PaddleOCR-VL 1.8…".to_owned());
        self.status_message = Some("Tự động khởi tạo PaddleOCR-VL 1.8 lần đầu…".to_owned());
        cx.notify();

        cx.spawn(async move |this, cx| {
            let py_res = cx
                .background_executor()
                .spawn(async move { worker::ensure_paddle_installed(None) })
                .await;

            let python = match py_res {
                Ok(p) => p,
                Err(err) => {
                    let _ = this.update(cx, |app, cx| {
                        app.setting_up = false;
                        app.setup_step = None;
                        app.error_message = Some(err);
                        app.status_message = Some("Khởi tạo PaddleOCR-VL thất bại.".to_owned());
                        cx.notify();
                    });
                    return;
                }
            };

            let _ = this.update(cx, |app, cx| {
                app.setup_step =
                    Some("Đang tải model PaddleOCR-VL 1.8 (PP-DocLayoutV4 + VLM)…".to_owned());
                cx.notify();
            });

            let models_res = cx
                .background_executor()
                .spawn(async move { worker::ensure_models_ready(&python) })
                .await;

            let info = cx
                .background_executor()
                .spawn(async move { worker::check_environment(None) })
                .await;

            let _ = this.update(cx, |app, cx| {
                app.setting_up = false;
                app.setup_step = None;
                app.env = Some(info);
                if app.doc.pdf_path.is_some() && app.doc.rendered_page.is_none() {
                    app.request_render_page(app.doc.current_page, cx);
                }
                match models_res {
                    Ok(()) => {
                        app.error_message = None;
                        app.status_message = Some(if app.doc.pdf_path.is_some() {
                            "PaddleOCR-VL 1.8 đã sẵn sàng. Bấm Trích xuất để chia khối.".to_owned()
                        } else {
                            "PaddleOCR-VL 1.8 đã sẵn sàng. Mở file PDF để bắt đầu.".to_owned()
                        });
                    }
                    Err(err) => {
                        app.error_message = Some(err);
                        app.status_message =
                            Some("Tải model PaddleOCR-VL chưa hoàn tất.".to_owned());
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn open_pdf(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        if self.sending || self.file_dialog_open {
            return;
        }
        self.leave_document(window, cx, Self::pick_pdf);
    }

    fn pick_pdf(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        self.file_dialog_open = true;
        // A blocking dialog keeps pumping messages while GPUI's App is borrowed,
        // so any background task that finishes meanwhile would panic.
        let dialog = rfd::AsyncFileDialog::new()
            .set_parent(&*window)
            .add_filter("PDF Guidelines", &["pdf"])
            .pick_file();
        cx.spawn(async move |this, cx| {
            let picked = dialog.await;
            let _ = this.update(cx, |app, cx| {
                app.file_dialog_open = false;
                if let Some(file) = picked
                    && !app.sending
                {
                    app.load_pdf(file.path().to_path_buf(), cx);
                }
            });
        })
        .detach();
    }

    fn load_pdf(&mut self, path: PathBuf, cx: &mut Context<Self>) {
        self.doc = DocumentState::for_pdf(path);
        self.trace_list.reset(0);
        self.error_message = None;
        self.status_message = Some("Đã mở PDF. Bấm Trích xuất để chia khối.".to_owned());
        cx.notify();

        self.request_render_page(1, cx);
    }

    fn request_render_page(&mut self, page: u32, cx: &mut Context<Self>) {
        let Some(path) = self.doc.pdf_path.clone() else {
            return;
        };
        let page = page.max(1);
        self.doc.current_page = page;
        self.doc.rendering_page = true;
        cx.notify();

        cx.spawn(async move |this, cx| {
            let path_bg = path.clone();
            let res = cx
                .background_executor()
                .spawn(async move { worker::render_pdf_page(&path_bg, page, 150, None) })
                .await;

            let _ = this.update(cx, |app, cx| {
                // Scrolling the Markdown can request several pages in a row;
                // only the latest request may land.
                if app.doc.current_page != page {
                    return;
                }
                app.doc.rendering_page = false;
                match res {
                    Ok(rendered) => {
                        app.doc.total_pages = rendered.page_count;
                        app.doc.current_page = rendered.page;
                        if app.end_page > rendered.page_count && rendered.page_count > 0 {
                            app.end_page = rendered.page_count;
                        }
                        let next_page =
                            (rendered.page < rendered.page_count).then_some(rendered.page + 1);
                        let prev_page = (rendered.page > 1).then_some(rendered.page - 1);
                        app.doc.rendered_page = Some(rendered);
                        app.error_message = None;

                        if let Some(next) = next_page {
                            let p = path.clone();
                            cx.background_executor()
                                .spawn(
                                    async move { worker::prefetch_pdf_page(&p, next, 150, None) },
                                )
                                .detach();
                        }
                        if let Some(prev) = prev_page {
                            let p = path.clone();
                            cx.background_executor()
                                .spawn(
                                    async move { worker::prefetch_pdf_page(&p, prev, 150, None) },
                                )
                                .detach();
                        }
                    }
                    Err(err) => {
                        app.error_message = Some(err);
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    /// Page navigation from the PDF side: with page sync on, the Markdown
    /// follows to the first block of that page.
    fn go_to_page(&mut self, page: u32, cx: &mut Context<Self>) {
        if self.doc.total_pages > 0 && page > self.doc.total_pages {
            return;
        }
        self.request_render_page(page, cx);
        if self.page_sync
            && let Some(row) = self.trace_row_of_page(page)
        {
            self.trace_list.scroll_to(ListOffset {
                item_ix: row,
                offset_in_item: px(0.),
            });
        }
    }

    fn cancel_parse(&mut self, cx: &mut Context<Self>) {
        if !self.parsing {
            return;
        }
        worker::cancel_ocr();
        self.status_message = Some("Đang hủy trích xuất…".to_owned());
        cx.notify();
    }

    fn run_parse(&mut self, cx: &mut Context<Self>) {
        let Some(path) = self.doc.pdf_path.clone() else {
            return;
        };
        if self.parsing || self.sending {
            return;
        }

        let engine = self.engine;
        let paddle_missing = self
            .env
            .as_ref()
            .is_some_and(|env| env.paddle_version.is_none());
        if engine.uses_paddle() && paddle_missing {
            self.error_message = Some(
                "PaddleOCR-VL chưa được cài. Mở menu ở cuối thanh bên → Khởi tạo lại PaddleOCR-VL."
                    .to_owned(),
            );
            cx.notify();
            return;
        }
        let use_layout_deform = self.use_layout_deform;
        let (start, end) = self.page_range();

        self.parsing = true;
        self.error_message = None;
        self.doc.editing_block_id = None;
        self.status_message = Some(format!(
            "Đang trích xuất bằng {} (trang {start}–{end})…",
            engine.label()
        ));
        cx.notify();

        enum ParseEvent {
            Progress { page: u32, current: u32, total: u32 },
            Done(Result<ParseResult, String>),
        }

        let (tx, rx) = mpsc::channel::<ParseEvent>();
        cx.background_executor()
            .spawn(async move {
                let res = if engine.uses_paddle() {
                    worker::parse_with_paddle(
                        &path,
                        Some(start),
                        Some(end),
                        use_layout_deform,
                        200,
                        None,
                        |page, current, total| {
                            let _ = tx.send(ParseEvent::Progress {
                                page,
                                current,
                                total,
                            });
                        },
                    )
                } else {
                    worker::parse_with_rust(&path)
                };
                let _ = tx.send(ParseEvent::Done(res));
            })
            .detach();

        cx.spawn(async move |this, cx| {
            let mut final_res: Option<Result<ParseResult, String>> = None;
            loop {
                while let Ok(event) = rx.try_recv() {
                    match event {
                        ParseEvent::Progress {
                            page,
                            current,
                            total,
                        } => {
                            let _ = this.update(cx, |app, cx| {
                                app.status_message = Some(format!(
                                    "Đang trích xuất trang {page} ({current}/{total})…"
                                ));
                                cx.notify();
                            });
                        }
                        ParseEvent::Done(res) => {
                            final_res = Some(res);
                        }
                    }
                }
                if let Some(res) = final_res.take() {
                    let _ = this.update(cx, |app, cx| {
                        app.parsing = false;
                        match res {
                            Ok(result) => {
                                // Pages already in a shared draft carry other people's work: keep them, and
                                // take only the pages it doesn't have yet.
                                let mut blocks: Vec<ReviewBlock> = result
                                    .blocks
                                    .iter()
                                    .filter(|b| !app.page_is_shared(b.page))
                                    .cloned()
                                    .collect();
                                blocks.extend(
                                    app.doc
                                        .blocks
                                        .iter()
                                        .filter(|b| b.lock_version.is_some())
                                        .cloned(),
                                );
                                blocks.sort_by_key(|b| (b.page, b.index));
                                let md = if blocks.is_empty() {
                                    result.markdown.clone()
                                } else {
                                    build_markdown_from_blocks(&blocks)
                                };
                                app.doc.total_pages = result.page_count.max(app.doc.total_pages);
                                app.doc.selected_block_id =
                                    result.blocks.first().map(|b| b.id.clone());
                                let first_page = result.blocks.first().map(|b| b.page);
                                app.status_message = Some(format!(
                                    "Đã trích xuất {} khối trong {:.0} giây.",
                                    result.blocks.len(),
                                    result.elapsed_ms as f64 / 1000.0
                                ));
                                app.doc.blocks = blocks;
                                app.doc.blocks_engine = engine;
                                app.doc.markdown = md;
                                app.doc_tab = DocTab::Markdown;
                                app.rebuild_derived_state(true);
                                if let Some(p) = first_page
                                    && p != app.doc.current_page
                                {
                                    app.request_render_page(p, cx);
                                }
                                // If already working inside a shared draft, upload newly extracted pages right away.
                                if app.doc.draft.is_some() && app.unsent_blocks() > 0 {
                                    app.send_unsent_blocks(cx);
                                }
                            }
                            Err(err) => {
                                app.error_message = Some(err);
                                app.status_message = Some("Trích xuất thất bại.".to_owned());
                            }
                        }
                        cx.notify();
                    });
                    break;
                }
                cx.background_executor()
                    .timer(Duration::from_millis(80))
                    .await;
            }
        })
        .detach();
    }

    fn reparse_current_page_deform(&mut self, cx: &mut Context<Self>) {
        let Some(path) = self.doc.pdf_path.clone() else {
            return;
        };
        if self.parsing || self.sending {
            return;
        }
        let target_page = self.doc.current_page;
        if self.page_is_shared(target_page) {
            self.error_message = Some(format!(
                "Trang {target_page} đã nằm trong bản nháp chung nên không trích xuất lại được. Hãy sửa trực tiếp từng khối."
            ));
            cx.notify();
            return;
        }

        self.parsing = true;
        self.error_message = None;
        self.doc.editing_block_id = None;
        self.status_message = Some(format!("Đang trích xuất lại trang {target_page}…"));
        cx.notify();

        cx.spawn(async move |this, cx| {
            let res = cx
                .background_executor()
                .spawn(async move {
                    worker::parse_with_paddle(
                        &path,
                        Some(target_page),
                        Some(target_page),
                        true,
                        250,
                        None,
                        |_, _, _| {},
                    )
                })
                .await;

            let _ = this.update(cx, |app, cx| {
                app.parsing = false;
                match res {
                    Ok(result) => {
                        app.doc.blocks.retain(|b| b.page != target_page);
                        app.doc.blocks.extend(result.blocks.iter().cloned());
                        app.doc.blocks.sort_by_key(|b| (b.page, b.index));
                        app.doc.markdown = build_markdown_from_blocks(&app.doc.blocks);
                        app.doc.selected_block_id = result.blocks.first().map(|b| b.id.clone());
                        app.rebuild_derived_state(false);
                        app.status_message = Some(format!(
                            "Đã trích xuất lại trang {target_page}: {} khối trong {:.0} giây.",
                            result.blocks.len(),
                            result.elapsed_ms as f64 / 1000.0
                        ));
                    }
                    Err(err) => {
                        app.error_message = Some(err);
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn save_markdown(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        if self.file_dialog_open {
            return;
        }
        self.file_dialog_open = true;
        let default_name = self
            .doc
            .file_name
            .as_deref()
            .map(|n| n.trim_end_matches(".pdf").to_owned() + ".md")
            .unwrap_or_else(|| "guideline.md".to_owned());

        // Save what was on screen when the button was pressed, even if an
        // extraction finishes while the dialog is open. Async as in `open_pdf`.
        let markdown = self.doc.markdown.clone();
        let dialog = rfd::AsyncFileDialog::new()
            .set_parent(&*window)
            .set_file_name(default_name)
            .add_filter("Markdown", &["md"])
            .save_file();
        cx.spawn(async move |this, cx| {
            let picked = dialog.await;
            let _ = this.update(cx, |app, cx| {
                app.file_dialog_open = false;
                let Some(file) = picked else {
                    return;
                };
                match fs::write(file.path(), &markdown) {
                    Ok(()) => {
                        app.status_message = Some(format!("Đã lưu: {}", file.path().display()));
                        app.error_message = None;
                    }
                    Err(err) => {
                        app.error_message = Some(format!("Không lưu được file: {err}"));
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    /// Number of distinct pages that have blocks.
    fn page_count(&self) -> usize {
        self.doc.blocks_page_count
    }

    fn rebuild_derived_state(&mut self, reset_list: bool) {
        self.doc.qa_issues = run_clinical_qa(&self.doc.markdown);
        self.doc.block_qa_issues.clear();
        for block in &self.doc.blocks {
            if !block.excluded {
                let issues = run_clinical_qa(&block.markdown);
                if !issues.is_empty() {
                    self.doc.block_qa_issues.insert(block.id.clone(), issues);
                }
            }
        }

        self.doc.trace_rows.clear();
        self.doc.trace_rows.reserve(self.doc.blocks.len() + 16);
        let mut last_page = None;
        let mut page_count = 0usize;
        for (ix, block) in self.doc.blocks.iter().enumerate() {
            if last_page != Some(block.page) {
                self.doc.trace_rows.push(TraceRow::Page(block.page));
                last_page = Some(block.page);
                page_count += 1;
            }
            self.doc.trace_rows.push(TraceRow::Block(ix));
        }
        self.doc.blocks_page_count = page_count;

        if reset_list || self.trace_list.item_count() != self.doc.trace_rows.len() {
            self.trace_list.reset(self.doc.trace_rows.len());
        } else {
            self.trace_list.remeasure();
        }
    }

    fn trace_row_of_page(&self, page: u32) -> Option<usize> {
        self.doc
            .trace_rows
            .iter()
            .position(|row| matches!(row, TraceRow::Page(p) if *p == page))
    }

    fn trace_row_of_block(&self, block_id: &str) -> Option<usize> {
        self.doc.trace_rows.iter().position(
            |row| matches!(row, TraceRow::Block(ix) if self.doc.blocks[*ix].id == block_id),
        )
    }

    /// Selects a block and shows its page. `reveal` also scrolls the
    /// Markdown list to it: wanted when the click came from the PDF, not when
    /// it came from the block itself.
    fn select_block(&mut self, block_id: String, reveal: bool, cx: &mut Context<Self>) {
        let target_page = self
            .doc
            .blocks
            .iter()
            .find(|b| b.id == block_id)
            .map(|b| b.page);
        if reveal && let Some(row) = self.trace_row_of_block(&block_id) {
            self.trace_list.scroll_to_reveal_item(row);
        }
        self.doc.selected_block_id = Some(block_id);
        if let Some(p) = target_page
            && p != self.doc.current_page
        {
            self.request_render_page(p, cx);
        }
        cx.notify();
    }

    fn set_hovered_block(&mut self, block_id: &str, hovered: bool, cx: &mut Context<Self>) {
        if hovered {
            if self.doc.hovered_block_id.as_deref() == Some(block_id) {
                return;
            }
            self.doc.hovered_block_id = Some(block_id.to_owned());
        } else if self.doc.hovered_block_id.as_deref() == Some(block_id) {
            self.doc.hovered_block_id = None;
        } else {
            return;
        }
        cx.notify();
    }

    /// With page sync on, the PDF follows the page being read in the Markdown:
    /// the row roughly a third of the way into the visible range.
    fn sync_pdf_to_markdown(&mut self, visible: Range<usize>, cx: &mut Context<Self>) {
        if !self.page_sync
            || self.doc.pdf_path.is_none()
            || self.doc.trace_rows.is_empty()
            || visible.is_empty()
        {
            return;
        }
        let ix = (visible.start + visible.len() / 3).min(self.doc.trace_rows.len() - 1);
        let page = match self.doc.trace_rows.get(ix) {
            Some(TraceRow::Page(p)) => *p,
            Some(TraceRow::Block(b)) => self.doc.blocks[*b].page,
            None => return,
        };
        if page != self.doc.current_page {
            self.request_render_page(page, cx);
        }
    }

    fn start_editing_block(
        &mut self,
        block_id: String,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        if let Some(block) = self.doc.blocks.iter().find(|b| b.id == block_id) {
            let content = block.markdown.clone();
            self.block_editor.update(cx, |ed, cx| {
                ed.set_value(content, window, cx);
            });
            self.doc.editing_block_id = Some(block_id.clone());
            self.doc.conflicted_block_id = None;
            self.doc.selected_block_id = Some(block_id);
            cx.notify();
        }
    }

    fn cancel_editing_block(&mut self, cx: &mut Context<Self>) {
        self.doc.editing_block_id = None;
        self.doc.conflicted_block_id = None;
        cx.notify();
    }

    fn commit_editing_block(&mut self, cx: &mut Context<Self>) {
        let Some(editing_id) = self.doc.editing_block_id.clone() else {
            return;
        };
        let change = BlockChange {
            markdown: Some(self.block_editor.read(cx).value().to_string()),
            status: None,
            stitch_mode: None,
        };
        self.change_block(&editing_id, change, cx);
    }

    fn toggle_block_reviewed(&mut self, block_id: &str, cx: &mut Context<Self>) {
        let Some(block) = self.doc.blocks.iter().find(|b| b.id == block_id) else {
            return;
        };
        let status = if block.reviewed {
            BlockStatus::Pending
        } else {
            BlockStatus::Approved
        };
        self.set_block_status(block_id, status, cx);
    }

    fn toggle_block_excluded(&mut self, block_id: &str, cx: &mut Context<Self>) {
        let Some(block) = self.doc.blocks.iter().find(|b| b.id == block_id) else {
            return;
        };
        let status = if block.excluded {
            BlockStatus::Pending
        } else {
            BlockStatus::Excluded
        };
        self.set_block_status(block_id, status, cx);
    }

    fn approve_current_page(&mut self, cx: &mut Context<Self>) {
        let ids: Vec<String> = self
            .doc
            .blocks
            .iter()
            .filter(|b| {
                b.page == self.doc.current_page
                    && !b.excluded
                    && !b.reviewed
                    && !b.markdown.trim().is_empty()
            })
            .map(|b| b.id.clone())
            .collect();
        for id in ids {
            self.set_block_status(&id, BlockStatus::Approved, cx);
        }
    }

    fn set_block_status(&mut self, block_id: &str, status: BlockStatus, cx: &mut Context<Self>) {
        let change = BlockChange {
            markdown: None,
            status: Some(status),
            stitch_mode: None,
        };
        self.change_block(block_id, change, cx);
    }

    fn page_is_shared(&self, page: u32) -> bool {
        self.doc
            .blocks
            .iter()
            .any(|b| b.page == page && b.lock_version.is_some())
    }

    fn sync_markdown_from_blocks(&mut self, cx: &mut Context<Self>) {
        self.doc.markdown = build_markdown_from_blocks(&self.doc.blocks);
        self.rebuild_derived_state(false);
        cx.notify();
    }
}

impl Render for StudioApp {
    fn render(&mut self, _window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        if !matches!(self.account, Account::SignedIn(_)) {
            return self.render_gate(cx).into_any_element();
        }

        h_flex()
            .key_context("Studio")
            .track_focus(&self.focus)
            .on_action(cx.listener(|this, _: &guard::OpenPdf, window, cx| {
                this.open_pdf(window, cx);
            }))
            .on_action(cx.listener(|this, _: &guard::SaveMarkdown, window, cx| {
                this.save_markdown(window, cx);
            }))
            .on_action(cx.listener(|this, _: &guard::PreviousPage, _, cx| {
                if this.doc.pdf_path.is_some() && this.doc.current_page > 1 {
                    this.go_to_page(this.doc.current_page - 1, cx);
                }
            }))
            .on_action(cx.listener(|this, _: &guard::NextPage, _, cx| {
                if this.doc.pdf_path.is_some() {
                    this.go_to_page(this.doc.current_page + 1, cx);
                }
            }))
            .on_action(cx.listener(|this, _: &guard::CancelEdit, window, cx| {
                this.request_cancel_edit(window, cx);
            }))
            .size_full()
            .items_start()
            .bg(hex(PAPER))
            .text_color(hex(INK))
            .font_family("Inter")
            .text_size(px(14.))
            .child(self.render_sidebar(cx))
            .child(
                v_flex()
                    .flex_1()
                    .min_w_0()
                    .h_full()
                    .when_some(self.error_message.clone(), |el, err| {
                        el.child(self.render_error_banner(err, cx))
                    })
                    .child(if self.doc_tab == DocTab::Library {
                        div()
                            .flex_1()
                            .min_h_0()
                            .w_full()
                            .child(self.render_library_tab(cx))
                            .into_any_element()
                    } else {
                        div()
                            .flex_1()
                            .min_h_0()
                            .child(
                                h_resizable("workspace")
                                    .child(
                                        resizable_panel()
                                            .size(px(620.))
                                            .size_range(px(360.)..px(1400.))
                                            .child(self.render_pdf_pane(cx)),
                                    )
                                    .child(
                                        resizable_panel()
                                            .size_range(px(380.)..px(1600.))
                                            .child(self.render_document(cx)),
                                    ),
                            )
                            .into_any_element()
                    }),
            )
            .into_any_element()
    }
}

impl Drop for StudioApp {
    fn drop(&mut self) {
        worker::shutdown_workers();
    }
}

pub fn run() {
    gpui_kit::application()
        .with_assets(theme::AppAssets)
        .run(|cx| {
            gpui_kit::init(cx);
            theme::install(cx);
            guard::bind_keys(cx);
            let options = WindowOptions {
                window_bounds: Some(WindowBounds::Windowed(Bounds::centered(
                    None,
                    size(px(1480.), px(920.)),
                    cx,
                ))),
                titlebar: Some(TitlebarOptions {
                    title: Some("Prelude Studio".into()),
                    ..TitlebarOptions::default()
                }),
                ..WindowOptions::default()
            };
            // `prelude-desktop guideline.pdf` opens that file, as "Open with" does.
            let initial_pdf = std::env::args_os()
                .nth(1)
                .map(PathBuf::from)
                .filter(|p| p.is_file());
            let window = gpui_kit::open_window(options, cx, |window, cx| {
                cx.new(|cx| {
                    let mut app = StudioApp::new(window, cx);
                    let this = cx.entity().downgrade();
                    window.on_window_should_close(cx, move |window, cx| {
                        this.update(cx, |app, cx| app.may_close(window, cx))
                            .unwrap_or(true)
                    });
                    if let Some(path) = initial_pdf {
                        app.doc_tab = DocTab::Markdown;
                        app.load_pdf(path, cx);
                    }
                    app
                })
            });
            cx.spawn(async move |_| {
                window.await.expect("failed to open Prelude Studio window");
            })
            .detach();
        });
    worker::shutdown_workers();
}
