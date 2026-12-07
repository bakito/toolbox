// Package types defines common types
package types

import (
	"slices"
	"strings"
)

type Toolbox struct {
	Tools            map[string]*Tool     `yaml:"tools,omitempty"`
	Target           string               `yaml:"target,omitempty"`
	Upx              bool                 `yaml:"upx,omitempty"`
	CreateTarget     *bool                `yaml:"createTarget,omitempty"`
	Aliases          *map[string][]string `yaml:"aliases,omitempty"`
	ExcludedSuffixes []string             `yaml:"excludedSuffixes,omitempty"`
	// GithubAPIToken is deprecated and only kept for backward compatibility, use the github token file instead.
	GithubAPIToken string `yaml:"githubApiToken,omitempty"`
}

func (t *Toolbox) GetTools() []*Tool {
	var tools []*Tool
	for n := range t.Tools {
		tool := t.Tools[n]

		if tool.Github != "" || tool.DownloadURL != "" || tool.Google != "" {
			if tool.Name == "" {
				tool.Name = n
			}
			tools = append(tools, tool)
		}
	}

	slices.SortFunc(tools, func(a, b *Tool) int {
		// process upx as first tool
		if t.Upx {
			if a.Name == "upx" {
				return -1
			}
			if b.Name == "upx" {
				return 1
			}
		}
		return strings.Compare(a.Name, b.Name)
	})

	return tools
}

func (t *Toolbox) Versions() *Versions {
	v := &Versions{Versions: map[string]string{}}
	tools := t.GetTools()
	for i := range tools {
		t := tools[i]
		if !t.CouldNotBeFound && !t.Invalid {
			v.Versions[t.Name] = t.Version
		}
	}
	return v
}

func (t *Toolbox) HasGithubTools() bool {
	for _, tool := range t.Tools {
		if tool.Github != "" {
			return true
		}
	}
	return false
}

type Tool struct {
	Name            string   `yaml:"name,omitempty"`
	Github          string   `yaml:"github,omitempty"`
	Google          string   `yaml:"google,omitempty"`
	DownloadURL     string   `yaml:"downloadURL,omitempty"`
	Version         string   `yaml:"version,omitempty"`
	Additional      []string `yaml:"additional,omitempty"`
	Check           string   `yaml:"check,omitempty"`
	SkipUpx         bool     `yaml:"skipUpx,omitempty"`
	ReleasePattern  string   `yaml:"releasePattern,omitempty"`
	CouldNotBeFound bool     `yaml:"-"`
	Invalid         bool     `yaml:"-"`
}

type ToolVersion struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
}

type Versions struct {
	Versions map[string]string `yaml:"versions"`
}
