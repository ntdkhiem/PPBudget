// Command admin provisions the first administrator from a trusted database
// connection. It is deliberately separate from the public API.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/mail"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
	"ntdkhiem/ppbudget-go/internal/auth"
)

func main() {
	_ = godotenv.Load()
	address := flag.String("email", "", "verified owner's email")
	create := flag.Bool("create", false, "create a new owner using PPBUDGET_ADMIN_PASSWORD")
	flag.Parse()
	email := strings.ToLower(strings.TrimSpace(*address))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 255 {
		log.Fatal("Provide an email address with -email.")
	}
	if os.Getenv("DATABASE_URL") == "" {
		log.Fatal("Set DATABASE_URL to the migrated PPBudget database.")
	}
	if err := provision(context.Background(), email, *create); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Administrator configured.")
}

func provision(ctx context.Context, email string, create bool) error {
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("could not connect to the configured database")
	}
	defer conn.Close(ctx)
	var hash string
	if create {
		password := os.Getenv("PPBUDGET_ADMIN_PASSWORD")
		if len([]rune(password)) < 6 || len(password) > 72 {
			return fmt.Errorf("set PPBUDGET_ADMIN_PASSWORD to a password with at least 6 characters and at most 72 bytes")
		}
		hash, err = auth.HashPassword(password)
		if err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE is_admin)").Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("an administrator already exists")
		}
		if create {
			_, err := tx.Exec(ctx, "INSERT INTO users (email, password_hash, is_admin) VALUES ($1, $2, true)", email, hash)
			return err
		}
		tag, err := tx.Exec(ctx, "UPDATE users SET is_admin = true WHERE email = $1 AND password_hash <> ''", email)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("no existing account with that email and a password")
		}
		return nil
	})
}
