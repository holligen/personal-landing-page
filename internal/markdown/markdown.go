package markdown

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

var (
	inlineCodeRe = regexp.MustCompile("`([^`]+)`")
	linkRe       = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	boldRe       = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	italicRe     = regexp.MustCompile(`\*([^*]+)\*`)
	orderedRe    = regexp.MustCompile(`^\d+\.\s+(.*)$`)
)

// Render converts a subset of Markdown into safe, XSS-resistant HTML.
// All raw HTML is escaped prior to formatting, and link URLs are restricted
// to http://, https://, mailto:, and relative paths starting with "/".
func Render(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(src, "\n")

	var out strings.Builder
	var para []string
	var inCode bool
	var codeBuf []string
	var listType string // "", "ul", "ol"

	flushPara := func() {
		if len(para) == 0 {
			return
		}
		out.WriteString("<p>")
		out.WriteString(renderInline(strings.Join(para, " ")))
		out.WriteString("</p>\n")
		para = nil
	}

	closeList := func() {
		if listType != "" {
			out.WriteString("</" + listType + ">\n")
			listType = ""
		}
	}

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)

		if strings.HasPrefix(trimmed, "```") {
			flushPara()
			closeList()
			if !inCode {
				inCode = true
				codeBuf = nil
			} else {
				inCode = false
				out.WriteString("<pre><code>")
				out.WriteString(html.EscapeString(strings.Join(codeBuf, "\n")))
				out.WriteString("</code></pre>\n")
			}
			continue
		}

		if inCode {
			codeBuf = append(codeBuf, rawLine)
			continue
		}

		if trimmed == "" {
			flushPara()
			closeList()
			continue
		}

		if trimmed == "---" || trimmed == "***" {
			flushPara()
			closeList()
			out.WriteString("<hr>\n")
			continue
		}

		if level, heading, ok := parseHeading(trimmed); ok {
			flushPara()
			closeList()
			tag := "h" + strconv.Itoa(level)
			out.WriteString("<" + tag + ">")
			out.WriteString(renderInline(heading))
			out.WriteString("</" + tag + ">\n")
			continue
		}

		if strings.HasPrefix(trimmed, "> ") {
			flushPara()
			closeList()
			out.WriteString("<blockquote><p>")
			out.WriteString(renderInline(strings.TrimPrefix(trimmed, "> ")))
			out.WriteString("</p></blockquote>\n")
			continue
		}

		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			flushPara()
			if listType != "ul" {
				closeList()
				listType = "ul"
				out.WriteString("<ul>\n")
			}
			out.WriteString("<li>")
			out.WriteString(renderInline(trimmed[2:]))
			out.WriteString("</li>\n")
			continue
		}

		if m := orderedRe.FindStringSubmatch(trimmed); m != nil {
			flushPara()
			if listType != "ol" {
				closeList()
				listType = "ol"
				out.WriteString("<ol>\n")
			}
			out.WriteString("<li>")
			out.WriteString(renderInline(m[1]))
			out.WriteString("</li>\n")
			continue
		}

		closeList()
		para = append(para, trimmed)
	}

	if inCode {
		out.WriteString("<pre><code>")
		out.WriteString(html.EscapeString(strings.Join(codeBuf, "\n")))
		out.WriteString("</code></pre>\n")
	}
	flushPara()
	closeList()

	return out.String()
}

func parseHeading(line string) (int, string, bool) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level >= 1 && level <= 4 && len(line) > level && line[level] == ' ' {
		return level, strings.TrimSpace(line[level+1:]), true
	}
	return 0, "", false
}

func renderInline(s string) string {
	// Escape all raw HTML first so no untrusted tags can survive.
	escaped := html.EscapeString(s)

	// Extract inline code spans to protect them from bold/italic/link parsing.
	var codeSpans []string
	escaped = inlineCodeRe.ReplaceAllStringFunc(escaped, func(match string) string {
		inner := match[1 : len(match)-1]
		idx := len(codeSpans)
		codeSpans = append(codeSpans, "<code>"+inner+"</code>")
		return "\x00CODE" + strconv.Itoa(idx) + "\x00"
	})

	// Extract links into placeholders so asterisks in URLs are never mangled by bold/italic.
	var linkSpans []string
	escaped = linkRe.ReplaceAllStringFunc(escaped, func(match string) string {
		m := linkRe.FindStringSubmatch(match)
		if len(m) != 3 {
			return match
		}
		label, url := formatEmphasis(m[1]), m[2]
		if !IsSafeURL(url) {
			return label
		}
		attrs := `href="` + url + `"`
		lowerURL := strings.ToLower(url)
		if strings.HasPrefix(lowerURL, "http://") || strings.HasPrefix(lowerURL, "https://") {
			attrs += ` target="_blank" rel="noopener noreferrer"`
		}
		idx := len(linkSpans)
		linkSpans = append(linkSpans, `<a `+attrs+`>`+label+`</a>`)
		return "\x00LINK" + strconv.Itoa(idx) + "\x00"
	})

	escaped = formatEmphasis(escaped)

	for idx, span := range linkSpans {
		escaped = strings.ReplaceAll(escaped, "\x00LINK"+strconv.Itoa(idx)+"\x00", span)
	}
	for idx, span := range codeSpans {
		escaped = strings.ReplaceAll(escaped, "\x00CODE"+strconv.Itoa(idx)+"\x00", span)
	}

	return escaped
}

func formatEmphasis(s string) string {
	s = boldRe.ReplaceAllString(s, "<strong>$1</strong>")
	s = italicRe.ReplaceAllString(s, "<em>$1</em>")
	return s
}

// IsSafeURL returns true for http://, https://, mailto:, and single-slash relative paths.
func IsSafeURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "mailto:") ||
		(strings.HasPrefix(lower, "/") && !strings.HasPrefix(lower, "//"))
}
