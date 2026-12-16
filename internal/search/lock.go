package search

import (
	"context"
	"log/slog"
	"path/filepath"

	"github.com/roman-16/proton-cli/internal/localfile"
)

func (s *Store) Claim() (*localfile.Lock, error) {
	if err := s.ensureDir(); err != nil {
		return nil, err
	}
	return localfile.Claim(s.lockPath())
}

func (s *Store) lockPath() string { return filepath.Join(s.dir, "lock") }

// ForQuery prend le verrou avant de charger le journal. Sinon, entre la
// lecture et le verrouillage, une autre commande pourrait ajouter des lignes
// que notre copie prendrait pour une écriture interrompue et tronquerait.
// Si une mise à jour est déjà en cours, lire la copie sans rien écrire.
// Recorded and not counted: les erreurs de synchronisation laissent
// disponibles les résultats de la dernière lecture complète.
func ForQuery[T Session](ctx context.Context, s *Store, app App, open func(context.Context) (T, error)) (T, error) {
	var lock *localfile.Lock
	if !s.Preview {
		var err error
		lock, err = s.Claim()
		if err != nil {
			slog.DebugContext(ctx, "search: using the existing index", "app", app, "error", err)
		}
		defer lock.Release()
	}
	if !s.Exists(app) {
		var zero T
		return zero, ErrNotIndexed
	}
	x, err := open(ctx)
	if err == nil && lock != nil {
		if _, syncErr := x.Sync(ctx); syncErr != nil {
			slog.DebugContext(ctx, "search: could not refresh the index", "app", app, "error", syncErr)
		}
	}
	return x, err
}
