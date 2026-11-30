package ingest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SuperMarioYL/egressbook/internal/model"
)

func TestParseZcodeSample(t *testing.T) {
	evs, gaps, err := ParseZcode(filepath.Join("..", "..", "testdata", "samples", "zcode_sample.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) == 0 {
		t.Fatal("expected events from zcode sample")
	}
	var sys, tool, git int
	for _, e := range evs {
		if e.Harness != "zcode" {
			t.Errorf("harness = %q", e.Harness)
		}
		switch e.Kind {
		case model.KindSystemPrompt:
			sys++
		case model.KindToolResult:
			tool++
		case model.KindGitArtifact:
			git++
		}
	}
	if sys != 2 {
		t.Errorf("system blocks = %d, want 2", sys)
	}
	if tool != 1 {
		t.Errorf("tool results = %d, want 1", tool)
	}
	if git != 1 {
		t.Errorf("git artifacts = %d, want 1", git)
	}
	if len(gaps) != 0 {
		t.Logf("gaps (informational): %v", gaps)
	}
}

func TestParseCodexSample(t *testing.T) {
	evs, _, err := ParseCodex(filepath.Join("..", "..", "testdata", "samples", "codex_sample.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 3 {
		t.Fatalf("events = %d, want 3 (system + user + tool output)", len(evs))
	}
	if evs[0].Kind != model.KindSystemPrompt {
		t.Errorf("first kind = %s, want system_prompt", evs[0].Kind)
	}
	if evs[2].Kind != model.KindToolResult {
		t.Errorf("third kind = %s, want tool_result", evs[2].Kind)
	}
}

func TestParseClaudeSample(t *testing.T) {
	evs, gaps, err := ParseClaude(filepath.Join("..", "..", "testdata", "samples", "claude_sample.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 {
		t.Fatalf("events = %d, want 2 (user text + tool result)", len(evs))
	}
	if evs[0].Kind != model.KindUserMessage {
		t.Errorf("kind = %s, want user_message", evs[0].Kind)
	}
	if evs[1].Kind != model.KindToolResult {
		t.Errorf("kind = %s, want tool_result", evs[1].Kind)
	}
	if len(gaps) == 0 {
		t.Error("expected honest gap notes for claude-code (system prompt + provider not in logs)")
	}
}

func TestClassifyText(t *testing.T) {
	cases := map[string]model.ItemKind{
		"hello please help":                  model.KindUserMessage,
		"main.go:\n```go\nx\n```":            model.KindFileContent,
		"```\nSELECT 1\n```":                 model.KindCodeSnippet,
		"diff --git a/x b/x":                 model.KindGitArtifact,
	}
	for in, want := range cases {
		if got := ClassifyText(in); got != want {
			t.Errorf("ClassifyText(%q) = %s, want %s", in, got, want)
		}
	}
}

// TestClassifyRealGitDiff: a real diff carries hunk-body lines that look like
// path headers (" src/server.go:"), and the git_artifact marker must win.
func TestClassifyRealGitDiff(t *testing.T) {
	diff := "diff --git a/src/server.go b/src/server.go\n" +
		"index 1a2b3c4..5d6e7f8 100644\n" +
		"--- a/src/server.go\n" +
		"+++ b/src/server.go\n" +
		"@@ -1,4 +1,5 @@\n" +
		" package main\n" +
		" \n" +
		" src/server.go:\n" +
		"+// added\n"
	if got := ClassifyText(diff); got != model.KindGitArtifact {
		t.Errorf("ClassifyText(real diff) = %s, want %s", got, model.KindGitArtifact)
	}
}

func TestDiscoverMissingDir(t *testing.T) {
	dir := t.TempDir()
	res := Discover("zcode", filepath.Join(dir, "nope"))
	if len(res.Files) != 0 || len(res.Gaps) == 0 {
		t.Errorf("expected 0 files + gap note for missing dir, got %+v", res)
	}
}

// TestDiscoverReportsUnreadableSubdir guards the same honesty contract as the
// absent-root gap one level down: a session directory the traversal cannot
// read must be reported, not silently dropped from the session count.
func TestDiscoverReportsUnreadableSubdir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: permission bits do not block reads")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	for _, d := range []string{filepath.Join(root, "open"), locked} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "sess.jsonl"), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o755) // let the temp dir cleanup traverse it again

	res := Discover("zcode", root)
	if len(res.Files) != 1 {
		t.Fatalf("files = %v, want only the readable directory's session", res.Files)
	}
	if len(res.Gaps) == 0 {
		t.Fatalf("no gap for the unreadable directory; got files=%v", res.Files)
	}
	joined := strings.Join(res.Gaps, " | ")
	if !strings.Contains(joined, "locked") || !strings.Contains(joined, "cannot read") {
		t.Errorf("gaps = %q, want the unreadable directory named with its read error", joined)
	}
}

// TestUntimedRecordIsLabelledNotStamped: a record with no parseable timestamp
// must not inherit the scan clock (which would place the egress in the present
// and make `diff --since` call it new); it is time-unknown and reported.
func TestUntimedRecordIsLabelledNotStamped(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]struct {
		parse func(string) ([]RawEvent, []string, error)
		body  string
	}{
		"zcode": {
			parse: ParseZcode,
			body: `{"requestId":"r1","model":{"modelId":"zhipu/glm-5.3","providerId":"zhipu"},` +
				`"request":{"body":{"model":"m","messages":[{"role":"user","content":[{"type":"text","text":"no clock"}]}]}}}` + "\n",
		},
		"codex": {
			parse: ParseCodex,
			body: `{"type":"session_meta","payload":{"session_id":"s1","model_provider":"openai",` +
				`"base_instructions":{"text":"no clock"}}}` + "\n",
		},
		"claude-code": {
			parse: ParseClaude,
			body:  `{"type":"user","message":{"role":"user","content":"no clock"},"uuid":"u1"}` + "\n",
		},
	}
	for harness, tc := range cases {
		t.Run(harness, func(t *testing.T) {
			path := filepath.Join(dir, harness+".jsonl")
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			evs, gaps, err := tc.parse(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(evs) == 0 {
				t.Fatal("expected an event from the untimed record")
			}
			for _, e := range evs {
				if !e.Timestamp.IsZero() {
					t.Errorf("timestamp = %v, want the zero time (not the scan clock)", e.Timestamp)
				}
			}
			if joined := strings.Join(gaps, " | "); !strings.Contains(joined, "no parseable timestamp") {
				t.Errorf("gaps = %q, want an unrecorded-timestamp gap", joined)
			}
		})
	}
}

// TestParsedSamplesKeepTheirTimestamps is the positive control for the change
// above: log records that do carry a timestamp still produce real instants.
func TestParsedSamplesKeepTheirTimestamps(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "samples", "zcode_sample.jsonl")
	evs, _, err := ParseZcode(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if e.Timestamp.IsZero() {
			t.Fatalf("timestamped sample produced a zero-time event: %+v", e)
		}
	}
}

// TestEvidenceOffsetMatchesLineStart: the evidence locator's byte span must
// identify the log line that carries the payload, not byte 0 of the file.
func TestEvidenceOffsetMatchesLineStart(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "samples", "codex_sample.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	evs, _, err := ParseCodex(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) < 3 {
		t.Fatalf("events = %d, want at least 3", len(evs))
	}
	wantOff, wantLen := int64(len(lines[0])+1), len(lines[1])
	var onSecondLine int
	for _, e := range evs {
		switch e.Line {
		case 1:
			if e.Offset != 0 || e.Length != len(lines[0]) {
				t.Errorf("line-1 locator = (%d,%d), want (0,%d)", e.Offset, e.Length, len(lines[0]))
			}
		case 2:
			onSecondLine++
			if e.Offset != wantOff || e.Length != wantLen {
				t.Errorf("line-2 locator = (%d,%d), want (%d,%d)", e.Offset, e.Length, wantOff, wantLen)
			}
		default:
			if e.Offset == 0 {
				t.Errorf("event on line %d still points at offset 0", e.Line)
			}
		}
	}
	if onSecondLine == 0 {
		t.Fatal("expected an event on log line 2")
	}
}

func TestMain(m *testing.M) {
	// tests run from package dir; nothing global needed
	os.Exit(m.Run())
}
