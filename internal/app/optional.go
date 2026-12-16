//go:build !restricted

package app

import "github.com/roman-16/proton-cli/internal/service/pass"

type optionalServices struct {
	Pass *pass.Service
}

func (a *App) setupOptionalServices() { a.Pass = pass.New(a.API, a.Unlock) }
