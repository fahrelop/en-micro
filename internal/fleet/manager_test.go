package fleet

import (
	"errors"
	"testing"
	"time"
)

func TestAutoscaleBackoff(t *testing.T) {
	m := New(Config{})
	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 30 * time.Minute, 30 * time.Minute}
	for i, w := range want {
		m.autoscaleResult(errors.New("droplet limit"))
		if m.asBackoff != w {
			t.Fatalf("attempt %d: backoff %v, want %v", i, m.asBackoff, w)
		}
		if d := time.Until(m.asNext); d < w-time.Second || d > w {
			t.Fatalf("attempt %d: next in %v", i, d)
		}
	}
	m.autoscaleResult(nil)
	if m.asErr != "" || m.asBackoff != 0 || !m.asNext.IsZero() {
		t.Fatal("success must clear the error state")
	}
}
