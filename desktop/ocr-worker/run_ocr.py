#!/usr/bin/env python3
"""
Local PaddleOCR-VL 1.8 worker for PreludeHealth Guideline Studio.

Supports two modes:
- `--serve`: persistent NDJSON worker over stdin/stdout (with OS fd 1 isolated
  from PaddlePaddle/PaddleX stdout logs) for fast warm inference and PDF paging.
- One-shot CLI (`--check-env`, `--preload`, `--render-page`, `--pdf`) for
  standalone debugging and testing.
"""

from __future__ import annotations

import argparse
from collections import Counter
from html.parser import HTMLParser
import importlib.metadata
import json
import os
from pathlib import Path
import re
import sys
import time
from typing import Any, Callable, TextIO


# Silence noisy telemetry/model-check banners from PaddleX/HF in worker logs.
os.environ.setdefault("PADDLE_PDX_DISABLE_MODEL_SOURCE_CHECK", "True")

GGUF_REPO_ID = "PaddlePaddle/PaddleOCR-VL-1.8-GGUF"
GGUF_MODEL_FILE = "PaddleOCR-VL-1.8-GGUF.gguf"
GGUF_MMPROJ_FILE = "PaddleOCR-VL-1.8-GGUF-mmproj.gguf"
VLM_MODEL_ALIAS = "PaddleOCR-VL-1.8-0.9B"
VLM_MAX_CONCURRENCY = 2
REGION_DPI = 200
PIPELINE_NAME = "PaddleOCR-VL-1.8"
LAYOUT_ONNX_DIR = "PP-DocLayoutV4_onnx"

_PIPELINE: tuple[str, Any] | None = None
_PDF_CACHE: tuple[str, int, int, Any] | None = None


def fix_legacy_glyphs(text: str) -> str:
    """Legacy Vietnamese fonts in older Bộ Y tế PDFs map 'ư' to 'ƣ' (U+01A3)."""
    return text.replace("ƣ", "ư").replace("Ƣ", "Ư")


class _HtmlTableParser(HTMLParser):
    """Lightweight stdlib HTML table -> GFM Markdown converter."""

    def __init__(self) -> None:
        super().__init__()
        self.rows: list[list[str]] = []
        self._in_row = False
        self._in_cell = False
        self._current_row: list[str] = []
        self._current_cell: list[str] = []

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        t = tag.lower()
        if t == "tr":
            self._in_row = True
            self._current_row = []
        elif t in ("td", "th") and self._in_row:
            self._in_cell = True
            self._current_cell = []
        elif t == "br" and self._in_cell:
            self._current_cell.append(" ")

    def handle_endtag(self, tag: str) -> None:
        t = tag.lower()
        if t in ("td", "th") and self._in_cell:
            cell_text = " ".join("".join(self._current_cell).split())
            cell_text = cell_text.replace("|", "\\|")
            self._current_row.append(cell_text)
            self._in_cell = False
        elif t == "tr" and self._in_row:
            if self._current_row:
                self.rows.append(self._current_row)
            self._in_row = False

    def handle_data(self, data: str) -> None:
        if self._in_cell:
            self._current_cell.append(data)


def html_table_to_markdown(raw_html: str) -> str:
    parser = _HtmlTableParser()
    parser.feed(raw_html)
    if not parser.rows:
        return fix_legacy_glyphs(re.sub(r"<[^>]+>", " ", raw_html).strip())

    col_count = max(len(r) for r in parser.rows)
    padded = [r + [""] * (col_count - len(r)) for r in parser.rows]

    header = "| " + " | ".join(padded[0]) + " |"
    divider = "| " + " | ".join("---" for _ in range(col_count)) + " |"
    body_lines = ["| " + " | ".join(row) + " |" for row in padded[1:]]
    return fix_legacy_glyphs("\n".join([header, divider, *body_lines]))


TOC_ENTRY_RE = re.compile(r"^(.*?)[\s.…·_]{3,}(\d{1,4})$")
HEADING_PREFIX_RE = re.compile(r"^(#{1,6})\s+(.*)$", re.DOTALL)


