package report

import (
	"sort"
	"strings"
	"testing"

	"github.com/SuperMarioYL/egressbook/internal/model"
)

// TestComputeDiffIsDeterministic: the diff sections are assembled from map
// iteration, whose order Go randomizes. The same pair of ledgers must always
// yield the same, sorted report.
func TestComputeDiffIsDeterministic(t *testing.T) {
	from := &model.Ledger{}
	to := model.NewLedger("host", nil, []model.EgressItem{
		{Kind: model.KindSystemPrompt, DestProvider: "Zhipu (GLM)", Bytes: 10},
		{Kind: model.KindUserMessage, DestProvider: "OpenAI", Bytes: 20},
		{Kind: model.KindToolResult, DestProvider: "Anthropic (Claude)", Bytes: 30},
		{Kind: model.KindGitArtifact, DestProvider: "OpenAI", Bytes: 40},
	})

	first := ComputeDiff(from, to)
	if len(first.NewDestinations) != 3 || len(first.NewKinds) != 4 {
		t.Fatalf("diff shape = %d destinations, %d kinds; want 3, 4", len(first.NewDestinations), len(first.NewKinds))
	}
	for i := 0; i < 50; i++ {
		got := ComputeDiff(from, to)
		if strings.Join(got.NewDestinations, "|") != strings.Join(first.NewDestinations, "|") ||
			strings.Join(got.NewKinds, "|") != strings.Join(first.NewKinds, "|") ||
			strings.Join(got.ProviderDeltas, "|") != strings.Join(first.ProviderDeltas, "|") {
			t.Fatalf("run %d printed a different diff:\n%+v\nvs\n%+v", i, got, first)
		}
	}
	for _, section := range [][]string{first.NewDestinations, first.NewKinds, first.ProviderDeltas} {
		if !sort.StringsAreSorted(section) {
			t.Errorf("section is not sorted: %v", section)
		}
	}
}
