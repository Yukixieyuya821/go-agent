package session

import (
	"context"
	"github.com/example/agent-foundation/pkg/contracts"
)

type Store interface {
	CreateSession(context.Context, contracts.RunRequest) (*contracts.Session, error)
	GetSession(context.Context, string) (*contracts.Session, error)
	ResetSession(context.Context, string) error
	ListMessages(context.Context, string) ([]contracts.Message, error)
}
