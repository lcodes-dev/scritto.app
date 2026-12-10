package core

import (
	"database/sql"
	"errors"
)

// sqlRunner is a database or a transaction: what SQL can run on.
type sqlRunner interface {
	Exec(query string, arguments ...any) (sql.Result, error)
	Query(query string, arguments ...any) (*sql.Rows, error)
	QueryRow(query string, arguments ...any) *sql.Row
}

// queryStrings returns the first column of every row.
func queryStrings(runner sqlRunner, query string, arguments ...any) ([]string, error) {
	rows, err := runner.Query(query, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

// queryOptional scans one row into targets; found is false without a row.
func queryOptional(runner sqlRunner, query string, arguments []any, targets ...any) (bool, error) {
	err := runner.QueryRow(query, arguments...).Scan(targets...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func boolAsInteger(value bool) int {
	if value {
		return 1
	}
	return 0
}

// queryAll reads every row with read; no rows is an empty list, not nil.
func queryAll[Row any](runner sqlRunner, read func(rows *sql.Rows) (Row, error), query string, arguments ...any) ([]Row, error) {
	rows, err := runner.Query(query, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []Row{}
	for rows.Next() {
		row, err := read(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, row)
	}
	return all, rows.Err()
}
