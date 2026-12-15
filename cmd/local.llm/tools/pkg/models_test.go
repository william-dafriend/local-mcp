package pkg

import "testing"

func TestSpeedLabelClassifiesByDecodeThroughput(t *testing.T) {
	cases := []struct {
		decode any
		want   string
	}{
		{53.715, speedFast},
		{speedFastMinDecodeTps, speedFast},
		{20.0, speedMedium},
		{speedMediumMinDecodeTps, speedMedium},
		{5.0, speedSlow},
		{0.0, speedSlow},
	}

	for _, c := range cases {
		got := speedLabel(Model{Stats: map[string]any{"decode_tps": c.decode}})
		if got != c.want {
			t.Fatalf("decode %v should classify as %q, got %q", c.decode, c.want, got)
		}
	}
}

func TestSpeedLabelLeavesModelsWithoutDecodeStatsUnclassified(t *testing.T) {
	for _, stats := range []map[string]any{
		nil,
		{},
		{"prefill_tps": 493.867},
		{"decode_tps": "53.715"},
	} {
		if got := speedLabel(Model{Stats: stats}); got != "" {
			t.Fatalf("stats %v should leave the model unclassified, got %q", stats, got)
		}
	}
}
