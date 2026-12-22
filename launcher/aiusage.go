package main

// AI usage (orOS AIQ-1, Chris 2026-12-21 thread «🧩 Προβολή χρήσης AI στο
// orOS», decisions D1, D3, D5, D7). Two things orOS's widget "AI usage"
// and the top bar's AI card can only get on the PC:
//
//   - POST /__oros/links-pc: the Claude API's cost this month with an
//     Anthropic Admin key (orOS links platform "antadm"). The browser
//     cannot call api.anthropic.com's organisation endpoints (no CORS),
//     and the key must never pass the relay (D7), so the launcher makes
//     the call for orOS, from orOS's own origin only (X-Oros-Links: 1,
//     same-origin). Only "antadm", only GETs of /me, /analytics/cost and
//     /cost_report with the same query rules as orOS links/core.js;
//     fixed host, no redirects, a timeout, 256 KB back. The key is used
//     for that call only: never stored, logged or echoed.
//     Body {p, key, reqs: [{m, path}]} → {ok, res: [{status, body} | {err}]}.
//
//   - GET /__oros/ai-usage/claude: the Claude plan's 5-hour and weekly
//     limits. Claude Code hands its status line command a JSON with
//     rate_limits; "orOS statusline" (set as Claude Code's statusLine)
//     keeps only rate_limits and the time in <config>/orOS/claude-usage.json
//     and prints a short line. This endpoint reads that file (X-Oros-AI: 1,
//     same-origin): 204 when there is none yet. claude.ai is never read.
//
//   - POST /__oros/ai-usage/claude/setup: puts "orOS statusline" into
//     Claude Code's ~/.claude/settings.json, only when it has no
//     statusLine of its own (never replaced), keeping a copy of the file.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	linksPCPath      = "/__oros/links-pc"
	aiClaudePath     = "/__oros/ai-usage/claude"
	aiClaudeSetup    = "/__oros/ai-usage/claude/setup"
	antHost          = "api.anthropic.com"
	antRoot          = "/v1/organizations"
	antOut           = 256 * 1024
	antTimeout       = 20 * time.Second
	claudeUsageFile  = "claude-usage.json"
	statuslineEvery  = 20 * time.Second // the file is written again at most this often when nothing changed
	statuslineStdin  = 256 * 1024
	claudeSettingsMx = 1 << 20
)

var (
	antKeyRE = regexp.MustCompile(`^sk-ant-admin01-[A-Za-z0-9_-]{20,200}$`)
	isoZRE   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	limitRE  = regexp.MustCompile(`^([1-9]|[12][0-9]|3[01])$`)
)

