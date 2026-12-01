package config

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseGroupBodyLimits validates per-group byte limits. Overrides may only
// tighten the global gateway limit; invalid configuration fails at startup.
func ParseGroupBodyLimits(raw string, globalMax int64) (map[int64]int64, error) {
	limits := make(map[int64]int64)
	if strings.TrimSpace(raw) == "" {
		return limits, nil
	}
	for _, entry := range strings.Split(raw, ",") {
		pair := strings.Split(strings.TrimSpace(entry), "=")
		if len(pair) != 2 {
			return nil, fmt.Errorf("gateway.group_body_limits must contain group_id=bytes pairs")
		}
		id, idErr := strconv.ParseInt(strings.TrimSpace(pair[0]), 10, 64)
		size, sizeErr := strconv.ParseInt(strings.TrimSpace(pair[1]), 10, 64)
		if idErr != nil || sizeErr != nil || id <= 0 || size <= 0 || size > globalMax {
			return nil, fmt.Errorf("gateway.group_body_limits requires positive group IDs and limits no greater than gateway.max_body_size")
		}
		if _, exists := limits[id]; exists {
			return nil, fmt.Errorf("gateway.group_body_limits contains duplicate group ID %d", id)
		}
		limits[id] = size
	}
	return limits, nil
}
