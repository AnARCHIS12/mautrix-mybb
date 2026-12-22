package forum

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Reading through the pages, for people who have an account but no database access.
// It relies on the identifiers MyBB's own scripts use (tid_N, post_N, pid_N), which
// themes normally keep.

var (
	forumLinkRe = regexp.MustCompile(`(?:forumdisplay\.php\?fid=|/forum-|^forum-)(\d+)(?:\.html)?$`)
	userLinkRe  = regexp.MustCompile(`(?:[?&]uid=|user-)(\d+)`)
)

// WebThread is a line of a forum's first page. Mark changes when somebody posts.
type WebThread struct {
	ID          int64
	Title, Mark string
}

type WebPost struct {
	ID, AuthorID         int64
	Author, Avatar, Hash string
	HTML, Text           string
	Files                []int64 // attachments
}

// WebPage is one page of a thread.
type WebPage struct {
	Title  string
	Number int
	Posts  []WebPost
	Poll   *Poll
	First  bool // earlier pages down to the first one were gathered in front
}

// Page fetches a page as the logged in member. A guest answer means the session ended.
func (s *Session) Page(ctx context.Context, path string) (*html.Node, error) {
	page, err := s.do(ctx, http.MethodGet, path, nil)
	// MyBB drops the cookie of a key it no longer accepts, whatever the page then shows.
	if !loggedInRe.MatchString(page) || (err == nil && s.Token() == "") {
		if err != nil && !strings.Contains(err.Error(), "HTTP 403") {
			return nil, err
		}
		return nil, ErrLoggedOut
	}
	if err != nil {
		return nil, &Refusal{Reason: reason(page)}
	}
	return html.Parse(strings.NewReader(page))
}

// Forums lists what the account sees on the front page, categories left out.
func (s *Session) Forums(ctx context.Context) (title string, forums []Forum, err error) {
	doc, err := s.Page(ctx, "index.php")
	if err != nil {
		return "", nil, err
	}
	title, forums = parseIndex(doc)
	return title, forums, nil
}

func parseIndex(doc *html.Node) (title string, forums []Forum) {
	seen := map[int64]bool{}
	for n := range doc.Descendants() {
		if n.DataAtom == atom.Title && title == "" {
			title = textOf(n)
		}
		if n.DataAtom != atom.A || within(n, "thead") {
			continue
		}
		match := forumLinkRe.FindStringSubmatch(attr(n, "href"))
		name := textOf(n)
		if match == nil || name == "" {
			continue
		}
		if id, _ := strconv.ParseInt(match[1], 10, 64); !seen[id] {
			seen[id] = true
			forums = append(forums, Forum{ID: id, Name: name, Mark: forumMark(n)})
		}
	}
	return title, forums
}

// forumMark summarises the counters and the last post shown beside a forum on the index:
// while it stays the same, the forum needs no reading. Dates are left out, being relative.
func forumMark(link *html.Node) (mark string) {
	row := link
	for row.Parent != nil && row.DataAtom != atom.Tr {
		row = row.Parent
	}
	for cell := range row.Descendants() {
		switch {
		case cell.DataAtom == atom.Td:
			if text := textOf(cell); text != "" && strings.Trim(text, "0123456789., -") == "" {
				mark += " " + text
			}
		case cell.DataAtom == atom.A:
			if href := attr(cell, "href"); strings.Contains(href, "lastpost") || userLinkRe.MatchString(href) {
				mark += " " + href + " " + textOf(cell)
			}
		}
	}
	return mark
}

// Threads lists a page of a forum, most recently active first.
func (s *Session) Threads(ctx context.Context, fid int64, page ...int) ([]WebThread, error) {
	path := fmt.Sprintf("forumdisplay.php?fid=%d", fid)
	if len(page) > 0 && page[0] > 1 {
		path += fmt.Sprintf("&page=%d", page[0])
	}
	doc, err := s.Page(ctx, path)
	if err != nil {
		return nil, err
	}
	return parseThreads(doc), nil
}

