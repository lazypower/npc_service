package ragfilter

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
)

type Issue struct {
	Filename string
	Line     int
	Message  string
}

func CheckDir(root string) ([]Issue, error) {
	filesByDir := map[string][]string{}

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == "vendor" || strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		dir := filepath.Dir(path)
		filesByDir[dir] = append(filesByDir[dir], path)
		return nil
	})
	if err != nil {
		return nil, err
	}

	var issues []Issue
	for dir, files := range filesByDir {
		fileSet := token.NewFileSet()
		parsed := make([]*ast.File, 0, len(files))
		for _, filePath := range files {
			file, parseErr := parser.ParseFile(fileSet, filePath, nil, 0)
			if parseErr != nil {
				return nil, fmt.Errorf("parse error in %s: %w", filePath, parseErr)
			}
			parsed = append(parsed, file)
		}
		for _, file := range parsed {
			issues = append(issues, analyzeFile(fileSet, file)...)
		}
		_ = dir
	}
	return issues, nil
}

func analyzeFile(fileSet *token.FileSet, file *ast.File) []Issue {
	var issues []Issue
	filterAlias := detectFilterAlias(file)

	ast.Inspect(file, func(node ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.FuncDecl:
			issues = append(issues, analyzeFunc(fileSet, stmt, filterAlias)...)
			return false
		case *ast.CompositeLit:
			if filterAlias == "" {
				return true
			}
			if isApprovedLoreChunkLiteral(stmt, filterAlias) {
				pos := fileSet.Position(stmt.Pos())
				if filepath.Base(pos.Filename) != "filter.go" {
					issues = append(issues, Issue{
						Filename: pos.Filename,
						Line:     pos.Line,
						Message:  "ApprovedLoreChunk literal outside filter.go",
					})
				}
			}
		case *ast.KeyValueExpr:
			if keyIdent, ok := stmt.Key.(*ast.Ident); ok && keyIdent.Name == "Notes" {
				if lit, ok := stmt.Value.(*ast.CompositeLit); ok {
					issues = append(issues, checkNotesLiteral(fileSet, lit)...)
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range stmt.Lhs {
				selector, ok := lhs.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "Notes" {
					continue
				}
				if i < len(stmt.Rhs) {
					if lit, ok := stmt.Rhs[i].(*ast.CompositeLit); ok {
						issues = append(issues, checkNotesLiteral(fileSet, lit)...)
					}
				}
			}
		}
		return true
	})

	return issues
}

func analyzeFunc(fileSet *token.FileSet, fn *ast.FuncDecl, filterAlias string) []Issue {
	var issues []Issue
	allowedChunks := map[string]bool{}

	ast.Inspect(fn, func(node ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.AssignStmt:
			if len(stmt.Rhs) > 0 {
				if call, ok := stmt.Rhs[0].(*ast.CallExpr); ok {
					if isFilterForRAGCall(call, filterAlias) {
						if len(stmt.Lhs) > 0 {
							if ident, ok := stmt.Lhs[0].(*ast.Ident); ok {
								allowedChunks[ident.Name] = true
							}
						}
					}
				}
			}
			for i, lhs := range stmt.Lhs {
				selector, ok := lhs.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "Notes" {
					continue
				}
				if i < len(stmt.Rhs) {
					if lit, ok := stmt.Rhs[i].(*ast.CompositeLit); ok {
						issues = append(issues, checkNotesLiteral(fileSet, lit)...)
					}
				}
			}
		case *ast.CallExpr:
			if isInsertCall(stmt) {
				if len(stmt.Args) == 0 {
					return true
				}
				lastArg := stmt.Args[len(stmt.Args)-1]
				if ident, ok := lastArg.(*ast.Ident); ok {
					if allowedChunks[ident.Name] {
						return true
					}
				}
				if lit, ok := lastArg.(*ast.CompositeLit); ok {
					if isApprovedLoreChunkLiteral(lit, filterAlias) {
						pos := fileSet.Position(stmt.Pos())
						issues = append(issues, Issue{
							Filename: pos.Filename,
							Line:     pos.Line,
							Message:  "ApprovedLoreChunk literal cannot be inserted directly",
						})
						return true
					}
				}
				if isFilterForRAGCallExpr(lastArg, filterAlias) {
					return true
				}
				pos := fileSet.Position(stmt.Pos())
				issues = append(issues, Issue{
					Filename: pos.Filename,
					Line:     pos.Line,
					Message:  "vecStore.Insert must use FilterForRAG output",
				})

			}
		case *ast.KeyValueExpr:
			if keyIdent, ok := stmt.Key.(*ast.Ident); ok && keyIdent.Name == "Notes" {
				if lit, ok := stmt.Value.(*ast.CompositeLit); ok {
					issues = append(issues, checkNotesLiteral(fileSet, lit)...)
				}
			}
		case *ast.IfStmt:
			if conditionContainsHoneypot(stmt.Cond) && blockContainsInsert(stmt.Body, stmt.Else) {
				pos := fileSet.Position(stmt.Pos())
				issues = append(issues, Issue{
					Filename: pos.Filename,
					Line:     pos.Line,
					Message:  "Insert call reachable when honeypot active",
				})
			}
		}
		return true
	})

	return issues
}

