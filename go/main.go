package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	_ "github.com/lib/pq"
)

type menuItem struct {
	title   string
	query   string
	reads   bool
	prompts []string
}

var menu = []menuItem{
	{"List sources", "list_sources", true, nil},
	{"Find sources by category", "sources_by_category", true, []string{"Category name"}},
	{"List materials from a source", "materials_by_source", true, []string{"Source ID"}},
	{"List materials with notes", "materials_with_notes", true, nil},
	{"Count materials per source", "count_materials", true, nil},
	{"Find materials published since a date", "materials_since", true, []string{"Date (YYYY-MM-DD)"}},
	{"Add a material", "add_material", false, []string{"Source ID", "Title", "Link", "Date (YYYY-MM-DD)"}},
	{"Rename a material", "rename_material", false, []string{"Material ID", "New title"}},
	{"Delete a material", "delete_material", false, []string{"Material ID"}},
	{"Show one material", "show_material", true, []string{"Material ID"}},
}

var ctx = context.Background()

// Each section starts with a line such as "-- @list_sources".
func readSQL(name string) (string, error) {
	data, err := os.ReadFile("portal.sql")
	if err != nil {
		return "", fmt.Errorf("run the program from the folder containing portal.sql: %w", err)
	}

	var query strings.Builder
	found := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "-- @") {
			if found {
				break
			}
			found = line == "-- @"+name
		} else if found {
			query.WriteString(line + "\n")
		}
	}
	if query.Len() == 0 {
		return "", fmt.Errorf("cannot read SQL section: %s", name)
	}
	return query.String(), nil
}

func printRows(db *sql.Conn, query string, args ...any) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	values := make([]sql.NullString, len(columns))
	destinations := make([]any, len(columns))
	for i := range values {
		destinations[i] = &values[i]
	}

	found := false
	for rows.Next() {
		if err := rows.Scan(destinations...); err != nil {
			return err
		}
		if !found {
			fmt.Println(strings.Join(columns, " | "))
			found = true
		}
		for i, value := range values {
			if i > 0 {
				fmt.Print(" | ")
			}
			if value.Valid {
				fmt.Print(value.String)
			} else {
				fmt.Print("NULL")
			}
		}
		fmt.Println()
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		fmt.Println("No rows found.")
	}
	return nil
}

func runQuery(db *sql.Conn, item menuItem, args []any) error {
	query, err := readSQL(item.query)
	if err != nil {
		return err
	}
	if item.reads {
		return printRows(db, query, args...)
	}
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	fmt.Println("Rows changed:", count)
	return nil
}

func demonstrateRollback(db *sql.Conn, args []any) (stop bool, err error) {
	rollback, err := readSQL("rollback")
	if err != nil {
		return false, err
	}
	begin, err := readSQL("begin")
	if err != nil {
		return false, err
	}
	update, err := readSQL("rename_material")
	if err != nil {
		return false, err
	}
	show, err := readSQL("show_material")
	if err != nil {
		return false, err
	}

	if _, err := db.ExecContext(ctx, begin); err != nil {
		return false, err
	}

	result, previewErr := db.ExecContext(ctx, update, args...)
	var count int64
	if previewErr == nil {
		count, previewErr = result.RowsAffected()
	}
	if previewErr == nil && count > 0 {
		fmt.Println("Inside the transaction:")
		previewErr = printRows(db, show, args[0])
	}
	if previewErr != nil {
		fmt.Fprintln(os.Stderr, "Error:", previewErr)
	} else if count == 0 {
		fmt.Println("Rows changed: 0")
	}

	if _, err := db.ExecContext(ctx, rollback); err != nil {
		return true, fmt.Errorf("rollback failed: %w", err)
	}
	if count > 0 {
		fmt.Println("After ROLLBACK:")
		return false, printRows(db, show, args[0])
	}
	return false, nil
}

func readArguments(input *bufio.Scanner, prompts []string) ([]any, bool) {
	var args []any
	for _, prompt := range prompts {
		fmt.Print(prompt, ": ")
		if !input.Scan() {
			return nil, false
		}
		value := input.Text()
		if strings.Trim(value, " \t\r") == "" || strings.IndexByte(value, 0) >= 0 {
			fmt.Println("Enter a non-empty text value.")
			return nil, false
		}
		args = append(args, value)
	}
	return args, true
}

func run() error {
	setup := len(os.Args) == 2 && os.Args[1] == "--init"
	if len(os.Args) != 1 && !setup {
		return errors.New("usage: osint_go [--init]")
	}

	connection := os.Getenv("OSINT_DB")
	if connection == "" {
		connection = "host=127.0.0.1 port=5432 dbname=osint_portal user=postgres sslmode=disable connect_timeout=5"
	}
	pool, err := sql.Open("postgres", connection)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Keep BEGIN, the update and ROLLBACK on one PostgreSQL connection.
	db, err := pool.Conn(ctx)
	if err != nil {
		return fmt.Errorf("connection error: %w", err)
	}
	defer db.Close()

	if setup {
		query, err := readSQL("setup")
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("setup error: %w", err)
		}
		fmt.Println("Tables and demo data are ready.")
		return nil
	}

	input := bufio.NewScanner(os.Stdin)
	rollbackItem := menuItem{title: "Demo: rename and roll back", prompts: []string{"Material ID", "Temporary title"}}
	for {
		fmt.Println("\nOSINT portal")
		for i, item := range menu {
			fmt.Printf("%d. %s\n", i+1, item.title)
		}
		fmt.Printf("11. %s\n0. Exit\nChoice: ", rollbackItem.title)
		if !input.Scan() || input.Text() == "0" {
			return input.Err()
		}
		choice := input.Text()
		var item *menuItem
		for i := range menu {
			if choice == fmt.Sprint(i+1) {
				item = &menu[i]
				break
			}
		}
		if choice == "11" {
			item = &rollbackItem
		}
		if item == nil {
			fmt.Println("Unknown menu option.")
			continue
		}
		args, ok := readArguments(input, item.prompts)
		if !ok {
			continue
		}
		if choice == "11" {
			stop, err := demonstrateRollback(db, args)
			if stop {
				return err
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "Error:", err)
			}
		} else if err := runQuery(db, *item, args); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
