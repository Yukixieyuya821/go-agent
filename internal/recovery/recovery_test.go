package recovery

import (
	"github.com/example/agent-foundation/internal/model"
	"testing"
	"time"
)

func TestClassifyHTTP(t *testing.T) {
	e := Classify(&model.HTTPError{StatusCode: 429})
	if e.Code != "rate_limit" || !e.Retryable {
		t.Fatalf("%+v", e)
	}
}
func TestBackoffBounded(t *testing.T) {
	d := Backoff(20, time.Second)
	if d <= 0 || d > 30*time.Second {
		t.Fatal(d)
	}
}