def index_to_markdown(content: str) -> str:
    """Normalizes TOC lines with dot leaders into a Markdown bullet list."""
    lines: list[str] = []
    for raw_line in content.splitlines():
        text = fix_legacy_glyphs(raw_line).strip()
        if not text:
            continue
        match = TOC_ENTRY_RE.match(text)
        lines.append(f"- {match.group(1).strip()} … {match.group(2)}" if match else f"- {text}")
    return "\n".join(lines)


def canonical_block_type(raw_label: str) -> str:
    """Maps PP-DocLayoutV4 labels to Prelude Studio's canonical block types."""
    label = raw_label.strip().lower()
    if label == "doc_title":
        return "doc_title"
    if label in ("paragraph_title", "title"):
        return "paragraph_title"
    if label == "table":
        return "table"
    if label in ("display_formula", "formula", "equation", "formula_number"):
        return "equation"
    if label in ("image", "figure", "chart", "seal"):
        return "image"
    if label in ("header", "header_image"):
        return "header"
    if label in ("footer", "footer_image"):
        return "footer"
    if label in ("number", "page_number"):
        return "page_number"
    if label in ("footnote", "vision_footnote", "page_footnote"):
        return "page_footnote"
    if label in ("content", "toc", "index"):
        return "index"
    if label == "list":
        return "list"
    return "text"


def normalize_bbox(raw_bbox: Any, width: int, height: int) -> list[float]:
    """Normalizes pixel [x1, y1, x2, y2] (or polygon) into [0..1] page coordinates."""
    if not isinstance(raw_bbox, (list, tuple)) or width <= 0 or height <= 0:
        return [0.0, 0.0, 1.0, 1.0]

    # Handle 4-point polygon [[x, y], ...] if ever emitted.
    if len(raw_bbox) >= 4 and isinstance(raw_bbox[0], (list, tuple)):
        xs = [float(pt[0]) for pt in raw_bbox if len(pt) >= 2]
        ys = [float(pt[1]) for pt in raw_bbox if len(pt) >= 2]
        if not xs or not ys:
            return [0.0, 0.0, 1.0, 1.0]
        x1, y1, x2, y2 = min(xs), min(ys), max(xs), max(ys)
    elif len(raw_bbox) >= 4:
        x1, y1, x2, y2 = (float(v) for v in raw_bbox[:4])
    else:
        return [0.0, 0.0, 1.0, 1.0]

    def clamp(val: float) -> float:
        return max(0.0, min(1.0, val))

    nx1 = clamp(x1 / width)
    ny1 = clamp(y1 / height)
    nx2 = clamp(x2 / width)
    ny2 = clamp(y2 / height)
    if nx2 < nx1:
        nx1, nx2 = nx2, nx1
    if ny2 < ny1:
        ny1, ny2 = ny2, ny1
    return [nx1, ny1, nx2, ny2]


def format_block_markdown(
    btype: str,
    raw_content: str,
    page_num: int,
    block_index: int,
    level_hint: int | None = None,
) -> str:
    text = fix_legacy_glyphs(raw_content).strip()

    if btype == "table":
        if not text:
            return ""
        if "<table" in text.lower():
            return html_table_to_markdown(text)
        return text

    if btype in ("doc_title", "paragraph_title"):
        if not text:
            return ""
        match = HEADING_PREFIX_RE.match(text)
        if match:
            existing_level = len(match.group(1))
            clean_text = match.group(2).strip()
            level = level_hint if level_hint is not None else existing_level
        else:
            clean_text = text
            level = level_hint if level_hint is not None else (1 if btype == "doc_title" else 2)
        level = max(1, min(6, int(level)))
        return f"{'#' * level} {clean_text}" if clean_text else ""

    if btype == "image":
        caption = " ".join(text.splitlines()).strip()
        caption_text = caption if caption else f"Hình minh họa (trang {page_num}, khối {block_index + 1})"
        return f"![{caption_text}](ocr://page-{page_num}/block-{block_index})"

    if btype == "equation":
        if not text:
            return ""
        if text.startswith("$$") and text.endswith("$$"):
            return text
        return f"$$\n{text}\n$$"

    if btype == "index":
        return index_to_markdown(text)

    return text


def is_likely_page_number(btype: str, bbox: list[float], text: str) -> bool:
    if btype in ("page_number", "page_footnote"):
        return True
    stripped = text.strip()
    if not stripped:
        return True
    if len(bbox) == 4 and bbox[1] >= 0.90 and re.fullmatch(r"\d{1,4}", stripped):
        return True
    if len(bbox) == 4 and bbox[3] <= 0.08 and re.fullmatch(r"\d{1,4}", stripped):
        return True
    return False


