package traffic

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PerryAlex-hub/quakebase/internal/migration"
)

type Query struct {
	Name string
	SQL  string
}

var header = regexp.MustCompile(`(?m)^--\s*name:\s*(.+?)\s*$`)

func Parse(sql string) ([]Query, error) {
	matches := header.FindAllStringSubmatchIndex(sql, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf(`no queries found: start each one with "-- name: login"`)
	}

	seen := map[string]bool{}
	var queries []Query
	for i, match := range matches {
		end := len(sql)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		name, body := sql[match[2]:match[3]], strings.TrimSpace(sql[match[1]:end])
		if len(migration.Split(body)) == 0 {
			return nil, fmt.Errorf("query %q has no SQL", name)
		}
		if seen[name] {
			return nil, fmt.Errorf("query %q is defined twice", name)
		}
		seen[name] = true
		queries = append(queries, Query{Name: name, SQL: body})
	}
	return queries, nil
}
