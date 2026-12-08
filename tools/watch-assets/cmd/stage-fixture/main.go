// Loopback-only camera fixture, serving a moving image without using cafe.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

func run(ctx context.Context) error {
	source, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer source.Close()
	camera, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer camera.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /settings", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true,"settings":{"width":640,"height":360,"fps":15,"focus_mode":"manual"}}`)
	})
	// Private fixture identity: staging dryl-auth rejects production SSO cookies.
	mux.HandleFunc("GET /api/auth/verify", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("dryl_session"); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Dryl-Username", "agent")
		w.Header().Set("X-Dryl-User", "agent")
	})
	srv := http.Server{Handler: mux, ReadHeaderTimeout: 2 * time.Second}
	go srv.Serve(camera)
	defer srv.Close()
	fmt.Printf("tcp://%s http://%s\n", source.Addr(), camera.Addr())
	go func() { <-ctx.Done(); source.Close() }()
	for {
		conn, err := source.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		cmd := exec.CommandContext(ctx, "/usr/bin/ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-re", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=15", "-an", "-c:v", "libx264", "-threads", "1", "-preset", "ultrafast", "-tune", "zerolatency", "-pix_fmt", "yuv420p", "-g", "30", "-f", "h264", "pipe:1")
		cmd.Stdout = conn
		cmd.Stderr = os.Stderr
		err = cmd.Run()
		conn.Close()
		if ctx.Err() != nil {
			return nil
		}
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			return err
		}
	}
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
