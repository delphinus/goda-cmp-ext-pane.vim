package pane

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
)

// wezterm asks WezTerm with `wezterm cli`.
type wezterm struct {
	command string
}

func (w wezterm) panes(ctx context.Context) ([]Pane, error) {
	out, err := exec.CommandContext(ctx, w.command, "cli", "list", "--format", "json").Output()
	if err != nil {
		return nil, err
	}
	var list []struct {
		WindowID int `json:"window_id"`
		TabID    int `json:"tab_id"`
		PaneID   int `json:"pane_id"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	ps := make([]Pane, 0, len(list))
	for _, l := range list {
		ps = append(ps, Pane{ID: strconv.Itoa(l.PaneID), Tab: strconv.Itoa(l.TabID), Win: strconv.Itoa(l.WindowID)})
	}
	return ps, nil
}

func (w wezterm) text(ctx context.Context, id string) (string, error) {
	out, err := exec.CommandContext(ctx, w.command, "cli", "get-text", "--pane-id", id).Output()
	return string(out), err
}