// antBase and antClient: tests point them at a fake server.
var antBase = "https://" + antHost + antRoot
var antClient = &http.Client{
	Timeout:       antTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// antPathOK mirrors orOS links/core.js ALLOW.antadm.
func antPathOK(m, p string) bool {
	if m != http.MethodGet || len(p) > 400 || !strings.HasPrefix(p, "/") || strings.Contains(p, "//") ||
		strings.ContainsAny(p, "#\\ @\r\n\t") || strings.Contains(p, "..") || strings.Contains(p, "%") {
		return false
	}
	path, query, _ := strings.Cut(p, "?")
	var rules map[string]*regexp.Regexp
	switch path {
	case "/me":
		return query == ""
	case "/analytics/cost":
		rules = map[string]*regexp.Regexp{"starting_at": isoZRE, "ending_at": isoZRE}
	case "/cost_report":
		rules = map[string]*regexp.Regexp{"starting_at": isoZRE, "ending_at": isoZRE, "bucket_width": regexp.MustCompile(`^1d$`), "limit": limitRE}
	default:
		return false
	}
	if query == "" {
		return false
	}
	seen := map[string]bool{}
	for _, kv := range strings.Split(query, "&") {
		k, v, _ := strings.Cut(kv, "=")
		re, ok := rules[k]
		if !ok || seen[k] || !re.MatchString(v) {
			return false
		}
		seen[k] = true
	}
	return seen["starting_at"]
}

type linksPCReq struct {
	M    string `json:"m"`
	Path string `json:"path"`
}

type linksPCBody struct {
	P    string       `json:"p"`
	Key  string       `json:"key"`
	Reqs []linksPCReq `json:"reqs"`
}

type linksPCRes struct {
	Status int    `json:"status,omitempty"`
	Body   string `json:"body,omitempty"`
	Err    string `json:"err,omitempty"`
}

// fromOrOS: a call orOS's own page made (the header only a same-origin
// script can set, and no other site's origin).
func fromOrOS(r *http.Request, header string) bool {
	return r.Header.Get(header) == "1" &&
		(r.Header.Get("Sec-Fetch-Site") == "" || r.Header.Get("Sec-Fetch-Site") == "same-origin") &&
		(r.Header.Get("Origin") == "" || allowedOrigin(r.Header.Get("Origin")))
}

func jsonOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func serveLinksPC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonOut(w, http.StatusMethodNotAllowed, map[string]string{"error": "method"})
		return
	}
	if !fromOrOS(r, "X-Oros-Links") {
		jsonOut(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	var b linksPCBody
	dec := json.NewDecoder(io.LimitReader(r.Body, 8*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil || b.P != "antadm" || !antKeyRE.MatchString(b.Key) || len(b.Reqs) == 0 || len(b.Reqs) > 3 {
		jsonOut(w, http.StatusBadRequest, map[string]string{"error": "bad"})
		return
	}
	for _, q := range b.Reqs {
		if !antPathOK(q.M, q.Path) {
			jsonOut(w, http.StatusBadRequest, map[string]string{"error": "path"})
			return
		}
	}
	out := make([]linksPCRes, len(b.Reqs))
	for i, q := range b.Reqs {
		out[i] = antCall(b.Key, q.Path)
	}
	jsonOut(w, http.StatusOK, map[string]any{"ok": true, "res": out})
}

// antCall: one GET; the key is never logged, and no error text (it may
// carry the address) leaves the launcher.
func antCall(key, path string) linksPCRes {
	req, err := http.NewRequest(http.MethodGet, antBase+path, nil)
	if err != nil {
		return linksPCRes{Err: "network"}
	}
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("anthropic-beta", "analytics-usage-cost-2026-08-24")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "orOS-Connect/1.0 (+https://useoros.online)")
	res, err := antClient.Do(req)
	if err != nil {
		var ne interface{ Timeout() bool }
		if errors.As(err, &ne) && ne.Timeout() {
			return linksPCRes{Err: "timeout"}
		}
		return linksPCRes{Err: "network"}
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, antOut+1))
	if err != nil {
		return linksPCRes{Status: res.StatusCode, Err: "network"}
	}
	if len(body) > antOut {
		return linksPCRes{Status: res.StatusCode, Err: "too-big"}
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return linksPCRes{Status: res.StatusCode, Err: "network"} // never followed
	}
	return linksPCRes{Status: res.StatusCode, Body: string(body)}
}

// ---------- The Claude plan (Claude Code's status line) ----------

// aiUsageDir: where "orOS statusline" leaves the limits, per computer
// user (tests set it).
var aiUsageDir = func() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "orOS"), nil
}

type claudeWin struct {
	Used     *float64 `json:"used_percentage,omitempty"`
	ResetsAt any      `json:"resets_at,omitempty"`
}

type claudeUsage struct {
	At         int64 `json:"at"`
	RateLimits struct {
		Five *claudeWin `json:"five_hour,omitempty"`
		Week *claudeWin `json:"seven_day,omitempty"`
	} `json:"rate_limits"`
}

// cleanWin keeps a number 0–1000 and a reset time (seconds, ms or ISO text).
func cleanWin(w *claudeWin) *claudeWin {
	if w == nil || w.Used == nil || *w.Used < 0 || *w.Used > 1000 {
		return nil
	}
	out := &claudeWin{Used: w.Used}
	switch v := w.ResetsAt.(type) {
	case float64:
		if v > 0 && v < 1e14 {
			out.ResetsAt = v
		}
	case string:
		if len(v) <= 40 {
			if _, err := time.Parse(time.RFC3339, v); err == nil {
				out.ResetsAt = v
			}
		}
	}
	return out
}

// statuslineRead: Claude Code's status line JSON → the limits only
// (never the session, the path or the model), or false.
func statuslineRead(b []byte, now time.Time) (claudeUsage, bool) {
	var in struct {
		RateLimits struct {
			Five *claudeWin `json:"five_hour"`
			Week *claudeWin `json:"seven_day"`
		} `json:"rate_limits"`
	}
	var u claudeUsage
	if json.Unmarshal(b, &in) != nil {
		return u, false
	}
	u.RateLimits.Five = cleanWin(in.RateLimits.Five)
	u.RateLimits.Week = cleanWin(in.RateLimits.Week)
	if u.RateLimits.Five == nil && u.RateLimits.Week == nil {
		return u, false
	}
	u.At = now.UnixMilli()
	return u, true
}

func pctText(w *claudeWin) string {
	if w == nil {
		return "–"
	}
	return fmt.Sprintf("%.0f%%", *w.Used)
}

