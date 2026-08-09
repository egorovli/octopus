package source

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/egorovli/octopus/internal/model"
)

type locationPayload struct {
	Name          string          `json:"name"`
	ServiceGroups json.RawMessage `json:"serviceGroups"`
}

type groupPayload struct {
	ServiceGroup string          `json:"serviceGroup"`
	PeopleCount  json.RawMessage `json:"peopleCount"`
}

func ParseCounts(payload []byte, targetLocation, targetGroup string) ([]model.Count, bool, error) {
	if len(bytes.TrimSpace(payload)) == 0 || bytes.Equal(bytes.TrimSpace(payload), []byte("null")) {
		return nil, false, fmt.Errorf("payload must be a JSON array")
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	var locations []locationPayload
	if err := decoder.Decode(&locations); err != nil {
		return nil, false, fmt.Errorf("decode locations: %w", err)
	}
	if err := ensureEOF(decoder); err != nil {
		return nil, false, err
	}

	counts := make([]model.Count, 0)
	targetFound := false
	seen := make(map[string]struct{})
	for locationIndex, location := range locations {
		if strings.TrimSpace(location.Name) == "" {
			return nil, false, fmt.Errorf("location %d has an empty name", locationIndex)
		}
		if len(location.ServiceGroups) == 0 || bytes.Equal(bytes.TrimSpace(location.ServiceGroups), []byte("null")) {
			return nil, false, fmt.Errorf("location %q has no serviceGroups array", location.Name)
		}

		var groups []groupPayload
		if err := json.Unmarshal(location.ServiceGroups, &groups); err != nil {
			return nil, false, fmt.Errorf("decode serviceGroups for %q: %w", location.Name, err)
		}
		for groupIndex, group := range groups {
			if strings.TrimSpace(group.ServiceGroup) == "" {
				return nil, false, fmt.Errorf("location %q group %d has an empty serviceGroup", location.Name, groupIndex)
			}
			peopleCount, err := parsePeopleCount(group.PeopleCount)
			if err != nil {
				return nil, false, fmt.Errorf("location %q group %q: %w", location.Name, group.ServiceGroup, err)
			}

			key := location.Name + "\x00" + group.ServiceGroup
			if _, exists := seen[key]; exists {
				return nil, false, fmt.Errorf("duplicate service group %q for location %q", group.ServiceGroup, location.Name)
			}
			seen[key] = struct{}{}
			counts = append(counts, model.Count{
				LocationName: location.Name,
				ServiceGroup: group.ServiceGroup,
				PeopleCount:  peopleCount,
			})
			if location.Name == targetLocation && group.ServiceGroup == targetGroup {
				targetFound = true
			}
		}
	}

	return counts, targetFound, nil
}

func parsePeopleCount(raw json.RawMessage) (int64, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return 0, fmt.Errorf("peopleCount is missing")
	}

	value := string(trimmed)
	if trimmed[0] == '"' {
		var quoted string
		if err := json.Unmarshal(trimmed, &quoted); err != nil {
			return 0, fmt.Errorf("decode quoted peopleCount: %w", err)
		}
		value = quoted
	}

	count, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("peopleCount must be a non-negative integer")
	}
	if count < 0 {
		return 0, fmt.Errorf("peopleCount must be non-negative")
	}
	return count, nil
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("payload contains more than one JSON value")
		}
		return fmt.Errorf("decode trailing payload: %w", err)
	}
	return nil
}
