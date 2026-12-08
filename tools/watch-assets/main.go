package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"balcony-watch-delivery/bundle"
	"balcony-watch-delivery/install"
	"balcony-watch-delivery/proof"
)

const root = "/home/pi/balcony-log"
const service = "balcony-watch.service"

func restart() error {
	cmd := exec.Command("sudo", "-n", "systemctl", "restart", service)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func production(ctx context.Context, b *bundle.Bundle, args []string) error {
	if host, _ := os.Hostname(); host != "dryl-prod" {
		return fmt.Errorf("production host required")
	}
	const binaryPath = "/opt/balcony-watch/current/balcony-watch"
	output, err := exec.Command(binaryPath, "-version").CombinedOutput()
	version := regexp.MustCompile(`\b[0-9a-f]{40}$`).FindString(strings.TrimSpace(string(output)))
	if err != nil || version == "" {
		return fmt.Errorf("cannot identify installed Go revision")
	}
	verifyRestored := func() error { return proof.Restored(b, version) }
	if args[0] == "rollback" {
		return restoreAndRestart(root, b, restart, verifyRestored)
	}
	if len(args) != 4 {
		return fmt.Errorf("missing staged executable digest")
	}
	// Refuse a different binary/release after staging. Bind to the running
	// process as well as the file systemd would load on the next restart.
	pid, err := exec.Command("systemctl", "show", "-p", "MainPID", "--value", service).Output()
	if err != nil {
		return err
	}
	for _, binary := range []string{"/proc/" + strings.TrimSpace(string(pid)) + "/exe", binaryPath} {
		data, err := os.ReadFile(binary)
		if err != nil || bundle.Sum(data) != args[3] {
			return fmt.Errorf("staged binary no longer matches %s", binary)
		}
	}
	return transaction(ctx, root, b, args[2], os.Stdin, os.Stdout, restart, func() error { return proof.Activated(b, version) }, verifyRestored)
}

func restoreAndRestart(root string, b *bundle.Bundle, restart, verifyRestored func() error) error {
	if err := install.Restore(root, b.Files); err != nil {
		return err
	}
	if err := restart(); err != nil {
		return err
	}
	if err := verifyRestored(); err != nil {
		return fmt.Errorf("rollback NOT verified: %w", err)
	}
	return nil
}

func transaction(ctx context.Context, root string, b *bundle.Bundle, digest string, in io.Reader, out io.Writer, restart, verifyActive, verifyRestored func() error) error {
	if err := install.Apply(root, b.Files); err != nil {
		return err
	}
	verify := func() error {
		if err := restart(); err != nil {
			return err
		}
		if err := verifyActive(); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out, "READY", digest); err != nil {
			return err
		}
		ch := make(chan string, 1)
		go func() { s, _ := bufio.NewReader(io.LimitReader(in, 100)).ReadString('\n'); ch <- s }()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Minute):
			return fmt.Errorf("public proof timed out")
		case s := <-ch:
			if s != "ACCEPT "+digest+"\n" {
				return fmt.Errorf("public proof missing")
			}
		}
		return nil
	}
	if err := verify(); err != nil {
		fmt.Fprintln(os.Stderr, "Restoring preimages and restarting", service)
		return errors.Join(err, restoreAndRestart(root, b, restart, verifyRestored))
	}
	return nil
}

func run(ctx context.Context, args []string) error {
	if len(args) == 2 && args[0] == "dependencies" {
		return dependencies(args[1])
	}
	if len(args) < 3 {
		return fmt.Errorf("usage: deliver pack BASE SHA OUT | stage|origin|promote|rollback BUNDLE DIGEST ...")
	}
	if args[0] == "pack" && (len(args) == 4 || len(args) == 5) {
		b, err := bundle.Pack(args[1], args[2], args[4:]...)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(b)
		if err != nil {
			return err
		}
		if err = os.WriteFile(args[3], raw, 0600); err != nil {
			return err
		}
		fmt.Println(bundle.Sum(raw))
		return nil
	}
	b, err := bundle.Load(args[1], args[2])
	if err != nil {
		return err
	}
	switch args[0] {
	case "stage":
		if len(args) == 4 {
			return install.Apply(args[3], b.Files)
		}
	case "stage-restore":
		if len(args) == 4 {
			return install.Restore(args[3], b.Files)
		}
	case "verify-restored":
		if len(args) == 4 {
			return proof.Restored(b, args[3])
		}
	case "verify-versions":
		if len(args) == 4 {
			return proof.KnownVersions(b, args[3])
		}
	case "origin":
		if len(args) == 5 {
			return proof.Run(b, args[3], args[4])
		}
	case "promote", "rollback":
		return production(ctx, b, args)
	}
	return fmt.Errorf("invalid action or arguments")
}
func main() {
	// A disconnected SSH client must yield EPIPE (and restore), not an
	// asynchronous process exit while writing the ready acknowledgement.
	signal.Ignore(syscall.SIGPIPE)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
