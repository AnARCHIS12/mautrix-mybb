// Package format converts between MyCode (BBCode) and Matrix message formats.
package format

import (
	"html"
	"regexp"
	"strings"
)

var (
	codeRe = regexp.MustCompile(`(?is)\[(?:code|php)\](.*?)\[/(?:code|php)\]`)
	// One pass over both forms, so that a produced link is never rewritten.
	linkRe  = regexp.MustCompile(`(?is)\[url=(?:&#34;|&#39;)?(.*?)(?:&#34;|&#39;)?\](.*?)\[/url\]|\[(?:url|img)(?:=[^\]]*)?\](.*?)\[/(?:url|img)\]`)
	quoteRe = regexp.MustCompile(`(?is)\[quote(?:=(?:&#39;|&#34;)?(.*?)(?:&#39;|&#34;)?(?: pid=[^\]]*)?)?\]`)
	stripRe = regexp.MustCompile(`(?i)\[/?(?:color|size|font|align|list|video|email|attachment)(?:=[^\]]*)?\]`)
	simple  = []struct{ tag, html string }{{"b", "strong"}, {"i", "em"}, {"u", "u"}, {"s", "del"}}
)

// HTML renders MyCode for Matrix. The whole input is escaped first: only the tags
// produced here can end up in the result.
func HTML(message string) string {
	text := html.EscapeString(strings.ReplaceAll(strings.ReplaceAll(message, "\r\n", "\n"), "\x00", ""))
	var blocks []string
	text = codeRe.ReplaceAllStringFunc(text, func(m string) string {
		blocks = append(blocks, "<pre><code>"+strings.Trim(codeRe.FindStringSubmatch(m)[1], "\n")+"</code></pre>")
		return "\x00"
	})
	text = linkRe.ReplaceAllStringFunc(text, func(m string) string {
		parts := linkRe.FindStringSubmatch(m)
		if parts[3] != "" {
			return link(parts[3], parts[3])
		}
		return link(parts[1], parts[2])
	})
	for _, s := range simple {
		text = balanced(text, "["+s.tag+"]", "[/"+s.tag+"]", "<"+s.html+">", "</"+s.html+">")
	}
	text = quotes(stripRe.ReplaceAllString(text, ""))
	text = strings.ReplaceAll(strings.ReplaceAll(text, "[*]", "• "), "\n", "<br>")
	for _, block := range blocks {
		text = strings.Replace(text, "\x00", block, 1)
	}
	return text
}

func link(target, label string) string {
	lower := strings.ToLower(target)
	if strings.ContainsAny(target, " \t\n[<\x00") || (!strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://")) {
		return label
	}
	return `<a href="` + target + `">` + label + `</a>`
}

// balanced converts a tag pair only when openings and closings match.
func balanced(text, open, end, htmlOpen, htmlEnd string) string {
	lower := strings.ToLower(text)
	if strings.Count(lower, open) != strings.Count(lower, end) {
		return text
	}
	re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(open) + "|" + regexp.QuoteMeta(end))
	return re.ReplaceAllStringFunc(text, func(m string) string {
		if strings.EqualFold(m, open) {
			return htmlOpen
		}
		return htmlEnd
	})
}

func quotes(text string) string {
	end := regexp.MustCompile(`(?i)\[/quote\]`)
	if len(quoteRe.FindAllString(text, -1)) != len(end.FindAllString(text, -1)) {
		return text
	}
	text = quoteRe.ReplaceAllStringFunc(text, func(m string) string {
		if author := quoteRe.FindStringSubmatch(m)[1]; author != "" {
			return "<blockquote><strong>" + author + "</strong><br>"
		}
		return "<blockquote>"
	})
	return end.ReplaceAllString(text, "</blockquote>")
}

var anyTagRe = regexp.MustCompile(`(?i)\[/?(?:b|i|u|s|url|img|quote|code|php|color|size|font|align|list|video|email)(?:=[^\]]*)?\]`)

// Plain is the fallback body of a Matrix message.
func Plain(message string) string {
	return strings.TrimSpace(anyTagRe.ReplaceAllString(strings.ReplaceAll(message, "\r\n", "\n"), ""))
}

// FromMatrix removes the quoted fallback Matrix clients add in front of replies.
func FromMatrix(body string, isReply bool) string {
	if isReply && strings.HasPrefix(body, "> ") {
		if _, rest, found := strings.Cut(body, "\n\n"); found {
			body = rest
		}
	}
	return strings.TrimSpace(body)
}

// Name makes a display name safe to write inside a MyCode tag.
func Name(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '[' || r == ']' || r < 32 {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 60 {
		name = string(runes[:60])
	}
	return strings.TrimSpace(name)
}
