package source

import (
	"strings"
	"testing"
)

func TestParseCounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		payload    string
		wantCounts int
		wantTarget bool
		wantPeople []int64
		wantError  string
	}{
		{
			name:       "closed response is valid but target is missing",
			payload:    `[{"name":"GOS Suchy Las","serviceGroups":[]}]`,
			wantCounts: 0,
		},
		{
			name: "collects every group and accepts integer representations",
			payload: `[{"name":"GOS Suchy Las","serviceGroups":[
				{"serviceGroup":"BASEN","peopleCount":42},
				{"serviceGroup":"SAUNA","peopleCount":"7"}
			]}]`,
			wantCounts: 2,
			wantTarget: true,
			wantPeople: []int64{42, 7},
		},
		{
			name:      "rejects negative count",
			payload:   `[{"name":"GOS Suchy Las","serviceGroups":[{"serviceGroup":"BASEN","peopleCount":-1}]}]`,
			wantError: "non-negative",
		},
		{
			name:      "rejects fractional count",
			payload:   `[{"name":"GOS Suchy Las","serviceGroups":[{"serviceGroup":"BASEN","peopleCount":1.5}]}]`,
			wantError: "non-negative integer",
		},
		{
			name:      "rejects missing serviceGroups",
			payload:   `[{"name":"GOS Suchy Las"}]`,
			wantError: "no serviceGroups array",
		},
		{
			name: "rejects duplicate group",
			payload: `[{"name":"GOS Suchy Las","serviceGroups":[
				{"serviceGroup":"BASEN","peopleCount":1},
				{"serviceGroup":"BASEN","peopleCount":2}
			]}]`,
			wantError: "duplicate service group",
		},
		{
			name:      "rejects trailing JSON",
			payload:   `[] {}`,
			wantError: "more than one JSON value",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			counts, targetFound, err := ParseCounts([]byte(test.payload), "GOS Suchy Las", "BASEN")
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("ParseCounts() error = %v, want %q", err, test.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCounts() error = %v", err)
			}
			if len(counts) != test.wantCounts || targetFound != test.wantTarget {
				t.Fatalf("ParseCounts() = %d counts, target %t", len(counts), targetFound)
			}
			for index, want := range test.wantPeople {
				if counts[index].PeopleCount != want {
					t.Fatalf("count %d = %d, want %d", index, counts[index].PeopleCount, want)
				}
			}
		})
	}
}
