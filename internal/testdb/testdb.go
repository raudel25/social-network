// Package testdb starts the PostgreSQL that the integration tests use.
package testdb

import (
	"context"
	"fmt"
	"log"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Start runs PostgreSQL in Docker and returns its connection string and a
// function that stops it.
func Start(ctx context.Context) (string, func(), error) {
	container, err := postgres.Run(ctx, "postgres:16",
		postgres.WithDatabase("social_network"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return "", nil, fmt.Errorf("starting postgres (is Docker running? use -short to skip): %w", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return "", nil, err
	}

	stop := func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			log.Printf("terminating postgres: %s", err)
		}
	}

	return dsn, stop, nil
}
