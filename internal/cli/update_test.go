package cli

import (
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestF8UpdateRequiresConfirmationAndCanCancel(t *testing.T) {
	m := modelState{state: stateInput}
	check, cmd := m.Update(tea.KeyMsg{Type: tea.KeyF8})
	if cmd == nil || check.(modelState).cancelUpdate == nil {
		t.Fatal("F8 should start a check")
	}
	cancelled, _ := check.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if got := cmd().(updateResult); got.message != "已取消更新" {
		t.Fatal(got)
	}
	offer, _ := cancelled.Update(updateResult{message: "v2", version: "2.0.0"})
	if !strings.Contains(offer.(modelState).updateMessage, "再按 F8") {
		t.Fatal("missing confirmation")
	}
	cleared, cmd := offer.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil || cleared.(modelState).updateOffer != "" {
		t.Fatal("expected cancel without install")
	}
}
