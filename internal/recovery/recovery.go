package recovery

import (
	"context"
	"errors"
	"math/rand"
	"net"
	"strings"
	"time"

	"github.com/example/agent-foundation/internal/model"
	"github.com/example/agent-foundation/pkg/contracts"
)

func Classify(err error) contracts.AgentError {
	if err == nil {
		return contracts.AgentError{}
	}
	var he *model.HTTPError
	if errors.As(err, &he) {
		switch he.StatusCode {
		case 401, 403:
			return contracts.AgentError{Code: "provider_auth", Category: "auth", Message: err.Error(), ShouldFallback: true}
		case 404:
			return contracts.AgentError{Code: "model_not_found", Category: "model", Message: err.Error(), ShouldFallback: true}
		case 429:
			return contracts.AgentError{Code: "rate_limit", Category: "rate_limit", Message: err.Error(), Retryable: true, RetryAfter: 1}
		case 500, 502, 503:
			return contracts.AgentError{Code: "provider_unavailable", Category: "provider", Message: err.Error(), Retryable: true}
		}
	}
	if errors.Is(err, context.Canceled) {
		return contracts.AgentError{Code: "cancelled", Category: "cancelled", Message: err.Error()}
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return contracts.AgentError{Code: "timeout", Category: "network", Message: err.Error(), Retryable: true}
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "context") && strings.Contains(msg, "token") {
		return contracts.AgentError{Code: "context_overflow", Category: "context", Message: err.Error(), Retryable: true, ShouldCompress: true}
	}
	return contracts.AgentError{Code: "internal_error", Category: "internal", Message: err.Error()}
}

func Backoff(attempt int, base time.Duration) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	max := base << attempt
	if max > 30*time.Second {
		max = 30 * time.Second
	}
	return max/2 + time.Duration(rand.Int63n(int64(max/2)+1))
}

func Decide(e contracts.AgentError, attempt, max int) contracts.RecoveryDecision {
	if e.ShouldCompress {
		return contracts.RecoveryDecision{Action: "compress", Reason: e.Code}
	}
	if e.Retryable && attempt < max {
		return contracts.RecoveryDecision{Action: "retry", Delay: Backoff(attempt, time.Second), Reason: e.Code}
	}
	if e.ShouldFallback {
		return contracts.RecoveryDecision{Action: "fallback", Reason: e.Code}
	}
	return contracts.RecoveryDecision{Action: "fail", Reason: e.Code}
}
