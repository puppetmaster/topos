package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/testimg"
)

func TestCheckReferences(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"sectors", "images/refs"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, s string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("topo.yaml", "title: T\ncover: images/a.jpg\n")
	write("images/a.jpg", string(testimg.BombPNG(1, 1)))
	write("images/refs/ok.jpg", string(testimg.BombPNG(1, 1)))
	write("sectors/01-a.yaml", `name: A
photos:
  - id: main
    file: ../images/a.jpg
    references:
      - file: ../images/refs/ok.jpg
        opacity: 0.4
        transform: [0.1, 0.2, 1.1, 5]
      - file: ../images/refs/absente.jpg
      - file: ../images/refs/ok.jpg
        opacity: 1.2
      - file: ../images/refs/ok.jpg
        transform: [0, 0, 0, 0]
      - file: ../images/refs/ok.jpg
        transform: [0, 0, 1]
routes: []
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Where, "référence") {
			msgs = append(msgs, is.Where+" | "+is.Msg)
		}
	}
	want := []string{"référence 2 | image de référence introuvable", "référence 3 | référence : opacity 1.2", "référence 4 | référence : échelle", "référence 5 | référence : transform doit"}
	if len(msgs) != len(want) {
		t.Fatalf("%d erreurs : %q", len(msgs), msgs)
	}
	for i, w := range want {
		if !strings.Contains(msgs[i], w) {
			t.Errorf("erreur %d = %q, attendu %q", i, msgs[i], w)
		}
	}
}

func TestCheckOverlay(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, s string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("topo.yaml", "title: T\ncover: a.jpg\n")
	write("a.jpg", string(testimg.BombPNG(1, 1)))
	write("sectors/01-a.yaml", `name: A
photos:
  - id: p1
    file: ../a.jpg
    overlay: none
  - id: p2
    file: ../a.jpg
    overlay: badges
  - id: p3
    file: ../a.jpg
    overlay: full
  - id: p4
    file: ../a.jpg
  - id: p5
    file: ../a.jpg
    overlay: hidden
routes: []
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Msg, "overlay") {
			msgs = append(msgs, is.Msg)
		}
	}
	if len(msgs) != 1 || !strings.Contains(msgs[0], `"p5"`) || !strings.Contains(msgs[0], `"hidden"`) {
		t.Fatalf("erreurs overlay : %q", msgs)
	}
}

func TestCheckNameOnLine(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, s string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("topo.yaml", "title: T\ncover: a.jpg\n")
	write("a.jpg", string(testimg.BombPNG(1, 1)))
	write("sectors/01-a.yaml", `name: A
photos:
  - id: p
    file: ../a.jpg
routes:
  - {num: "1", name: ok, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], name: true, name_at: 0.5, name_side: right}}
  - {num: "2", name: at0, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], name: true, name_at: 0}}
  - {num: "3", name: at1, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], name_at: 1.0}}
  - {num: "4", name: side, grade: 5a, line: {photo: p, points: [[0.1, 0.9], [0.2, 0.2]], name_side: top}}
`)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && (strings.Contains(is.Msg, "name_at") || strings.Contains(is.Msg, "name_side")) {
			msgs = append(msgs, is.Where+" | "+is.Msg)
		}
	}
	if len(msgs) != 3 || !strings.Contains(msgs[0], "voie \"2\"") || !strings.Contains(msgs[1], "voie \"3\"") || !strings.Contains(msgs[2], "name_side \"top\"") {
		t.Fatalf("erreurs : %q", msgs)
	}
}

func TestCheckRejectsBadImageFormat(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, s string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("topo.yaml", "title: T\ncover: images/a.jpg\n")
	write("images/a.jpg", "pas une image")
	write("sectors/01-a.yaml", "name: A\nroutes: []\n")
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Msg, "image illisible") {
			found = true
		}
	}
	if !found {
		t.Errorf("format invalide non signalé : %+v", topo.Check())
	}
}
