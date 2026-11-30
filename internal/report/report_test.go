package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/SuperMarioYL/egressbook/internal/model"
)

func TestShortFileKeepsFileName(t *testing.T) {
	cases := map[string]string{
		"/tmp/demo-home/.zcode/cli/rollout/model-io-sess-test.jsonl":   "…/rollout/model-io-sess-test.jsonl",
		"/tmp/demo-home/.codex/sessions/2026/09/18/rollout-test.jsonl": "…/18/rollout-test.jsonl",
		"/tmp/demo-home/.claude/projects/-proj/abc.jsonl":              "…/-proj/abc.jsonl",
		"abc.jsonl":     "abc.jsonl",
		"dir/abc.jsonl": "dir/abc.jsonl",
	}
	for in, want := range cases {
		if got := shortFile(in); got != want {
			t.Errorf("shortFile(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestRenderUnknownTimestamp: an item whose log record carried no parseable
// timestamp must render as unknown, not as a plausible date.
func TestRenderUnknownTimestamp(t *testing.T) {
	led := &model.Ledger{
		GeneratedAt: time.Now().UTC(),
		Source:      "host",
		Harnesses:   []model.Coverage{{Harness: "zcode", SessionsFound: 1, SessionsParsed: 1}},
		Items: []model.EgressItem{{
			Harness:      "zcode",
			Kind:         model.KindUserMessage,
			DestProvider: "Zhipu (GLM)",
			Bytes:        5,
			Evidence:     model.Locator{File: "/home/u/.zcode/cli/rollout/a.jsonl", Line: 2, Offset: 41, Length: 120},
		}},
	}
	var term bytes.Buffer
	Terminal(&term, led)
	if !strings.Contains(term.String(), "time unknown") {
		t.Errorf("terminal table does not label the unrecorded timestamp:\n%s", term.String())
	}

	var page bytes.Buffer
	if err := HTML(&page, led); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "time unknown") {
		t.Error("HTML report does not label the unrecorded timestamp")
	}
}

// TestHTMLReportEvidenceNamesTheFile checks the rendered artifact, not just the
// helper: the shareable report's evidence column must identify the log file.
func TestHTMLReportEvidenceNamesTheFile(t *testing.T) {
	led := &model.Ledger{
		GeneratedAt: time.Now().UTC(),
		Source:      "host",
		Harnesses:   []model.Coverage{{Harness: "claude-code", SessionsFound: 1, SessionsParsed: 1}},
		Items: []model.EgressItem{{
			Timestamp:    time.Now().UTC(),
			Harness:      "claude-code",
			SessionID:    "abc",
			Kind:         model.KindUserMessage,
			DestProvider: "Anthropic (Claude)",
			Bytes:        12,
			Evidence:     model.Locator{File: "/home/u/.claude/projects/-proj/abc.jsonl", Line: 7},
		}},
	}
	var buf bytes.Buffer
	if err := HTML(&buf, led); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "abc.jsonl:7") {
		t.Errorf("HTML evidence column does not name the log file:\n%s", buf.String())
	}
}
