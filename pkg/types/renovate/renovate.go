// Package renovate defines renovate types
package renovate

const (
	// Preset is the renovate preset handling version comments in Makefiles and *.mk files.
	// https://docs.renovatebot.com/presets-customManagers/#custommanagersmakefileversions
	Preset = "customManagers:makefileVersions"

	// legacy regex custom manager values, used to detect and remove the old toolbox config.
	legacyCustomType            = "regex"
	legacyDescriptionDeprecated = "Update toolbox tools in Makefile"
	legacyDescription           = "Update toolbox tools in .toolbox.mk"
	legacyMatchString           = `# renovate: packageName=(?<packageName>.+?)\s+.+?_VERSION \?= (?<currentValue>.+?)\s`
)

// IsLegacyToolboxManager checks if the given custom manager is the legacy toolbox regex manager.
func IsLegacyToolboxManager(manager map[string]any) bool {
	if manager["customType"] != legacyCustomType {
		return false
	}
	switch manager["description"] {
	case legacyDescription, legacyDescriptionDeprecated:
		return true
	}
	if ms, ok := manager["matchStrings"].([]any); ok {
		for _, m := range ms {
			if m == legacyMatchString {
				return true
			}
		}
	}
	return false
}