def running_texts(converted_pages: list[list[tuple[str, str]]]) -> set[str]:
    """Headers and footers that repeat across pages are excluded automatically."""
    counts = Counter(
        md
        for page_items in converted_pages
        for btype, md in page_items
        if btype in ("header", "footer") and md
    )
    return {text for text, count in counts.items() if count > 1}


def extract_parsing_blocks(res_obj: Any) -> list[dict[str, Any]]:
    """Extracts `parsing_res_list` from a PaddleOCRVL result object or dict."""
    data: Any
    if hasattr(res_obj, "json"):
        data = res_obj.json
        if callable(data):
            data = data()
    elif isinstance(res_obj, dict):
        data = res_obj
    else:
        return []

    if not isinstance(data, dict):
        return []
    if isinstance(data.get("parsing_res_list"), list):
        return data["parsing_res_list"]
    inner = data.get("res")
    if isinstance(inner, dict) and isinstance(inner.get("parsing_res_list"), list):
        return inner["parsing_res_list"]
    return []


def _installed_version(pkg: str) -> str | None:
    try:
        return importlib.metadata.version(pkg)
    except importlib.metadata.PackageNotFoundError:
        return None


def _official_models_dir() -> Path:
    paddlex_home = os.environ.get("PADDLE_PDX_CACHE_HOME")
    base = Path(paddlex_home) if paddlex_home else (Path.home() / ".paddlex")
    return base / "official_models"


def check_health() -> dict[str, Any]:
    paddleocr_version = _installed_version("paddleocr")
    paddle_version = _installed_version("paddlepaddle-gpu") or _installed_version("paddlepaddle")

    models_dir = _official_models_dir()
    gguf_dir = models_dir / "PaddleOCR-VL-1.8-GGUF"
    gguf_model = gguf_dir / GGUF_MODEL_FILE
    gguf_mmproj = gguf_dir / GGUF_MMPROJ_FILE

    layout_runtime_ready = _installed_version("onnxruntime-directml") is not None
    layout_ready = (models_dir / LAYOUT_ONNX_DIR / "inference.onnx").is_file()
    gguf_ready = gguf_model.is_file() and gguf_mmproj.is_file()

    return {
        "paddleocr_version": paddleocr_version,
        "paddle_version": paddle_version,
        "layout_runtime_ready": layout_runtime_ready,
        "models_ready": layout_runtime_ready and layout_ready and gguf_ready,
        "gguf_ready": gguf_ready,
        "gguf_model_path": str(gguf_model),
        "gguf_mmproj_path": str(gguf_mmproj),
    }


def download_gguf() -> dict[str, str]:
    from huggingface_hub import hf_hub_download  # type: ignore

    gguf_dir = _official_models_dir() / "PaddleOCR-VL-1.8-GGUF"
    gguf_dir.mkdir(parents=True, exist_ok=True)
    model_path = hf_hub_download(
        GGUF_REPO_ID, GGUF_MODEL_FILE, local_dir=str(gguf_dir)
    )
    mmproj_path = hf_hub_download(
        GGUF_REPO_ID, GGUF_MMPROJ_FILE, local_dir=str(gguf_dir)
    )
    return {
        "gguf_model_path": str(model_path),
        "gguf_mmproj_path": str(mmproj_path),
    }


def _layout_engine_config() -> dict[str, Any]:
    """Runs PP-DocLayoutV4 on the GPU; ONNX Runtime retries on the CPU if it can't."""
    import onnxruntime as ort  # type: ignore

    if "DmlExecutionProvider" not in ort.get_available_providers():
        return {"providers": ["CPUExecutionProvider"]}
    return {
        "providers": ["DmlExecutionProvider", "CPUExecutionProvider"],
        # DirectML's default adapter can be the integrated GPU, which is slower
        # than the CPU here.
        "provider_options": [{"performance_preference": "high_performance"}, {}],
    }


