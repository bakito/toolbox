package makefile

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"

	"github.com/bakito/toolbox/pkg/types/renovate"
)

const renovateJSON = "renovate.json"

func updateRenovateConf() error {
	withRenovate, cfg, err := updateRenovateConfInternal(renovateJSON)
	if err != nil || !withRenovate {
		return err
	}
	return os.WriteFile(renovateJSON, cfg, 0o600)
}

func updateRenovateConfInternal(renovateCfgFile string) (bool, []byte, error) {
	if _, err := os.Stat(renovateCfgFile); errors.Is(err, os.ErrNotExist) {
		// no renovate config found, abort
		return false, nil, nil
	}

	renovateCfg, err := readRenovateConfig(renovateCfgFile)
	if err != nil {
		return false, nil, err
	}

	if err := removeLegacyManagers(renovateCfg); err != nil {
		return false, nil, err
	}
	if err := addPreset(renovateCfg); err != nil {
		return false, nil, err
	}

	pp, err := prettyPrint(renovateCfg)
	return true, pp, err
}

// removeLegacyManagers removes the legacy toolbox regex manager and migrates fileMatch of other managers.
func removeLegacyManagers(renovateCfg map[string]any) error {
	cm, ok := renovateCfg["customManagers"]
	if !ok {
		return nil
	}
	var managers []map[string]any
	if err := covert(&cm, &managers); err != nil {
		return err
	}

	var kept []map[string]any
	for _, manager := range managers {
		if renovate.IsLegacyToolboxManager(manager) {
			continue
		}
		if fm, ok := manager["fileMatch"]; ok {
			if _, ok := manager["managerFilePatterns"]; !ok {
				manager["managerFilePatterns"] = fm
			}
			delete(manager, "fileMatch")
		}
		kept = append(kept, manager)
	}

	if len(kept) == 0 {
		delete(renovateCfg, "customManagers")
	} else {
		renovateCfg["customManagers"] = kept
	}
	return nil
}

// addPreset adds the makefileVersions preset to extends if not yet present.
func addPreset(renovateCfg map[string]any) error {
	var extends []string
	if ext, ok := renovateCfg["extends"]; ok {
		if err := covert(&ext, &extends); err != nil {
			return err
		}
	}
	if !slices.Contains(extends, renovate.Preset) {
		extends = append(extends, renovate.Preset)
	}
	renovateCfg["extends"] = extends
	return nil
}

func covert(from, to any) error {
	b, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, to)
}

func readRenovateConfig(renovateCfgFile string) (map[string]any, error) {
	b, err := os.ReadFile(renovateCfgFile)
	if err != nil {
		return nil, err
	}
	renovateConfig := make(map[string]any)
	if err := json.Unmarshal(b, &renovateConfig); err != nil {
		return nil, err
	}
	return renovateConfig, nil
}

func prettyPrint(renovateConfig map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(renovateConfig); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
