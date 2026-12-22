package forum

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// MaxFile bounds what is carried between the forum and Matrix, in either direction.
const MaxFile = 20 << 20

var (
	// Templates link attachments relatively; a link typed by a member is always absolute.
	attachmentRe = regexp.MustCompile(`^attachment\.php\?(?:aid|thumbnail)=(\d+)`)
	pmLinkRe     = regexp.MustCompile(`^(?:[^?#]*/)?private\.php\?action=read&pmid=(\d+)$`)
	sidRe        = regexp.MustCompile(`action=results(?:&amp;|&)sid=([0-9a-f]{32})`)
	pollRe       = regexp.MustCompile(`^polls\.php\?action=showresults&pid=(\d+)`)
	optionRe     = regexp.MustCompile(`^option(?:\[(\d+)\])?$`)
	foundPostRe  = regexp.MustCompile(`#pid(\d+)$`)
)

// Upload is a file to attach to a post.
type Upload struct {
	Name, Type string
	Data       []byte
}

// ErrNoFile means the forum will never give this account that file.
var ErrNoFile = errors.New("file not available")

// Attachment downloads a file of a post, with the permissions of the account.
func (s *Session) Attachment(ctx context.Context, aid int64) (file Upload, err error) {
	res, err := s.roundTrip(ctx, http.MethodGet, fmt.Sprintf("attachment.php?aid=%d", aid), "", nil)
	if err != nil {
		return file, err
	}
	defer res.Body.Close()
	// Without this header the forum is showing a page, not handing out a file.
	disposition, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
	if res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusNotFound ||
		(res.StatusCode == http.StatusOK && (err != nil || disposition == "")) {
		return file, ErrNoFile
	}
	if res.StatusCode != http.StatusOK {
		return file, fmt.Errorf("forum answered HTTP %d", res.StatusCode)
	}
	file.Data, err = io.ReadAll(io.LimitReader(res.Body, MaxFile+1))
	if err != nil {
		return file, err
	}
	if len(file.Data) > MaxFile {
		return file, ErrNoFile
	}
	file.Name = path.Base(params["filename"])
	file.Type = http.DetectContentType(file.Data)
	return file, nil
}

// send posts a form, as multipart when it carries files.
func (s *Session) send(ctx context.Context, target string, form url.Values, files []Upload) (string, error) {
	if len(files) == 0 {
		return s.do(ctx, http.MethodPost, target, form)
	}
	hash := make([]byte, 16)
	if _, err := rand.Read(hash); err != nil {
		return "", err
	}
	// MyBB only takes files along when the submit button is part of the form.
	form.Set("posthash", hex.EncodeToString(hash))
	form.Set("submit", "1")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, values := range form {
		for _, value := range values {
			if err := writer.WriteField(key, value); err != nil {
				return "", err
			}
		}
	}
	for _, file := range files {
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", `form-data; name="attachments[]"; filename="`+quoted(file.Name)+`"`)
		header.Set("Content-Type", file.Type)
		part, err := writer.CreatePart(header)
		if err != nil {
			return "", err
		}
		if _, err = part.Write(file.Data); err != nil {
			return "", err
		}
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	return s.read(ctx, http.MethodPost, target, writer.FormDataContentType(), &body)
}

// quoted prepares a file name for a form header, keeping accented letters as they are.
func quoted(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name)
}

// PM is a line of a private message folder.
type PM struct {
	ID      int64
	Subject string
}

// Folder lists the first page of a private message folder (1 inbox, 2 sent).
func (s *Session) Folder(ctx context.Context, folder int) ([]PM, error) {
	doc, err := s.Page(ctx, fmt.Sprintf("private.php?fid=%d", folder))
	if err != nil {
		return nil, err
	}
	return parseFolder(doc), nil
}

func parseFolder(doc *html.Node) (out []PM) {
	for n := range doc.Descendants() {
		if n.DataAtom != atom.A {
			continue
		}
		match := pmLinkRe.FindStringSubmatch(attr(n, "href"))
		subject := textOf(n)
		// Folder lines are table rows; the banner announcing a new message is not.
		if match == nil || subject == "" || !inRow(n) {
			continue
		}
		id, _ := strconv.ParseInt(match[1], 10, 64)
		if !slices.ContainsFunc(out, func(p PM) bool { return p.ID == id }) {
			out = append(out, PM{ID: id, Subject: subject})
		}
	}
	slices.SortFunc(out, func(a, b PM) int { return int(a.ID - b.ID) })
	return out
}

// ReadPM reads one private message, which the forum then marks as read.
func (s *Session) ReadPM(ctx context.Context, pmid int64) (*WebPost, error) {
	doc, err := s.Page(ctx, fmt.Sprintf("private.php?action=read&pmid=%d", pmid))
	if err != nil {
		return nil, err
	}
	for n := range doc.Descendants() {
		if n.DataAtom == atom.Div && hasClass(n, "post") && !within(n, "post_body") {
			if post, ok := parsePM(n); ok {
				post.ID = pmid
				return &post, nil
			}
		}
	}
	return nil, errors.New("private message not found on the page")
}

