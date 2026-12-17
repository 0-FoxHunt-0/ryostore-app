package ui

import (
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

func TestProviderMatchesHost(t *testing.T) {
	for _, d := range model.SupportedDistros() {
		for _, kind := range []model.ProviderKind{model.ProviderDNF, model.ProviderPacman, model.ProviderXBPS, model.ProviderNixConfig} {
			want := (kind == model.ProviderDNF && d == model.DistroFedora) || (kind == model.ProviderPacman && (d == model.DistroArch || d == model.DistroCachyOS)) || (kind == model.ProviderXBPS && d == model.DistroVoid) || (kind == model.ProviderNixConfig && d == model.DistroNixOS)
			if providerMatchesHost(d, kind) != want {
				t.Errorf("provider %s on %s", kind, d)
			}
		}
	}
}
