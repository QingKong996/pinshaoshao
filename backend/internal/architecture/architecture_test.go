package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	featureImportPattern = regexp.MustCompile(`^pinshaoshao/internal/feature/([^/]+)(?:/(.+))?$`)
	featurePorts         = map[string]bool{
		"cart/application/checkoutport":   true,
		"inventory/application/stockport": true,
		"order/application/paymentport":   true,
		"order/application/shippingport":  true,
		"product/application/catalogport": true,
	}
	tableWritePattern = regexp.MustCompile(
		`\b(?:INSERT\s+INTO|UPDATE|DELETE\s+FROM)\s+([A-Za-z_][A-Za-z0-9_]*)`,
	)
	rowLockPattern = regexp.MustCompile(
		`\bFOR\s+UPDATE(?:\s+OF\s+[A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)?`,
	)
	upsertPattern      = regexp.MustCompile(`\bDO\s+UPDATE\b`)
	featureTableOwners = map[string]string{
		"admin_sessions":       "admin",
		"admins":               "admin",
		"user_addresses":       "address",
		"cart_items":           "cart",
		"inventory_items":      "inventory",
		"shipment_dispatches":  "logistics",
		"shipments":            "logistics",
		"shipment_events":      "logistics",
		"orders":               "order",
		"sub_orders":           "order",
		"order_item_snapshots": "order",
		"outbox_events":        "outbox",
		"payments":             "payment",
		"refunds":              "payment",
		"products":             "product",
		"product_categories":   "product",
		"product_skus":         "product",
		"shops":                "shop",
		"shop_sessions":        "shop",
		"users":                "user",
		"sessions":             "user",
	}
)

func TestFeatureDependencyBoundaries(t *testing.T) {
	root := filepath.Join("..", "feature")
	fileSet := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(relative), "/")
		layer := "module"
		if len(parts) > 2 {
			layer = strings.Join(parts[1:len(parts)-1], "/")
			switch layer {
			case "application", "domain", "interface", "infrastructure", "mocks":
			default:
				if !featurePorts[parts[0]+"/"+layer] {
					t.Errorf("%s: unexpected feature package %s", path, layer)
				}
			}
		}
		file, err := parser.ParseFile(fileSet, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if !featureMayImport(parts[0], layer, importPath) {
				t.Errorf("%s: %s must not import %s", fileSet.Position(spec.Pos()), layer, importPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("inspect feature imports: %v", err)
	}
}

func featureMayImport(feature, layer, importPath string) bool {
	if strings.HasPrefix(importPath, "pinshaoshao/internal/mock/") {
		return false
	}
	match := featureImportPattern.FindStringSubmatch(importPath)
	if featurePorts[feature+"/"+layer] {
		return !strings.Contains(strings.SplitN(importPath, "/", 2)[0], ".")
	}
	if len(match) > 0 {
		if match[1] != feature {
			return layer != "domain" && featurePorts[match[1]+"/"+match[2]]
		}
		switch layer {
		case "domain":
			return false
		case "application":
			return match[2] == "domain" || featurePorts[match[1]+"/"+match[2]]
		case "interface", "infrastructure":
			return match[2] == "application" || match[2] == "domain" || featurePorts[match[1]+"/"+match[2]]
		default:
			return match[2] != "mocks"
		}
	}
	if strings.HasPrefix(importPath, "pinshaoshao/internal/feature/") {
		return false
	}
	if layer != "domain" && layer != "application" {
		return true
	}
	switch {
	case importPath == "database/sql", importPath == "net/http",
		strings.HasPrefix(importPath, "github.com/jackc/pgx"),
		strings.HasPrefix(importPath, "github.com/gin-gonic/gin"):
		return false
	case !strings.HasPrefix(importPath, "pinshaoshao/"):
		return true
	case layer == "domain":
		return importPath == "pinshaoshao/internal/delivery"
	default:
		switch importPath {
		case "pinshaoshao/internal/coordination/cancellation/port", "pinshaoshao/internal/delivery",
			"pinshaoshao/internal/security", "pinshaoshao/internal/transaction":
			return true
		default:
			return false
		}
	}
}

func TestModulesWriteOnlyOwnedTables(t *testing.T) {
	backendRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve backend root: %v", err)
	}

	featureRoot := filepath.Join(backendRoot, "internal", "feature")
	entries, err := os.ReadDir(featureRoot)
	if err != nil {
		t.Fatalf("resolve feature root: %v", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		requireOnlyOwnedTableWrites(
			t,
			backendRoot,
			filepath.Join(featureRoot, entry.Name()),
			entry.Name(),
		)
	}

	requireOnlyOwnedTableWrites(
		t,
		backendRoot,
		filepath.Join(backendRoot, "internal", "coordination", "cancellation"),
		"cancellation",
	)
	requireOnlyOwnedTableWrites(
		t,
		backendRoot,
		filepath.Join(backendRoot, "internal", "outbox"),
		"outbox",
	)
}

func requireOnlyOwnedTableWrites(
	t *testing.T,
	backendRoot string,
	moduleRoot string,
	module string,
) {
	t.Helper()

	err := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				return true
			}
			value = rowLockPattern.ReplaceAllString(value, " ")
			value = upsertPattern.ReplaceAllString(value, " ")
			for _, match := range tableWritePattern.FindAllStringSubmatch(value, -1) {
				table := match[1]
				owner, known := featureTableOwners[table]
				if !known {
					relative, relErr := filepath.Rel(backendRoot, path)
					if relErr != nil {
						relative = path
					}
					t.Errorf("%s writes table %s without an owner", relative, table)
					continue
				}
				if owner != module {
					relative, relErr := filepath.Rel(backendRoot, path)
					if relErr != nil {
						relative = path
					}
					t.Errorf(
						"%s (%s) writes table %s owned by %s",
						relative,
						module,
						table,
						owner,
					)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("inspect table writes under %s: %v", moduleRoot, err)
	}
}
