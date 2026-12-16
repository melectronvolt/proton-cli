package proton

import (
	"slices"

	"github.com/roman-16/proton-cli/internal/errs"
)

// Batch est la réponse à une opération sur plusieurs éléments. Un succès
// HTTP ne dit rien du résultat de chaque élément.
type Batch[T any] struct {
	Responses []struct {
		Index      *int
		ID, LinkID string
		Response   T
	}
}

// BatchStatus donne le résultat d'un élément du lot.
type BatchStatus struct {
	Code  int
	Error string
}

func (s BatchStatus) Refusal() string {
	if s.Error != "" {
		return s.Error
	}
	if !Succeeded(s.Code) {
		return "Proton did not accept it"
	}
	return ""
}

// Ordered suit les numéros fournis par Contacts et Calendar.
func (b Batch[T]) Ordered(count int) ([]T, error) { return b.order(count, nil) }

// ForIDs suit les identifiants de Mail et Drive. Sur les routes qui
// n'en renvoient aucun, la position dans le lot sert de référence.
func (b Batch[T]) ForIDs(ids []string) ([]T, error) { return b.order(len(ids), ids) }

func (b Batch[T]) order(count int, ids []string) ([]T, error) {
	if len(b.Responses) != count {
		return nil, errs.Problemf("Proton returned %d results for %d changes. Check what changed before trying again.", len(b.Responses), count)
	}
	out := make([]T, count)
	seen := make([]bool, count)
	for i, entry := range b.Responses {
		pos := i
		switch {
		case ids != nil && entry.ID != "":
			pos = slices.Index(ids, entry.ID)
		case ids != nil && entry.LinkID != "":
			pos = slices.Index(ids, entry.LinkID)
		case entry.Index != nil:
			pos = *entry.Index
		case ids == nil && count > 1:
			return nil, errs.Problemf("Proton did not identify a result. Check what changed before trying again.")
		}
		if pos < 0 || pos >= count || seen[pos] {
			return nil, errs.Problemf("Proton returned an unexpected or duplicate result. Check what changed before trying again.")
		}
		out[pos], seen[pos] = entry.Response, true
	}
	return out, nil
}
