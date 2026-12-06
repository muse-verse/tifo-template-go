// SPDX-FileCopyrightText: 2026 Kaio Cunha
// SPDX-License-Identifier: MIT-0

package main

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func readTemplateFile(t *testing.T, name string) string {
	t.Helper()
	root, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	data, err := root.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTemplateToolchainVersionsAgree(t *testing.T) {
	pattern := regexp.MustCompile(`(?m)^go ([0-9]+\.[0-9]+\.[0-9]+)$`)
	root := pattern.FindStringSubmatch(readTemplateFile(t, "go.mod"))
	if root == nil {
		t.Fatal("go.mod must specify an exact Go patch release")
	}
	for _, name := range []string{"tools/go.mod", "tools/actionlint/go.mod"} {
		match := pattern.FindStringSubmatch(readTemplateFile(t, name))
		if match == nil || match[1] != root[1] {
			t.Errorf("%s must use Go %s", name, root[1])
		}
	}
	dockerfile := readTemplateFile(t, "Dockerfile")
	if !strings.Contains(dockerfile, "FROM golang:"+root[1]+"-alpine@sha256:") {
		t.Error("the Docker builder must use the application Go patch release and a digest")
	}
	if !strings.Contains(readTemplateFile(t, "README.md"), "Go **"+root[1]+"**") {
		t.Error("document the selected Go patch release in the prerequisites")
	}
	for _, name := range []string{"ci", "security", "release"} {
		workflow := readTemplateFile(t, ".github/workflows/"+name+".yaml")
		if !strings.Contains(workflow, "go-version-file: go.mod") {
			t.Errorf("%s workflow must select Go from go.mod", name)
		}
	}
}

func TestTemplateContainerBasesArePinned(t *testing.T) {
	pattern := regexp.MustCompile(`^FROM \S+@sha256:[0-9a-f]{64}( AS [a-z-]+)?$`)
	for _, name := range []string{"Dockerfile", "tools/Dockerfile"} {
		for _, line := range strings.Split(readTemplateFile(t, name), "\n") {
			if strings.HasPrefix(line, "FROM ") && !pattern.MatchString(line) {
				t.Errorf("%s contains an unpinned or invalid base: %s", name, line)
			}
		}
	}
}

func TestReleaseTagValidation(t *testing.T) {
	for _, tc := range []struct {
		tag   string
		valid bool
	}{
		{"v0.0.0", true},
		{"v1.2.3", true},
		{"v1.2.3-rc.1", true},
		{"v1.2.3+build.01", true},
		{"v1.2.3-rc.1+build.2", true},
		{"1.2.3", false},
		{"v01.2.3", false},
		{"v1.2", false},
		{"v1.2.3-01", false},
		{"v1.2.3-..", false},
		{"v1.2.3+", false},
		{"v1.2.3-rc..1", false},
		{"v1.2.3;printf invalid", false},
		{"v1.2.3\ninvalid", false},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			// #nosec G204 -- Fixed command and script; test strings are literal argv values, never shell source.
			cmd := exec.CommandContext(t.Context(), "bash", "scripts/validate-release-tag.sh", tc.tag)
			output, err := cmd.CombinedOutput()
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v, output=%s", tc.valid, err, output)
			}
		})
	}
}