func parseThreads(doc *html.Node) (out []WebThread) {
	for n := range doc.Descendants() {
		rest, ok := strings.CutPrefix(attr(n, "id"), "tid_")
		id, err := strconv.ParseInt(rest, 10, 64)
		if !ok || err != nil {
			continue
		}
		thread := WebThread{ID: id, Title: textOf(n)}
		row := n
		for row.Parent != nil && row.DataAtom != atom.Tr {
			row = row.Parent
		}
		// Dates are relative ("5 minutes ago"), so only the reply count and the last author count.
		for cell := range row.Descendants() {
			if strings.Contains(attr(cell, "onclick"), "whoPosted") {
				thread.Mark += "r" + textOf(cell)
			}
			if cell.DataAtom == atom.A && within(cell, "lastpost") && userLinkRe.MatchString(attr(cell, "href")) {
				thread.Mark += " " + textOf(cell)
			}
		}
		out = append(out, thread)
	}
	return out
}

// Thread reads one page of a thread. A zero page means the last one.
func (s *Session) Thread(ctx context.Context, tid int64, page int) (*WebPage, error) {
	path := fmt.Sprintf("showthread.php?tid=%d&action=lastpost&mode=linear", tid)
	if page > 0 {
		path = fmt.Sprintf("showthread.php?tid=%d&page=%d&mode=linear", tid, page)
	}
	return s.threadPage(ctx, path)
}

// PostPage reads the page of a thread that holds a post. It has no such post when it is gone.
func (s *Session) PostPage(ctx context.Context, pid int64) (*WebPage, error) {
	return s.threadPage(ctx, fmt.Sprintf("showthread.php?pid=%d&mode=linear", pid))
}

func (s *Session) threadPage(ctx context.Context, path string) (*WebPage, error) {
	doc, err := s.Page(ctx, path)
	if err != nil {
		return nil, err
	}
	return parseThread(doc), nil
}

// FormSubject is the subject the forum itself proposes in a reply or edit form.
func (s *Session) FormSubject(ctx context.Context, path string) (string, error) {
	doc, err := s.Page(ctx, path)
	if err != nil {
		return "", err
	}
	for n := range doc.Descendants() {
		if n.DataAtom == atom.Input && attr(n, "name") == "subject" {
			return attr(n, "value"), nil
		}
	}
	return "", &Refusal{}
}

// FormMessage is the text of a post as its edit form holds it, markup included.
func (s *Session) FormMessage(ctx context.Context, pid int64) (string, error) {
	doc, err := s.Page(ctx, fmt.Sprintf("editpost.php?pid=%d", pid))
	if err != nil {
		return "", err
	}
	for n := range doc.Descendants() {
		if n.DataAtom == atom.Textarea && attr(n, "name") == "message" {
			var text strings.Builder
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				text.WriteString(c.Data)
			}
			return text.String(), nil
		}
	}
	return "", &Refusal{}
}

func parseThread(doc *html.Node) *WebPage {
	out := &WebPage{Number: 1, Poll: parsePoll(doc)}
	for n := range doc.Descendants() {
		switch {
		case n.DataAtom == atom.Title && out.Title == "":
			out.Title = textOf(n)
		case hasClass(n, "pagination_current"):
			if number, err := strconv.Atoi(textOf(n)); err == nil {
				out.Number = number
			}
		// A post drawn inside a message is part of that message, not a post.
		case n.DataAtom == atom.Div && hasClass(n, "post") && !within(n, "post_body"):
			if post, ok := parsePost(n); ok {
				out.Posts = append(out.Posts, post)
			}
		}
	}
	slices.SortStableFunc(out.Posts, func(a, b WebPost) int { return int(a.ID - b.ID) })
	out.Posts = slices.CompactFunc(out.Posts, func(a, b WebPost) bool { return a.ID == b.ID })
	return out
}

