package makefile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-resty/resty/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/bakito/toolbox/pkg/types"
)

const testDataDir = "../../testdata"

func TestMake_Generate(t *testing.T) {
	tempDir := t.TempDir()

	originalGetRelease := getRelease
	getRelease = func(_ *resty.Client, _, _ string, _ bool, _ string) (*types.GithubRelease, error) {
		return &types.GithubRelease{TagName: "v0.2.1"}, nil
	}
	defer func() { getRelease = originalGetRelease }()

	tests := []struct {
		name             string
		setup            func(t *testing.T, tempDir string) (string, string) // returns makeFilePath, includeFilePath
		renovate         bool
		renovateComments bool
		toolchain        bool
		goVersion        string
		toolsGo          string
		args             []string
		expectedMake     string
		expectedInclude  string
	}{
		{
			name: "should generateForTools a correct output",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.content.expected",
		},
		{
			name: "should migrate to include correct output",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content.migrate", tempDir), filepath.Join(tempDir, includeFileName)
			},
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.content.expected",
		},
		{
			name: "should generateForTools a correct output with hybrid tools",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			toolsGo: filepath.Join(testDataDir, "tools.go.tst"),
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.hybrid.expected",
		},
		{
			name: "should generateForTools a correct output with renovate enabled",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			renovate: true,
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.renovate.expected",
		},
		{
			name: "should generateForTools a correct output with renovate comments enabled",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			renovateComments: true,
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.renovate-comments.expected",
		},
		{
			name: "should generateForTools a correct output with renovate and renovate comments enabled",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			renovate:         true,
			renovateComments: true,
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.renovate-both.expected",
		},
		{
			name: "should generateForTools a correct output with renovate comments and toolchain enabled",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			renovateComments: true,
			toolchain:        true,
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.renovate-comments-toolchain.expected",
		},
		{
			name: "should generateForTools a correct output with renovate comments and versioned tool",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			renovateComments: true,
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint?--version",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
				"go.uber.org/mock/mockgen@github.com/uber-go/mock?--version",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.renovate-comments-version.expected",
		},
		{
			name: "should generateForTools a correct output with toolchain enabled",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			toolchain: true,
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.toolchain.expected",
		},
		{
			name: "should generateForTools a correct output with explicit toolchain version",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			toolchain: true,
			goVersion: "1.27.3",
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.toolchain-version.expected",
		},
		{
			name: "should generateForTools a correct output with versioned tool",
			setup: func(t *testing.T, tempDir string) (string, string) {
				t.Helper()
				return copyFile(t, "Makefile.content", tempDir), filepath.Join(tempDir, includeFileName)
			},
			args: []string{
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint?--version",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
				"go.uber.org/mock/mockgen@github.com/uber-go/mock?--version",
			},
			expectedMake:    "Makefile.content.expected",
			expectedInclude: ".toolbox.mk.version.expected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runTempDir := filepath.Join(tempDir, tt.name)
			_ = os.MkdirAll(runTempDir, 0o755)
			makeFilePath, includeFilePath := tt.setup(t, runTempDir)
			err := Generate(
				resty.New(),
				makeFilePath,
				tt.renovate,
				tt.renovateComments,
				tt.toolchain,
				tt.goVersion,
				tt.toolsGo,
				tt.args...)
			if err != nil {
				t.Fatalf("Generate() error = %v", err)
			}

			assertEqualFiles(t, makeFilePath, filepath.Join(testDataDir, tt.expectedMake))
			assertEqualFiles(t, includeFilePath, filepath.Join(testDataDir, tt.expectedInclude))
		})
	}
}

