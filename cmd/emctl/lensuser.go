package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/fahrelop/en-micro/internal/store"
)

// lensUser manages public accounts directly in the database (run it on the
// controller host). There is no email service yet, so a forgotten password
// is reset here and the new one is given to the user another way.
func lensUser(ctx context.Context, args []string) error {
	usage := errors.New("usage: emctl lens-user reset-password|disable|enable <email>   (needs EM_DATABASE_URL)")
	if len(args) != 2 {
		return usage
	}
	url := os.Getenv("EM_DATABASE_URL")
	if url == "" {
		return errors.New("EM_DATABASE_URL is not set")
	}
	st, err := store.Open(ctx, url)
	if err != nil {
		return err
	}
	defer st.Close()
	email := strings.ToLower(strings.TrimSpace(args[1]))
	switch args[0] {
	case "reset-password":
		pw := store.RandomToken()[:20]
		if err := st.SetLensPassword(ctx, email, pw); err != nil {
			return err
		}
		fmt.Printf("new password for %s: %s\n(all of their sessions were ended)\n", email, pw)
	case "disable", "enable":
		if err := st.SetLensDisabled(ctx, email, args[0] == "disable"); err != nil {
			return err
		}
		fmt.Printf("%s: %sd\n", email, args[0])
	default:
		return usage
	}
	return nil
}
