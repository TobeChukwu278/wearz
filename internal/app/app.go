// Package app wires the application's dependencies together.
package app

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/TobeChukwu278/wearz.git/internal/config"
	"github.com/TobeChukwu278/wearz.git/internal/database"
	"github.com/TobeChukwu278/wearz.git/internal/web"
)

// Application is a fully assembled WEARZ instance.
type Application struct {
	// Handler serves all HTTP routes.
	Handler http.Handler

	db *database.DB
}

// New assembles the application. It deliberately does not verify database
// connectivity, so an instance can start and report readiness separately.
func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Application, error) {
	db, err := database.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	return &Application{
		Handler: web.NewRouter(logger, db),
		db:      db,
	}, nil
}

// Close releases the application's resources.
func (a *Application) Close() {
	a.db.Close()
}
