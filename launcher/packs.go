package main

// Offline packs on the stick (orOS PACKS-1, self-contained OS study ΑΥΤ-2,
// Chris 2026-12-21: web + USB + Portable). orOS's Settings › System ›
// Tools › Without internet keeps model files for use with no internet.
// In the browser they go into each profile's own cache; here, in orOS
// Portable, the installers and orOS USB (which runs this launcher), they
// are downloaded once into <data>/packs/ and every profile and every user
// of this orOS reads them from the stick:
//
//   GET  /__oros/packs/f/<host>/<path>  a kept file (read only, no cookie:
//        the same as the app's own files; only koulaxizis.github.io)
//   GET  /__oros/packs/state            {"have":[url…],"busy","done","total","error"}
//   POST /__oros/packs/get   {"files":[{"url","size","sha"}]}  downloads in
//        the background, one file at a time; a file is kept only when its
//        size (and SHA-256 when given) match, written to a temporary name
//        and renamed, so a half file is never served
//   POST /__oros/packs/stop             stops after the current file
//   POST /__oros/packs/drop  {"urls":[…]} removes kept files
//
// The POSTs and state need the page's cookie (set with the app's pages)
// and Sec-Fetch-Site same-origin, like the other /__oros/ APIs. Only our
// own mirrors are fetched (oros-models, -vision, -large on GitHub Pages),
// never another address, and nothing downloaded is ever run.

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	packsPrefix  = "/__oros/packs/"
	packsCookie  = "oros_packs"
	packsHost    = "koulaxizis.github.io"
	packsMaxFile = 200 << 20 // a Pages file is at most 100 MB; room to spare
	packsMaxList = 4000
)

var (
	packsURLRe  = regexp.MustCompile(`^https://koulaxizis\.github\.io/(oros-models|oros-models-vision|oros-models-large|oros-tools)/[A-Za-z0-9._/-]{1,240}$`)
	packsShaRe  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	errPackSize = errors.New("size")
	errPackHash = errors.New("hash")
)

type packFile struct {
	URL  string `json:"url"`
	Size int64  `json:"size"`
	Sha  string `json:"sha"`
}

type packsServer struct {
	mu     sync.Mutex
	dir    string
	token  string
	client *http.Client
	busy   bool
	stop   bool
	done   int64
	total  int64
	err    string
}

var packsAPI = newPacksServer()

func newPacksServer() *packsServer {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return &packsServer{token: base64.RawURLEncoding.EncodeToString(b), client: &http.Client{Timeout: 10 * time.Minute}}
}

func (p *packsServer) setDir(d string) {
	p.mu.Lock()
	p.dir = d
	p.mu.Unlock()
}

func (p *packsServer) setCookie(w http.ResponseWriter) {
	w.Header().Add("Set-Cookie", packsCookie+"="+p.token+"; Path="+packsPrefix+"; HttpOnly; SameSite=Strict")
}

