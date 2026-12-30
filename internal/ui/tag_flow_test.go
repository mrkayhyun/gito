package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/i18n"
)

func loadTags(t *testing.T, m tea.Model) tagModel {
	t.Helper()
	m, _ = m.Update(doTagLoad()())
	return m.(tagModel)
}

func newTagFlowModel() tagModel {
	// The inputs RunTag builds; a zero textinput panics on Focus.
	return tagModel{nameInput: textinput.New(), msgInput: textinput.New(), width: 80, height: 24}
}

// Create an annotated tag through the form, look at it, push it to origin.
func TestTagCreateShowPushFlow(t *testing.T) {
	bare := setupUITagRepo(t)
	m := loadTags(t, newTagFlowModel())
	if len(m.tags) != 1 {
		t.Fatalf("tags = %+v", m.tags)
	}

	res, _ := feed(t, m, keyMsg("c"))
	if res.(tagModel).pane != tagPaneCreate {
		t.Fatal("c must open the create form")
	}
	// enter on an empty name moves to the message; enter there needs a name.
	res, _ = feed(t, res, enterKey(), enterKey())
	if res.(tagModel).errMsg != i18n.T("tag.err_name_required") {
		t.Fatalf("err = %q", res.(tagModel).errMsg)
	}
	if v := res.View(); !strings.Contains(v, i18n.T("tag.err_name_required")) {
		t.Errorf("create view:\n%s", v)
	}
	res, _ = feed(t, res, tea.KeyMsg{Type: tea.KeyTab}, keyMsg("v2.0.0"),
		tea.KeyMsg{Type: tea.KeyShiftTab}, keyMsg("second release"), enterKey())
	tm := res.(tagModel)
	if tm.errMsg != "" || tm.pane != tagPaneList {
		t.Fatalf("create: err %q pane %v", tm.errMsg, tm.pane)
	}
	if got := gitText(t, "cat-file", "-t", "v2.0.0"); got != "tag" {
		t.Errorf("v2.0.0 is a %s, want an annotated tag", got)
	}
	if got := gitText(t, "tag", "-l", "--format=%(contents:subject)", "v2.0.0"); got != "second release" {
		t.Errorf("message = %q", got)
	}

	tm = loadTags(t, tm)
	idx := -1
	for i, tg := range tm.tags {
		if tg.Name == "v2.0.0" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("new tag not listed: %+v", tm.tags)
	}
	tm.cursor = idx
	if v := tm.View(); !strings.Contains(v, "v2.0.0") || !strings.Contains(v, "second release") {
		t.Errorf("list view:\n%s", v)
	}

	res, cmd := feed(t, tm, enterKey())
	if v := res.View(); !strings.Contains(v, i18n.T("common.loading")) {
		t.Errorf("show pane before content:\n%s", v)
	}
	res, _ = res.Update(cmd())
	res, _ = res.Update(tea.WindowSizeMsg{Width: 90, Height: 30})
	if v := res.View(); !strings.Contains(v, "second release") {
		t.Errorf("show view:\n%s", v)
	}
	res, _ = feed(t, res, tea.KeyMsg{Type: tea.KeyDown}, escKey())
	if res.(tagModel).pane != tagPaneList {
		t.Fatal("esc must return to the list")
	}

	res, _ = feed(t, res, keyMsg("p"))
	if tm := res.(tagModel); tm.errMsg != "" || tm.successMsg == "" {
		t.Fatalf("push: err %q", tm.errMsg)
	}
	if got := lsRemoteTags(t, bare); !strings.Contains(got, "refs/tags/v2.0.0") {
		t.Errorf("remote tags:\n%s", got)
	}
}

// Creating a tag that already exists reports git's error and keeps the form.
func TestTagCreateDuplicateKeepsForm(t *testing.T) {
	setupUILocalTagRepo(t)
	m := loadTags(t, newTagFlowModel())
	res, _ := feed(t, m, keyMsg("c"), keyMsg("v1.2.3"), enterKey(), enterKey())
	tm := res.(tagModel)
	if tm.errMsg == "" || tm.pane != tagPaneCreate {
		t.Errorf("duplicate: err %q pane %v", tm.errMsg, tm.pane)
	}
	res, _ = feed(t, tm, escKey())
	if res.(tagModel).pane != tagPaneList {
		t.Error("esc must leave the form")
	}
}

// Pushing without an origin remote shows git's error.
func TestTagPushWithoutOrigin(t *testing.T) {
	setupUILocalTagRepo(t)
	m := loadTags(t, newTagFlowModel())
	res, _ := feed(t, m, keyMsg("p"))
	if tm := res.(tagModel); tm.errMsg == "" || tm.successMsg != "" {
		t.Errorf("push without origin: err %q success %q", tm.errMsg, tm.successMsg)
	}
	first := strings.SplitN(res.(tagModel).errMsg, "\n", 2)[0]
	if v := res.View(); !strings.Contains(v, first) {
		t.Errorf("error not shown:\n%s", v)
	}
}

func TestTagListEmptyAndNavigation(t *testing.T) {
	flowRepo(t)
	m := loadTags(t, newTagFlowModel())
	if v := m.View(); !strings.Contains(v, i18n.T("tag.none")) {
		t.Errorf("empty view:\n%s", v)
	}
	res, _ := feed(t, m, keyMsg("G"), keyMsg("j"), keyMsg("k"), keyMsg("g"))
	if c := res.(tagModel).cursor; c != 0 {
		t.Errorf("cursor on an empty list = %d", c)
	}
	// p, D, P and enter do nothing without tags.
	for _, k := range []string{"p", "D", "P"} {
		if res, cmd := feed(t, m, keyMsg(k)); cmd != nil || res.(tagModel).confirmDelete || res.(tagModel).confirmRemoteDelete {
			t.Errorf("%s on an empty list acted", k)
		}
	}
	runGit(t, ".", "tag", "a1")
	runGit(t, ".", "tag", "a2")
	runGit(t, ".", "tag", "a3")
	m = loadTags(t, m)
	res, _ = feed(t, m, keyMsg("G"))
	if c := res.(tagModel).cursor; c != 2 {
		t.Errorf("G = %d", c)
	}
	res, _ = feed(t, res, keyMsg("j"), keyMsg("k"), keyMsg("k"), keyMsg("k"), keyMsg("k"))
	if c := res.(tagModel).cursor; c != 0 {
		t.Errorf("k clamps at 0, got %d", c)
	}
	// Deleting the last tag pulls the cursor back on reload.
	tm := res.(tagModel)
	tm.cursor = 2
	runGit(t, ".", "tag", "-d", "a3")
	tm = loadTags(t, tm)
	if tm.cursor != 1 {
		t.Errorf("cursor after shrink = %d", tm.cursor)
	}
	if tm.Init() == nil {
		t.Error("Init must load tags")
	}
}
