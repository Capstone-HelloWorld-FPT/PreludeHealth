#!/usr/bin/env python3
"""
Local MinerU 4.3+ worker for PreludeHealth Guideline Studio.
Runs `mineru-kit parse -f middle_json` and returns both clean Markdown
and per-block layout metadata (normalized bbox, type, page) for the
Human-in-the-Loop review UI.
"""

from __future__ import annotations

import argparse
import html
import json
import re
import shutil
import subprocess
import sys
import tempfile
import time
from html.parser import HTMLParser
from pathlib import Path
from typing import Any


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
    parser.feed(html.unescape(raw_html))
    if not parser.rows:
        return fix_legacy_glyphs(re.sub(r"<[^>]+>", " ", raw_html).strip())

    col_count = max(len(r) for r in parser.rows)
    padded = [r + [""] * (col_count - len(r)) for r in parser.rows]

    header = "| " + " | ".join(padded[0]) + " |"
    divider = "| " + " | ".join("---" for _ in range(col_count)) + " |"
    body_lines = ["| " + " | ".join(row) + " |" for row in padded[1:]]
    return fix_legacy_glyphs("\n".join([header, divider, *body_lines]))


def render_inline_spans(content: Any) -> str:
    if isinstance(content, str):
        return fix_legacy_glyphs(content)
    if not isinstance(content, list):
        return ""

    parts: list[str] = []
    for span in content:
        if isinstance(span, str):
            parts.append(fix_legacy_glyphs(span))
            continue
        if not isinstance(span, dict):
            continue

        span_type = span.get("type", "text")
        text = span.get("content", "")
        if isinstance(text, list):
            text = render_inline_spans(text)
        text = fix_legacy_glyphs(str(text))
        if not text:
            continue

        styles = set(span.get("styles") or [])
        if span_type == "equation_inline":
            parts.append(f"${text}$")
        elif "superscript" in styles or span_type == "superscript":
            parts.append(f"<sup>{text}</sup>")
        elif "subscript" in styles or span_type == "subscript":
            parts.append(f"<sub>{text}</sub>")
        elif "bold" in styles and text.strip():
            parts.append(f"**{text.strip()}** ")
        elif "italic" in styles and text.strip():
            parts.append(f"*{text.strip()}* ")
        else:
            parts.append(text)

    merged = "".join(parts)
    merged = re.sub(r"\s{2,}", " ", merged).strip()
    return merged


TOC_ENTRY_RE = re.compile(r"^(.*?)[\s.…·_]{3,}(\d{1,4})$")


def index_to_markdown(content: Any) -> str:
    """A table of contents: MinerU gives one item per entry, each "Title .....7".

    Joining the items as inline text runs every entry into the next, so each
    becomes a list line with its dot leader shortened to an ellipsis."""
    items = content if isinstance(content, list) else [content]
    lines: list[str] = []
    for item in items:
        text = render_inline_spans(item.get("content") if isinstance(item, dict) else item)
        if not text:
            continue
        match = TOC_ENTRY_RE.match(text)
        lines.append(f"- {match.group(1).strip()} … {match.group(2)}" if match else f"- {text}")
    return "\n".join(lines)


def block_to_markdown(block: dict[str, Any], page_num: int, block_index: int) -> str:
    btype = str(block.get("type", "text"))
    content = block.get("content")

    if btype == "table":
        if isinstance(content, list):
            chunks: list[str] = []
            for item in content:
                if not isinstance(item, dict):
                    continue
                itype = item.get("type", "")
                icontent = item.get("content", "")
                if itype == "table_body" and isinstance(icontent, str):
                    chunks.append(html_table_to_markdown(icontent))
                elif icontent:
                    chunks.append(render_inline_spans(icontent))
            return "\n\n".join(c for c in chunks if c)
        if isinstance(content, str):
            return html_table_to_markdown(content)
        return ""

    # In these guidelines a "doc_title" is the name of a disease or a technique.
    if btype in ("title", "doc_title", "paragraph_title"):
        level = int(block.get("level") or (2 if btype == "paragraph_title" else 1))
        level = max(1, min(6, level))
        text = render_inline_spans(content)
        return f"{'#' * level} {text}" if text else ""

    if btype == "image":
        captions: list[str] = []
        if isinstance(content, list):
            for item in content:
                if isinstance(item, dict) and item.get("type") in ("image_caption", "image_footnote"):
                    cap = render_inline_spans(item.get("content"))
                    if cap:
                        captions.append(cap)
        caption_text = " — ".join(captions) if captions else f"Hình minh họa (trang {page_num}, khối {block_index + 1})"
        return f"![{caption_text}](mineru://page-{page_num}/block-{block_index})"

    if btype == "equation":
        text = render_inline_spans(content)
        return f"$$\n{text}\n$$" if text else ""

    if btype == "index":
        return index_to_markdown(content)

    if btype == "list":
        if isinstance(content, list):
            lines: list[str] = []
            for item in content:
                if isinstance(item, dict):
                    line = render_inline_spans(item.get("content", item))
                else:
                    line = render_inline_spans(item)
                if line:
                    lines.append(line if re.match(r"^[-+*]\s", line) else f"- {line}")
            return "\n".join(lines)

    return render_inline_spans(content)


