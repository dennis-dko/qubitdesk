package service

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// ConfigReader reads the options of the system configuration a rule obeys.
type ConfigReader interface {
	Bool(ctx context.Context, name string) (bool, error)
	String(ctx context.Context, name string) (string, error)
	Number(ctx context.Context, name string) (int, error)
}

// configured is what an option of text says, or its default where a service was
// given no configuration to read.
func configured(ctx context.Context, config ConfigReader, name string) (string, error) {
	if config == nil {
		option, _ := model.ConfigOptionNamed(name)

		return option.Default, nil
	}

	return config.String(ctx, name)
}
