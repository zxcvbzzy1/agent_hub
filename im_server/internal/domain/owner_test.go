package domain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// owners 是 Ctx 每组字段的唯一写入方。
var owners = map[string]string{
	"Chat": "domain/chat", "Task": "domain/task", "Asset": "domain/asset", "Agent": "domain/agent",
	"User": "flow", "Request": "flow", "Pinned": "plugins",
}

// 检查 c.组.字段 = 值、c.组 = 值，以及 c.Pinned = 值。约定 Ctx 的变量名都是 c。
func TestEachGroupHasOneWriter(t *testing.T) {
	var files []string
	for _, pattern := range []string{"*/*.go", "../flow/*.go", "../plugins/*.go", "../api/*.go", "../worker/*.go"} {
		found, err := filepath.Glob(pattern)
		require.NoError(t, err)
		files = append(files, found...)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(name)
		require.NoError(t, err)
		if !strings.Contains(string(source), "domain.Ctx") {
			continue // 没有用到 Ctx 的文件，里面的 c 是别的变量，例如 gin.Context
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, source, 0)
		require.NoError(t, err)
		full, err := filepath.Abs(name)
		require.NoError(t, err)
		ast.Inspect(file, func(node ast.Node) bool {
			if field, ok := node.(*ast.Field); ok && isCtx(field.Type) {
				for _, one := range field.Names {
					assert.Contains(t, []string{"c", "_"}, one.Name, "%s: Ctx 的变量名必须是 c", set.Position(one.Pos()))
				}
			}
			if assign, ok := node.(*ast.AssignStmt); ok {
				for _, left := range assign.Lhs {
					group := groupOf(left)
					owner := owners[group]
					assert.True(t, owner == "" || strings.HasSuffix(filepath.ToSlash(filepath.Dir(full)), "/"+owner),
						"%s: Ctx.%s 只能由 %s 写入", set.Position(left.Pos()), group, owner)
				}
			}
			return true
		})
	}
}

func isCtx(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	selector, ok := star.X.(*ast.SelectorExpr)
	return ok && selector.Sel.Name == "Ctx"
}

// groupOf 返回被赋值的 Ctx 字段组。只认约定的变量名 c，业务自己的字段不受影响。
func groupOf(left ast.Expr) string {
	if index, ok := left.(*ast.IndexExpr); ok {
		left = index.X
	}
	path := []string{}
	for {
		selector, ok := left.(*ast.SelectorExpr)
		if !ok {
			break
		}
		path, left = append([]string{selector.Sel.Name}, path...), selector.X
	}
	if root, ok := left.(*ast.Ident); !ok || root.Name != "c" || len(path) == 0 {
		return ""
	}
	return path[0]
}
