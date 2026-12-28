package outline

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelineblock"
)

type block struct {
	page     int
	kind     guidelineblock.Kind
	markdown string
}

const (
	title = guidelineblock.KindTitle
	text  = guidelineblock.KindText
)

func build(pageCount int, blankPages []int, blocks ...block) Outline {
	rows := make([]*ent.GuidelineBlock, len(blocks))
	for i, b := range blocks {
		var id uuid.UUID
		binary.BigEndian.PutUint64(id[8:], uint64(i+1))
		rows[i] = &ent.GuidelineBlock{ID: id, Page: b.page, Kind: b.kind, Markdown: b.markdown, Status: guidelineblock.StatusApproved}
	}
	return Build(rows, pageCount, blankPages)
}

func containing(o Outline, text string) []Chunk {
	return slices.DeleteFunc(slices.Clone(o.Chunks), func(c Chunk) bool { return !strings.Contains(c.Content, text) })
}

func TestHeadingsBecomeATreeAndAShortArticleStaysWhole(t *testing.T) {
	o := build(5, nil,
		block{1, text, "BỘ Y TẾ"},
		block{1, title, "## QUYẾT ĐỊNH"},
		block{2, title, "# **BẠI NÃO**"},
		block{2, text, "## I. ĐẠI CƯƠNG\nTổn thương não không tiến triển."},
		block{3, title, "## II. CHẨN ĐOÁN"},
		block{3, title, "#### 1. Lâm sàng"},
		block{4, text, "Tăng trương lực cơ. ![Hình 1](mineru://page-4/block-2)"},
		block{5, title, "# VẸO CỔ"},
		block{5, text, "Vật lý trị liệu sớm."},
	)
	var tree []string
	for _, s := range o.Sections {
		parent := -1
		if s.Parent != nil {
			parent = *s.Parent
		}
		tree = append(tree, fmt.Sprint(s.Title, " ", parent, " ", s.Position, " ", s.LastPage))
	}
	want := []string{
		"Phần mở đầu -1 0 1", "BẠI NÃO -1 1 4", "I. ĐẠI CƯƠNG 1 0 2", "II. CHẨN ĐOÁN 1 1 4", "1. Lâm sàng 3 0 4", "VẸO CỔ -1 2 5",
	}
	if !slices.Equal(tree, want) {
		t.Errorf("got %q", tree)
	}
	if len(o.Chunks) != 2 {
		t.Fatalf("got %d chunks", len(o.Chunks))
	}
	c := o.Chunks[0]
	if c.Heading != "BẠI NÃO" || c.FirstPage != 2 || c.LastPage != 4 || c.Content != "## I. ĐẠI CƯƠNG\n\nTổn thương não không tiến triển.\n\n"+
		"## II. CHẨN ĐOÁN\n\n#### 1. Lâm sàng\n\nTăng trương lực cơ. [Hình 1]" {
		t.Errorf("got %+v", c)
	}
}

func TestADoseCutByAPageBreakIsReadWhole(t *testing.T) {
	o := build(2, nil,
		block{1, title, "# ĐIỀU TRỊ CO CỨNG"},
		block{1, title, "## I. THUỐC GIÃN CƠ"},
		block{1, text, strings.Repeat("Theo dõi sát mạch, huyết áp và nhịp thở của người bệnh. ", 35)},
		block{1, text, "Liều tối đa không quá"},
		block{2, text, "10 mg mỗi ngày cho trẻ dưới 12 tuổi."},
	)
	found := containing(o, "Liều tối đa không quá 10 mg mỗi ngày cho trẻ dưới 12 tuổi.")
	if len(found) != 1 || found[0].FirstPage != 1 || found[0].LastPage != 2 {
		t.Errorf("got %+v", o.Chunks)
	}
}

func TestEveryPartOfALongListRepeatsItsIntroduction(t *testing.T) {
	var items []string
	for i := range 60 {
		items = append(items, fmt.Sprintf("- Chống chỉ định số %d: tình trạng lâm sàng nặng không được áp dụng kỹ thuật này.", i))
	}
	o := build(1, nil,
		block{1, title, "# ĐIỆN XUNG TRỊ LIỆU"},
		block{1, title, "## III. CHỐNG CHỈ ĐỊNH"},
		block{1, text, "Chống chỉ định tuyệt đối:"},
		block{1, guidelineblock.KindList, strings.Join(items, "\n")},
	)
	if len(o.Chunks) < 2 {
		t.Fatal("the list was not split")
	}
	for _, c := range o.Chunks {
		if !strings.HasPrefix(c.Content, "Chống chỉ định tuyệt đối:\n- Chống chỉ định số") {
			t.Errorf("got %q", c.Content)
		}
	}
	for _, item := range items {
		if n := len(containing(o, item)); n != 1 {
			t.Errorf("%q is in %d chunks", item, n)
		}
	}
}

