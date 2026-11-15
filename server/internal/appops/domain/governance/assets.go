// Package governance models a trusted source's metadata projection, never asset content.
package governance

import (
	"errors"
	"strings"
)

type Reference struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Version string `json:"version"`
}
type Asset struct {
	Kind         string      `json:"kind"`
	ID           string      `json:"id"`
	Version      string      `json:"version"`
	VersionState string      `json:"versionState"`
	Dependencies []Reference `json:"dependencies"`
}
type Snapshot struct {
	Source   string  `json:"source"`
	State    string  `json:"state"`
	Complete bool    `json:"complete"`
	Assets   []Asset `json:"assets"`
}

func validReference(kind, id string) bool {
	return kind != "" && id != "" && strings.TrimSpace(kind) == kind && strings.TrimSpace(id) == id && len(kind) <= 64 && len(id) <= 255
}

// NormalizeSnapshot accepts only metadata from a trusted, already-authorized source.
// Missing or partial source evidence is unknown and cannot be presented as an empty inventory.
func NormalizeSnapshot(in Snapshot) (Snapshot, error) {
	if strings.TrimSpace(in.Source) == "" || strings.TrimSpace(in.Source) != in.Source {
		return Snapshot{}, errors.New("asset source required")
	}
	out := Snapshot{Source: in.Source, State: "unknown", Assets: []Asset{}}
	if in.State != "ready" || !in.Complete {
		return out, nil
	}
	seen := map[Reference]bool{}
	for _, a := range in.Assets {
		if !validReference(a.Kind, a.ID) || strings.TrimSpace(a.Version) != a.Version {
			return Snapshot{}, errors.New("invalid asset reference")
		}
		key := Reference{Kind: a.Kind, ID: a.ID}
		if seen[key] {
			return Snapshot{}, errors.New("duplicate asset reference")
		}
		seen[key] = true
		item := Asset{Kind: a.Kind, ID: a.ID, Version: a.Version, VersionState: "unknown", Dependencies: make([]Reference, 0, len(a.Dependencies))}
		if a.Version != "" {
			item.VersionState = "known"
		}
		deps := map[Reference]bool{}
		for _, d := range a.Dependencies {
			if !validReference(d.Kind, d.ID) || strings.TrimSpace(d.Version) != d.Version || deps[d] {
				return Snapshot{}, errors.New("invalid dependency reference")
			}
			deps[d] = true
			item.Dependencies = append(item.Dependencies, d)
		}
		out.Assets = append(out.Assets, item)
	}
	out.State = "ready"
	out.Complete = true
	return out, nil
}
