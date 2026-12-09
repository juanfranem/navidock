package images

import (
	"context"
	"errors"

	"github.com/juanfranem/navidock/internal/integration"
)

// ghcrTags is written in the next step (AC4).
func (g Images) ghcrTags(_ context.Context, _ integration.Env, _ string) ([]tag, error) {
	return nil, errors.New("not implemented")
}
