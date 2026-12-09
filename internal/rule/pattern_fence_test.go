package rule_test

import (
	"fmt"
	"testing"

	"github.com/rfizzle/cairn/internal/rule"
)

// fenceContract holds each pattern rule twice: as written, and with code = true.
func fenceContract() string {
	r := func(id, extra string) string {
		return fmt.Sprintf("[[rule]]\nid = %q\ntype = \"pattern\"\n%s\nbar = \"none\"\n", id, extra)
	}
	return "[contract]\ntype = \"standard\"\n[[section]]\nid = \"rules\"\nmatch = \"Rules\"\nbar = \"none\"\n" +
		r("todo", "forbid = 'TODO'") +
		r("todo-code", "forbid = 'TODO'\ncode = true") +
		r("todo-line", "scope = \"line\"\nforbid = 'TODO'") +
		r("todo-line-code", "scope = \"line\"\nforbid = 'TODO'\ncode = true") +
		r("todo-rules", "scope = \"sections:rules\"\nforbid = 'TODO'") +
		r("words", "max = { words = 3 }") +
		r("words-code", "max = { words = 3 }\ncode = true") +
		r("words-line", "scope = \"line\"\nmax = { words = 3 }") +
		r("words-line-code", "scope = \"line\"\nmax = { words = 3 }\ncode = true") +
		r("find", "find = 'TODO'") +
		r("find-code", "find = 'TODO'\ncode = true")
}

func TestPatternFencedCode(t *testing.T) {
	const p = "Standards/Review.md"
	check := func(t *testing.T, doc, id string, want ...string) {
		t.Helper()
		e := prepare(t, corpusFiles(map[string]string{"standard.toml": fenceContract()}, map[string]string{p: doc}), rule.Options{})
		expect(t, ruleTexts(t, e, "standard", id, p), want...)
	}

	t.Run("default skips a fence, code matches it, text after it keeps its line", func(t *testing.T) {
		doc := "# R\n\n## Rules\n\n```go\n// TODO inside\n```\n\nTODO outside.\n"
		check(t, doc, "todo", `9 Rules: Found "TODO".`)
		check(t, doc, "todo-code", `6 Rules: Found "TODO".`, `9 Rules: Found "TODO".`)
		check(t, doc, "todo-rules", `9 Rules: Found "TODO".`)
	})
	t.Run("tilde fence and a longer closing fence", func(t *testing.T) {
		doc := "# R\n\n## Rules\n\n~~~text extra info\nTODO\n~~~~\n\nTODO\n"
		check(t, doc, "todo", `9 Rules: Found "TODO".`)
	})
	t.Run("a shorter or different fence does not close", func(t *testing.T) {
		doc := "# R\n\n## Rules\n\n````\nTODO a\n```\nTODO b\n~~~\nTODO c\n````\n\nTODO d\n"
		check(t, doc, "todo", `13 Rules: Found "TODO".`)
	})
	t.Run("an unclosed fence runs to the end of the document", func(t *testing.T) {
		doc := "# R\n\nTODO lead.\n\n## Rules\n\n```\nTODO\n\n## Not a heading\nTODO\n"
		check(t, doc, "todo", `3 : Found "TODO".`)
		check(t, doc, "todo-code", `3 : Found "TODO".`, `8 Rules: Found "TODO".`, `11 Rules: Found "TODO".`)
	})
	t.Run("line scope skips fence lines too", func(t *testing.T) {
		doc := "# R\n\n## Rules\n\n```go TODO\nTODO\n```\nTODO\n"
		check(t, doc, "todo-line", `8 Rules: Found "TODO".`)
		check(t, doc, "todo-line-code", `5 Rules: Found "TODO".`, `6 Rules: Found "TODO".`, `8 Rules: Found "TODO".`)
	})
	t.Run("an indented code block is still matched", func(t *testing.T) {
		doc := "# R\n\n## Rules\n\n    TODO indented\n"
		check(t, doc, "todo", `5 Rules: Found "TODO".`)
	})
	t.Run("a fence in a list item or block quote is not a fence", func(t *testing.T) {
		doc := "# R\n\n## Rules\n\n- item\n    ```\n    TODO\n    ```\n> ```\n> TODO\n> ```\n"
		check(t, doc, "todo", `7 Rules: Found "TODO".`, `10 Rules: Found "TODO".`)
	})
	t.Run("max words counts no fenced text", func(t *testing.T) {
		doc := "# R\n\n## Rules\n\n```\none two three four five six\n```\n\nfour words are here.\n"
		check(t, doc, "words", `9 Rules: The paragraph has 4 words, over 3.`)
		check(t, doc, "words-code", `9 Rules: The paragraph has 4 words, over 3.`) // paragraphs hold no fence
		check(t, doc, "words-line", `9 Rules: The line has 4 words, over 3.`)
		check(t, doc, "words-line-code", `6 Rules: The line has 6 words, over 3.`, `9 Rules: The line has 4 words, over 3.`)
	})
	t.Run("find ignores a fence unless code is set", func(t *testing.T) {
		doc := "# R\n\n## Rules\n\n```\nTODO\n```\n"
		check(t, doc, "find", "4 : Nothing in the body matches TODO.")
		check(t, doc, "find-code")
	})
}
