package main

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"go.abhg.dev/goldmark/hashtag"
)

var goldmarkOption goldmark.Option
var tuiStyle = lipgloss.NewStyle()

type HashtagResolver struct {
	ExomemDir string
}

func (resolver HashtagResolver) ResolveHashtag(node *hashtag.Node) ([]byte, error) {
	return fmt.Appendf(fmt.Appendf([]byte{}, "%s/.tag/", resolver.ExomemDir), "%s", node.Tag), nil
}

type mdItem struct {
	title, path string
	tags        []string
}

func (i mdItem) Title() string { return i.title }
func (i mdItem) Description() string {
	if len(i.tags) > 0 {
		return fmt.Sprintf("#%s", strings.Join(i.tags, " #"))
	} else {
		return ""
	}
}
func (i mdItem) FilterValue() string { return strings.Join(i.tags, " ") }

type model struct {
	exomemDir string
	mdItems   list.Model
}

func (m model) Init() tea.Cmd {
	return nil
}

func LazyFilter(query string, tags []string) []list.Rank {
	queryTags := strings.Split(query, " ")
	i := 0
	queryLen := len(queryTags)
	l := make([]list.Rank, 1)
	for itemIdx, itemTags := range tags {
		matchedIndexes := make([]int, 0)
		for _, queryTag := range queryTags {
			for k, itemTag := range strings.Split(itemTags, " ") {
				if queryTag == itemTag {
					i++
					matchedIndexes = append(matchedIndexes, k)
				}
			}
		}
		if i == queryLen {
			l = append(l, list.Rank{Index: itemIdx, MatchedIndexes: matchedIndexes})
		}
		i = 0
	}
	return l
}

type editorExitMsg struct{ err error }
type viewerExitMsg struct{ err error }

func printHTML(mdFile string) string {
	data, err := os.ReadFile(mdFile)
	if err != nil {
		log.Fatal(err)
	}
	var buf bytes.Buffer
	md := goldmark.New(goldmarkOption)
	if err := md.Convert(data, &buf); err != nil {
		panic(err)
	}
	return buf.String()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+e":
			// edit
			return m, tea.ExecProcess(
				exec.Command("hx", m.mdItems.SelectedItem().(mdItem).path),
				func(err error) tea.Msg {
					return editorExitMsg{err}
				},
			)
		case "ctrl+v":
			// view
			viewCmd := exec.Command("w3m", "-T", "text/html", "-")
			viewCmd.Stdin = strings.NewReader(fmt.Sprintf("<html><body>%s</body></html>", printHTML(m.mdItems.SelectedItem().(mdItem).path)))
			return m, tea.ExecProcess(viewCmd, func(err error) tea.Msg {
				return viewerExitMsg{err}
			})
		case "ctrl+i":
			// paste
			out, err := exec.Command("pbpaste").Output()
			if err == nil {
				os.Create(fmt.Sprintf("%s/%s.md", m.exomemDir, out))
			}
			return m, nil
		case "q":
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		x, y := tuiStyle.GetFrameSize()
		m.mdItems.SetSize(msg.Width-x, msg.Height-y)
	}
	var cmd tea.Cmd
	m.mdItems, cmd = m.mdItems.Update(msg)
	return m, cmd
}

func (m model) View() string {
	return tuiStyle.Render(m.mdItems.View())
}

func findMdItems(exomemDir string) []list.Item {
	var mdFiles []string
	filepath.WalkDir(exomemDir, func(path string, dirEntry fs.DirEntry, err error) error {
		if strings.HasSuffix(path, ".md") {
			mdFiles = append(mdFiles, path)
		}
		return nil
	})
	var mdItems []list.Item
	taggedFiles := make(map[string][]string)
	for _, mdFile := range mdFiles {
		mdItem := mdItem{
			title: strings.TrimSuffix(strings.TrimPrefix(mdFile, fmt.Sprintf("%s/", exomemDir)), ".md"),
			path:  mdFile,
		}
		mdData, err := os.ReadFile(mdFile)
		if err != nil {
			log.Fatal(err)
		}
		mdAST := goldmark.New(goldmarkOption).Parser().Parse(text.NewReader(mdData))
		ast.Walk(mdAST, func(node ast.Node, enter bool) (ast.WalkStatus, error) {
			if tagNode, ok := node.(*hashtag.Node); ok && enter {
				tag := string(tagNode.Tag)
				mdItem.tags = append(mdItem.tags, tag)
				tagMdFiles := taggedFiles[tag]
				taggedFiles[tag] = append(tagMdFiles, mdFile)
			}
			return ast.WalkContinue, nil
		})
		mdItems = append(mdItems, mdItem)
	}
	return mdItems
}

func tui(mdItems []list.Item, exomemDir string) {
	mdl := model{mdItems: list.New(mdItems, list.NewDefaultDelegate(), 0, 0)}
	mdl.mdItems.Filter = LazyFilter
	mdl.mdItems.Title = "exomem"
	mdl.exomemDir = exomemDir
	if _, err := tea.NewProgram(mdl, tea.WithAltScreen()).Run(); err != nil {
		log.Fatal(err)
	}
}

func web(mdItems []list.Item) {
	http.HandleFunc("/search", func(w http.ResponseWriter, req *http.Request) {
		tmpl, err := template.New("tableData").Parse(`
			{{range .}}
			<article>
			  <header>{{.Title}}</header>
			  {{.Description}}
			</article>
			{{end}}
			`)
		if err != nil {
			log.Fatal(err)
		}
		tmpl.Execute(w, mdItems)
	})
	http.Handle("/", http.FileServer(http.Dir("static")))
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func main() {
	exomemDir, ok := os.LookupEnv("EXOMEM_DIR")
	if !ok {
		log.Fatal("EXOMEM_DIR env var not set")
	}
	goldmarkOption = goldmark.WithExtensions(
		extension.GFM,
		&hashtag.Extender{Variant: hashtag.ObsidianVariant, Resolver: HashtagResolver{ExomemDir: exomemDir}},
	)
	mdItems := findMdItems(exomemDir)
	tui(mdItems, exomemDir)
	// web(mdItems)
}
