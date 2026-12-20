package telemetry

import (
	"errors"

	"go.opentelemetry.io/otel/attribute"
)

type Subject struct {
	NamespaceID string
	InstanceID  string
	ComponentID string
}

func Global() Subject {
	return Subject{}
}

func Namespace(ns string) Subject {
	return Subject{NamespaceID: ns}
}

func Collector(ns, instance string) Subject {
	return Subject{NamespaceID: ns, InstanceID: instance}
}

func Component(ns, instance, component string) Subject {
	return Subject{NamespaceID: ns, InstanceID: instance, ComponentID: component}
}

func (s Subject) Granularity() Granularity {
	switch {
	case s.ComponentID != "":
		return GranularityComponent
	case s.InstanceID != "":
		return GranularityCollector
	case s.NamespaceID != "":
		return GranularityNamespace
	default:
		return GranularityGlobal
	}
}

func (s Subject) Attributes() []attribute.KeyValue {
	var attrs []attribute.KeyValue
	if s.NamespaceID != "" {
		attrs = append(attrs, AttrNamespaceID.String(s.NamespaceID))
	}
	if s.InstanceID != "" {
		attrs = append(attrs, AttrInstanceID.String(s.InstanceID))
	}
	if s.ComponentID != "" {
		attrs = append(attrs, AttrComponentID.String(s.ComponentID))
	}
	return attrs
}

func (s Subject) validate() error {
	switch s.Granularity() {
	case GranularityComponent:
		if s.InstanceID == "" {
			return errors.New("component subject is missing an instance ID")
		}
		fallthrough
	case GranularityCollector:
		if s.NamespaceID == "" {
			return errors.New("collector subject is missing a namespace ID")
		}
	}
	return nil
}
