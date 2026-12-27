package dav

import (
	"context"
	"due/core"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeDrive struct {
	files          map[string]string
	tag            string
	moves, updates int
	dropWrite      bool
}

// In memory only. Simulate the observed duplicate PUT -> 204, unquoted
// ETags and no-overwrite MOVE -> 409 when the destination already exists.
func (d *fakeDrive) RoundTrip(r *http.Request) (*http.Response, error) {
	name := strings.TrimPrefix(r.URL.Path, "/dav/due-sync/")
	code, body, header := 200, "", http.Header{}
	old, exists := d.files[name]
	switch r.Method {
	case "PROPFIND":
		code = 207
		row := func(p string) string {
			return "<response><href>/dav/due-sync/" + p + "</href><status>HTTP/1.1 200 OK</status></response>"
		}
		body = "<multistatus xmlns=\"DAV:\">" + row(name)
		if r.Header.Get("Depth") == "1" {
			if name == "" {
				body += row("backups/")
			}
			for k := range d.files {
				if strings.HasPrefix(k, name) && !strings.Contains(strings.TrimPrefix(k, name), "/") {
					body += row(k)
				}
			}
		}
		body += "</multistatus>"
	case "GET":
		if !exists {
			code = 404
		} else {
			body = old
			header.Set("ETag", d.tag)
		}
	case "PUT":
		if name == "state.due" {
			d.updates++
			if !exists || r.Header.Get("If-Match") != d.tag {
				code = 412
				break
			}
		} else if r.Header.Get("If-None-Match") != "*" {
			return nil, errors.New("missing create precondition")
		}
		code = 201
		if exists {
			code = 204
		}
		b, _ := io.ReadAll(r.Body)
		if !d.dropWrite {
			d.files[name] = string(b)
		}
	case "MOVE":
		d.moves++
		if !exists || !stageName.MatchString(name) || r.Header.Get("Destination") != "https://dav.jianguoyun.com/dav/due-sync/state.due" || r.Header.Get("Overwrite") != "F" {
			return nil, errors.New("unsafe MOVE")
		}
		if _, ok := d.files["state.due"]; ok {
			code = 409
			break
		}
		d.files["state.due"] = old
		delete(d.files, name)
		code = 201
	default:
		return nil, fmt.Errorf("unexpected method %s", r.Method)
	}
	return &http.Response{StatusCode: code, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func driveFixture(t *testing.T) (*fakeDrive, Client, core.Package) {
	t.Helper()
	d := &fakeDrive{files: map[string]string{}, tag: "12345-abcdef"}
	old := http.DefaultTransport
	http.DefaultTransport = d
	t.Cleanup(func() { http.DefaultTransport = old })
	c := Client{Target: "https://dav.jianguoyun.com/dav/due-sync/", Key: core.Key()}
	p := core.Package{Schema: 1, Dataset: core.ID(), Export: "2026-12-27T00:00:00Z", Version: 1, ID: core.ID(), Data: core.Fresh()}
	return d, c, p
}

func TestJianguoyunSequentialDevices(t *testing.T) {
	ctx := context.Background()
	d, c, p := driveFixture(t)
	probe := "probe-" + core.ID()
	d.files[probe] = "old"
	if err := c.Probe(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckEmpty(ctx); err != nil {
		t.Fatal(err)
	}
	created, err := c.Write(ctx, p, Reply{Code: 404, Tag: "*"})
	if err != nil || d.moves != 1 || d.updates != 0 || d.files[probe] != "old" {
		t.Fatalf("initial publish: %v", err)
	}
	if _, err = c.Write(ctx, p, Reply{Code: 404, Tag: "*"}); err == nil || d.files["state.due"] != created.Body {
		t.Fatal("creation overwrote existing data")
	}
	other := Client{Target: c.Target, Key: c.Key}
	for i, device := range []Client{other, c} {
		r, err := device.Read(ctx, "state.due")
		if err != nil {
			t.Fatal(err)
		}
		got, err := device.Decode(r)
		if err != nil || core.JSON(got) != core.JSON(p) {
			t.Fatalf("device %d did not read previous edit", i)
		}
		if err = device.Backup(ctx, r, got); err != nil {
			t.Fatal(err)
		}
		p.Version++
		p.Parent, p.ID = p.ID, core.ID()
		p.Data.Tags[core.ID()] = core.Label{Name: fmt.Sprintf("标签%d", i)}
		if _, err = device.Write(ctx, p, r); err != nil {
			t.Fatal(err)
		}
	}
	if d.updates != 2 {
		t.Fatal("missing updates")
	}
	if _, err = c.Write(ctx, p, created); err == nil || d.updates != 2 {
		t.Fatal("same tag, different content must trigger re-merge")
	}
	r, err := other.Read(ctx, "state.due")
	if err != nil {
		t.Fatal(err)
	}
	q, err := other.Decode(r)
	if err != nil || core.JSON(q) != core.JSON(p) {
		t.Fatal("edits did not round-trip")
	}
	d.dropWrite = true
	if _, err = c.Write(ctx, p, r); err == nil {
		t.Fatal("accepted a false success without matching readback")
	}
}

func TestJianguoyunGuards(t *testing.T) {
	d, c, _ := driveFixture(t)
	for _, name := range []string{"probe-unknown", "notes.txt", "backups/previous.due", "state.due"} {
		d.files[name] = "other"
		if c.CheckEmpty(context.Background()) == nil {
			t.Errorf("ignored %q", name)
		}
		delete(d.files, name)
	}
	for _, tag := range []string{"*", "W/\"weak\"", "a,b", "a\nb", ""} {
		if c.validTag(tag) {
			t.Errorf("accepted %q", tag)
		}
	}
	for _, target := range []string{"https://dav.jianguoyun.com.example.org/", "https://example.org/dav.jianguoyun.com/", "http://dav.jianguoyun.com/", "https://dav.jianguoyun.com:444/"} {
		other := Client{Target: target}
		if other.Jianguoyun() || other.validTag(d.tag) {
			t.Errorf("provider fallback leaked to %s", target)
		}
	}
	standard := Client{Target: "https://example.org/dav/due-sync/"}
	if err := standard.Probe(context.Background()); !errors.Is(err, ErrLimited) || !strings.Contains(err.Error(), "204") {
		t.Fatalf("standard WebDAV must reject duplicate PUT: %v", err)
	}
}
