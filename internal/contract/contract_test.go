package contract

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/model"
)

const testModel = `
[corpus]
packs = ["handbook"]
[bars]
order = ["structure", "substance"]
[tiers]
order = ["canonical", "applied"]
[types.standard]
tier  = "canonical"
match = { directory = "Standards" }
[types.proposal]
tier  = "applied"
match = { directory = "Proposals" }
`

func testM(t *testing.T) model.Model {
	t.Helper()
	m, err := model.Parse([]byte(testModel))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func handbookPack() PackLayer {
	return PackLayer{Name: "handbook", File: ".cairn/packs/handbook/pack.toml", Items: []RawItem{
		{Kind: KindRule, Line: 3, Fields: map[string]any{"id": "pack-rule", "type": "pattern", "bar": "none", "forbid": "x"}},
		{Kind: KindHeader, Line: 9, Fields: map[string]any{"id": "owner-header", "key": "Owner", "bar": "structure"}},
	}}
}

func rule(id, bar, extra string) string {
	return "[[rule]]\nid = \"" + id + "\"\ntype = \"pattern\"\nbar = \"" + bar + "\"\nforbid = \"x\"\n" + extra + "\n"
}

func load(t *testing.T, files map[string]string) (Set, error) {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[Dir+"/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	return Load(fsys, testM(t), []PackLayer{handbookPack()})
}

func ids(items []Item) string {
	var s []string
	for _, it := range items {
		s = append(s, it.ID)
	}
	return strings.Join(s, ",")
}

func TestMergeProvenance(t *testing.T) {
	set, err := load(t, map[string]string{
		"universal.toml":       rule("a", "structure", "") + rule("b", "structure", "") + rule("c", "structure", ""),
		"tiers/canonical.toml": rule("b", "substance", "") + rule("d", "structure", ""),
		"standard.toml":        "[contract]\ntype = \"standard\"\ndisable = [\"a\"]\n" + rule("e", "structure", ""),
		"tiers/applied.toml":   rule("f", "structure", ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	std := set.For("standard")
	if got, want := ids(std.Items), "b,c,pack-rule,owner-header,d,e"; got != want {
		t.Fatalf("standard items = %s, want %s", got, want)
	}
	b, _ := std.Find(KindRule, "b")
	if b.Layer != "tier:canonical" || b.Bar != "substance" || b.File != Dir+"/tiers/canonical.toml" {
		t.Fatalf("b = %+v", b.Origin)
	}
	if got := ids(std.Shadowed); got != "b,a" {
		t.Fatalf("shadowed = %s", got)
	}
	b0, a := std.Shadowed[0], std.Shadowed[1]
	if a.Disabled == nil || a.Disabled.Layer != "type:standard" || a.Disabled.Line != 3 {
		t.Fatalf("a disabled-by = %+v", a.Disabled)
	}
	if b0.Replaced == nil || b0.Replaced.Layer != "tier:canonical" || b0.Layer != "universal" {
		t.Fatalf("b replaced-by = %+v", b0.Replaced)
	}
	p, _ := std.Find(KindRule, "pack-rule")
	if p.Layer != "pack:handbook" || p.Line != 3 {
		t.Fatalf("pack rule = %+v", p.Origin)
	}

	prop := set.For("proposal")
	if got, want := ids(prop.Items), "a,b,c,pack-rule,owner-header,f"; got != want {
		t.Fatalf("proposal items = %s, want %s", got, want)
	}
	// The fallback type has no tier layer.
	if got, want := ids(set.For("nonesuch").Items), "a,b,c,pack-rule,owner-header"; got != want {
		t.Fatalf("fallback items = %s, want %s", got, want)
	}
	if got := strings.Join(set.Types(), ","); got != "standard,proposal,document" {
		t.Fatalf("types = %s", got)
	}
}

func TestItemHash(t *testing.T) {
	base := rule("r", "structure", "message = \"one\"\nfix = \"f\"\nlevel = \"warning\"")
	hashOf := func(universal, std string) string {
		t.Helper()
		files := map[string]string{"universal.toml": universal}
		if std != "" {
			files["standard.toml"] = std
		}
		set, err := load(t, files)
		if err != nil {
			t.Fatal(err)
		}
		it, ok := set.For("standard").Find(KindRule, "r")
		if !ok {
			t.Fatal("rule r missing")
		}
		return it.Hash
	}
	h := hashOf(base, "")
	if !strings.HasPrefix(h, "sha256:") {
		t.Fatalf("hash = %s", h)
	}
	if got := hashOf("", "[contract]\ntype = \"standard\"\n"+base); got != h {
		t.Fatalf("moving the item to another file changed its hash: %s vs %s", got, h)
	}
	reworded := rule("r", "structure", "message = \"two\"\nfix = \"g\"\nlevel = \"error\"\ndescription = \"d\"")
	if got := hashOf(reworded, ""); got != h {
		t.Fatalf("message, fix, level or description changed the hash")
	}
	if got := hashOf(rule("r", "substance", "message = \"one\""), ""); got == h {
		t.Fatalf("changing bar left the hash unchanged")
	}
	if got := hashOf(rule("r", "structure", "max = 3"), ""); got == h {
		t.Fatalf("adding a key left the hash unchanged")
	}
}

func TestCriterionHash(t *testing.T) {
	crit := func(question string) string {
		return "[[criterion]]\nid = \"c\"\nquestion = \"" + question + "\"\nevidence = \"e\"\npass_anchor = \"p\"\nfail_anchor = \"f\"\nbar = \"substance\"\n"
	}
	hashOf := func(q string) string {
		set, err := load(t, map[string]string{"universal.toml": crit(q)})
		if err != nil {
			t.Fatal(err)
		}
		it, _ := set.For("standard").Find(KindCriterion, "c")
		return it.Hash
	}
	if hashOf("one?") == hashOf("two?") {
		t.Fatal("a reworded question did not change the hash")
	}
	first := hashOf("one?")
	if second := hashOf("one?"); first != second {
		t.Fatal("hash is not stable")
	}
}

// The section a criterion names is what the grader is shown, so it is in the
// item hash: adding it, or naming another, makes the stored verdicts stale.
func TestCriterionSectionIsInTheHash(t *testing.T) {
	crit := func(extra string) string {
		return "[[criterion]]\nid = \"c\"\nquestion = \"q\"\nevidence = \"e\"\npass_anchor = \"p\"\nfail_anchor = \"f\"\nbar = \"substance\"\n" + extra
	}
	hashOf := func(extra string) string {
		set, err := load(t, map[string]string{"universal.toml": crit(extra)})
		if err != nil {
			t.Fatal(err)
		}
		it, _ := set.For("standard").Find(KindCriterion, "c")
		return it.Hash
	}
	whole, scope, other := hashOf(""), hashOf("section = \"scope\"\n"), hashOf("section = \"requirements\"\n")
	if whole == scope || scope == other {
		t.Fatalf("hashes %s, %s and %s: the section is not in the hash", whole, scope, other)
	}
	if hashOf("section = \"scope\"\n") != scope {
		t.Fatal("the hash with a section is not stable")
	}
	// A description is still not in it.
	if hashOf("section = \"scope\"\ndescription = \"d\"\n") != scope {
		t.Fatal("a description changed the hash")
	}
}

// applies_when decides only whether the grader is asked, so it is not in the
// item hash: adding it, or changing its test, leaves the stored verdicts
// current. See docs/decisions.md#d14-how-is-a-criterion-not-applicable.
func TestCriterionAppliesWhenIsNotInTheHash(t *testing.T) {
	crit := func(extra string) string {
		return "[[criterion]]\nid = \"c\"\nquestion = \"q\"\nevidence = \"e\"\npass_anchor = \"p\"\nfail_anchor = \"f\"\nbar = \"substance\"\n" + extra
	}
	hashOf := func(extra string) string {
		t.Helper()
		set, err := load(t, map[string]string{"universal.toml": crit(extra)})
		if err != nil {
			t.Fatal(err)
		}
		it, _ := set.For("standard").Find(KindCriterion, "c")
		return it.Hash
	}
	without := hashOf("")
	for _, extra := range []string{
		"applies_when = { section = \"scope\" }\n",
		"applies_when = { find = 'p' }\n",
		"applies_when = { find = '(p|f)', scope = \"line\" }\n",
	} {
		if got := hashOf(extra); got != without {
			t.Errorf("%s changed the hash: %s, was %s", strings.TrimSpace(extra), got, without)
		}
	}
}

// The shape of applies_when is checked when the file is read, with the file,
// the line of the key and the key named.
func TestCriterionAppliesWhenShape(t *testing.T) {
	const crit = "[[criterion]]\nid = \"c\"\nquestion = \"q\"\nevidence = \"e\"\npass_anchor = \"p\"\nfail_anchor = \"f\"\nbar = \"substance\"\n"
	cases := []struct {
		name, line, want string
	}{
		{"both", `applies_when = { section = "scope", find = 'p' }`, "takes exactly one of section and find"},
		{"neither", `applies_when = { scope = "body" }`, "takes exactly one of section and find"},
		{"empty", `applies_when = {}`, "takes exactly one of section and find"},
		{"scope without find", `applies_when = { section = "scope", scope = "body" }`, "scope goes with find only"},
		{"not a table", `applies_when = "scope"`, "a criterion's applies_when is a table with section, or find and optionally scope"},
		{"find not a string", `applies_when = { find = 3 }`, "find must be a string"},
		{"section not a string", `applies_when = { section = ["scope"] }`, "section must be a string"},
		{"scope not a string", `applies_when = { find = 'p', scope = 1 }`, "scope must be a string"},
		{"unknown key", `applies_when = { find = 'p', question = "q" }`, "question: unknown key"},
		{"section not an id", `applies_when = { section = "Not An Id" }`, `section "Not An Id" is not a section id`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := load(t, map[string]string{"universal.toml": crit + tc.line + "\n"})
			want := "universal.toml:8: criterion.applies_when: " + tc.want
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want it to contain %q", err, want)
			}
		})
	}
}

func TestMetadataAndSections(t *testing.T) {
	set, err := load(t, map[string]string{
		"universal.toml": "[metadata]\nversion = { required = true, bar = \"structure\" }\nlast_updated = { bar = \"structure\" }\n",
		"standard.toml":  "[contract]\ntype = \"standard\"\npurpose = \"p\"\n[authoring]\ndirectory = \"Standards\"\n[[section]]\nid = \"scope\"\nmatch = [\"Scope\"]\nbar = \"structure\"\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	c := set.For("standard")
	if got := ids(c.Of(KindMetadata)); got != "version,last_updated" {
		t.Fatalf("metadata = %s", got)
	}
	if c.Purpose != "p" || c.Authoring.Directory != "Standards" || len(c.Of(KindSection)) != 1 {
		t.Fatalf("contract = %+v", c)
	}
	if set.For("proposal").Purpose != "" {
		t.Fatal("purpose inherited")
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"unknown key", map[string]string{"universal.toml": "[bogus]\nx = 1\n"}, "universal.toml:2: bogus.x: unknown key"},
		{"bad bar", map[string]string{"universal.toml": "\n" + rule("r", "gold", "")}, "universal.toml:5: rule.bar: \"gold\" is not a bar"},
		{"no bar", map[string]string{"universal.toml": "[[rule]]\nid = \"r\"\ntype = \"pattern\"\n"}, "rule.bar: is required"},
		{"duplicate", map[string]string{"universal.toml": rule("r", "structure", "") + rule("r", "structure", "")}, "rule \"r\" is defined twice"},
		{"disable nothing", map[string]string{"standard.toml": "[contract]\ntype = \"standard\"\ndisable = [\"ghost\"]\n"}, "standard.toml:3: contract.disable: no item \"ghost\""},
		{"disable and define", map[string]string{"universal.toml": rule("r", "structure", ""), "standard.toml": "[contract]\ndisable = [\"r\"]\n" + rule("r", "structure", "")}, "both disabled and defined"},
		{"type in universal", map[string]string{"universal.toml": "[contract]\ntype = \"x\"\n"}, "contract.type: only a type's own file"},
		{"wrong type", map[string]string{"standard.toml": "[contract]\ntype = \"proposal\"\n"}, "does not match the file name"},
		{"stray type file", map[string]string{"ghost.toml": ""}, "contracts/ghost.toml: \"ghost\" is not a type of cairn.toml"},
		{"stray tier file", map[string]string{"tiers/gold.toml": ""}, "tiers/gold.toml: \"gold\" is not a tier of tiers.order"},
		{"bad criterion key", map[string]string{"universal.toml": "[[criterion]]\nid = \"c\"\nquestion = \"q\"\nevidence = \"e\"\npass_anchor = \"p\"\nfail_anchor = \"f\"\nbar = \"substance\"\nextra = 1\n"}, "criterion.extra: unknown key"},
		{"criterion section not an id", map[string]string{"universal.toml": "[[criterion]]\nid = \"c\"\nquestion = \"q\"\nevidence = \"e\"\npass_anchor = \"p\"\nfail_anchor = \"f\"\nbar = \"substance\"\nsection = \"Not An Id\"\n"}, "universal.toml:8: criterion.section: Not An Id is not a section id"},
		{"criterion section not a string", map[string]string{"universal.toml": "[[criterion]]\nid = \"c\"\nquestion = \"q\"\nevidence = \"e\"\npass_anchor = \"p\"\nfail_anchor = \"f\"\nbar = \"substance\"\nsection = 3\n"}, "criterion.section: 3 is not a section id"},
		{"syntax", map[string]string{"universal.toml": "[[rule]\n"}, "universal.toml:2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := load(t, tc.files)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestErrorsNotRepeatedPerType(t *testing.T) {
	_, err := load(t, map[string]string{"universal.toml": "[contract]\ndisable = [\"ghost\"]\n"})
	if err == nil || strings.Count(err.Error(), "ghost") != 1 {
		t.Fatalf("error = %v", err)
	}
}

func TestPackProblems(t *testing.T) {
	m := testM(t)
	if _, err := Load(fstest.MapFS{}, m, nil); err == nil || !strings.Contains(err.Error(), `pack "handbook" is listed but was not loaded`) {
		t.Fatalf("missing pack: %v", err)
	}
	bad := handbookPack()
	bad.Items = append(bad.Items, RawItem{Kind: KindRule, Line: 20, Fields: map[string]any{"id": "x", "type": "pattern", "bar": "gold"}})
	_, err := Load(fstest.MapFS{}, m, []PackLayer{bad})
	if err == nil || !strings.Contains(err.Error(), "pack.toml:20: rule.bar") {
		t.Fatalf("bad pack item: %v", err)
	}
}

func TestFixture(t *testing.T) {
	root := os.DirFS("../../testdata/handbook")
	m, err := model.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture lists the handbook pack. The pack package reads it and
	// imports this one, so the test passes the layer without its items.
	set, err := Load(root, m, []PackLayer{{Name: "handbook", File: ".cairn/packs/handbook/pack.toml"}})
	if err != nil {
		t.Fatal(err)
	}

	std := set.For("standard")
	if got := ids(std.Of(KindSection)); got != "scope,values,requirements" {
		t.Fatalf("standard sections = %s", got)
	}
	// The type's metadata replaces the universal one.
	v, _ := std.Find(KindMetadata, "version")
	if v.Layer != "type:standard" {
		t.Fatalf("version from %s", v.Layer)
	}
	var shadowed *Item
	for i := range std.Shadowed {
		if std.Shadowed[i].ID == "version" {
			shadowed = &std.Shadowed[i]
		}
	}
	if shadowed == nil || shadowed.Layer != "universal" || shadowed.Replaced.Layer != "type:standard" {
		t.Fatalf("version shadowed = %+v", shadowed)
	}
	if _, ok := std.Find(KindCriterion, "reusable"); !ok {
		t.Fatal("the canonical tier criterion is missing from standard")
	}
	if _, ok := std.Find(KindRule, "placeholder"); !ok {
		t.Fatal("the universal placeholder rule is missing from standard")
	}

	prop := set.For("proposal")
	if _, ok := prop.Find(KindRule, "paragraph-length"); ok {
		t.Fatal("proposal should disable paragraph-length")
	}
	if len(prop.Shadowed) != 1 || prop.Shadowed[0].Disabled == nil {
		t.Fatalf("proposal shadowed = %+v", prop.Shadowed)
	}
	if _, ok := set.For("value").Find(KindRule, "paragraph-length"); !ok {
		t.Fatal("a type without a file inherits the universal rules")
	}
	if n := len(set.For("document").Of(KindCriterion)); n > 4 {
		t.Fatalf("universal holds %d criteria, at most four", n)
	}
}