func TestATableOverTwoPagesKeepsItsHeaderAndEveryRow(t *testing.T) {
	rows := func(from, to int) string {
		var lines []string
		for i := from; i <= to; i++ {
			lines = append(lines, fmt.Sprintf("| Cơ số %d | %d độ | Ghi chú lâm sàng chi tiết %d |", i, i, i))
		}
		return strings.Join(lines, "\n")
	}
	o := build(2, nil,
		block{1, title, "# ĐO TẦM VẬN ĐỘNG"},
		block{1, guidelineblock.KindTable, "| Cơ | Góc | Ghi chú |\n|:---|---:|:---:|\n" + rows(1, 80)},
		// The extractor took the page's first row for a header.
		block{2, guidelineblock.KindTable, rows(81, 81) + "\n|---|---:|---|\n" + rows(82, 83)},
	)
	if len(o.Chunks) < 2 || o.Report.Stats.StitchedTables != 1 {
		t.Fatalf("got %d chunks and %+v", len(o.Chunks), o.Report.Stats)
	}
	for _, c := range o.Chunks {
		if !strings.HasPrefix(c.Content, "| Cơ | Góc | Ghi chú |\n| :--- | ---: | :---: |\n| Cơ số") {
			t.Errorf("got %q", c.Content)
		}
	}
	for i := 1; i <= 83; i++ {
		if n := len(containing(o, rows(i, i))); n != 1 {
			t.Errorf("row %d is in %d chunks", i, n)
		}
	}
}

func TestAHeaderRepeatedOnTheNextPageIsDropped(t *testing.T) {
	o := build(2, nil,
		block{1, title, "# CO CỨNG"},
		block{1, guidelineblock.KindTable, "| Thuốc | Liều |\n| --- | --- |\n| Baclofen | 5 mg |"},
		block{2, guidelineblock.KindTable, "| **Thuốc** (tiếp theo) | Liều |\n| --- | --- |\n| Diazepam | 2 mg |"},
	)
	if len(o.Chunks) != 1 || o.Chunks[0].Content != "| Thuốc | Liều |\n| --- | --- |\n| Baclofen | 5 mg |\n| Diazepam | 2 mg |" {
		t.Errorf("got %+v", o.Chunks)
	}
}

func TestJoiningTablesNeverDropsACell(t *testing.T) {
	joined := true
	o := Build([]*ent.GuidelineBlock{
		{ID: uuid.New(), Page: 1, Kind: title, Markdown: "# CO CỨNG"},
		{ID: uuid.New(), Page: 1, Kind: guidelineblock.KindTable, Markdown: "| Thuốc | Liều |\n| --- | --- |\n| Baclofen | 5 mg |"},
		{ID: uuid.New(), Page: 1, Kind: guidelineblock.KindTable, Markdown: "| Diazepam | 2 mg | buổi tối |", ContinuesPrevious: &joined},
	}, 1, nil)
	if len(o.Chunks) != 1 || len(containing(o, "| Diazepam | 2 mg | buổi tối |")) != 1 {
		t.Errorf("got %+v", o.Chunks)
	}
}

func TestReferencesAreNotSearchable(t *testing.T) {
	o := build(1, nil,
		block{1, title, "# ĐỘT QUỴ NÃO"},
		block{1, text, "Mở đầu.\n\n## II. PHỤC HỒI\nTập vận động sớm.\n\n## III. TÀI LIỆU THAM KHẢO:\n1. Bộ Y tế (2014)."},
	)
	if len(o.Chunks) != 1 || len(containing(o, "Tập vận động sớm.")) != 1 || len(containing(o, "Bộ Y tế (2014)")) != 0 {
		t.Errorf("got %+v", o.Chunks)
	}
}

func TestSentencesKeepAbbreviationsAndDecimalsWhole(t *testing.T) {
	got := splitSentences("Theo PGS. TS. Nguyễn Văn A, liều dùng là 0.5 mg/kg (mã bệnh J18.9) cho trẻ em. " +
		"BS. điều trị cần theo dõi sát vd. nhịp tim và huyết áp. Ngừng thuốc khi có dị ứng.")
	want := []string{
		"Theo PGS. TS. Nguyễn Văn A, liều dùng là 0.5 mg/kg (mã bệnh J18.9) cho trẻ em.",
		"BS. điều trị cần theo dõi sát vd. nhịp tim và huyết áp.",
		"Ngừng thuốc khi có dị ứng.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestAMissingPageBlocksSubmissionUnlessItIsBlank(t *testing.T) {
	blocks := []block{{2, title, "# BẠI NÃO"}, {2, text, "Phục hồi chức năng sớm giúp cải thiện vận động cho trẻ bại não."}}
	o := build(2, nil, blocks...)
	if o.Report.CanSubmit || o.Report.BlockingErrors[0].Code != "missing_pages" || !slices.Equal(o.Report.Stats.MissingPageNumbers, []int{1}) {
		t.Errorf("got %+v", o.Report)
	}
	if o = build(2, []int{1}, blocks...); !o.Report.CanSubmit || o.Report.Stats.CoverageRatio != 1 {
		t.Errorf("got %+v", o.Report)
	}
}

func TestNoChunkIsLongerThanTheModelReads(t *testing.T) {
	for _, long := range []string{
		strings.Repeat("Kéo giãn nhẹ nhàng 30 giây. ", 150), strings.Repeat("không dấu câu ", 600), strings.Repeat("x", 9000),
	} {
		o := build(1, nil, block{1, title, "# BẠI NÃO"}, block{1, title, "## I. ĐIỀU TRỊ"}, block{1, text, long})
		if len(o.Chunks) < 2 || o.Report.Stats.MaxChunkChars > maxLength || !o.Report.CanSubmit {
			t.Errorf("got %+v", o.Report)
		}
	}
}
