package pane

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
)

// kitty asks kitty through its remote control socket, as `kitten @` does:
// a command is the JSON between the escape sequences below, and so is the
// answer.
type kitty struct {
	network, addr string
}

const (
	kittyPrefix = "\x1bP@kitty-cmd"
	kittySuffix = "\x1b\\"
)

// newKitty parses $KITTY_LISTEN_ON: unix:/path, unix:@abstract or
// tcp:host:port.
func newKitty(listen string) (*kitty, bool) {
	network, addr, ok := strings.Cut(listen, ":")
	if !ok || addr == "" || network != "unix" && network != "tcp" {
		return nil, false
	}
	return &kitty{network: network, addr: addr}, true
}

type kittyResponse struct {
	OK    bool   `json:"ok"`
	Data  string `json:"data"`
	Error string `json:"error"`
}

// call sends the command cmd with payload, and returns the data of the
// answer.
func (k *kitty) call(ctx context.Context, cmd string, payload any) (string, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, k.network, k.addr)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	msg, err := json.Marshal(map[string]any{
		"cmd":     cmd,
		"version": []int{0, 26, 0},
		"payload": payload,
	})
	if err != nil {
		return "", err
	}
	if _, err := conn.Write([]byte(kittyPrefix + string(msg) + kittySuffix)); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	r := bufio.NewReader(conn)
	for !bytes.HasSuffix(buf.Bytes(), []byte(kittySuffix)) {
		chunk, err := r.ReadBytes('\\')
		buf.Write(chunk)
		if err != nil {
			return "", err
		}
	}
	body, ok := bytes.CutPrefix(bytes.TrimSuffix(buf.Bytes(), []byte(kittySuffix)), []byte(kittyPrefix))
	if !ok {
		return "", errors.New("kitty: unexpected answer")
	}
	var res kittyResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return "", err
	}
	if !res.OK {
		return "", errors.New("kitty: " + res.Error)
	}
	return res.Data, nil
}

type kittyOSWindow struct {
	ID   int `json:"id"`
	Tabs []struct {
		ID      int `json:"id"`
		Windows []struct {
			ID int `json:"id"`
		} `json:"windows"`
	} `json:"tabs"`
}

func (k *kitty) panes(ctx context.Context) ([]Pane, error) {
	data, err := k.call(ctx, "ls", nil)
	if err != nil {
		return nil, err
	}
	var oss []kittyOSWindow
	if err := json.Unmarshal([]byte(data), &oss); err != nil {
		return nil, err
	}
	var ps []Pane
	for _, o := range oss {
		for _, t := range o.Tabs {
			for _, w := range t.Windows {
				ps = append(ps, Pane{ID: strconv.Itoa(w.ID), Tab: strconv.Itoa(t.ID), Win: strconv.Itoa(o.ID)})
			}
		}
	}
	return ps, nil
}

func (k *kitty) text(ctx context.Context, id string) (string, error) {
	return k.call(ctx, "get-text", map[string]any{"match": "id:" + id})
}
