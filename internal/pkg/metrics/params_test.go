package metrics

import "testing"

func TestParamsFilter(t *testing.T) {
	none := params{}
	if !none.Filter("anything") {
		t.Fatal("empty prefix should match any line")
	}

	p := params{Prefix: "llamacpp:"}
	if !p.Filter("llamacpp:tokens_total 5") {
		t.Fatal("line with matching prefix should pass")
	}
	if p.Filter("process_cpu_seconds_total 0.1") {
		t.Fatal("line without matching prefix should be filtered")
	}
}

func TestParamsLimited(t *testing.T) {
	none := params{}
	if none.Limited(5) {
		t.Fatal("zero limit should never limit")
	}

	p := params{Limit: 2}
	if p.Limited(1) {
		t.Fatal("count below limit should not limit")
	}
	if !p.Limited(2) {
		t.Fatal("count at limit should limit")
	}
	if !p.Limited(3) {
		t.Fatal("count above limit should limit")
	}
}
