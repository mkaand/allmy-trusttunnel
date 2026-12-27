package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var unitPath = regexp.MustCompile("^/[A-Za-z0-9_./-]+$")

// The policy is additive and is rendered only on explicit administrator request.
// It is not installed by the bridge or image updater.
func registryAccess(c Settings) (string, error) {
	invalid := errors.New("registry access requires canonical, root-owned installation paths and a dedicated configuration directory")
	if err := c.discover(); err != nil {
		return "", invalid
	}
	dir := filepath.Dir(c.Registry)
	rel, err := filepath.Rel(c.Install, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", invalid
	}
	for _, p := range []string{c.Install, dir, c.Registry, c.Main, c.Hosts, c.Executable} {
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil || resolved != p || filepath.Clean(p) != p || !unitPath.MatchString(p) {
			return "", invalid
		}
	}
	// No writable or untrusted ancestor may redirect the exception.
	for p := dir; ; p = filepath.Dir(p) {
		st, err := os.Lstat(p)
		if err != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 || st.Sys().(*syscall.Stat_t).Uid != 0 {
			return "", invalid
		}
		if p == "/" { break }
	}
	reg, err := os.Stat(c.Registry)
	if err != nil { return "", invalid }
	for _, p := range []string{c.Main, c.Hosts, c.Executable} {
		st, err := os.Stat(p)
		if err != nil || os.SameFile(reg, st) { return "", invalid }
	}
	return fmt.Sprintf("[Service]\nReadWritePaths=%s\nReadOnlyPaths=%s %s %s\n", dir, c.Main, c.Hosts, c.Executable), nil
}

func renderRegistryAccess(path string) error {
	if os.Getuid() != 0 || os.Geteuid() != 0 {
		return errors.New("registry access policy must be rendered by root")
	}
	raw, err := readFile(path, false)
	if err != nil { return err }
	var c Settings
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(&struct{}{}) != io.EOF {
		return errors.New("invalid bridge configuration")
	}
	policy, err := registryAccess(c)
	if err != nil { return err }
	_, err = fmt.Print(policy)
	return err
}
