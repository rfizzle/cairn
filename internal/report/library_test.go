package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func scored(path, typ, pos string, met, total int, fixes ...Fix) Document {
	return Document{
		Identity: Identity{Path: path, Type: typ},
		Bar:      Standing{Met: "none", Target: "structure", Position: pos},
		Score:    &Score{MetWeight: met, TotalWeight: total, BlockingMet: len(fixes) == 0, Fixes: fixes},
	}
}

func TestNewLibrarySumsDocumentsAndRanksTheDirection(t *testing.T) {
	ph := Fix{Rule: "placeholder", Layer: "universal", Blocking: true, Weight: 3, Findings: 2, Fix: "remove it"}
	pl := Fix{Rule: "paragraph-length", Layer: "universal", Weight: 1, Findings: 1, Fix: "split it"}
	retired := Document{Identity: Identity{Path: "Old.md", Type: "standard", Retired: true}}
	lib := NewLibrary(LibraryInput{
		Date: "2026-12-09", Name: "x",
		Types: []TypeInfo{{"standard", "canonical", "structure"}, {"note", "applied", ""}},
		Docs: []Document{
			scored("B.md", "standard", "below", 5, 10, ph, pl),
			scored("A.md", "standard", "met", 10, 10),
			scored("C.md", "standard", "none", 9, 10, pl),
			retired,
			{Identity: Identity{Path: "N.md", Type: "note"}},
		},
	})
	s := lib.Score
	if s.WithTarget != 3 || s.AtTarget != 1 || s.MetWeight != 24 || s.Weight != 30 || s.BlockingMet != 1 {
		t.Errorf("score %+v", s)
	}
	if lib.Retired != 1 {
		t.Errorf("retired count %d, want 1: the count is the length of the list", lib.Retired)
	}
	if lib.Documents != 4 || len(lib.RetiredDocs) != 1 || lib.Suspect == nil || len(lib.Suspect) != 0 {
		t.Errorf("documents %d, retired %v, suspect %v", lib.Documents, lib.RetiredDocs, lib.Suspect)
	}
	if got := lib.Direction[0]; got.Rule != "placeholder" || got.Weight != 3 {
		t.Errorf("direction[0] = %+v", got)
	}
	if got := lib.Direction[1]; got.Rule != "paragraph-length" || got.Weight != 2 || got.Documents != 2 {
		t.Errorf("direction[1] = %+v", got)
	}
	if lib.Short[0].Path != "B.md" || lib.Short[1].Path != "C.md" || len(lib.Short) != 2 {
		t.Errorf("short %+v", lib.Short)
	}
}

func TestRenderLibraryCapsTextAndKeepsJSONWhole(t *testing.T) {
	var docs []Document
	for i := 0; i < 13; i++ {
		docs = append(docs, scored(string(rune('A'+i))+".md", "standard", "none", 1, 2, Fix{Rule: "r" + string(rune('a'+i)), Layer: "universal", Weight: 3, Findings: 1, Fix: "do it"}))
	}
	lib := NewLibrary(LibraryInput{Types: []TypeInfo{{"standard", "canonical", "structure"}}, Docs: docs})
	var text, js bytes.Buffer
	if err := RenderLibrary(&text, FormatText, lib); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "and 3 more") || strings.Contains(text.String(), "M.md") {
		t.Errorf("text:\n%s", text.String())
	}
	if err := RenderLibrary(&js, FormatJSON, lib); err != nil {
		t.Fatal(err)
	}
	var back struct {
		Version   int         `json:"report_version"`
		Direction []Direction `json:"direction"`
		Short     []ShortDoc  `json:"short_of_target"`
		Suspect   []string    `json:"suspect"`
	}
	if err := json.Unmarshal(js.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	if back.Version != 1 || len(back.Direction) != 13 || len(back.Short) != 13 || back.Suspect == nil {
		t.Errorf("json: %+v", back)
	}
}

func TestLibraryCountsCriteriaThatDoNotApplyApartFromThoseNotGraded(t *testing.T) {
	d := scored("A.md", "standard", "met", 10, 10)
	d.Score.NotApplicable = 2
	lib := NewLibrary(LibraryInput{Types: []TypeInfo{{"standard", "canonical", "structure"}}, Docs: []Document{d, d}})
	if lib.Score.NotApplicable != 4 || lib.Score.NotGraded != 0 {
		t.Errorf("score %+v, want 4 not applicable and none not graded", lib.Score)
	}
	var b bytes.Buffer
	if err := RenderLibrary(&b, FormatText, lib); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "100% of the weight met (20 of 20); 4 criteria not applicable") || strings.Contains(b.String(), "not graded") {
		t.Errorf("text:\n%s", b.String())
	}
}

// What is not known leads the headline, in text, Markdown and JSON alike.
func TestLibraryHeadlineLeadsWithWhatIsNotGraded(t *testing.T) {
	a := scored("A.md", "standard", "met", 10, 10)
	b := scored("B.md", "standard", "below", 6, 10)
	b.Score.NotGraded = 3
	c := scored("C.md", "standard", "below", 6, 10)
	c.Score.NotGraded = 2
	lib := NewLibrary(LibraryInput{Types: []TypeInfo{{"standard", "canonical", "structure"}}, Docs: []Document{a, b, c}})
	if lib.Score.NotGraded != 5 || lib.Score.DocumentsNotGraded != 2 {
		t.Fatalf("score %+v", lib.Score)
	}
	want := "5 criteria not graded in 2 documents; 73% of the graded weight met (22 of 30)"
	for _, f := range []string{FormatText, FormatMarkdown} {
		var out bytes.Buffer
		if err := RenderLibrary(&out, f, lib); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s lacks %q:\n%s", f, want, out.String())
		}
	}
	var js bytes.Buffer
	if err := RenderLibrary(&js, FormatJSON, lib); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js.String(), `"documents_not_graded": 2`) || !strings.Contains(js.String(), `"criteria_not_graded": 5`) {
		t.Errorf("json:\n%s", js.String())
	}
}

func TestWeightWordSaysGradedWhileCriteriaAreNotGraded(t *testing.T) {
	if weightWord(0) != "weight" || weightWord(2) != "graded weight" {
		t.Errorf("weightWord: %q, %q", weightWord(0), weightWord(2))
	}
}