func detectFilterAlias(file *ast.File) string {
	for _, imp := range file.Imports {
		pathValue := strings.Trim(imp.Path.Value, "\"")
		if pathValue == "npc_service/internal/classifier/filter" {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return "filter"
		}
	}
	return ""
}

func isFilterForRAGCall(call *ast.CallExpr, alias string) bool {
	if alias == "" {
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	ident, ok := selector.X.(*ast.Ident)
	if !ok || ident.Name != alias {
		return false
	}
	return selector.Sel.Name == "FilterForRAG"
}

func isInsertCall(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return selector.Sel.Name == "Insert"
}

func isFilterForRAGCallExpr(expr ast.Expr, alias string) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	return isFilterForRAGCall(call, alias)
}

func isApprovedLoreChunkLiteral(lit *ast.CompositeLit, alias string) bool {
	switch expr := lit.Type.(type) {
	case *ast.SelectorExpr:
		ident, ok := expr.X.(*ast.Ident)
		if !ok {
			return false
		}
		return ident.Name == alias && expr.Sel.Name == "ApprovedLoreChunk"
	case *ast.Ident:
		return expr.Name == "ApprovedLoreChunk"
	default:
		return false
	}
}

func conditionContainsHoneypot(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		ident, ok := node.(*ast.Ident)
		if ok && strings.Contains(strings.ToLower(ident.Name), "honeypot") {
			found = true
			return false
		}
		return true
	})
	return found
}

func blockContainsInsert(block *ast.BlockStmt, elseBlock ast.Stmt) bool {
	if bodyContainsInsert(block) {
		return true
	}
	switch stmt := elseBlock.(type) {
	case *ast.BlockStmt:
		return bodyContainsInsert(stmt)
	case *ast.IfStmt:
		return blockContainsInsert(stmt.Body, stmt.Else)
	default:
		return false
	}
}

func bodyContainsInsert(block *ast.BlockStmt) bool {
	if block == nil {
		return false
	}
	found := false
	ast.Inspect(block, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if isInsertCall(call) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func checkNotesLiteral(fileSet *token.FileSet, lit *ast.CompositeLit) []Issue {
	var issues []Issue
	if len(lit.Elts) > 2 {
		pos := fileSet.Position(lit.Pos())
		issues = append(issues, Issue{
			Filename: pos.Filename,
			Line:     pos.Line,
			Message:  "notes must contain at most 2 items",
		})
	}
	for _, elt := range lit.Elts {
		basic, ok := elt.(*ast.BasicLit)
		if !ok || basic.Kind != token.STRING {
			continue
		}
		value := strings.Trim(basic.Value, "\"")
		if len(value) > 140 {
			pos := fileSet.Position(basic.Pos())
			issues = append(issues, Issue{
				Filename: pos.Filename,
				Line:     pos.Line,
				Message:  "notes items must be <= 140 chars",
			})
		}
		lower := strings.ToLower(value)
		for _, keyword := range []string{"worldbuilding", "faction", "magic", "origin", "history", "geography", "culture", "myth", "continuity", "meta"} {
			if strings.Contains(lower, keyword) {
				pos := fileSet.Position(basic.Pos())
				issues = append(issues, Issue{
					Filename: pos.Filename,
					Line:     pos.Line,
					Message:  "notes must be diagnostic only",
				})
				break
			}
		}
	}
	return issues
}