func TestMake_GenerateInvalidGoVersion(t *testing.T) {
	for _, v := range []string{
		"not-a-go-version",
		"go1.27.3",
		"v1.27.3",
		"1.27",
		"1",
		"1.27.3rc1",
		"1.27rc1",
		"1.27.3-rc.1",
		"1.27.3+build",
		"01.27.3",
		"1.27.3.1",
		" 1.27.3",
	} {
		t.Run(v, func(t *testing.T) {
			makeFilePath := copyFile(t, "Makefile.content", t.TempDir())
			err := Generate(resty.New(), makeFilePath, false, false, true, v, "", "")
			if err == nil {
				t.Fatalf("Generate() error = nil for %q, want invalid Go version error", v)
			}
		})
	}
}

func TestMake_generateForTools(t *testing.T) {
	tempDir := t.TempDir()

	makeFilePath := copyFile(t, "Makefile.content", tempDir)
	includeFilePath := filepath.Join(tempDir, includeFileName)

	td := []toolData{
		dataForTool(true, "sigs.k8s.io/controller-tools/cmd/controller-gen"),
		dataForTool(true, "github.com/bakito/semver"),
		dataForTool(true, "github.com/bakito/toolbox"),
	}
	err := generateForTools(resty.New(), makeFilePath, false, false, false, "", nil, td)
	if err != nil {
		t.Fatalf("generateForTools() error = %v", err)
	}
	assertEqualFiles(t, makeFilePath, filepath.Join(testDataDir, "Makefile.content.expected"))
	assertEqualFiles(t, includeFilePath, filepath.Join(testDataDir, ".toolbox.mk.tools.go.expected"))
}

func TestMake_GenerateRenovateJSON(t *testing.T) {
	originalGetRelease := getRelease
	getRelease = func(_ *resty.Client, _, _ string, _ bool, _ string) (*types.GithubRelease, error) {
		return &types.GithubRelease{TagName: "v0.2.1"}, nil
	}
	defer func() { getRelease = originalGetRelease }()

	tests := []struct {
		name             string
		renovate         bool
		renovateComments bool
		expectedRenovate string
		expectedInclude  string
	}{
		{
			name:             "renovate modifies renovate.json",
			renovate:         true,
			expectedRenovate: "renovate.no-managers.expected.json",
			expectedInclude:  ".toolbox.mk.renovate.expected",
		},
		{
			name:             "renovate comments keep renovate.json untouched",
			renovateComments: true,
			expectedRenovate: "renovate.no-managers.json",
			expectedInclude:  ".toolbox.mk.renovate-comments.expected",
		},
		{
			name:             "renovate and renovate comments modify renovate.json",
			renovate:         true,
			renovateComments: true,
			expectedRenovate: "renovate.no-managers.expected.json",
			expectedInclude:  ".toolbox.mk.renovate-both.expected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tempDir := t.TempDir()
			makeFilePath := copyFile(t, "Makefile.content", tempDir)
			renovateFile := copyFile(t, "renovate.no-managers.json", tempDir)
			if err := os.Rename(renovateFile, filepath.Join(tempDir, renovateJSON)); err != nil {
				t.Fatalf("failed to rename renovate file: %v", err)
			}
			expectedRenovate, err := filepath.Abs(filepath.Join(testDataDir, tt.expectedRenovate))
			if err != nil {
				t.Fatal(err)
			}
			expectedInclude, err := filepath.Abs(filepath.Join(testDataDir, tt.expectedInclude))
			if err != nil {
				t.Fatal(err)
			}

			t.Chdir(tempDir)

			err = Generate(resty.New(), makeFilePath, tt.renovate, tt.renovateComments, false, "", "",
				"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
				"github.com/bakito/semver",
				"github.com/bakito/toolbox",
			)
			if err != nil {
				t.Fatalf("Generate() error = %v", err)
			}

			assertEqualFiles(t, filepath.Join(tempDir, renovateJSON), expectedRenovate)
			assertEqualFiles(t, filepath.Join(tempDir, includeFileName), expectedInclude)
		})
	}
}

