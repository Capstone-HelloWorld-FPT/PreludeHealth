use std::fs;
use std::path::PathBuf;

use gpui_kit::component::input::TextareaState;
use gpui_kit::component::{h_flex, h_resizable, resizable_panel, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use crate::models::{
    EngineKind, EnvironmentInfo, OcrMode, ParseResult, RenderedPage, ReviewBlock,
    build_markdown_from_blocks,
};
use crate::theme::{self, INK, PAPER, hex};
use crate::worker;

use account::Account;

mod account;
mod chrome;
mod document;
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
    Markdown,
    Blocks,
    Source,
    Qa,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum ReviewScope {
    CurrentPage,
    AllPages,
}

/// One child of the Markdown review scroller: a page divider or a block
/// (an index into `StudioApp::blocks`). Scroll handles address children by
/// position, so this list is the single source of that order.
#[derive(Debug, Clone, Copy)]
enum TraceRow {
    Page(u32),
    Block(usize),
}

pub struct StudioApp {
    account: Account,
    env: Option<EnvironmentInfo>,
    pdf_path: Option<PathBuf>,
    file_name: Option<String>,
    current_page: u32,
    total_pages: u32,
    zoom: f32,
    show_overlay: bool,
    page_sync: bool,
    rendered_page: Option<RenderedPage>,
    rendering_page: bool,

    engine: EngineKind,
    ocr_mode: OcrMode,
    start_page: u32,
    end_page: u32,

    parsing: bool,
    setting_up: bool,
    setup_step: Option<String>,
    status_message: Option<String>,
    error_message: Option<String>,

    parse_result: Option<ParseResult>,
    blocks: Vec<ReviewBlock>,
    markdown: String,
    selected_block_id: Option<String>,
    hovered_block_id: Option<String>,
    editing_block_id: Option<String>,

    sidebar_collapsed: bool,
    doc_tab: DocTab,
    review_scope: ReviewScope,
    trace_scroll: ScrollHandle,
    blocks_scroll: ScrollHandle,

    block_editor: Entity<TextareaState>,
    full_editor: Entity<TextareaState>,
}

impl StudioApp {
    fn new(window: &mut Window, cx: &mut Context<Self>) -> Self {
        let block_editor = cx.new(|cx| TextareaState::new(window, cx));
        let full_editor = cx.new(|cx| {
            let mut state = TextareaState::new(window, cx);
            state.set_value(DEMO_MARKDOWN, window, cx);
            state
        });

        let mut app = Self {
            account: Account::Restoring,
            env: None,
            pdf_path: None,
            file_name: None,
            current_page: 1,
            total_pages: 0,
            zoom: 1.0,
            show_overlay: true,
            page_sync: true,
            rendered_page: None,
            rendering_page: false,
            engine: EngineKind::MinerUStandard,
            ocr_mode: OcrMode::Auto,
            start_page: 1,
            end_page: 10,
            parsing: false,
            setting_up: false,
            setup_step: None,
            status_message: Some("Đang kiểm tra môi trường MinerU…".to_owned()),
            error_message: None,
            parse_result: None,
            blocks: Vec::new(),
            markdown: DEMO_MARKDOWN.to_owned(),
            selected_block_id: None,
            hovered_block_id: None,
            editing_block_id: None,
            sidebar_collapsed: false,
            doc_tab: DocTab::Markdown,
            review_scope: ReviewScope::CurrentPage,
            trace_scroll: ScrollHandle::new(),
            blocks_scroll: ScrollHandle::new(),
            block_editor,
            full_editor,
        };

        cx.spawn(async move |this, cx| {
            let info = cx
                .background_executor()
                .spawn(async move { worker::check_environment(None) })
                .await;
            let needs_setup = info.mineru_version.is_none() || !info.models_ready;
            let python_missing = info.python_missing;
            let _ = this.update(cx, |app, cx| {
                app.env = Some(info);
                if python_missing {
                    // Nothing to install MinerU with: say so, and keep the app
                    // usable with the extractor that needs no Python.
                    app.engine = EngineKind::RustPdfInspector;
                    app.error_message = Some(worker::missing_python_message());
                    app.status_message =
                        Some("Đang dùng pdf-inspector (không cần Python).".to_owned());
                } else if needs_setup {
                    app.start_auto_setup(cx);
                } else if app.pdf_path.is_none() {
                    app.status_message =
                        Some("MinerU GPU đã sẵn sàng. Mở file PDF để bắt đầu.".to_owned());
                }
                cx.notify();
            });
        })
        .detach();

        app.restore_account(cx);
        app
    }

    fn busy(&self) -> bool {
        self.parsing || self.setting_up
    }

    fn start_auto_setup(&mut self, cx: &mut Context<Self>) {
        if self.setting_up {
            return;
        }
        self.setting_up = true;
        self.error_message = None;
        self.setup_step = Some("Đang tạo .venv & cài MinerU 4.3…".to_owned());
        self.status_message = Some("Tự động khởi tạo MinerU lần đầu…".to_owned());
        cx.notify();

        cx.spawn(async move |this, cx| {
            let py_res = cx
                .background_executor()
                .spawn(async move { worker::ensure_mineru_installed(None) })
                .await;

            let python = match py_res {
                Ok(p) => p,
                Err(err) => {
                    let _ = this.update(cx, |app, cx| {
                        app.setting_up = false;
                        app.setup_step = None;
                        app.error_message = Some(err);
                        app.status_message = Some("Khởi tạo MinerU thất bại.".to_owned());
                        cx.notify();
                    });
                    return;
                }
            };

            let _ = this.update(cx, |app, cx| {
                app.setup_step = Some("Đang tải model GPU (Standard / Advanced VLM)…".to_owned());
                cx.notify();
            });

            let models_res = cx
                .background_executor()
                .spawn(async move { worker::ensure_standard_models(&python) })
                .await;

            let info = cx
                .background_executor()
                .spawn(async move { worker::check_environment(None) })
                .await;

            let _ = this.update(cx, |app, cx| {
                app.setting_up = false;
                app.setup_step = None;
                app.env = Some(info);
                // Pages are drawn with MinerU's Python, so a PDF opened during
                // setup could not be shown until now.
                if app.pdf_path.is_some() && app.rendered_page.is_none() {
                    app.request_render_page(app.current_page, cx);
                }
                match models_res {
                    Ok(()) => {
                        app.error_message = None;
                        app.status_message = Some(if app.pdf_path.is_some() {
                            "MinerU đã sẵn sàng. Bấm Trích xuất để chia khối.".to_owned()
                        } else {
                            "MinerU đã sẵn sàng. Mở file PDF để bắt đầu.".to_owned()
                        });
                    }
                    Err(err) => {
                        app.error_message = Some(err);
                        app.status_message = Some("Tải model GPU chưa hoàn tất.".to_owned());
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn open_pdf(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let picked = rfd::FileDialog::new()
            .add_filter("PDF Guidelines", &["pdf"])
            .pick_file();
        if let Some(path) = picked {
            self.load_pdf(path, window, cx);
        }
    }

    fn load_pdf(&mut self, path: PathBuf, _window: &mut Window, cx: &mut Context<Self>) {
        let name = path
            .file_name()
            .and_then(|n| n.to_str())
            .unwrap_or("document.pdf")
            .to_owned();

        self.pdf_path = Some(path);
        self.file_name = Some(name);
        self.current_page = 1;
        self.total_pages = 0;
        self.rendered_page = None;
        self.parse_result = None;
        self.blocks.clear();
        self.selected_block_id = None;
        self.hovered_block_id = None;
        self.editing_block_id = None;
        self.error_message = None;
        self.status_message = Some("Đã mở PDF. Bấm Trích xuất để chia khối.".to_owned());
        cx.notify();

        self.request_render_page(1, cx);
    }

    fn request_render_page(&mut self, page: u32, cx: &mut Context<Self>) {
        let Some(path) = self.pdf_path.clone() else {
            return;
        };
        let page = page.max(1);
        self.current_page = page;
        self.rendering_page = true;
        cx.notify();

        cx.spawn(async move |this, cx| {
            let res = cx
                .background_executor()
                .spawn(async move { worker::render_pdf_page(&path, page, 150, None) })
                .await;

            let _ = this.update(cx, |app, cx| {
                // Scrolling the Markdown can request several pages in a row;
                // only the latest request may land.
                if app.current_page != page {
                    return;
                }
                app.rendering_page = false;
                match res {
                    Ok(rendered) => {
                        app.total_pages = rendered.page_count;
                        app.current_page = rendered.page;
                        if app.end_page > rendered.page_count && rendered.page_count > 0 {
                            app.end_page = rendered.page_count;
                        }
                        app.rendered_page = Some(rendered);
                        app.error_message = None;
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
    fn go_to_page(&mut self, page: u32, _window: &mut Window, cx: &mut Context<Self>) {
        if self.total_pages > 0 && page > self.total_pages {
            return;
        }
        self.request_render_page(page, cx);
        if self.page_sync
            && let Some(row) = self.trace_row_of_page(page)
        {
            self.trace_scroll.scroll_to_top_of_item(row);
        }
    }

    fn run_parse(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let Some(path) = self.pdf_path.clone() else {
            return;
        };
        if self.parsing {
            return;
        }

        let engine = self.engine;
        let mineru_missing = self
            .env
            .as_ref()
            .is_some_and(|env| env.mineru_version.is_none());
        if engine.mineru_tier().is_some() && mineru_missing {
            let python_missing = self.env.as_ref().is_some_and(|env| env.python_missing);
            self.error_message = Some(if python_missing {
                worker::missing_python_message()
            } else {
                "MinerU chưa được cài. Mở menu ở cuối thanh bên → Khởi tạo lại MinerU.".to_owned()
            });
            cx.notify();
            return;
        }
        let ocr_mode = self.ocr_mode;
        let start = self.start_page;
        let end = self.end_page.max(start);

        self.parsing = true;
        self.error_message = None;
        self.editing_block_id = None;
        self.status_message = Some(format!(
            "Đang trích xuất bằng {} (trang {start}–{end})…",
            engine.label()
        ));
        cx.notify();

        cx.spawn_in(window, async move |this, cx| {
            let res = cx
                .background_executor()
                .spawn(async move {
                    if let Some(tier) = engine.mineru_tier() {
                        worker::parse_with_mineru(
                            &path,
                            tier,
                            ocr_mode.as_str(),
                            Some(start),
                            Some(end),
                            None,
                        )
                    } else {
                        worker::parse_with_rust(&path)
                    }
                })
                .await;

            let _ = this.update_in(cx, |app, window, cx| {
                app.parsing = false;
                match res {
                    Ok(result) => {
                        let md = if result.blocks.is_empty() {
                            result.markdown.clone()
                        } else {
                            build_markdown_from_blocks(&result.blocks)
                        };
                        app.total_pages = result.page_count.max(app.total_pages);
                        app.selected_block_id = result.blocks.first().map(|b| b.id.clone());
                        let first_page = result.blocks.first().map(|b| b.page);
                        let ocr_note = if result.ocr_pages.is_empty() {
                            String::new()
                        } else {
                            let pages = result
                                .ocr_pages
                                .iter()
                                .map(u32::to_string)
                                .collect::<Vec<_>>()
                                .join(", ");
                            format!(" · đọc lại bằng OCR trang {pages} (lớp chữ PDF bị lỗi font)")
                        };
                        app.status_message = Some(format!(
                            "Xong {} · {} khối · {:.2}s{ocr_note}",
                            result.pdf_type,
                            result.blocks.len(),
                            result.elapsed_ms as f64 / 1000.0
                        ));
                        app.blocks = result.blocks.clone();
                        app.markdown = md.clone();
                        app.full_editor.update(cx, |ed, cx| {
                            ed.set_value(md, window, cx);
                        });
                        app.parse_result = Some(result);
                        app.doc_tab = DocTab::Markdown;
                        app.trace_scroll.set_offset(point(px(0.), px(0.)));
                        if let Some(p) = first_page
                            && p != app.current_page
                        {
                            app.request_render_page(p, cx);
                        }
                    }
                    Err(err) => {
                        app.error_message = Some(err);
                        app.status_message = Some("Trích xuất thất bại.".to_owned());
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn reparse_current_page_advanced(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let Some(path) = self.pdf_path.clone() else {
            return;
        };
        if self.parsing {
            return;
        }
        let target_page = self.current_page;
        let ocr_mode = self.ocr_mode;

        self.parsing = true;
        self.error_message = None;
        self.editing_block_id = None;
        self.status_message = Some(format!(
            "Đang phân tích lại trang {target_page} bằng MinerU Advanced (VLM GPU)…"
        ));
        cx.notify();

        cx.spawn_in(window, async move |this, cx| {
            let res = cx
                .background_executor()
                .spawn(async move {
                    worker::parse_with_mineru(
                        &path,
                        "advanced",
                        ocr_mode.as_str(),
                        Some(target_page),
                        Some(target_page),
                        None,
                    )
                })
                .await;

            let _ = this.update_in(cx, |app, window, cx| {
                app.parsing = false;
                match res {
                    Ok(result) => {
                        app.blocks.retain(|b| b.page != target_page);
                        app.blocks.extend(result.blocks.iter().cloned());
                        app.blocks.sort_by_key(|b| (b.page, b.index));
                        let md = build_markdown_from_blocks(&app.blocks);
                        app.markdown = md.clone();
                        app.full_editor.update(cx, |ed, cx| {
                            ed.set_value(md, window, cx);
                        });
                        app.selected_block_id = result.blocks.first().map(|b| b.id.clone());
                        app.status_message = Some(format!(
                            "Đã phân tích lại trang {target_page} (Advanced) · {} khối · {:.2}s",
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

    fn save_markdown(&mut self, cx: &mut Context<Self>) {
        let default_name = self
            .file_name
            .as_deref()
            .map(|n| n.trim_end_matches(".pdf").to_owned() + ".md")
            .unwrap_or_else(|| "guideline.md".to_owned());

        let Some(target) = rfd::FileDialog::new()
            .set_file_name(&default_name)
            .add_filter("Markdown", &["md"])
            .save_file()
        else {
            return;
        };

        match fs::write(&target, &self.markdown) {
            Ok(()) => {
                self.status_message = Some(format!("Đã lưu: {}", target.display()));
                self.error_message = None;
            }
            Err(err) => {
                self.error_message = Some(format!("Không lưu được file: {err}"));
            }
        }
        cx.notify();
    }

    /// Number of distinct pages that have blocks.
    fn page_count(&self) -> usize {
        self.trace_rows()
            .iter()
            .filter(|row| matches!(row, TraceRow::Page(_)))
            .count()
    }

    fn trace_rows(&self) -> Vec<TraceRow> {
        let mut rows = Vec::with_capacity(self.blocks.len() + 16);
        let mut last_page = None;
        for (ix, block) in self.blocks.iter().enumerate() {
            if last_page != Some(block.page) {
                rows.push(TraceRow::Page(block.page));
                last_page = Some(block.page);
            }
            rows.push(TraceRow::Block(ix));
        }
        rows
    }

    fn trace_row_of_page(&self, page: u32) -> Option<usize> {
        self.trace_rows()
            .iter()
            .position(|row| matches!(row, TraceRow::Page(p) if *p == page))
    }

    fn trace_row_of_block(&self, block_id: &str) -> Option<usize> {
        self.trace_rows()
            .iter()
            .position(|row| matches!(row, TraceRow::Block(ix) if self.blocks[*ix].id == block_id))
    }

    fn visible_list_blocks(&self) -> Vec<&ReviewBlock> {
        match self.review_scope {
            ReviewScope::CurrentPage => self
                .blocks
                .iter()
                .filter(|b| b.page == self.current_page)
                .collect(),
            ReviewScope::AllPages => self.blocks.iter().collect(),
        }
    }

    /// Selects a block and shows its page. `reveal` also scrolls the
    /// Markdown and block list to it: wanted when the click came from the
    /// PDF, not when it came from the block itself.
    fn select_block(
        &mut self,
        block_id: String,
        reveal: bool,
        _window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let target_page = self
            .blocks
            .iter()
            .find(|b| b.id == block_id)
            .map(|b| b.page);
        if reveal {
            if let Some(row) = self.trace_row_of_block(&block_id) {
                self.trace_scroll.scroll_to_item(row);
            }
            if let Some(pos) = self
                .visible_list_blocks()
                .iter()
                .position(|b| b.id == block_id)
            {
                self.blocks_scroll.scroll_to_item(pos);
            }
        }
        self.selected_block_id = Some(block_id);
        if let Some(p) = target_page
            && p != self.current_page
        {
            self.request_render_page(p, cx);
        }
        cx.notify();
    }

    fn set_hovered_block(&mut self, block_id: &str, hovered: bool, cx: &mut Context<Self>) {
        if hovered {
            self.hovered_block_id = Some(block_id.to_owned());
        } else if self.hovered_block_id.as_deref() == Some(block_id) {
            self.hovered_block_id = None;
        } else {
            return;
        }
        cx.notify();
    }

    /// With page sync on, the PDF follows the page being read in the Markdown:
    /// the first row whose bottom edge is below the top third of the viewport.
    fn sync_pdf_to_markdown(&mut self, _window: &mut Window, cx: &mut Context<Self>) {
        if !self.page_sync || self.pdf_path.is_none() || self.blocks.is_empty() {
            return;
        }
        let viewport = self.trace_scroll.bounds();
        let reading_line = viewport.origin.y + viewport.size.height * 0.3;
        let rows = self.trace_rows();
        let mut ix = self
            .trace_scroll
            .top_item()
            .min(rows.len().saturating_sub(1));
        while ix + 1 < rows.len()
            && self
                .trace_scroll
                .bounds_for_item(ix)
                .is_some_and(|b| b.bottom() < reading_line)
        {
            ix += 1;
        }
        let page = match rows.get(ix) {
            Some(TraceRow::Page(p)) => *p,
            Some(TraceRow::Block(b)) => self.blocks[*b].page,
            None => return,
        };
        if page != self.current_page {
            self.request_render_page(page, cx);
        }
    }

    fn start_editing_block(
        &mut self,
        block_id: String,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        if let Some(block) = self.blocks.iter().find(|b| b.id == block_id) {
            let content = block.markdown.clone();
            self.block_editor.update(cx, |ed, cx| {
                ed.set_value(content, window, cx);
            });
            self.editing_block_id = Some(block_id.clone());
            self.selected_block_id = Some(block_id);
            cx.notify();
        }
    }

    fn cancel_editing_block(&mut self, cx: &mut Context<Self>) {
        self.editing_block_id = None;
        cx.notify();
    }

    fn commit_editing_block(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let Some(editing_id) = self.editing_block_id.take() else {
            return;
        };
        let new_text = self.block_editor.read(cx).value().to_string();
        if let Some(block) = self.blocks.iter_mut().find(|b| b.id == editing_id) {
            block.markdown = new_text;
        }
        self.sync_markdown_from_blocks(window, cx);
    }

    fn toggle_block_reviewed(&mut self, block_id: &str, cx: &mut Context<Self>) {
        if let Some(block) = self.blocks.iter_mut().find(|b| b.id == block_id) {
            block.reviewed = !block.reviewed;
        }
        cx.notify();
    }

    fn toggle_block_excluded(
        &mut self,
        block_id: &str,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        if let Some(block) = self.blocks.iter_mut().find(|b| b.id == block_id) {
            block.excluded = !block.excluded;
            if block.excluded {
                block.reviewed = false;
            }
        }
        self.sync_markdown_from_blocks(window, cx);
    }

    fn approve_current_page(&mut self, cx: &mut Context<Self>) {
        for block in &mut self.blocks {
            if block.page == self.current_page && !block.excluded {
                block.reviewed = true;
            }
        }
        cx.notify();
    }

    fn sync_markdown_from_blocks(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let md = build_markdown_from_blocks(&self.blocks);
        self.markdown = md.clone();
        self.full_editor.update(cx, |ed, cx| {
            ed.set_value(md, window, cx);
        });
        cx.notify();
    }

    fn apply_full_editor(&mut self, cx: &mut Context<Self>) {
        self.markdown = self.full_editor.read(cx).value().to_string();
        self.status_message = Some("Đã cập nhật Markdown từ trình soạn thảo.".to_owned());
        cx.notify();
    }
}

impl Render for StudioApp {
    fn render(&mut self, _window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        h_flex()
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
                    .child(
                        div().flex_1().min_h_0().child(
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
                        ),
                    ),
            )
    }
}

pub fn run() {
    gpui_kit::application()
        .with_assets(theme::AppAssets)
        .run(|cx| {
            gpui_kit::init(cx);
            theme::install(cx);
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
            gpui_kit::open_window(options, cx, |window, cx| {
                cx.new(|cx| {
                    let mut app = StudioApp::new(window, cx);
                    if let Some(path) = initial_pdf {
                        app.load_pdf(path, window, cx);
                    }
                    app
                })
            })
            .expect("failed to open Prelude Studio window");
        });
}