def get_pipeline(server_url: str) -> Any:
    global _PIPELINE
    if _PIPELINE is not None and _PIPELINE[0] == server_url:
        return _PIPELINE[1]
    from paddleocr import PaddleOCRVL  # type: ignore
    from paddlex.inference import load_pipeline_config  # type: ignore

    # PaddleOCRVL's own `engine` argument would also apply to the VLM.
    config = load_pipeline_config(PIPELINE_NAME)
    config["SubModules"]["LayoutDetection"].update(
        engine="onnxruntime",
        engine_config={"onnxruntime": _layout_engine_config()},
    )
    pipeline = PaddleOCRVL(
        paddlex_config=config,
        pipeline_version="v1.8",
        vl_rec_backend="llama-cpp-server",
        vl_rec_server_url=server_url,
        vl_rec_api_model_name=VLM_MODEL_ALIAS,
        vl_rec_max_concurrency=VLM_MAX_CONCURRENCY,
        # Beside a picture, merging joins separate list items into one block and
        # leaves the others empty; reviewers need one block per item.
        merge_layout_blocks=False,
    )
    _PIPELINE = (server_url, pipeline)
    return pipeline


def _open_pdf(pdf_path: str) -> Any:
    global _PDF_CACHE
    import pypdfium2 as pdfium  # type: ignore

    stat = os.stat(pdf_path)
    mtime_ns = stat.st_mtime_ns
    size = stat.st_size
    if _PDF_CACHE is not None:
        cached_path, cached_mtime, cached_size, cached_doc = _PDF_CACHE
        if cached_path == pdf_path and cached_mtime == mtime_ns and cached_size == size:
            return cached_doc
        try:
            cached_doc.close()
        except Exception:
            pass

    doc = pdfium.PdfDocument(pdf_path)
    _PDF_CACHE = (pdf_path, mtime_ns, size, doc)
    return doc


def render_pdf_page(pdf_path: str, page_num: int, dpi: int, out_path: str) -> dict[str, Any]:
    doc = _open_pdf(pdf_path)
    total_pages = len(doc)
    safe_page = max(1, min(total_pages, page_num))
    page = doc[safe_page - 1]
    bitmap = page.render(scale=dpi / 72.0)
    pil_image = bitmap.to_pil()
    target = Path(out_path)
    target.parent.mkdir(parents=True, exist_ok=True)
    pil_image.save(target, format="PNG", compress_level=1)
    return {
        "page": safe_page,
        "page_count": total_pages,
        "width": pil_image.width,
        "height": pil_image.height,
        "image_path": str(target),
    }


def render_region(pdf_path: str, page_num: int, bbox: list[float], out_path: str) -> dict[str, Any]:
    """Saves the part of a page inside a normalized [x1, y1, x2, y2] box as a PNG."""
    page = _open_pdf(pdf_path)[page_num - 1]
    image = page.render(scale=REGION_DPI / 72.0).to_pil()
    x1, y1, x2, y2 = bbox
    left, top = int(x1 * image.width), int(y1 * image.height)
    right = max(left + 1, round(x2 * image.width))
    bottom = max(top + 1, round(y2 * image.height))
    target = Path(out_path)
    target.parent.mkdir(parents=True, exist_ok=True)
    # Under another name until complete: the app takes an existing file as done.
    partial = target.with_suffix(".part")
    image.crop((left, top, right, bottom)).save(partial, format="PNG", compress_level=1)
    partial.replace(target)
    return {"image_path": str(target)}