func TestMake_GenerateRenovateCommentsWithoutRenovateJSON(t *testing.T) {
	originalGetRelease := getRelease
	getRelease = func(_ *resty.Client, _, _ string, _ bool, _ string) (*types.GithubRelease, error) {
		return &types.GithubRelease{TagName: "v0.2.1"}, nil
	}
	defer func() { getRelease = originalGetRelease }()

	tempDir := t.TempDir()
	makeFilePath := copyFile(t, "Makefile.content", tempDir)
	expectedInclude, err := filepath.Abs(filepath.Join(testDataDir, ".toolbox.mk.renovate-comments.expected"))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(tempDir)

	err = Generate(resty.New(), makeFilePath, false, true, false, "", "",
		"sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools",
		"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
		"github.com/bakito/semver",
		"github.com/bakito/toolbox",
	)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	assertEqualFiles(t, filepath.Join(tempDir, includeFileName), expectedInclude)
	if _, err := os.Stat(filepath.Join(tempDir, renovateJSON)); !os.IsNotExist(err) {
		t.Errorf("%s must not be created with renovate comments only, stat error = %v", renovateJSON, err)
	}
}

func TestMake_updateRenovateConfInternal(t *testing.T) {
	tests := []struct {
		name     string
		file     string
		expected string
	}{
		{
			name:     "should add a customManagers section",
			file:     "renovate.no-managers.json",
			expected: "renovate.no-managers.expected.json",
		},
		{
			name:     "should add the toolbox customManager",
			file:     "renovate.other-managers.json",
			expected: "renovate.other-managers.expected.json",
		},
		{
			name:     "should add the toolbox customManager with fileMatch",
			file:     "renovate.other-managers-fileMatch.json",
			expected: "renovate.other-managers.expected.json",
		},
		{
			name:     "should update the toolbox customManager",
			file:     "renovate.incorrect-managers.json",
			expected: "renovate.incorrect-managers.expected.json",
		},
		{
			name:     "should remove the legacy toolbox customManager and keep extends",
			file:     "renovate.legacy-managers.json",
			expected: "renovate.legacy-managers.expected.json",
		},
		{
			name:     "should not duplicate the preset",
			file:     "renovate.preset-present.json",
			expected: "renovate.legacy-managers.expected.json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withRenovate, cfg, err := updateRenovateConfInternal(filepath.Join(testDataDir, tt.file))
			if err != nil {
				t.Fatalf("updateRenovateConfInternal() error = %v", err)
			}
			if !withRenovate {
				t.Error("updateRenovateConfInternal() withRenovate = false, want true")
			}

			expectedContent, err := os.ReadFile(filepath.Join(testDataDir, tt.expected))
			if err != nil {
				t.Fatalf("failed to read expected file: %v", err)
			}

			if diff := cmp.Diff(string(expectedContent), string(cfg)); diff != "" {
				t.Errorf("updateRenovateConfInternal() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func copyFile(t *testing.T, name, targetDir string) string {
	t.Helper()
	bytesRead, err := os.ReadFile(filepath.Join(testDataDir, name))
	if err != nil {
		t.Fatalf("failed to read file %s: %v", name, err)
	}

	path := filepath.Join(targetDir, name)
	err = os.WriteFile(path, bytesRead, 0o600)
	if err != nil {
		t.Fatalf("failed to write file %s: %v", path, err)
	}
	return path
}

func assertEqualFiles(t *testing.T, actualFile, expectedFile string) {
	t.Helper()
	actual, err := os.ReadFile(actualFile)
	if err != nil {
		t.Fatalf("failed to read actual file %s: %v", actualFile, err)
	}
	expected, err := os.ReadFile(expectedFile)
	if err != nil {
		t.Fatalf("failed to read expected file %s: %v", expectedFile, err)
	}

	if diff := cmp.Diff(string(expected), string(actual)); diff != "" {
		t.Errorf("File %s mismatch (-want +got):\n%s", actualFile, diff)
	}
}