def is_likely_page_number(btype: str, bbox: list[float], text: str) -> bool:
    if btype in ("page_number", "header", "footer", "page_footnote"):
        return True
    stripped = text.strip()
    if not stripped:
        return True
    if len(bbox) == 4 and bbox[1] >= 0.90 and re.fullmatch(r"\d{1,4}", stripped):
        return True
    if len(bbox) == 4 and bbox[3] <= 0.08 and re.fullmatch(r"\d{1,4}", stripped):
        return True
    return False


# Vietnamese words always carry a vowel. Text layers built on legacy fonts
# drop the precomposed vowels (ộ, ệ, ủ…), leaving words like "Ngh đnh" or "bnh".
VOWELS = set("aăâeêioôơuưyáàảãạắằẳẵặấầẩẫậéèẻẽẹếềểễệíìỉĩịóòỏõọốồổỗộớờởỡợúùủũụứừửữựýỳỷỹỵ")
WORD_RE = re.compile(r"[^\W\d_]+")
# Links, emails and file names are vowel-light without being broken.
NON_PROSE_RE = re.compile(r"\S*(?:https?://|www\.|@)\S*|\S+\.(?:pdf|html?|docx?)\b", re.IGNORECASE)
# Across ~1,400 pages of five Bộ Y tế PDFs, readable pages stayed under 5%
# vowel-less words (units such as mg, ml); a broken layer measured 24%.
# Pages in capitals only are not judged: their words read as abbreviations.
BROKEN_WORD_SHARE = 0.15
MIN_WORDS = 20


def page_text_layer_is_broken(page_obj: dict[str, Any]) -> bool:
    words: list[str] = []
    for block in page_obj.get("blocks") or []:
        text = NON_PROSE_RE.sub(" ", block_to_markdown(block, 0, 0))
        # Single letters are list markers or symbols; upper-case words are
        # abbreviations such as BYT or KCB. Neither says anything about the font.
        words.extend(w for w in WORD_RE.findall(text) if len(w) > 1 and not w.isupper())
    if len(words) < MIN_WORDS:
        return False
    vowelless = sum(1 for w in words if not VOWELS.intersection(w.lower()))
    return vowelless / len(words) >= BROKEN_WORD_SHARE


def contiguous_ranges(pages: list[int]) -> list[tuple[int, int]]:
    ranges: list[tuple[int, int]] = []
    for page in sorted(pages):
        if ranges and page == ranges[-1][1] + 1:
            ranges[-1] = (ranges[-1][0], page)
        else:
            ranges.append((page, page))
    return ranges


def find_mineru_kit() -> list[str]:
    scripts_dir = Path(sys.executable).parent
    for name in ("mineru-kit.exe", "mineru-kit"):
        candidate = scripts_dir / name
        if candidate.exists():
            return [str(candidate)]
    found = shutil.which("mineru-kit")
    if found:
        return [found]
    return [sys.executable, "-m", "mineru.kit.main"]


def parse_middle_json(
    pdf_path: str,
    tier: str,
    ocr_mode: str,
    start_page: int | None,
    end_page: int | None,
) -> dict[str, Any]:
    with tempfile.TemporaryDirectory(prefix="prelude_mineru_") as tmp:
        out_json = Path(tmp) / "middle.json"
        cmd = [
            *find_mineru_kit(),
            "parse",
            pdf_path,
            "-o",
            str(out_json),
            "-f",
            "middle_json",
            "--tier",
            tier,
            "--ocr-mode",
            ocr_mode,
        ]
        if start_page is not None or end_page is not None:
            s = max(1, start_page or 1)
            e = end_page if end_page is not None and end_page >= s else s
            cmd.extend(["-p", f"{s}-{e}"])

        proc = subprocess.run(cmd, capture_output=True, text=True, encoding="utf-8", errors="replace")
        if proc.returncode != 0:
            err = (proc.stderr or proc.stdout or "mineru-kit exited with error").strip()
            raise RuntimeError(err)

        if not out_json.exists():
            raise RuntimeError(f"mineru-kit không tạo được file {out_json.name}.")

        return json.loads(out_json.read_text(encoding="utf-8"))


