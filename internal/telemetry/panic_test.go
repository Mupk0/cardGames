package telemetry

import (
	"strings"
	"testing"
)

func TestProtect(t *testing.T) {
	if !Protect(t.Context(), "test", func() {}) {
		t.Error("a normal call is reported as a panic")
	}
	if !strings.Contains(scrape(t), "cardsgo_panics_total 0") {
		t.Error("the metric must be zero before the first panic")
	}
	if Protect(t.Context(), "test", func() { panic("bug") }) {
		t.Error("the panic is not reported")
	}
	if !strings.Contains(scrape(t), "cardsgo_panics_total 1") {
		t.Error("the panic is not counted")
	}
}
