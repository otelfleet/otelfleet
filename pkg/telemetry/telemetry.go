package telemetry

import (
	"fmt"

	"go.opentelemetry.io/otel/attribute"
)

type Layer string

const (
	LayerInternal  Layer = "internal"
	LayerFleet     Layer = "fleet"
	LayerCollector Layer = "collector"
)

var Layers = []Layer{LayerInternal, LayerFleet, LayerCollector}

type Granularity string

const (
	GranularityGlobal    Granularity = "global"
	GranularityNamespace Granularity = "namespace"
	GranularityCollector Granularity = "collector"
	GranularityComponent Granularity = "component"
)

const (
	AttrLayer       = attribute.Key("otelfleet.layer")
	AttrNamespaceID = attribute.Key("otelfleet.namespace.id")
	AttrInstanceID  = attribute.Key("service.instance.id")
	AttrComponentID = attribute.Key("otelcol.component.id")
)

var validPairs = map[Layer]map[Granularity]bool{
	LayerInternal: {
		GranularityGlobal:    true,
		GranularityNamespace: true,
	},
	LayerFleet: {
		GranularityGlobal:    true,
		GranularityNamespace: true,
		GranularityCollector: true,
	},
	LayerCollector: {
		GranularityNamespace: true,
		GranularityCollector: true,
		GranularityComponent: true,
	},
}

func Validate(layer Layer, subject Subject) error {
	pairs, ok := validPairs[layer]
	if !ok {
		return fmt.Errorf("unknown telemetry layer %q", layer)
	}
	if err := subject.validate(); err != nil {
		return err
	}
	if g := subject.Granularity(); !pairs[g] {
		return fmt.Errorf("telemetry layer %q does not allow %s granularity", layer, g)
	}
	return nil
}

func Attributes(layer Layer, subject Subject) []attribute.KeyValue {
	return append([]attribute.KeyValue{AttrLayer.String(string(layer))}, subject.Attributes()...)
}
