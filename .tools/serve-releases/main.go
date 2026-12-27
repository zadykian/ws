// Command serve-releases serves a release layout as GitHub does, for the cases of CI's jobs that
// install ws.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// handler serves dir's files, and the redirect of /latest.
func handler(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/latest" {
			files.ServeHTTP(w, r)
			return
		}
		tag, err := os.ReadFile(filepath.Join(dir, "latest")) //nolint:gosec // dir is the command's own argument
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "http://"+r.Host+"/tag/"+strings.TrimSpace(string(tag)), http.StatusFound) //nolint:gosec // the stand-in answers the host that asked, as GitHub does
	})
}

// answered keeps the status that a handler wrote, for logged's line.
type answered struct {
	http.ResponseWriter
	status int
}

func (a *answered) WriteHeader(status int) {
	a.status = status
	a.ResponseWriter.WriteHeader(status)
}

// logged writes each request's method, path and status to out, so that a job shows what a machine
// fetched.
func logged(out io.Writer, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := &answered{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(a, r)
		_, _ = fmt.Fprintf(out, "%s %q %d\n", r.Method, r.URL.Path, a.status)
	})
}

// newCommand returns serve-releases, which serves until it fails.
func newCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "serve-releases DIR PORT [PORT_FILE]",
		Short: "serve a release layout as GitHub does",
		Long: "DIR holds download/TAG/FILE, and latest, the tag that /latest redirects to: write it to " +
			"change the latest release. PORT is on loopback, 0 for a free one, and the port goes to PORT_FILE " +
			"once the server listens. Each request's method, path and status goes to the standard error.",
		Args:          cobra.RangeArgs(2, 3),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(_ *cobra.Command, args []string) error {
			portFile := ""
			if len(args) == 3 {
				portFile = args[2]
			}
			return serve(args[0], args[1], portFile)
		},
	}
}

// serve listens on loopback's port, writes the port it got to portFile where one is given, and
// serves dir. It logs each request to its standard error.
func serve(dir, port, portFile string) error {
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return err
	}
	if portFile != "" {
		got := ln.Addr().(*net.TCPAddr).Port
		if err := os.WriteFile(portFile, fmt.Appendf(nil, "%d\n", got), 0o600); err != nil {
			_ = ln.Close()
			return err
		}
	}
	srv := &http.Server{Handler: logged(os.Stderr, handler(dir)), ReadHeaderTimeout: time.Minute}
	return srv.Serve(ln)
}

func main() {
	if err := newCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "serve-releases:", err)
		os.Exit(1)
	}
}
