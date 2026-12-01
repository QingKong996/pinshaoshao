package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	admininfra "pinshaoshao/internal/feature/admin/infrastructure"
	"strings"
	"syscall"
	"time"

	adminapplication "pinshaoshao/internal/feature/admin/application"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/term"
)

const (
	usage = `Usage: adminctl register --username <username>
The password is read from the terminal.`
	databaseOperationTimeout = 10 * time.Second
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:]); err != nil {
		slog.ErrorContext(ctx, "adminctl", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}

	switch args[0] {
	case "register":
		return runRegister(ctx, args[1:])
	case "help", "-h", "--help":
		fmt.Fprintln(os.Stdout, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}

func runRegister(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("register", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	username := flags.String("username", "", "administrator username")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stdout, usage)
			return nil
		}
		return fmt.Errorf("%s: %w", usage, err)
	}
	if flags.NArg() != 0 || strings.TrimSpace(*username) == "" {
		return errors.New(usage)
	}

	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load .env file: %w", err)
	}

	connectCtx, cancelConnect := context.WithTimeout(ctx, databaseOperationTimeout)
	defer cancelConnect()
	pool, err := openDatabasePool(connectCtx, "DATABASE_URL")
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()

	password, err := readPassword("Password: ")
	if err != nil {
		return err
	}
	confirmation, err := readPassword("Confirm password: ")
	if err != nil {
		return err
	}
	if password != confirmation {
		return errors.New("passwords do not match")
	}

	service := adminapplication.NewAdminService(
		admininfra.NewAdminRepository(pool),
		nil,
		nil,
	)
	registerCtx, cancelRegister := context.WithTimeout(ctx, databaseOperationTimeout)
	defer cancelRegister()
	if err := service.Register(registerCtx, *username, password); err != nil {
		return err
	}

	slog.InfoContext(registerCtx, "administrator registered", "username", strings.TrimSpace(*username))
	return nil
}

func openDatabasePool(ctx context.Context, environment string) (*pgxpool.Pool, error) {
	dsn := strings.TrimSpace(os.Getenv(environment))
	if dsn == "" {
		return nil, fmt.Errorf("%s is not set", environment)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func readPassword(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("password input requires an interactive terminal")
	}

	fmt.Fprint(os.Stdout, prompt)
	password, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stdout)
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return string(password), nil
}
