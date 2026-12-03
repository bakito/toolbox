package renovate

import "testing"

func TestIsLegacyToolboxManager(t *testing.T) {
	tests := []struct {
		name    string
		manager map[string]any
		want    bool
	}{
		{
			name:    "current description",
			manager: map[string]any{"customType": "regex", "description": legacyDescription},
			want:    true,
		},
		{
			name:    "deprecated description",
			manager: map[string]any{"customType": "regex", "description": legacyDescriptionDeprecated},
			want:    true,
		},
		{
			name: "match string",
			manager: map[string]any{
				"customType":   "regex",
				"description":  "custom",
				"matchStrings": []any{"other", legacyMatchString},
			},
			want: true,
		},
		{
			name:    "other regex manager",
			manager: map[string]any{"customType": "regex", "description": "custom", "matchStrings": []any{"other"}},
			want:    false,
		},
		{
			name:    "other custom type",
			manager: map[string]any{"customType": "jsonata", "description": legacyDescription},
			want:    false,
		},
		{name: "empty", manager: map[string]any{}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsLegacyToolboxManager(tt.manager); got != tt.want {
				t.Errorf("IsLegacyToolboxManager() = %v, want %v", got, tt.want)
			}
		})
	}
}