// statuslineMain: "orOS statusline", run by Claude Code with its JSON on
// stdin. Prints one short line; keeps the limits for orOS. Always exit 0:
// a status line that fails would only show an error in Claude Code.
func statuslineMain(stdin io.Reader, stdout io.Writer, now time.Time) int {
	b, _ := io.ReadAll(io.LimitReader(bufio.NewReader(stdin), statuslineStdin))
	u, ok := statuslineRead(b, now)
	if !ok {
		fmt.Fprintln(stdout, "orOS")
		return 0
	}
	fmt.Fprintf(stdout, "orOS · 5h %s · 7d %s\n", pctText(u.RateLimits.Five), pctText(u.RateLimits.Week))
	dir, err := aiUsageDir()
	if err != nil {
		return 0
	}
	_ = os.MkdirAll(dir, 0o700)
	f := filepath.Join(dir, claudeUsageFile)
	out, _ := json.Marshal(u)
	// the same figures written a moment ago: leave the file alone
	if old, err := os.ReadFile(f); err == nil {
		var o claudeUsage
		if json.Unmarshal(old, &o) == nil && now.UnixMilli()-o.At < statuslineEvery.Milliseconds() {
			o.At = u.At
			if same, _ := json.Marshal(o); bytes.Equal(same, out) {
				return 0
			}
		}
	}
	_ = writeFileAtomic(f, out)
	return 0
}

func serveAIClaude(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == aiClaudeSetup {
		serveAIClaudeSetup(w, r)
		return
	}
	if r.Method != http.MethodGet {
		jsonOut(w, http.StatusMethodNotAllowed, map[string]string{"error": "method"})
		return
	}
	if !fromOrOS(r, "X-Oros-AI") {
		jsonOut(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	dir, err := aiUsageDir()
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	b, err := os.ReadFile(filepath.Join(dir, claudeUsageFile))
	var u claudeUsage
	if err != nil || len(b) > 4096 || json.Unmarshal(b, &u) != nil || u.At <= 0 {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	u.RateLimits.Five = cleanWin(u.RateLimits.Five)
	u.RateLimits.Week = cleanWin(u.RateLimits.Week)
	jsonOut(w, http.StatusOK, u)
}

// claudeSettingsPath: Claude Code's user settings (tests set it).
var claudeSettingsPath = func() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".claude", "settings.json"), nil
}

// statuslineCommand: this launcher, run as "statusline" (tests set it).
var statuslineCommand = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(exe, "\"\r\n") {
		return "", errors.New("odd path")
	}
	return `"` + exe + `" statusline`, nil
}

var claudeSetupMu sync.Mutex

// serveAIClaudeSetup: GET says whether Claude Code has a status line;
// POST sets "orOS statusline" only where it has none. → {state:
// "ours" | "other" | "none" | "added", ...}
func serveAIClaudeSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		jsonOut(w, http.StatusMethodNotAllowed, map[string]string{"error": "method"})
		return
	}
	if !fromOrOS(r, "X-Oros-AI") {
		jsonOut(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	claudeSetupMu.Lock()
	defer claudeSetupMu.Unlock()
	state, err := claudeStatuslineSetup(r.Method == http.MethodPost)
	if err != nil {
		jsonOut(w, http.StatusOK, map[string]string{"state": "error"})
		return
	}
	jsonOut(w, http.StatusOK, map[string]string{"state": state})
}

func claudeStatuslineSetup(write bool) (string, error) {
	p, err := claudeSettingsPath()
	if err != nil {
		return "", err
	}
	cmd, err := statuslineCommand()
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(p)
	settings := map[string]json.RawMessage{}
	switch {
	case errors.Is(err, os.ErrNotExist):
		raw = nil
	case err != nil:
		return "", err
	case len(raw) > claudeSettingsMx:
		return "", errors.New("too big")
	default:
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &settings); err != nil {
				return "", err // a file we cannot read is never rewritten
			}
		}
	}
	if sl, ok := settings["statusLine"]; ok {
		var s struct {
			Command string `json:"command"`
		}
		if json.Unmarshal(sl, &s) == nil && s.Command == cmd {
			return "ours", nil
		}
		return "other", nil // the person's own status line stays
	}
	if !write {
		return "none", nil
	}
	sl, _ := json.Marshal(map[string]any{"type": "command", "command": cmd, "padding": 0})
	settings["statusLine"] = sl
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	if raw != nil {
		if err := os.WriteFile(p+".oros-backup", raw, 0o600); err != nil {
			return "", err
		}
	}
	if err := writeFileAtomic(p, append(out, '\n')); err != nil {
		return "", err
	}
	return "added", nil
}
