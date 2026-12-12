package kernel

import (
	"encoding/json"
	"sort"
)

type EngineManifest struct {
	ID          string   `json:"id"`
	AtomicNum   uint16   `json:"atomic_number"`
	Category    string   `json:"category"`
	Description string   `json:"description"`
	ValenceReq  uint16   `json:"valence_req"`
	Tags        []string `json:"tags"`
}

type Registry struct {
	sup       *Supervisor
	manifests map[string]EngineManifest
	presets   map[string][]string
}

func NewRegistry(sup *Supervisor) *Registry {
	return &Registry{
		sup:       sup,
		manifests: make(map[string]EngineManifest),
		presets:   make(map[string][]string),
	}
}

func (r *Registry) RegisterElement(m EngineManifest, impl Engine, defaultOn bool) {
	r.manifests[m.ID] = m
	r.sup.Register(impl, defaultOn)
}

func (r *Registry) DefineMolecule(name string, engineIDs ...string) {
	r.presets[name] = engineIDs
}

func (r *Registry) ActivateMolecule(name string) error {
	targetList, ok := r.presets[name]
	if !ok {
		return nil
	}
	desired := make(map[string]bool, len(targetList))
	for _, id := range targetList {
		desired[id] = true
	}
	for id := range r.manifests {
		if err := r.sup.Toggle(id, desired[id]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Registry) CatalogJSON() ([]byte, error) {
	list := make([]EngineManifest, 0, len(r.manifests))
	for _, m := range r.manifests {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].AtomicNum < list[j].AtomicNum })
	return json.MarshalIndent(list, "", "  ")
}
