package agentserver

// The cases are pathspec 1.1.1's answers: each expectation was made by running
// PathSpec.from_lines("gitwildmatch", lines).match_file(path) in Python.

import (
	"slices"
	"testing"
)

var gitWildMatchCases = []struct {
	lines []string
	// matched are the paths of gitWildMatchPaths the spec ignores.
	matched []string
}{
	{[]string{"foo"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c"}},
	{[]string{"foo/"}, []string{"foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo/", "a/b/foo/c"}},
	{[]string{"/foo"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt"}},
	{[]string{"/foo/"}, []string{"foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt"}},
	{[]string{"foo/bar"}, []string{"foo/bar", "foo/bar/", "foo/bar/baz.txt"}},
	{[]string{"foo/bar/"}, []string{"foo/bar/", "foo/bar/baz.txt"}},
	{[]string{"foo/*"}, []string{"foo/bar", "foo/bar/", "foo/bar/baz.txt"}},
	{[]string{"foo/**"}, []string{"foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt"}},
	{[]string{"**/foo"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c"}},
	{[]string{"**/foo/"}, []string{"foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo/", "a/b/foo/c"}},
	{[]string{"a/**/foo"}, []string{"a/foo", "a/foo/", "a/b/foo/c"}},
	{[]string{"a/**/b"}, []string{"a/b/foo/c", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"**"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar", "bar/", "a/bar/", "baz.txt", "a.log", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", ".hidden", "x/.hidden/y", "data1", "dataA", "data/", "a b", "a#b", "#x", "!x", "x[1]", "x]", "a-b", "a\\b", "abc", "ABC", "é", "/lead", "./lead", "lead", "fooo", "xfoo", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"**/"}, []string{"foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar/", "a/bar/", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", "x/.hidden/y", "data/", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"*"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar", "bar/", "a/bar/", "baz.txt", "a.log", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", ".hidden", "x/.hidden/y", "data1", "dataA", "data/", "a b", "a#b", "#x", "!x", "x[1]", "x]", "a-b", "a\\b", "abc", "ABC", "é", "/lead", "./lead", "lead", "fooo", "xfoo", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"*/"}, []string{"foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar/", "a/bar/", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", "x/.hidden/y", "data/", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"/"}, []string{}},
	{[]string{"/*"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar", "bar/", "a/bar/", "baz.txt", "a.log", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", ".hidden", "x/.hidden/y", "data1", "dataA", "data/", "a b", "a#b", "#x", "!x", "x[1]", "x]", "a-b", "a\\b", "abc", "ABC", "é", "/lead", "./lead", "lead", "fooo", "xfoo", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"/**"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar", "bar/", "a/bar/", "baz.txt", "a.log", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", ".hidden", "x/.hidden/y", "data1", "dataA", "data/", "a b", "a#b", "#x", "!x", "x[1]", "x]", "a-b", "a\\b", "abc", "ABC", "é", "/lead", "./lead", "lead", "fooo", "xfoo", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"**/**"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar", "bar/", "a/bar/", "baz.txt", "a.log", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", ".hidden", "x/.hidden/y", "data1", "dataA", "data/", "a b", "a#b", "#x", "!x", "x[1]", "x]", "a-b", "a\\b", "abc", "ABC", "é", "/lead", "./lead", "lead", "fooo", "xfoo", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"**/**/"}, []string{"foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar/", "a/bar/", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", "x/.hidden/y", "data/", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"a/**/**/b"}, []string{"a/b/foo/c", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"*.log"}, []string{"a.log", "dir/a.log", "dir/sub/a.log"}},
	{[]string{"dir/*.log"}, []string{"dir/a.log"}},
	{[]string{"**/*.log"}, []string{"a.log", "dir/a.log", "dir/sub/a.log"}},
	{[]string{"/*.log"}, []string{"a.log"}},
	{[]string{"dir/**/*.log"}, []string{"dir/a.log", "dir/sub/a.log"}},
	{[]string{"data[0-9]"}, []string{"data1"}},
	{[]string{"data[!0-9]"}, []string{"dataA", "data/"}},
	{[]string{"data[^0-9]"}, []string{"dataA", "data/"}},
	{[]string{"x[[]1]"}, []string{"x[1]"}},
	{[]string{"x\\[1\\]"}, []string{"x[1]"}},
	{[]string{"x[]]"}, []string{"x]"}},
	{[]string{"[!]]x"}, []string{"#x", "!x"}},
	{[]string{"a[-]b"}, []string{"a-b"}},
	{[]string{"a[a-]b"}, []string{"a-b"}},
	{[]string{"a[\\\\]b"}, []string{"a\\b"}},
	{[]string{"a[\\]b"}, []string{"a\\b"}},
	{[]string{"data[0-9"}, []string{}},
	{[]string{"["}, []string{}},
	{[]string{"x[[:digit:]]"}, []string{}},
	{[]string{"a?c"}, []string{"abc"}},
	{[]string{"a??"}, []string{"a b", "a#b", "a-b", "a\\b", "abc"}},
	{[]string{"\\#x"}, []string{"#x"}},
	{[]string{"#x"}, []string{}},
	{[]string{"\\!x"}, []string{"!x"}},
	{[]string{"!x"}, []string{}},
	{[]string{"a\\ b"}, []string{"a b"}},
	{[]string{"a b  "}, []string{"a b"}},
	{[]string{"a b\\ "}, []string{}},
	{[]string{"  foo"}, []string{}},
	{[]string{"foo", "!foo/bar"}, []string{"foo", "foo/", "a/foo", "a/foo/", "a/b/foo/c"}},
	{[]string{"*", "!foo"}, []string{"bar", "bar/", "a/bar/", "baz.txt", "a.log", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", ".hidden", "x/.hidden/y", "data1", "dataA", "data/", "a b", "a#b", "#x", "!x", "x[1]", "x]", "a-b", "a\\b", "abc", "ABC", "é", "/lead", "./lead", "lead", "fooo", "xfoo", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"*", "!foo/", "foo/bar"}, []string{"foo", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "bar", "bar/", "a/bar/", "baz.txt", "a.log", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", ".hidden", "x/.hidden/y", "data1", "dataA", "data/", "a b", "a#b", "#x", "!x", "x[1]", "x]", "a-b", "a\\b", "abc", "ABC", "é", "/lead", "./lead", "lead", "fooo", "xfoo", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}},
	{[]string{"foo/", "!foo/bar/"}, []string{"foo/", "foo/bar", "a/foo/", "a/b/foo/c"}},
	{[]string{"!foo", "foo"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c"}},
	{[]string{"dir", "!dir/sub/", "*.log"}, []string{"a.log", "dir/a.log", "dir/sub/a.log", "dir/"}},
	{[]string{"É"}, []string{}},
	{[]string{"é"}, []string{"é"}},
	{[]string{"lead"}, []string{"/lead", "./lead", "lead"}},
	{[]string{"./lead"}, []string{}},
	{[]string{".*"}, []string{".hidden", "x/.hidden/y"}},
	{[]string{".hidden/"}, []string{"x/.hidden/y"}},
	{[]string{"fo*"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "fooo", "foo.txt/"}},
	{[]string{"*oo"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "fooo", "xfoo"}},
	{[]string{"f*o"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "fooo"}},
	{[]string{"**foo"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "xfoo"}},
	{[]string{"foo**"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "fooo", "foo.txt/"}},
	{[]string{"a/**b"}, []string{"a/b/foo/c", "a/b/c/d", "a/b"}},
	{[]string{"a**/b"}, []string{"a/b/foo/c", "a/b/c/d", "a/b"}},
	{[]string{"foo/**/"}, []string{"foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt"}},
	{[]string{"", "  ", "foo", "#c"}, []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c"}},
	{[]string{"a.b"}, []string{}},
	{[]string{"a+b"}, []string{}},
	{[]string{"(foo)"}, []string{}},
	{[]string{"a|b"}, []string{}},
	{[]string{"^foo$"}, []string{}},
	{[]string{"x[1-]"}, []string{}},
	{[]string{"[a-c]bc"}, []string{"abc"}},
	{[]string{"[A-Z]BC"}, []string{"ABC"}},
	{[]string{"a\\-b"}, []string{"a-b"}},
	{[]string{"foo/./bar"}, []string{}},
	{[]string{"foo//bar"}, []string{}},
}

var gitWildMatchPaths = []string{"foo", "foo/", "foo/bar", "foo/bar/", "foo/bar/baz.txt", "a/foo", "a/foo/", "a/b/foo/c", "bar", "bar/", "a/bar/", "baz.txt", "a.log", "dir/a.log", "dir/sub/a.log", "dir/", "dir/sub/", ".hidden", "x/.hidden/y", "data1", "dataA", "data/", "a b", "a#b", "#x", "!x", "x[1]", "x]", "a-b", "a\\b", "abc", "ABC", "é", "/lead", "./lead", "lead", "fooo", "xfoo", "foo.txt/", "a/b/c/d", "a/x/b", "a/b"}

var gitWildMatchErrors = []struct {
	lines []string
	want  string
}{
	{[]string{"!"}, "Invalid git pattern: '!'"},
	{[]string{"foo\\"}, "Invalid git pattern: 'foo\\\\'"},
	{[]string{"ok", "!"}, "Invalid git pattern: '!'"},
	{[]string{"a/b\\"}, "Invalid git pattern: 'a/b\\\\'"},
}

func TestGitWildMatchMatchesPathspec(t *testing.T) {
	for _, test := range gitWildMatchCases {
		spec, err := newGitWildMatchSpec(test.lines)
		if err != nil {
			t.Errorf("newGitWildMatchSpec(%q): %v", test.lines, err)
			continue
		}
		matched := []string{}
		for _, path := range gitWildMatchPaths {
			if spec.matchFile(path) {
				matched = append(matched, path)
			}
		}
		if !slices.Equal(matched, test.matched) {
			t.Errorf("patterns %q match\n%q\nwant\n%q", test.lines, matched, test.matched)
		}
	}
}

func TestGitWildMatchRejectsWhatPathspecRejects(t *testing.T) {
	for _, test := range gitWildMatchErrors {
		_, err := newGitWildMatchSpec(test.lines)
		if err == nil || err.Error() != test.want {
			t.Errorf("newGitWildMatchSpec(%q) error = %v; want %q", test.lines, err, test.want)
		}
	}
}