func parsePost(node *html.Node) (post WebPost, ok bool) {
	rest, found := strings.CutPrefix(attr(node, "id"), "post_")
	id, err := strconv.ParseInt(rest, 10, 64)
	if !found || err != nil {
		return post, false
	}
	post.ID = id
	for n := range node.Descendants() {
		if match := attachmentRe.FindStringSubmatch(attr(n, "href") + attr(n, "src")); match != nil && !within(n, "signature") {
			if aid, _ := strconv.ParseInt(match[1], 10, 64); !slices.Contains(post.Files, aid) {
				post.Files = append(post.Files, aid)
			}
		}
		switch {
		case hasClass(n, "largetext") && post.Author == "":
			post.Author = textOf(n)
			for link := range n.Descendants() {
				if match := userLinkRe.FindStringSubmatch(attr(link, "href")); match != nil {
					post.AuthorID, _ = strconv.ParseInt(match[1], 10, 64)
				}
			}
		case n.DataAtom == atom.Img && within(n, "author_avatar") && post.Avatar == "":
			post.Avatar = attr(n, "src")
		case attr(n, "id") == "pid_"+rest && !ok: // the first one: the body, without the signature
			post.HTML, post.Text = clean(n)
			sum := sha256.Sum256([]byte(post.HTML))
			post.Hash, ok = hex.EncodeToString(sum[:16]), true
		}
	}
	return post, ok
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	return n.Type == html.ElementNode && slices.Contains(strings.Fields(attr(n, "class")), class)
}

func within(n *html.Node, class string) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if hasClass(p, class) {
			return true
		}
	}
	return false
}

func textOf(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// kept maps the forum's elements to the ones Matrix accepts; others only lend their content.
var kept = map[atom.Atom]string{
	atom.B: "strong", atom.Strong: "strong", atom.I: "em", atom.Em: "em", atom.U: "u", atom.S: "del",
	atom.Del: "del", atom.Br: "br", atom.P: "p", atom.Blockquote: "blockquote", atom.Cite: "strong",
	atom.Pre: "pre", atom.Code: "code", atom.Ul: "ul", atom.Ol: "ol", atom.Li: "li",
}

// clean rebuilds a post body from text and known tags only: nothing of the page is copied as is.
func clean(body *html.Node) (markup, plain string) {
	var h, t strings.Builder
	var walk func(*html.Node, int)
	walk = func(n *html.Node, depth int) {
		if depth > 30 || n.DataAtom == atom.Script || n.DataAtom == atom.Style {
			return
		}
		if n.Type == html.TextNode {
			h.WriteString(html.EscapeString(n.Data))
			// MyBB writes a newline after each <br />, which already made one in the text.
			if p := n.PrevSibling; p != nil && p.DataAtom == atom.Br {
				t.WriteString(strings.TrimPrefix(n.Data, "\n"))
				return
			}
			t.WriteString(n.Data)
			return
		}
		tag, href := kept[n.DataAtom], ""
		switch {
		case n.DataAtom == atom.A && isWeb(attr(n, "href")):
			tag, href = "a", ` href="`+html.EscapeString(attr(n, "href"))+`"`
		case n.DataAtom == atom.Img && hasClass(n, "mycode_img") && isWeb(attr(n, "src")):
			// Pictures hosted elsewhere are linked, never fetched by the bridge.
			source := html.EscapeString(attr(n, "src"))
			h.WriteString(`<a href="` + source + `">` + source + `</a>`)
			t.WriteString(attr(n, "src"))
		case n.DataAtom == atom.Img && attr(n, "alt") != "": // smilies keep their code
			h.WriteString(html.EscapeString(attr(n, "alt")))
			t.WriteString(attr(n, "alt"))
		}
		if tag != "" {
			h.WriteString("<" + tag + href + ">")
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child, depth+1)
		}
		if tag != "" && tag != "br" {
			h.WriteString("</" + tag + ">")
		}
		if tag == "br" || tag == "p" || tag == "blockquote" || tag == "li" {
			t.WriteString("\n")
		}
	}
	for child := body.FirstChild; child != nil; child = child.NextSibling {
		walk(child, 0)
	}
	return strings.TrimSpace(h.String()), strings.TrimSpace(t.String())
}

func isWeb(target string) bool {
	return strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "http://")
}