func (p *packsServer) allowed(r *http.Request) bool {
	ck, err := r.Cookie(packsCookie)
	if err != nil || subtle.ConstantTimeCompare([]byte(ck.Value), []byte(p.token)) != 1 {
		return false
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin" &&
		(r.Header.Get("Origin") == "" || allowedOrigin(r.Header.Get("Origin")))
}

// packURLOK: one of our mirrors, a plain path without ".." segments.
func packURLOK(u string) bool {
	if !packsURLRe.MatchString(u) {
		return false
	}
	for _, s := range strings.Split(strings.TrimPrefix(u, "https://"+packsHost+"/"), "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// path of a mirror address on the stick: <dir>/<host>/<path>.
func (p *packsServer) path(u string) string {
	return filepath.Join(p.dir, packsHost, filepath.FromSlash(strings.TrimPrefix(u, "https://"+packsHost+"/")))
}

func (p *packsServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p.mu.Lock()
	dir := p.dir
	p.mu.Unlock()
	if dir == "" {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, packsPrefix)
	if strings.HasPrefix(rest, "f/") {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		u := "https://" + strings.TrimPrefix(rest, "f/")
		if !packURLOK(u) {
			http.NotFound(w, r)
			return
		}
		f, err := os.Open(p.path(u))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, "", st.ModTime(), f)
		return
	}
	if !p.allowed(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch {
	case rest == "state" && r.Method == http.MethodGet:
		p.state(w)
	case rest == "get" && r.Method == http.MethodPost:
		var in struct {
			Files []packFile `json:"files"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&in) != nil || len(in.Files) == 0 || len(in.Files) > packsMaxList {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var todo []packFile
		for _, f := range in.Files {
			if !packURLOK(f.URL) || f.Size <= 0 || f.Size > packsMaxFile || (f.Sha != "" && !packsShaRe.MatchString(f.Sha)) {
				http.Error(w, "bad file", http.StatusBadRequest)
				return
			}
			todo = append(todo, f)
		}
		if !p.start(todo) {
			http.Error(w, "busy", http.StatusConflict)
			return
		}
		p.state(w)
	case rest == "stop" && r.Method == http.MethodPost:
		p.mu.Lock()
		p.stop = true
		p.mu.Unlock()
		p.state(w)
	case rest == "drop" && r.Method == http.MethodPost:
		var in struct {
			URLs []string `json:"urls"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&in) != nil || len(in.URLs) > packsMaxList {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		for _, u := range in.URLs {
			if packURLOK(u) {
				_ = os.Remove(p.path(u))
			}
		}
		p.state(w)
	default:
		http.NotFound(w, r)
	}
}

// have: every kept file, as its mirror address.
func (p *packsServer) have() []string {
	root := filepath.Join(p.dir, packsHost)
	out := []string{}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(d.Name(), ".part-tmp") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		u := "https://" + packsHost + "/" + filepath.ToSlash(rel)
		if packURLOK(u) {
			out = append(out, u)
		}
		return nil
	})
	return out
}

func (p *packsServer) state(w http.ResponseWriter) {
	p.mu.Lock()
	s := struct {
		Have  []string `json:"have"`
		Busy  bool     `json:"busy"`
		Done  int64    `json:"done"`
		Total int64    `json:"total"`
		Error string   `json:"error"`
	}{nil, p.busy, p.done, p.total, p.err}
	p.mu.Unlock()
	s.Have = p.have()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}

// start runs the downloads in the background; false while a run is on.
func (p *packsServer) start(files []packFile) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.busy {
		return false
	}
	var total int64
	for _, f := range files {
		total += f.Size
	}
	p.busy, p.stop, p.done, p.total, p.err = true, false, 0, total, ""
	go p.run(files)
	return true
}

func (p *packsServer) run(files []packFile) {
	var err error
	for _, f := range files {
		p.mu.Lock()
		stop := p.stop
		p.mu.Unlock()
		if stop {
			err = errors.New("cancelled")
			break
		}
		if st, e := os.Stat(p.path(f.URL)); e == nil && st.Size() == f.Size {
			p.add(f.Size) // kept already (checked when it was written)
			continue
		}
		if err = p.fetch(f); err != nil {
			break
		}
		p.add(f.Size)
	}
	p.mu.Lock()
	p.busy = false
	if err != nil {
		switch {
		case errors.Is(err, errPackHash), errors.Is(err, errPackSize):
			p.err = "hash"
		case err.Error() == "cancelled":
			p.err = "cancelled"
		case isNoSpace(err):
			p.err = "quota"
		default:
			p.err = "download"
		}
	}
	p.mu.Unlock()
}

func (p *packsServer) add(n int64) {
	p.mu.Lock()
	p.done += n
	p.mu.Unlock()
}

func isNoSpace(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "no space") || strings.Contains(s, "not enough space") || strings.Contains(s, "disk full")
}

// fetch downloads one file to a temporary name next to its place, checks
// it and renames it; anything else removes the temporary file.
func (p *packsServer) fetch(f packFile) error {
	dst := p.path(f.URL)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	res, err := p.client.Get(f.URL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Request == nil || !packURLOK(res.Request.URL.String()) {
		return errors.New("download")
	}
	tmp := dst + ".part-tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(res.Body, f.Size+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n != f.Size {
		err = errPackSize
	}
	if err == nil && f.Sha != "" && hex.EncodeToString(h.Sum(nil)) != f.Sha {
		err = errPackHash
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
