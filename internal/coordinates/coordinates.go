// Package coordinates loads per-folder GPS hints from coordinate-hint.yaml
// files (docs/IMPLEMENTATION.md "Coordinate Hint Files").
package coordinates

import (
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

const HintFileName = "coordinate-hint.yaml"

// GPSCoordinate is a WGS84 decimal-degree coordinate.
type GPSCoordinate struct {
	Latitude  float64
	Longitude float64
}

// Warning is a non-fatal problem with a coordinate-hint.yaml file: the
// folder is skipped (no coordinates applied) but processing continues.
type Warning struct {
	Message string
}

// Load reads coordinate-hint.yaml from folderPath, if present. A missing
// file is not an error and not a warning — it returns (nil, nil, nil).
// A malformed file or one missing latitude/longitude returns a Warning
// (log at WARN, skip coordinates for the folder) rather than an error, per
// docs/IMPLEMENTATION.md's edge-case table. Only genuine I/O failures
// (e.g. permission denied) are returned as an error.
func Load(folderPath string) (*GPSCoordinate, *Warning, error) {
	path := filepath.Join(folderPath, HintFileName)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("reading %s: %w", path, err)
	}

	var raw struct {
		Latitude  *float64 `yaml:"latitude"`
		Longitude *float64 `yaml:"longitude"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, &Warning{Message: fmt.Sprintf("malformed %s in %s: %v", HintFileName, folderPath, err)}, nil
	}

	if raw.Latitude == nil || raw.Longitude == nil {
		return nil, &Warning{Message: fmt.Sprintf("%s in %s is missing latitude or longitude", HintFileName, folderPath)}, nil
	}

	return &GPSCoordinate{Latitude: *raw.Latitude, Longitude: *raw.Longitude}, nil, nil
}
