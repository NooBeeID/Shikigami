package main

import (
	"github.com/NooBeeID/shikigami/internal/agents"
	"github.com/NooBeeID/shikigami/internal/ipc"
	"github.com/NooBeeID/shikigami/internal/launchpreset"
	"github.com/NooBeeID/shikigami/internal/provider"
	"github.com/NooBeeID/shikigami/internal/session"
)

func init() {
	RegisterModule("presets", func(srv *ipc.Server, d *Deps) {
		store := launchpreset.Open(launchpreset.DefaultPath(d.DataDir))
		d.Provide("presets.store", store)
		launchpreset.RegisterIPC(srv, store)
		session.PresetGuard = provider.ValidatePreset
		agents.PresetLookup = func(id string) (string, bool) {
			p, err := store.Get(id)
			if err != nil {
				return "", false
			}
			return p.Provider, true
		}
		provider.SetPresetSource(func(id string) (provider.PresetSpec, bool) {
			p, err := store.Get(id)
			if err != nil {
				return provider.PresetSpec{}, false
			}
			spec := provider.PresetSpec{ProviderID: p.Provider, Env: p.Env}
			if p.Command != "" {
				toks, err := launchpreset.SplitCommand(p.Command)
				if err != nil || len(toks) == 0 {
					return provider.PresetSpec{}, false
				}
				spec.Binary, spec.Args = toks[0], toks[1:]
			}
			return spec, true
		})
	})
}
