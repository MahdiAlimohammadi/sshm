package cmd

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
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/web"

	"github.com/spf13/cobra"
)

var (
	configWebPort   int
	configWebNoOpen bool
)

var configWebCmd = &cobra.Command{
	Use:   "config",
	Short: "Configure sshm and SSH hosts in your browser",
	Long: `Open a local web interface, like fish_config, to configure sshm.

From the browser you can add, edit and delete SSH hosts, manage saved host
groups, and change sshm application settings. The server listens on
127.0.0.1 only and stops when you press Ctrl+C.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runWebConfig(cmd.OutOrStdout())
	},
}

func init() {
	configWebCmd.Flags().IntVar(&configWebPort, "port", 0, "Port to listen on (default: choose a free port)")
	configWebCmd.Flags().BoolVar(&configWebNoOpen, "no-open", false, "Do not open the browser automatically")
	RootCmd.AddCommand(configWebCmd)
}

func runWebConfig(out io.Writer) error {
	if configWebPort < 0 || configWebPort > 65535 {
		return fmt.Errorf("invalid port %d: must be between 0 and 65535", configWebPort)
	}

	handler, err := web.NewServer(web.Options{ConfigFile: configFile})
	if err != nil {
		return err
	}

	listenAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(configWebPort))
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("start config server: %w", err)
	}

	server := &http.Server{
		Handler:           handler.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	url := "http://" + listener.Addr().String() + "/"
	fmt.Fprintf(out, "sshm config UI: %s\n", url)
	fmt.Fprintln(out, "Press Ctrl+C to stop the server.")

	if !configWebNoOpen {
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(out, "Could not open a browser automatically: %v\n", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
		}
		err := <-serveErr
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		fmt.Fprintln(out, "Config server stopped.")
		return nil
	}
}

func openBrowser(url string) error {
	var command string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		command = "open"
		args = []string{url}
	case "windows":
		command = "rundll32"
		args = []string{"url.dll,FileProtocolHandler", url}
	default:
		command = "xdg-open"
		args = []string{url}
	}
	if _, err := exec.LookPath(command); err != nil {
		return err
	}
	cmd := exec.Command(command, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