def parse_pdf(
    pdf_path: str,
    server_url: str,
    start_page: int | None,
    end_page: int | None,
    use_layout_deform: bool,
    dpi: int,
    on_progress: Callable[[int, int, int], None] | None = None,
) -> dict[str, Any]:
    started = time.perf_counter()
    doc = _open_pdf(pdf_path)
    total_pages = len(doc)
    if total_pages == 0:
        return {
            "markdown": "",
            "page_count": 0,
            "blocks": [],
            "elapsed_ms": 0,
        }

    s = max(1, start_page or 1)
    e = min(total_pages, end_page if end_page is not None else total_pages)
    if e < s:
        e = s
    page_numbers = list(range(s, e + 1))

    pipeline = get_pipeline(server_url)
    page_results: list[Any] = []
    page_dims: list[tuple[int, int, int]] = []

    total = len(page_numbers)
    for idx, page_num in enumerate(page_numbers, start=1):
        page = doc[page_num - 1]
        bitmap = page.render(scale=dpi / 72.0)
        # pypdfium2 renders BGR(A) on little-endian; pass contiguous 3-ch BGR directly to PaddleOCR.
        arr = bitmap.to_numpy()[:, :, :3].copy()
        img_h, img_w = int(arr.shape[0]), int(arr.shape[1])

        preds = list(pipeline.predict(arr, use_layout_deform=use_layout_deform))
        if preds:
            page_results.append(preds[0])
        else:
            page_results.append({"parsing_res_list": []})
        page_dims.append((page_num, img_w, img_h))

        if on_progress is not None:
            on_progress(page_num, idx, total)

    if len(page_results) > 1 and hasattr(pipeline, "restructure_pages"):
        try:
            restructured = list(
                pipeline.restructure_pages(
                    page_results,
                    merge_tables=True,
                    relevel_titles=True,
                    concatenate_pages=False,
                )
            )
            if len(restructured) == len(page_results):
                page_results = restructured
        except Exception as exc:
            print(f"restructure_pages warning: {exc}", file=sys.stderr)

    # First pass: normalize blocks and compute running headers/footers across pages.
    parsed_pages: list[tuple[int, list[dict[str, Any]]]] = []
    running_input: list[list[tuple[str, str]]] = []

    for (page_num, img_w, img_h), res_obj in zip(page_dims, page_results):
        raw_blocks = extract_parsing_blocks(res_obj)
        indexed_blocks = list(enumerate(raw_blocks))
        indexed_blocks.sort(
            key=lambda pair: (
                pair[1].get("block_order")
                if isinstance(pair[1].get("block_order"), (int, float))
                else pair[0],
                pair[0],
            )
        )

        converted: list[dict[str, Any]] = []
        page_pairs: list[tuple[str, str]] = []
        for out_idx, (_, blk) in enumerate(indexed_blocks):
            raw_label = str(blk.get("block_label") or blk.get("label") or "text")
            btype = canonical_block_type(raw_label)
            bbox = normalize_bbox(blk.get("block_bbox") or blk.get("bbox"), img_w, img_h)
            raw_content = str(blk.get("block_content") or blk.get("content") or "")
            raw_level = blk.get("block_level") or blk.get("level")
            level_hint = int(raw_level) if isinstance(raw_level, int) else None
            md = format_block_markdown(btype, raw_content, page_num, out_idx, level_hint)

            converted.append(
                {
                    "id": f"p{page_num}-b{out_idx}",
                    "page": page_num,
                    "index": out_idx,
                    "blockType": btype,
                    "bbox": bbox,
                    "markdown": md,
                }
            )
            page_pairs.append((btype, md))

        parsed_pages.append((page_num, converted))
        running_input.append(page_pairs)

    repeated = running_texts(running_input)
    review_blocks: list[dict[str, Any]] = []
    page_md_chunks: list[str] = []

    for page_num, converted in parsed_pages:
        active_md_parts: list[str] = []
        for blk in converted:
            btype = blk["blockType"]
            md = blk["markdown"]
            excluded = is_likely_page_number(btype, blk["bbox"], md) or (
                btype in ("header", "footer") and md in repeated
            )
            review_blocks.append(
                {
                    "id": blk["id"],
                    "page": blk["page"],
                    "index": blk["index"],
                    "blockType": btype,
                    "bbox": blk["bbox"],
                    "markdown": md,
                    "excluded": excluded,
                    "reviewed": False,
                }
            )
            if md and not excluded:
                active_md_parts.append(md)

        if active_md_parts:
            page_md_chunks.append(f"<!-- page: {page_num} -->\n\n" + "\n\n".join(active_md_parts))

    elapsed_ms = int((time.perf_counter() - started) * 1000)
    return {
        "markdown": "\n\n".join(page_md_chunks).strip(),
        "page_count": total_pages,
        "blocks": review_blocks,
        "elapsed_ms": elapsed_ms,
    }


def _isolate_stdout() -> TextIO:
    """Duplicates OS fd 1 for JSON output and redirects fd 1 -> fd 2 so
    PaddlePaddle/PaddleX C++ and Python logs never corrupt stdout."""
    proto_fd = os.dup(1)
    os.dup2(2, 1)
    proto_out = os.fdopen(proto_fd, "w", encoding="utf-8", buffering=1)
    sys.stdout = sys.stderr
    return proto_out


