// SPDX-FileCopyrightText: 2026 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: CC0-1.0

package internal

import (
	"path/filepath"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/crossplane/uptest/v2/internal/config"
)

func TestHookScriptPath(t *testing.T) {
	manifestDir := t.TempDir()
	manifestFile := filepath.Join(manifestDir, "example.yaml")

	tests := []struct {
		name        string
		annotation  string
		defaultPath string
		wantPath    string
		wantErr     bool
	}{
		{
			name:        "AnnotationTakesPrecedenceOverDefault",
			annotation:  "hooks/pre.sh",
			defaultPath: filepath.Join(t.TempDir(), "default.sh"),
			wantPath:    filepath.Join(manifestDir, "hooks", "pre.sh"),
		},
		{
			name:       "AnnotationOnly",
			annotation: "../shared/post.sh",
			wantPath:   filepath.Clean(filepath.Join(manifestDir, "..", "shared", "post.sh")),
		},
		{
			name:        "DefaultOnly",
			defaultPath: "hooks/default.sh",
			wantPath:    mustAbs(t, "hooks/default.sh"),
		},
		{
			name:     "NeitherSet",
			wantPath: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := hookScriptPath(manifestFile, tt.annotation, tt.defaultPath)
			if (err != nil) != tt.wantErr {
				t.Fatalf("hookScriptPath() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.wantPath {
				t.Errorf("hookScriptPath() = %q, want %q", got, tt.wantPath)
			}
		})
	}
}

func TestPrepareConfigHooks(t *testing.T) {
	manifestDir := t.TempDir()
	defaultDir := t.TempDir()

	newManifest := func(name string, annotations map[string]string) config.Manifest {
		ann := make(map[string]interface{}, len(annotations))
		for k, v := range annotations {
			ann[k] = v
		}
		obj := &unstructured.Unstructured{Object: map[string]interface{}{
			"apiVersion": "example.org/v1",
			"kind":       "Widget",
			"metadata": map[string]interface{}{
				"name":        name,
				"annotations": ann,
			},
		}}
		return config.Manifest{
			FilePath: filepath.Join(manifestDir, name+".yaml"),
			Object:   obj,
		}
	}

	defaults := &config.AutomatedTest{
		PreAssertHookPath:  filepath.Join(defaultDir, "pre-assert.sh"),
		PostAssertHookPath: filepath.Join(defaultDir, "post-assert.sh"),
		PreDeleteHookPath:  filepath.Join(defaultDir, "pre-delete.sh"),
		PostDeleteHookPath: filepath.Join(defaultDir, "post-delete.sh"),
		DefaultTimeout:     time.Minute,
		DefaultConditions:  []string{"Ready"},
	}

	tests := []struct {
		name     string
		manifest config.Manifest
		check    func(t *testing.T, r config.Resource)
	}{
		{
			name:     "DefaultsAppliedWhenNoAnnotations",
			manifest: newManifest("plain", nil),
			check: func(t *testing.T, r config.Resource) {
				if r.PreAssertScriptPath != defaults.PreAssertHookPath {
					t.Errorf("PreAssertScriptPath = %q, want %q", r.PreAssertScriptPath, defaults.PreAssertHookPath)
				}
				if r.PostAssertScriptPath != defaults.PostAssertHookPath {
					t.Errorf("PostAssertScriptPath = %q, want %q", r.PostAssertScriptPath, defaults.PostAssertHookPath)
				}
				if r.PreDeleteScriptPath != defaults.PreDeleteHookPath {
					t.Errorf("PreDeleteScriptPath = %q, want %q", r.PreDeleteScriptPath, defaults.PreDeleteHookPath)
				}
				if r.PostDeleteScriptPath != defaults.PostDeleteHookPath {
					t.Errorf("PostDeleteScriptPath = %q, want %q", r.PostDeleteScriptPath, defaults.PostDeleteHookPath)
				}
			},
		},
		{
			name: "AnnotationOverridesDefault",
			manifest: newManifest("annotated", map[string]string{
				config.AnnotationKeyPreAssertHook:  "hooks/custom-pre.sh",
				config.AnnotationKeyPostDeleteHook: "hooks/custom-post-delete.sh",
			}),
			check: func(t *testing.T, r config.Resource) {
				if want := filepath.Join(manifestDir, "hooks", "custom-pre.sh"); r.PreAssertScriptPath != want {
					t.Errorf("PreAssertScriptPath = %q, want %q", r.PreAssertScriptPath, want)
				}
				if want := filepath.Join(manifestDir, "hooks", "custom-post-delete.sh"); r.PostDeleteScriptPath != want {
					t.Errorf("PostDeleteScriptPath = %q, want %q", r.PostDeleteScriptPath, want)
				}
				// Unannotated hooks still use the CLI defaults.
				if r.PostAssertScriptPath != defaults.PostAssertHookPath {
					t.Errorf("PostAssertScriptPath = %q, want default %q", r.PostAssertScriptPath, defaults.PostAssertHookPath)
				}
				if r.PreDeleteScriptPath != defaults.PreDeleteHookPath {
					t.Errorf("PreDeleteScriptPath = %q, want default %q", r.PreDeleteScriptPath, defaults.PreDeleteHookPath)
				}
			},
		},
		{
			name:     "NoHooksWhenNoDefaultsOrAnnotations",
			manifest: newManifest("bare", nil),
			check: func(t *testing.T, r config.Resource) {
				if r.PreAssertScriptPath != "" || r.PostAssertScriptPath != "" ||
					r.PreDeleteScriptPath != "" || r.PostDeleteScriptPath != "" {
					t.Errorf("expected no hook paths, got %+v", r)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := *defaults
			if tt.name == "NoHooksWhenNoDefaultsOrAnnotations" {
				opts.PreAssertHookPath = ""
				opts.PostAssertHookPath = ""
				opts.PreDeleteHookPath = ""
				opts.PostDeleteHookPath = ""
			}
			tester := NewTester([]config.Manifest{tt.manifest}, &opts)
			_, examples, err := tester.prepareConfig()
			if err != nil {
				t.Fatalf("prepareConfig() error = %v", err)
			}
			if len(examples) != 1 {
				t.Fatalf("prepareConfig() returned %d examples, want 1", len(examples))
			}
			tt.check(t, examples[0])
		})
	}
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("filepath.Abs(%q): %v", p, err)
	}
	return abs
}