func parsePM(node *html.Node) (post WebPost, ok bool) {
	for n := range node.Descendants() {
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
		case hasClass(n, "post_body") && !ok:
			post.HTML, post.Text = clean(n)
			ok = true
		}
	}
	return post, ok
}

// SendPM sends a private message and keeps a copy. The caller checks the sent folder.
func (s *Session) SendPM(ctx context.Context, to, subject, message string) (string, error) {
	page, err := s.submit(ctx, "private.php", url.Values{
		"action": {"do_send"}, "to": {to}, "subject": {subject}, "message": {message},
		"options[savecopy]": {"1"}, "options[signature]": {"1"},
	})
	return reason(page), err
}

// Poll is a thread's poll as the account sees it.
type Poll struct {
	ID       int64
	Multiple bool
	Open     bool // the page offers the account a vote
	Lines    []string
}

func parsePoll(doc *html.Node) *Poll {
	var link *html.Node
	poll := &Poll{}
	for n := range doc.Descendants() {
		if n.DataAtom != atom.A || within(n, "post") {
			continue
		}
		if match := pollRe.FindStringSubmatch(attr(n, "href")); match != nil {
			poll.ID, _ = strconv.ParseInt(match[1], 10, 64)
			link = n
			break
		}
	}
	if link == nil {
		return nil
	}
	table := link
	for table.Parent != nil && table.DataAtom != atom.Table {
		table = table.Parent
	}
	// The vote form puts the link in a second table, after the one listing the options.
	root := table
	if root.Parent != nil && root.Parent.DataAtom == atom.Form {
		root = root.Parent
	}
	for row := range root.Descendants() {
		if row.DataAtom != atom.Tr {
			continue
		}
		number := ""
		for input := range row.Descendants() {
			match := optionRe.FindStringSubmatch(attr(input, "name"))
			if input.DataAtom != atom.Input || match == nil {
				continue
			}
			poll.Open = true
			number = match[1]
			if number == "" {
				number = attr(input, "value")
			} else {
				poll.Multiple = true
			}
		}
		line := textOf(row)
		if within(link, "tr") && row.FirstChild != nil && containsNode(row, link) {
			continue
		}
		if number != "" {
			line = number + ". " + line
		}
		if runes := []rune(line); len(runes) > 200 {
			line = string(runes[:200]) + "…"
		}
		if line != "" && len(poll.Lines) < 30 {
			poll.Lines = append(poll.Lines, line)
		}
	}
	return poll
}

func inRow(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.DataAtom == atom.Tr {
			return true
		}
	}
	return false
}

func containsNode(parent, child *html.Node) bool {
	for p := child; p != nil; p = p.Parent {
		if p == parent {
			return true
		}
	}
	return false
}

// Vote answers the poll of a thread.
func (s *Session) Vote(ctx context.Context, poll *Poll, choices []int) (string, error) {
	form := url.Values{"action": {"vote"}, "pid": {strconv.FormatInt(poll.ID, 10)}}
	for _, choice := range choices {
		if poll.Multiple {
			form.Set(fmt.Sprintf("option[%d]", choice), "1")
		} else {
			form.Set("option", strconv.Itoa(choice))
		}
	}
	page, err := s.submit(ctx, "polls.php", form)
	return reason(page), err
}

// Found is one search result.
type Found struct {
	Title string
	URL   string
}

// Search asks the forum's own search for posts.
func (s *Session) Search(ctx context.Context, words string) ([]Found, string, error) {
	page, err := s.submit(ctx, "search.php", url.Values{
		"action": {"do_search"}, "keywords": {words}, "postthread": {"1"}, "showresults": {"posts"},
		"forums[]": {"all"}, "sortby": {"lastpost"}, "sortordr": {"desc"},
	})
	if err != nil {
		return nil, "", err
	}
	// Forums with a redirect page hand out the address of the results instead of sending there.
	if match := sidRe.FindStringSubmatch(page); match != nil && !strings.Contains(page, "#pid") {
		page, err = s.do(ctx, http.MethodGet, "search.php?action=results&sid="+match[1], nil)
		if err != nil {
			return nil, "", err
		}
	}
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, "", err
	}
	found := parseSearch(doc, s.base)
	if len(found) == 0 {
		return nil, reason(page), nil
	}
	return found, "", nil
}

func parseSearch(doc *html.Node, base *url.URL) (out []Found) {
	for n := range doc.Descendants() {
		if n.DataAtom != atom.A || !foundPostRe.MatchString(attr(n, "href")) || textOf(n) == "" {
			continue
		}
		target, err := base.Parse(attr(n, "href"))
		if err != nil || target.Host != base.Host {
			continue
		}
		target.RawQuery = strings.Split(target.RawQuery, "&highlight=")[0]
		if !slices.ContainsFunc(out, func(f Found) bool { return f.URL == target.String() }) && len(out) < 8 {
			out = append(out, Found{Title: textOf(n), URL: target.String()})
		}
	}
	return out
}
