package intel

import (
	"fmt"

	"github.com/canonical/lscompute/pkg/machine/host"
)

// AdditionalProperties returns device specific properties
func AdditionalProperties(h host.Host, slot string, isGpu bool) (any, error) {
	if isGpu {
		properties, err := gpuProperties(h, slot)
		if err != nil {
			return nil, fmt.Errorf("getting gpu properties: %w", err)
		}
		return properties, nil
	}

	// Future: handle other Intel device classes like NPUs

	return nil, nil
}
