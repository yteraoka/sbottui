package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/yteraoka/sbottui/internal/domain"
)

func update(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	nm, ok := next.(Model)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return nm, cmd
}

func loadedModel(t *testing.T) (Model, *fakeAPI) {
	t.Helper()
	f, client := newFakeAPI(t)
	m := New(client)
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = update(t, m, MsgLoaded{Items: listItems()})
	return m, f
}

func TestModelLoadFlow(t *testing.T) {
	_, client := newFakeAPI(t)
	m := New(client)
	if m.state != stateLoading {
		t.Fatalf("initial state = %d", m.state)
	}
	if m.Init() == nil {
		t.Error("Init should return a command")
	}

	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.width != 100 || m.list.width != 100 || m.list.height != 30 {
		t.Errorf("size not propagated: %+v", m.list)
	}

	m, _ = update(t, m, MsgLoaded{Items: listItems()})
	if m.state != stateList || len(m.list.items) != 3 {
		t.Errorf("state=%d items=%d", m.state, len(m.list.items))
	}
}

func TestModelLoadErrorAndRetry(t *testing.T) {
	_, client := newFakeAPI(t)
	m := New(client)
	m, _ = update(t, m, MsgLoadError{Err: errors.New("boom")})
	if m.state != stateError || m.err == nil {
		t.Fatalf("state = %d, err = %v", m.state, m.err)
	}

	m, cmd := update(t, m, keyRune('r'))
	if m.state != stateLoading || cmd == nil {
		t.Errorf("retry should switch to loading, state=%d", m.state)
	}
}

func TestModelQuit(t *testing.T) {
	m, _ := loadedModel(t)
	_, cmd := update(t, m, keyRune('q'))
	if cmd == nil {
		t.Fatal("q should return a command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("q should quit")
	}
}

func TestModelListNavigationAndSort(t *testing.T) {
	m, _ := loadedModel(t)

	m, _ = update(t, m, keyRune('j'))
	m, _ = update(t, m, keyDown)
	if m.list.cursor != 2 {
		t.Errorf("cursor = %d, want 2", m.list.cursor)
	}
	m, _ = update(t, m, keyUp)
	if m.list.cursor != 1 {
		t.Errorf("cursor = %d, want 1", m.list.cursor)
	}

	m, _ = update(t, m, keyRight)
	if m.list.sortOrder != domain.SortByKind {
		t.Errorf("sortOrder = %d, want SortByKind", m.list.sortOrder)
	}
	m, _ = update(t, m, keyLeft)
	if m.list.sortOrder != domain.SortByName {
		t.Errorf("sortOrder = %d, want SortByName", m.list.sortOrder)
	}

	m, cmd := update(t, m, keyRune('r'))
	if m.state != stateLoading || cmd == nil {
		t.Errorf("refresh should switch to loading, state=%d", m.state)
	}
}

func TestModelExecuteScene(t *testing.T) {
	m, f := loadedModel(t)
	// cursor 0 is "Alpha" (scene)
	m, cmd := update(t, m, keyEnter)
	if m.state != stateList {
		t.Errorf("scene should not open overlay, state=%d", m.state)
	}
	msg := runCmd(t, cmd)
	if got := f.lastCall(t).Path; got != "/scenes/a/execute" {
		t.Errorf("path = %q", got)
	}

	m, _ = update(t, m, msg)
	if m.statusMsg != "Scene 'Alpha' executed" || m.statusErr {
		t.Errorf("statusMsg = %q, err = %v", m.statusMsg, m.statusErr)
	}

	m, _ = update(t, m, MsgSceneDone{Name: "Alpha", Err: errors.New("offline")})
	if !m.statusErr || !strings.Contains(m.statusMsg, "offline") {
		t.Errorf("statusMsg = %q, err = %v", m.statusMsg, m.statusErr)
	}
}

func TestModelOverlayLifecycle(t *testing.T) {
	m, _ := loadedModel(t)
	m, _ = update(t, m, keyDown) // Bravo: Color Bulb
	m, cmd := update(t, m, keyEnter)
	if m.state != stateOverlay {
		t.Fatalf("state = %d, want overlay", m.state)
	}
	bulb, ok := m.overlay.(*bulbOverlay)
	if !ok {
		t.Fatalf("overlay = %T, want *bulbOverlay", m.overlay)
	}
	if cmd == nil {
		t.Fatal("bulb overlay should fetch status")
	}

	m, _ = update(t, m, runCmd(t, cmd))
	if bulb.loading {
		t.Error("status should have been applied")
	}

	// Keys are forwarded to the overlay.
	m, _ = update(t, m, keyDown)
	if bulb.focus != bulbRowBrightness {
		t.Errorf("focus = %d, want brightness", bulb.focus)
	}

	m, _ = update(t, m, MsgCommandDone{})
	if m.statusMsg != "Command sent successfully" || m.statusErr {
		t.Errorf("statusMsg = %q", m.statusMsg)
	}
	m, _ = update(t, m, MsgCommandDone{Err: errors.New("bad")})
	if !m.statusErr || m.statusMsg != "Error: bad" {
		t.Errorf("statusMsg = %q", m.statusMsg)
	}

	if out := stripANSI(m.viewOverlay()); !strings.Contains(out, "Color Bulb: Bravo") {
		t.Errorf("overlay view missing title:\n%s", out)
	}

	m, _ = update(t, m, keyEsc)
	if m.state != stateList || m.overlay != nil {
		t.Errorf("esc should close overlay, state=%d", m.state)
	}
}

func TestModelIgnoresStatusErrors(t *testing.T) {
	m, _ := loadedModel(t)
	m, _ = update(t, m, keyDown)
	m, _ = update(t, m, keyEnter)
	bulb := m.overlay.(*bulbOverlay)

	m, _ = update(t, m, MsgDeviceStatus{Err: errors.New("fail")})
	if !bulb.loading {
		t.Error("failed status should not be applied")
	}
	_ = m
}

func TestModelView(t *testing.T) {
	m, _ := loadedModel(t)
	v := m.View()
	if !strings.Contains(stripANSI(v.Content), "Alpha") {
		t.Errorf("list view missing items:\n%s", v.Content)
	}
}
