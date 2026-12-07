package github

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// TokenFile is the location of the github token file, relative to the user's home dir.
const TokenFile = ".config/toolbox/github-token"

// TokenFilePath returns the absolute path of the github token file.
func TokenFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not resolve home dir for github token file: %w", err)
	}
	return filepath.Join(home, TokenFile), nil
}

// ReadTokenFile reads the github token from the given file.
// An empty token is returned if the file does not exist or is blank.
func ReadTokenFile(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("could not read github token file %q: %w", path, err)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("could not read github token file %q: %w", path, err)
	}

	// windows does not support unix file permissions
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		log.Printf("⚠️ github token file %q is accessible by other users, 'chmod 600' is recommended", path)
	}
	return strings.TrimSpace(string(b)), nil
}
