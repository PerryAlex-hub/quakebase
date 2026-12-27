package migration

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

const AppName = "quakebase_migration"

const (
	idle           = 'I'
	maxErrorLength = 500
)

var noTransaction = regexp.MustCompile(`(?i)^(BEGIN|START\s+TRANSACTION|VACUUM|((CREATE|DROP)\s+(UNIQUE\s+)?INDEX|REINDEX\b.*?)\s+CONCURRENTLY)\b`)

func Statements(sql string, transaction bool) []string {
	statements := Split(sql)
	if transaction && len(statements) > 0 {
		return append(append([]string{"BEGIN"}, statements...), "COMMIT")
	}
	return statements
}

func OwnTransaction(sql string) string {
	statements := Split(sql)
	if len(statements) < 2 || slices.ContainsFunc(statements, func(statement string) bool {
		return noTransaction.MatchString(skipComments(statement))
	}) {
		return sql
	}
	return "BEGIN;\n" + sql + "\n;\nCOMMIT;"
}

func skipComments(statement string) string {
	for {
		statement = strings.TrimSpace(statement)
		switch {
		case strings.HasPrefix(statement, "--"):
			statement = statement[until(statement, "\n", 0):]
		case strings.HasPrefix(statement, "/*"):
			statement = statement[blockComment(statement):]
		default:
			return statement
		}
	}
}

func shorten(statement string) string {
	if text := []rune(statement); len(text) > maxErrorLength {
		return string(text[:maxErrorLength]) + "..."
	}
	return statement
}

func Run(ctx context.Context, url, appName string, statements []string) (saved []int, err error) {
	if len(statements) == 0 {
		return nil, errors.New("no SQL statements found")
	}
	conn, err := sandbox.Connect(ctx, url, appName)
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.WithoutCancel(ctx))

	for i, statement := range statements {
		if _, err := conn.PgConn().Exec(ctx, statement).ReadAll(); err != nil {
			return saved, fmt.Errorf("%w\nstatement: %s", err, shorten(statement))
		}
		if conn.PgConn().TxStatus() == idle {
			saved = append(saved, i+1)
		}
	}
	return saved, nil
}
