package forum

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	userAgent   = "mautrix-mybb"
	maxPageSize = 4 << 20
	authCookie  = "mybbuser"
)

var (
	// ErrLoggedOut means the stored session is no longer accepted by the forum.
	ErrLoggedOut = errors.New("forum session expired")
	postKeyRe    = regexp.MustCompile(`(?:my_post_key\s*=\s*['"]|name="my_post_key"[^>]*value=")([0-9a-f]{32})`)
	errorRe      = regexp.MustCompile(`(?s)<div class="(?:red_alert|error)"[^>]*>(.*?)</div>|<td class="trow1"[^>]*>(.*?)</td>`)
	loggedInRe   = regexp.MustCompile(`member\.php\?action=logout&(?:amp;)?logoutkey=`)
	tagRe        = regexp.MustCompile(`<[^>]*>`)
)

// Refusal is what the forum answered when it declined to do something.
type Refusal struct{ Reason string }

func (r *Refusal) Error() string { return "forum refused: " + r.Reason }

// Session is one account logged in to the forum, acting through the same forms as a browser.
type Session struct {
	base   *url.URL
	client *http.Client
	jar    *cookiejar.Jar
	// Pace is the least time between two requests, to stay light on someone else's server.
	Pace time.Duration
	last time.Time
}

// NewSession prepares a session. Passing a saved token resumes an earlier login.
func NewSession(baseURL, token string) (*Session, error) {
	base, err := url.Parse(strings.TrimRight(baseURL, "/") + "/")
	if err != nil {
		return nil, fmt.Errorf("parse forum URL: %w", err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		jar.SetCookies(base, []*http.Cookie{{Name: authCookie, Value: token, Path: "/"}})
	}
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second, CheckRedirect: sameHost(base.Host)}
	return &Session{base: base, client: client, jar: jar}, nil
}

func sameHost(host string) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if req.URL.Host != host || len(via) > 5 {
			return http.ErrUseLastResponse
		}
		return nil
	}
}

// Token is the persistent login cookie. It is as sensitive as a password.
func (s *Session) Token() string {
	for _, c := range s.jar.Cookies(s.base) {
		if c.Name == authCookie {
			return c.Value
		}
	}
	return ""
}

// UserID is read from the login cookie, which MyBB builds as "uid_loginkey".
func (s *Session) UserID() int64 {
	head, _, _ := strings.Cut(s.Token(), "_")
	id, err := strconv.ParseInt(head, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func (s *Session) do(ctx context.Context, method, path string, form url.Values) (string, error) {
	if form == nil {
		return s.read(ctx, method, path, "", nil)
	}
	return s.read(ctx, method, path, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
}

// roundTrip sends one request, keeping the pace set for the session.
// Files take longer than pages.
const fileTimeout = 5 * time.Minute

func (s *Session) roundTrip(ctx context.Context, method, path, kind string, body io.Reader) (*http.Response, error) {
	target, err := s.base.Parse(path)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	if wait := time.Until(s.last.Add(s.Pace)); s.Pace > 0 && wait > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	s.last = time.Now()
	client := *s.client
	if strings.HasPrefix(path, "attachment.php") || strings.HasPrefix(kind, "multipart/") {
		client.Timeout = fileTimeout
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("forum request: %w", err)
	}
	return res, nil
}

func (s *Session) read(ctx context.Context, method, path, kind string, body io.Reader) (string, error) {
	res, err := s.roundTrip(ctx, method, path, kind, body)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	page, err := io.ReadAll(io.LimitReader(res.Body, maxPageSize))
	if err == nil && res.StatusCode >= 400 {
		err = fmt.Errorf("forum answered HTTP %d", res.StatusCode)
	}
	return string(page), err
}

func (s *Session) postKey(ctx context.Context, path string) (string, error) {
	page, err := s.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	match := postKeyRe.FindStringSubmatch(page)
	if match == nil {
		return "", &Refusal{Reason: reason(page)}
	}
	return match[1], nil
}

// Login authenticates with a password, which is used once and never kept.
func (s *Session) Login(ctx context.Context, username, password string) error {
	key, err := s.postKey(ctx, "member.php?action=login")
	if err != nil {
		return err
	}
	page, err := s.do(ctx, http.MethodPost, "member.php", url.Values{
		"action": {"do_login"}, "my_post_key": {key}, "remember": {"yes"},
		"username": {username}, "password": {password},
	})
	if err != nil {
		return err
	}
	if s.Token() == "" {
		return &Refusal{Reason: reason(page)}
	}
	return nil
}

// submit sends a form with the anti-forgery key of the logged in account.
func (s *Session) submit(ctx context.Context, path string, form url.Values, files ...Upload) (string, error) {
	if s.Token() == "" {
		return "", ErrLoggedOut
	}
	// A guest also gets a page with a posting key, so only the logout link proves the login.
	page, err := s.do(ctx, http.MethodGet, "usercp.php?action=options", nil)
	if !loggedInRe.MatchString(page) {
		if err != nil && !strings.Contains(err.Error(), "HTTP 403") {
			return "", err
		}
		return "", ErrLoggedOut
	}
	match := postKeyRe.FindStringSubmatch(page)
	if err != nil || match == nil {
		return "", errors.Join(err, &Refusal{Reason: reason(page)})
	}
	key := match[1]
	form.Set("my_post_key", key)
	return s.send(ctx, path, form, files)
}

// Reply posts in an existing thread. The caller checks the database to know whether it worked.
func (s *Session) Reply(ctx context.Context, tid int64, subject, message string, files ...Upload) (string, error) {
	page, err := s.submit(ctx, fmt.Sprintf("newreply.php?tid=%d", tid), url.Values{
		"action": {"do_newreply"}, "tid": {strconv.FormatInt(tid, 10)},
		"subject": {subject}, "message": {message},
	}, files...)
	return reason(page), err
}

// NewThread opens a thread in a forum.
func (s *Session) NewThread(ctx context.Context, fid int64, subject, message string, files ...Upload) (string, error) {
	page, err := s.submit(ctx, fmt.Sprintf("newthread.php?fid=%d", fid), url.Values{
		"action": {"do_newthread"}, "subject": {subject}, "message": {message},
	}, files...)
	return reason(page), err
}

// Edit replaces the text of a post.
func (s *Session) Edit(ctx context.Context, pid int64, subject, message string) (string, error) {
	page, err := s.submit(ctx, fmt.Sprintf("editpost.php?pid=%d", pid), url.Values{
		"action": {"do_editpost"}, "pid": {strconv.FormatInt(pid, 10)},
		"subject": {subject}, "message": {message},
	})
	return reason(page), err
}

// Delete removes a post, as far as the forum permissions of the account allow it.
func (s *Session) Delete(ctx context.Context, pid int64) (string, error) {
	page, err := s.submit(ctx, fmt.Sprintf("editpost.php?pid=%d", pid), url.Values{
		"action": {"deletepost"}, "pid": {strconv.FormatInt(pid, 10)}, "delete": {"1"},
	})
	return reason(page), err
}

// reason extracts the message of a MyBB error page as plain text.
func reason(page string) string {
	match := errorRe.FindStringSubmatch(page)
	if match == nil {
		return ""
	}
	text := html.UnescapeString(tagRe.ReplaceAllString(match[1]+match[2], " "))
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > 300 {
		text = string(runes[:300])
	}
	return text
}