def run_mineru(
    pdf_path: str,
    tier: str,
    ocr_mode: str,
    start_page: int | None,
    end_page: int | None,
) -> dict[str, Any]:
    data = parse_middle_json(pdf_path, tier, ocr_mode, start_page, end_page)

    # In auto mode MinerU trusts a PDF's text layer; re-read the pages whose
    # layer is broken with OCR instead.
    ocr_pages: list[int] = []
    if ocr_mode == "auto":
        pages = data.get("pages") or []
        ocr_pages = [int(p.get("page_idx", 0)) + 1 for p in pages if page_text_layer_is_broken(p)]
        replacements: dict[int, dict[str, Any]] = {}
        for first, last in contiguous_ranges(ocr_pages):
            redone = parse_middle_json(pdf_path, tier, "ocr", first, last)
            for page_obj in redone.get("pages") or []:
                replacements[int(page_obj.get("page_idx", 0))] = page_obj
        data["pages"] = [replacements.get(int(p.get("page_idx", 0)), p) for p in pages]

    total_pages = int(
        data.get("metadata", {}).get("document", {}).get("page_count")
        or len(data.get("pages") or [])
    )

    review_blocks: list[dict[str, Any]] = []
    page_md_chunks: list[str] = []

    for page_obj in data.get("pages") or []:
        page_num = int(page_obj.get("page_idx", 0)) + 1
        active_md_parts: list[str] = []

        for idx, block in enumerate(page_obj.get("blocks") or []):
            btype = str(block.get("type", "text"))
            raw_bbox = block.get("bbox") or [0.0, 0.0, 1.0, 1.0]
            bbox = [float(v) for v in raw_bbox[:4]]
            if len(bbox) < 4:
                bbox = [0.0, 0.0, 1.0, 1.0]

            md = block_to_markdown(block, page_num, idx)
            excluded = is_likely_page_number(btype, bbox, md)

            review_blocks.append(
                {
                    "id": f"p{page_num}-b{idx}",
                    "page": page_num,
                    "index": idx,
                    "blockType": btype,
                    "bbox": bbox,
                    "markdown": md,
                    "excluded": excluded,
                    "reviewed": False,
                }
            )
            if md and not excluded:
                active_md_parts.append(md)

        if active_md_parts:
            page_md_chunks.append(f"<!-- page: {page_num} -->\n\n" + "\n\n".join(active_md_parts))

    return {
        "markdown": "\n\n".join(page_md_chunks).strip(),
        "page_count": total_pages,
        "blocks": review_blocks,
        "ocr_pages": ocr_pages,
    }


def render_pdf_page(pdf_path: str, page_num: int, dpi: int, out_path: str) -> dict[str, Any]:
    import pypdfium2 as pdfium

    doc = pdfium.PdfDocument(pdf_path)
    total_pages = len(doc)
    safe_page = max(1, min(total_pages, page_num))
    page = doc[safe_page - 1]
    bitmap = page.render(scale=dpi / 72.0)
    pil_image = bitmap.to_pil()
    target = Path(out_path)
    target.parent.mkdir(parents=True, exist_ok=True)
    pil_image.save(target, format="PNG")
    return {
        "page": safe_page,
        "page_count": total_pages,
        "width": pil_image.width,
        "height": pil_image.height,
        "image_path": str(target),
    }


def main() -> None:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    if hasattr(sys.stderr, "reconfigure"):
        sys.stderr.reconfigure(encoding="utf-8")

    parser = argparse.ArgumentParser()
    parser.add_argument("--pdf", required=True)
    parser.add_argument("--tier", choices=["flash", "basic", "standard", "advanced"], default="standard")
    parser.add_argument("--ocr-mode", choices=["auto", "txt", "ocr"], default="auto")
    parser.add_argument("--start-page", type=int, default=None)
    parser.add_argument("--end-page", type=int, default=None)
    parser.add_argument("--render-page", type=int, default=None)
    parser.add_argument("--render-out", type=str, default=None)
    parser.add_argument("--dpi", type=int, default=150)
    args = parser.parse_args()

    started = time.perf_counter()
    try:
        if args.render_page is not None:
            if not args.render_out:
                raise RuntimeError("--render-out is required when --render-page is set.")
            result = render_pdf_page(args.pdf, args.render_page, args.dpi, args.render_out)
        else:
            result = run_mineru(
                pdf_path=args.pdf,
                tier=args.tier,
                ocr_mode=args.ocr_mode,
                start_page=args.start_page,
                end_page=args.end_page,
            )
    except Exception as exc:
        print(str(exc), file=sys.stderr)
        sys.exit(1)

    elapsed_ms = int((time.perf_counter() - started) * 1000)
    result["elapsed_ms"] = elapsed_ms
    print(json.dumps(result, ensure_ascii=False))


if __name__ == "__main__":
    main()
