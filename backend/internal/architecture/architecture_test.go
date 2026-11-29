package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestFeatureAndMockDependencyBoundary(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve backend root: %v", err)
	}

	requireNoImports(
		t,
		filepath.Join(root, "internal", "feature"),
		"pinshaoshao/internal/mock",
	)
	requireNoImports(
		t,
		filepath.Join(root, "internal", "mock"),
		"pinshaoshao/internal/feature",
	)
	requireNoImports(
		t,
		filepath.Join(root, "internal", "mock", "payment"),
		"pinshaoshao/internal/mock/logistics",
	)
	requireNoImports(
		t,
		filepath.Join(root, "internal", "mock", "logistics"),
		"pinshaoshao/internal/mock/payment",
	)
}

func TestFeaturesDoNotImportOtherFeatureImplementations(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "internal", "feature"))
	if err != nil {
		t.Fatalf("resolve feature root: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read feature root: %v", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		requireNoFeatureImplementationImports(t, root, entry.Name())
	}
}

func requireNoFeatureImplementationImports(t *testing.T, root string, feature string) {
	t.Helper()

	featureRoot := filepath.Join(root, feature)
	err := filepath.WalkDir(featureRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imported := range file.Imports {
			value, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				return err
			}
			targetFeature, subpackage, ok := splitFeatureImport(value)
			if !ok || targetFeature == feature ||
				!isFeatureImplementation(subpackage) {
				continue
			}
			relative, relErr := filepath.Rel(filepath.Dir(root), path)
			if relErr != nil {
				relative = path
			}
			t.Errorf(
				"%s imports %s implementation package %s",
				relative,
				targetFeature,
				value,
			)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("inspect imports under %s: %v", featureRoot, err)
	}
}

func splitFeatureImport(value string) (string, string, bool) {
	const prefix = "pinshaoshao/internal/feature/"
	if !strings.HasPrefix(value, prefix) {
		return "", "", false
	}
	remainder := strings.TrimPrefix(value, prefix)
	parts := strings.SplitN(remainder, "/", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func isFeatureImplementation(subpackage string) bool {
	for _, implementation := range []string{
		"controller",
		"service",
		"repository",
		"dto",
		"mocks",
		"gateway",
	} {
		if subpackage == implementation ||
			strings.HasPrefix(subpackage, implementation+"/") {
			return true
		}
	}
	return false
}

func requireNoImports(t *testing.T, root string, forbiddenPrefix string) {
	t.Helper()

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imported := range file.Imports {
			value, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				return err
			}
			if value == forbiddenPrefix || strings.HasPrefix(value, forbiddenPrefix+"/") {
				relative, relErr := filepath.Rel(filepath.Dir(root), path)
				if relErr != nil {
					relative = path
				}
				t.Errorf("%s imports forbidden package %s", relative, value)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("inspect imports under %s: %v", root, err)
	}
}
