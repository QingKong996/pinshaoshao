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
	tableWritePattern = regexp.MustCompile(
		`\b(?:INSERT\s+INTO|UPDATE|DELETE\s+FROM)\s+([A-Za-z_][A-Za-z0-9_]*)`,
	)
	rowLockPattern = regexp.MustCompile(
		`\bFOR\s+UPDATE(?:\s+OF\s+[A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)?`,
	)
	upsertPattern      = regexp.MustCompile(`\bDO\s+UPDATE\b`)
	featureTableOwners = map[string]string{
		"user_addresses":       "address",
		"cart_items":           "cart",
		"inventory_items":      "inventory",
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
