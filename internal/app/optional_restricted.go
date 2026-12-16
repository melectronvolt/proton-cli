//go:build restricted

package app

type optionalServices struct{}

func (a *App) setupOptionalServices() { a.IDCache = nil }
