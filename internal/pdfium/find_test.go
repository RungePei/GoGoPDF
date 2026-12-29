package pdfium

import "testing"

// TestCollapseSpace covers the page text a result list shows: every run of
// whitespace, including the line breaks PDFium returns, becomes one space, and
// a run at either end stays as one space so it still separates the text from
// the match beside it.
func TestCollapseSpace(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{"empty", "", ""},
		{"plain", "plain text", "plain text"},
		{"newline", "two\nlines", "two lines"},
		{"run", "a \t\n  b", "a b"},
		{"leading", "\n matched", " matched"},
		{"trailing", "matched \n", "matched "},
		{"all space", " \n\t", " "},
		{"ideographic space", "中\u3000文", "中 文"},
	} {
		if got := collapseSpace(tc.in); got != tc.want {
			t.Errorf("%s: collapseSpace(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

// TestUTF16Units checks the text index arithmetic of the regular-expression
// path: a character outside the basic plane counts as two UTF-16 units, as
// FPDFText_GetText counts the page text.
func TestUTF16Units(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"中", 1},
		{"😀", 2},
		{"a😀b", 4},
	} {
		if got := utf16Units(tc.in); got != tc.want {
			t.Errorf("utf16Units(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