def _write_ndjson(proto_out: TextIO, payload: dict[str, Any]) -> None:
    proto_out.write(json.dumps(payload, ensure_ascii=False) + "\n")
    proto_out.flush()


def serve(proto_out: TextIO) -> None:

    for raw_line in sys.stdin:
        line = raw_line.strip()
        if not line:
            continue
        req_id: Any = None
        try:
            req = json.loads(line)
            req_id = req.get("id")
            op = req.get("op")

            if op == "health":
                result = check_health()
            elif op == "download_gguf":
                result = download_gguf()
            elif op == "preload":
                get_pipeline(req["server_url"])
                result = {"models_ready": True}
            elif op == "render_page":
                result = render_pdf_page(
                    pdf_path=req["pdf"],
                    page_num=int(req.get("page", 1)),
                    dpi=int(req.get("dpi", 150)),
                    out_path=req["out"],
                )
            elif op == "render_region":
                result = render_region(
                    pdf_path=req["pdf"],
                    page_num=int(req["page"]),
                    bbox=req["bbox"],
                    out_path=req["out"],
                )
            elif op == "parse":
                def emit_progress(page: int, current: int, total: int) -> None:
                    _write_ndjson(
                        proto_out,
                        {
                            "id": req_id,
                            "event": "progress",
                            "page": page,
                            "current": current,
                            "total": total,
                        },
                    )

                result = parse_pdf(
                    pdf_path=req["pdf"],
                    server_url=req["server_url"],
                    start_page=req.get("start_page"),
                    end_page=req.get("end_page"),
                    use_layout_deform=bool(req.get("use_layout_deform", False)),
                    dpi=int(req.get("dpi", 200)),
                    on_progress=emit_progress,
                )
            else:
                raise ValueError(f"Unknown op: {op}")

            _write_ndjson(proto_out, {"id": req_id, "ok": True, "result": result})
        except Exception as exc:
            _write_ndjson(proto_out, {"id": req_id, "ok": False, "error": str(exc)})


def main() -> None:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    if hasattr(sys.stderr, "reconfigure"):
        sys.stderr.reconfigure(encoding="utf-8")

    parser = argparse.ArgumentParser()
    parser.add_argument("--serve", action="store_true")
    parser.add_argument("--check-env", action="store_true")
    parser.add_argument("--download-gguf", action="store_true")
    parser.add_argument("--preload", action="store_true")
    parser.add_argument("--server-url", type=str, default=None)
    parser.add_argument("--pdf", type=str, default=None)
    parser.add_argument("--start-page", type=int, default=None)
    parser.add_argument("--end-page", type=int, default=None)
    parser.add_argument("--use-layout-deform", action="store_true")
    parser.add_argument("--render-page", type=int, default=None)
    parser.add_argument("--render-out", type=str, default=None)
    parser.add_argument("--dpi", type=int, default=None)
    args = parser.parse_args()

    proto_out = _isolate_stdout()

    if args.serve:
        serve(proto_out)
        return

    try:
        if args.check_env:
            result = check_health()
        elif args.download_gguf:
            result = download_gguf()
        elif args.preload:
            if not args.server_url:
                raise RuntimeError("--server-url is required when --preload is set.")
            get_pipeline(args.server_url)
            result = {"models_ready": True}
        elif args.render_page is not None:
            if not args.pdf or not args.render_out:
                raise RuntimeError("--pdf and --render-out are required when --render-page is set.")
            result = render_pdf_page(args.pdf, args.render_page, args.dpi or 150, args.render_out)
        elif args.pdf:
            if not args.server_url:
                raise RuntimeError("--server-url is required when --pdf is set.")
            result = parse_pdf(
                pdf_path=args.pdf,
                server_url=args.server_url,
                start_page=args.start_page,
                end_page=args.end_page,
                use_layout_deform=args.use_layout_deform,
                dpi=args.dpi or 200,
            )
        else:
            raise RuntimeError("Specify --serve, --check-env, --preload, --render-page, or --pdf.")
    except Exception as exc:
        print(str(exc), file=sys.stderr)
        sys.exit(1)

    _write_ndjson(proto_out, result)


if __name__ == "__main__":
    main()
