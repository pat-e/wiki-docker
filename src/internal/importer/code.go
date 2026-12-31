package importer

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Languages the editor's highlighter knows (src/frontend/src/editor/languages.ts).
var codeLanguages = map[string]bool{
	"bash": true, "c": true, "cpp": true, "csharp": true, "css": true, "diff": true, "dockerfile": true,
	"go": true, "graphql": true, "http": true, "ini": true, "java": true, "javascript": true, "json": true,
	"kotlin": true, "less": true, "lua": true, "makefile": true, "markdown": true, "nginx": true,
	"objectivec": true, "perl": true, "php": true, "php-template": true, "plaintext": true, "powershell": true,
	"python": true, "python-repl": true, "r": true, "ruby": true, "rust": true, "scss": true, "shell": true,
	"sql": true, "swift": true, "typescript": true, "vbnet": true, "wasm": true, "xml": true, "yaml": true,
}

var codeAliases = map[string]string{
	"js": "javascript", "jsx": "javascript", "jscript": "javascript", "ts": "typescript", "tsx": "typescript",
	"py": "python", "sh": "bash", "zsh": "bash", "console": "shell", "yml": "yaml", "html": "xml", "svg": "xml",
	"xhtml": "xml", "xslt": "xml", "html/xml": "xml", "toml": "ini", "conf": "ini", "md": "markdown",
	"rs": "rust", "rb": "ruby", "kt": "kotlin", "cs": "csharp", "c#": "csharp", "c-sharp": "csharp",
	"c++": "cpp", "docker": "dockerfile", "ps": "powershell", "ps1": "powershell", "golang": "go",
	"text": "plaintext", "txt": "plaintext", "plain": "plaintext", "none": "plaintext", "patch": "diff",
	"vb": "vbnet", "javafx": "java",
}

// canonicalLanguage returns the highlighter's name for a language, or "" when it has none.
func canonicalLanguage(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if alias, ok := codeAliases[name]; ok {
		name = alias
	}
	if codeLanguages[name] {
		return name
	}
	return ""
}

var brushRe = regexp.MustCompile(`\bbrush:\s*([^;\s]+)`)

// codeLanguage reads the language of a code element from its own markup and that of its code children.
func codeLanguage(n *html.Node) string {
	candidates := []*html.Node{n}
	candidates = append(candidates, findAll(n, func(c *html.Node) bool { return c.Data == "code" })...)
	if n.Parent != nil {
		candidates = append(candidates, n.Parent)
	}
	for _, c := range candidates {
		for _, params := range []string{attr(c, "data-syntaxhighlighter-params"), attr(c, "class")} {
			if m := brushRe.FindStringSubmatch(params); m != nil {
				return canonicalLanguage(m[1])
			}
		}
		if lang := canonicalLanguage(attr(c, "data-language")); lang != "" {
			return lang
		}
	}
	for _, c := range candidates {
		for _, class := range strings.Fields(attr(c, "class")) {
			name, prefixed := strings.CutPrefix(class, "language-")
			if !prefixed {
				name, prefixed = strings.CutPrefix(class, "lang-")
			}
			// A bare class such as "bash" or "sql" names the language too; "code", "wiki" and friends don't.
			if lang := canonicalLanguage(name); lang != "" && (prefixed || (name != "code" && name != "r" && name != "c")) {
				return lang
			}
		}
	}
	return ""
}

// codeText is the text of a code element with its line breaks, without line numbers.
func codeText(root *html.Node) string {
	var b strings.Builder
	breakPending := false
	write := func(s string) {
		if s == "" {
			return
		}
		if breakPending && !strings.HasPrefix(s, "\n") && b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte('\n')
		}
		breakPending = false
		b.WriteString(s)
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			write(n.Data)
		case html.ElementNode:
			if hasClass(n, "gutter") || hasClass(n, "linenumber") || hasClass(n, "hidden") || n.Data == "script" || n.Data == "style" {
				return
			}
			if n.Data == "br" {
				breakPending = false
				b.WriteByte('\n')
				return
			}
			block := n != root && (n.Data == "li" || n.Data == "div" || n.Data == "p" || n.Data == "tr")
			if block {
				breakPending = true
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			if block {
				breakPending = true
			}
		}
	}
	walk(root)
	return cleanCode(b.String())
}

// highlighterText joins the lines of a rendered SyntaxHighlighter table, leaving out its line numbers.
func highlighterText(root *html.Node) string {
	lines := findAll(root, func(n *html.Node) bool {
		return hasClass(n, "line") && findAncestor(n, root, func(a *html.Node) bool { return hasClass(a, "gutter") }) == nil
	})
	if len(lines) == 0 {
		return codeText(root)
	}
	text := make([]string, len(lines))
	for i, line := range lines {
		text[i] = textContent(line)
	}
	return cleanCode(strings.Join(text, "\n"))
}

func cleanCode(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u00a0", " ", "\x00", "").Replace(s)
	return strings.TrimRight(strings.TrimLeft(s, "\n"), " \t\n")
}

func codeBlock(text, language string) *Node {
	n := &Node{Type: "codeBlock", Attrs: map[string]any{"language": nil}}
	if language != "" {
		n.Attrs["language"] = language
	}
	if text != "" {
		n.Content = []*Node{textNode(text)}
	}
	return n
}
