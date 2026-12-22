// Command site builds the documentation: Markdown in content/<language>, one template,
// no external resources.
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

//go:embed content templates static
var sources embed.FS

var (
	languages = []string{"eo", "fr", "en", "es"} // the first one lives at the site's root
	names     = map[string]string{"eo": "Esperanto", "fr": "Français", "en": "English", "es": "Español"}
	pages     = []string{"index", "install", "personal", "mirror", "usage", "security", "troubleshooting"}
	tagRe     = regexp.MustCompile(`<[^>]*>`)
)

type link struct {
	Code, Name, URL string
	Current         bool
}

type view struct {
	Lang, Page, Title, Version string
	// Root leads to the site's root, Here to the current language.
	Root, Here  string
	UI          map[string]string
	Body        template.HTML
	Nav, Others []link
	Previous    *link
	Next        *link
}

type entry struct {
	Title string `json:"t"`
	URL   string `json:"u"`
	Text  string `json:"x"`
}

func file(page string) string {
	if page == "index" {
		return "./"
	}
	return page + ".html"
}

// document returns a Markdown page: its first line is the title.
func document(md goldmark.Markdown, lang, page string) (title string, body []byte, err error) {
	source, err := sources.ReadFile(path.Join("content", lang, page+".md"))
	if err != nil {
		return "", nil, err
	}
	head, _, _ := strings.Cut(string(source), "\n")
	title, ok := strings.CutPrefix(head, "# ")
	if !ok {
		return "", nil, fmt.Errorf("%s/%s: no title", lang, page)
	}
	var out bytes.Buffer
	if err = md.Convert(source, &out); err != nil {
		return "", nil, err
	}
	return title, out.Bytes(), nil
}

func strs(lang string) (map[string]string, error) {
	raw, err := sources.ReadFile(path.Join("content", lang, "ui.json"))
	if err != nil {
		return nil, err
	}
	var out map[string]string
	return out, json.Unmarshal(raw, &out)
}

func build(out, version string) error {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	layout, err := template.ParseFS(sources, "templates/*.html")
	if err != nil {
		return err
	}
	for _, lang := range languages {
		if err = buildLanguage(out, version, lang, md, layout); err != nil {
			return fmt.Errorf("%s: %w", lang, err)
		}
	}
	return fs.WalkDir(sources, "static", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := sources.ReadFile(name)
		if err != nil {
			return err
		}
		return write(filepath.Join(out, filepath.FromSlash(name)), data)
	})
}

func buildLanguage(out, version, lang string, md goldmark.Markdown, layout *template.Template) error {
	ui, err := strs(lang)
	if err != nil {
		return err
	}
	dir, root := "", ""
	if lang != languages[0] {
		dir, root = lang, "../"
	}
	titles := map[string]string{}
	bodies := map[string][]byte{}
	for _, page := range pages {
		if titles[page], bodies[page], err = document(md, lang, page); err != nil {
			return err
		}
	}
	var index []entry
	for i, page := range pages {
		v := view{Lang: lang, Page: page, Title: titles[page], Version: version, Root: root, Here: "./",
			UI: ui, Body: template.HTML(bodies[page])} // our own Markdown, not user input
		for _, other := range pages[1:] {
			v.Nav = append(v.Nav, link{Name: titles[other], URL: file(other), Current: other == page})
		}
		for _, code := range languages {
			target := root + code + "/"
			if code == languages[0] {
				target = root
			}
			if page != "index" {
				target += file(page)
			}
			if target == "" {
				target = "./"
			}
			v.Others = append(v.Others, link{Code: code, Name: names[code], URL: target, Current: code == lang})
		}
		if i > 1 {
			v.Previous = &link{Name: titles[pages[i-1]], URL: file(pages[i-1])}
		}
		if i > 0 && i < len(pages)-1 {
			v.Next = &link{Name: titles[pages[i+1]], URL: file(pages[i+1])}
		}
		var rendered bytes.Buffer
		if err = layout.ExecuteTemplate(&rendered, "page.html", v); err != nil {
			return err
		}
		name := page + ".html"
		if err = write(filepath.Join(out, dir, name), rendered.Bytes()); err != nil {
			return err
		}
		text := strings.Join(strings.Fields(tagRe.ReplaceAllString(string(bodies[page]), " ")), " ")
		index = append(index, entry{Title: titles[page], URL: file(page), Text: text})
	}
	data, err := json.Marshal(index)
	if err != nil {
		return err
	}
	return write(filepath.Join(out, dir, "search.json"), data)
}

func write(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, data, 0o644)
}

func main() {
	out := flag.String("out", "../public", "output directory")
	source := flag.String("version", "../VERSION", "file holding the bridge version")
	flag.Parse()
	version, err := os.ReadFile(*source)
	if err != nil {
		log.Fatal(err)
	}
	if err = build(*out, strings.TrimSpace(string(version))); err != nil {
		log.Fatal(err)
	}
	logo, err := os.ReadFile("../docs/assets/logo.svg")
	if err == nil {
		err = write(filepath.Join(*out, "static", "logo.svg"), logo)
	}
	if err != nil {
		log.Fatal(err)
	}
}
