package otelconfig

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"strings"

	"gopkg.in/yaml.v3"
)

type Partial struct {
	Receivers  map[string]any `yaml:"receivers,omitempty"`
	Processors map[string]any `yaml:"processors,omitempty"`
	Connectors map[string]any `yaml:"connectors,omitempty"`
	Exporters  map[string]any `yaml:"exporters,omitempty"`
	Extensions map[string]any `yaml:"extensions,omitempty"`
	Service    Service        `yaml:"service,omitempty"`

	// sha256-hash of the entire config contents
	Hash string `yaml:"-"`
}

type Service struct {
	Extensions []string                  `yaml:"extensions,omitempty"`
	Pipelines  map[string]map[string]any `yaml:"pipelines,omitempty"`
}

func ConfigBytesToPartial(data []byte) (Partial, error) {
	out := Partial{}
	hash := sha256.Sum256(data)
	if err := yaml.Unmarshal(data, &out); err != nil {
		return Partial{}, err
	}
	if err := out.validateIDs(); err != nil {
		return Partial{}, err
	}
	out.Hash = hex.EncodeToString(hash[:])
	return out, nil
}

func (p *Partial) validateIDs() error {
	for section, components := range map[string]map[string]any{
		"receivers":  p.Receivers,
		"processors": p.Processors,
		"connectors": p.Connectors,
		"exporters":  p.Exporters,
		"extensions": p.Extensions,
	} {
		for id := range components {
			if _, err := ParseID(id); err != nil {
				return fmt.Errorf("%s: %w", section, err)
			}
		}
	}
	for id := range p.Service.Pipelines {
		if _, err := ParseID(id); err != nil {
			return fmt.Errorf("service::pipelines: %w", err)
		}
	}
	return nil
}

const collisionSuffixLen = 8

// MergePartial merges left to right: on collision the leftmost ID is kept and later ones are suffixed.
// Partials with the same hash are merged once.
func MergePartial(ps ...Partial) Partial {
	out := Partial{
		Receivers:  map[string]any{},
		Processors: map[string]any{},
		Connectors: map[string]any{},
		Exporters:  map[string]any{},
		Extensions: map[string]any{},
		Service: Service{
			Pipelines: map[string]map[string]any{},
		},
	}
	seen := map[string]struct{}{}
	hash := sha256.New()
	for _, p := range ps {
		if _, ok := seen[p.Hash]; ok {
			continue
		}
		seen[p.Hash] = struct{}{}
		hash.Write([]byte(p.Hash))
		out.merge(p)
	}
	out.Hash = hex.EncodeToString(hash.Sum(nil))
	return out
}

func (p *Partial) merge(other Partial) {
	// The collector rejects a connector sharing an ID with a receiver or exporter.
	receivers := collisions(other.Receivers, other.Hash, p.Receivers, p.Connectors)
	exporters := collisions(other.Exporters, other.Hash, p.Exporters, p.Connectors)
	connectors := collisions(other.Connectors, other.Hash, p.Connectors, p.Receivers, p.Exporters)
	processors := collisions(other.Processors, other.Hash, p.Processors)
	extensions := collisions(other.Extensions, other.Hash, p.Extensions)
	pipelines := collisions(other.Service.Pipelines, other.Hash, p.Service.Pipelines)

	refs := refRenamer{extensions: extensions, pipelines: pipelines}
	refs.copyComponents(p.Receivers, other.Receivers, receivers)
	refs.copyComponents(p.Exporters, other.Exporters, exporters)
	refs.copyComponents(p.Connectors, other.Connectors, connectors)
	refs.copyComponents(p.Processors, other.Processors, processors)
	refs.copyComponents(p.Extensions, other.Extensions, extensions)

	maps.Copy(receivers, connectors)
	maps.Copy(exporters, connectors)
	stages := map[string]map[string]string{
		"receivers":  receivers,
		"processors": processors,
		"exporters":  exporters,
	}
	for id, pipeline := range other.Service.Pipelines {
		renamed := make(map[string]any, len(pipeline))
		for stage, ids := range pipeline {
			renamed[stage] = renameIDs(ids, stages[stage])
		}
		p.Service.Pipelines[renameID(id, pipelines)] = renamed
	}
	for _, id := range other.Service.Extensions {
		p.Service.Extensions = append(p.Service.Extensions, renameID(id, extensions))
	}
}

// collisions maps each ID in src that is already taken to its suffixed ID.
func collisions[T any](src map[string]T, hash string, taken ...map[string]T) map[string]string {
	renamed := map[string]string{}
	for id := range src {
		for _, t := range taken {
			if _, ok := t[id]; ok {
				renamed[id] = suffixID(id, hash)
				break
			}
		}
	}
	return renamed
}

// Config fields of the routing and failover connectors.
var pipelineRefFields = map[string]struct{}{
	"default_pipelines": {},
	"pipelines":         {},
	"priority_levels":   {},
}

type refRenamer struct {
	extensions map[string]string
	pipelines  map[string]string
}

func (r refRenamer) copyComponents(dst, src map[string]any, renamed map[string]string) {
	for id, config := range src {
		dst[renameID(id, renamed)] = r.renameRefs(config)
	}
}

// renameRefs treats any string equal to a renamed extension ID as a reference to that extension.
func (r refRenamer) renameRefs(config any) any {
	switch config := config.(type) {
	case map[string]any:
		out := make(map[string]any, len(config))
		for field, v := range config {
			if _, ok := pipelineRefFields[field]; ok {
				out[field] = renameIDs(v, r.pipelines)
			} else {
				out[field] = r.renameRefs(v)
			}
		}
		return out
	case []any:
		out := make([]any, len(config))
		for i, v := range config {
			out[i] = r.renameRefs(v)
		}
		return out
	case string:
		return renameID(config, r.extensions)
	default:
		return config
	}
}

// renameIDs renames an ID or an arbitrarily nested list of IDs.
func renameIDs(ids any, renamed map[string]string) any {
	switch ids := ids.(type) {
	case []any:
		out := make([]any, len(ids))
		for i, id := range ids {
			out[i] = renameIDs(id, renamed)
		}
		return out
	case string:
		return renameID(ids, renamed)
	default:
		return ids
	}
}

func renameID(id string, renamed map[string]string) string {
	if newID, ok := renamed[id]; ok {
		return newID
	}
	return id
}

func suffixID(id, hash string) string {
	suffix := hash[:min(collisionSuffixLen, len(hash))]
	// "-" is only valid in the name part of a type/name ID.
	if strings.Contains(id, "/") {
		return id + "-" + suffix
	}
	return id + "/" + suffix
}
