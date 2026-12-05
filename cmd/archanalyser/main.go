// Command archanalyser scans AWS accounts read-only and reports their architecture.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"archanalyser"
	"archanalyser/internal/awsx"
	"archanalyser/internal/catalog"
	"archanalyser/internal/engine"
	"archanalyser/internal/export"
	"archanalyser/internal/i18n"
	"archanalyser/internal/report"
	"archanalyser/internal/scanner"
	"archanalyser/internal/secret"
	"archanalyser/internal/server"
	"archanalyser/internal/store"
	"archanalyser/internal/view"
	"archanalyser/web"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	engine.Version = version
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "scan":
		err = scan(os.Args[2:])
	case "permissions":
		err = permissions(os.Args[2:])
	case "admin":
		err = admin(os.Args[2:])
	case "mcp":
		err = mcpStdio(os.Args[2:])
	case "healthcheck":
		err = healthcheck()
	case "version":
		fmt.Println("archanalyser", version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `ArchAnalyser: read-only AWS architecture scanner

  archanalyser serve [--addr :8080] [--data ./data]
  archanalyser scan [--profile P] [--role-arn ARN --external-id ID] [--regions eu-central-1,…|all] [--out DIR] [--lang en|fr|…]
                    [--formats json,html,xlsx,md,doc] [--program NAME [--env ENV]] [--title TITLE]
  archanalyser permissions [--format policy|cloudformation]
  archanalyser admin setup-code [--data ./data]   (prints a new first-start code while no account exists)
  archanalyser admin reset-link --email E [--data ./data] [--url URL]
  archanalyser mcp --url https://archanalyser.example.com   (MCP server on stdio, key in $ARCHANALYSER_API_KEY)
  archanalyser healthcheck   (exit 0 when the local server answers, for container health checks)
  archanalyser version
`)
}

// healthcheck asks the server on this machine for /api/health; distroless images have no curl.
func healthcheck() error {
	_, port, err := net.SplitHostPort(envOr("ARCHANALYSER_ADDR", ":8080"))
	if err != nil {
		return err
	}
	c := &http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://127.0.0.1:" + port + "/api/health")
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health: %s", res.Status)
	}
	return nil
}

// mcpStdio serves the MCP tools on stdin/stdout for desktop assistants, calling a remote instance.
func mcpStdio(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	base := fs.String("url", os.Getenv("ARCHANALYSER_URL"), "URL of the ArchAnalyser instance (default $ARCHANALYSER_URL)")
	_ = fs.Parse(args)
	srv, err := server.RemoteMCP(version, *base, os.Getenv("ARCHANALYSER_API_KEY"))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return srv.Run(ctx, &mcp.StdioTransport{})
}

func dataDir(v string) string {
	if v != "" {
		return v
	}
	if d := os.Getenv("ARCHANALYSER_DATA"); d != "" {
		return d
	}
	return "data"
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("ARCHANALYSER_ADDR", ":8080"), "listen address")
	data := fs.String("data", "", "data directory (default $ARCHANALYSER_DATA or ./data)")
	_ = fs.Parse(args)
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))

	dir := dataDir(*data)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	box, created, err := secret.Load(dir)
	if err != nil {
		return err
	}
	if created {
		slog.Warn("a new master key was generated: back it up, or set ARCHANALYSER_SECRET_KEY", "file", filepath.Join(dir, "secret.key"))
	}
	st, err := store.Open(dir)
	if err != nil {
		return err
	}
	defer st.Close()
	runner := scanner.New(st, box)
	srv, err := server.New(st, box, runner, version, web.FS())
	if err != nil {
		return err
	}
	srv.Changelog = archanalyser.Changelog
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runner.Start(ctx)
	go srv.Maintenance(ctx)
	go srv.Scheduler(ctx)

	base := srv.Settings().General.PublicURL
	if base == "" {
		host := *addr
		if strings.HasPrefix(host, ":") {
			host = "localhost" + host
		}
		base = "http://" + host
	}
	if code, err := srv.SetupCode(); err != nil {
		return err
	} else if code != "" {
		slog.Info("no account yet: open "+base+" and enter this setup code to create the first administrator (valid 24 h)", "code", code)
	}

	hs := &http.Server{Addr: *addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second,
		WriteTimeout: 10 * time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 1 << 20}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	slog.Info("ArchAnalyser listening", "addr", ln.Addr().String(), "version", version, "data", dir)
	errc := make(chan error, 1)
	go func() { errc <- hs.Serve(ln) }()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
		sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}
	return nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func admin(args []string) error {
	if len(args) < 1 {
		usage()
		os.Exit(2)
	}
	fs := flag.NewFlagSet("admin", flag.ExitOnError)
	data := fs.String("data", "", "data directory")
	url := fs.String("url", envOr("ARCHANALYSER_PUBLIC_URL", "http://localhost:8080"), "public URL of the instance")
	email := fs.String("email", "", "account e-mail")
	_ = fs.Parse(args[1:])
	st, err := store.Open(dataDir(*data))
	if err != nil {
		return err
	}
	defer st.Close()
	base := strings.TrimRight(*url, "/")
	switch args[0] {
	case "setup-code":
		n, err := st.CountUsers()
		if err != nil {
			return err
		}
		if n > 0 {
			return errors.New("accounts already exist: use 'admin reset-link --email' instead")
		}
		code := secret.Code()
		if err := st.SaveToken(store.TokenSetup, "", code, 24*time.Hour); err != nil {
			return err
		}
		fmt.Println(code)
	case "reset-link":
		u, err := st.GetUserByEmail(*email)
		if err != nil {
			return fmt.Errorf("no account for %q", *email)
		}
		token, err := st.CreateToken(store.TokenReset, u.ID, 2*time.Hour)
		if err != nil {
			return err
		}
		st.Audit(store.AuditEntry{Action: "user.password.reset-link", Target: u.Email, Detail: "from the command line"})
		fmt.Println(base + "/reset#token=" + token)
	default:
		usage()
		os.Exit(2)
	}
	return nil
}

func scan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	profile := fs.String("profile", "", "AWS shared config profile")
	roleARN := fs.String("role-arn", "", "role to assume in the scanned account")
	externalID := fs.String("external-id", "", "external ID required by the role")
	regionsFlag := fs.String("regions", "all", "comma-separated regions, or 'all' for every enabled region")
	outDir := fs.String("out", "archanalyser-report", "output directory")
	lang := fs.String("lang", "en", "report language")
	parallel := fs.Int("parallel", 8, "concurrent collectors")
	verbose := fs.Bool("v", false, "verbose progress")
	formats := fs.String("formats", "json,html", "files to write: json (scan.json), html (report.html), xlsx (architecture.xlsx), md (architecture.md), doc (architecture.html)")
	program := fs.String("program", "", "limit the xlsx, md and doc files to one program")
	env := fs.String("env", "", "with --program: limit them to one environment")
	title := fs.String("title", "", "title of the documents (default: the account alias or ID)")
	_ = fs.Parse(args)

	want := map[string]bool{}
	for _, f := range strings.Split(*formats, ",") {
		switch f = strings.TrimSpace(f); f {
		case "":
		case "json", "html", "xlsx", "md", "doc":
			want[f] = true
		default:
			return fmt.Errorf("unknown format %q (json, html, xlsx, md, doc)", f)
		}
	}

	ctx := context.Background()
	rec := awsx.NewRecorder()
	cfg, err := awsx.Load(ctx, awsx.Options{Profile: *profile, RoleARN: *roleARN, ExternalID: *externalID}, rec)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Scanning…")
	s, err := engine.Run(ctx, cfg, rec, engine.Options{Regions: scanner.SplitRegions(*regionsFlag), Parallel: *parallel, OnProgress: func(p engine.Progress) {
		if *verbose && p.Current != "" {
			fmt.Fprintf(os.Stderr, "  [%d/%d] %s\n", p.Done, p.Total, p.Current)
		}
	}})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*outDir, 0o750); err != nil {
		return err
	}
	var written []string
	out := func(name string, fn func(*os.File) error) error {
		path := filepath.Join(*outDir, name)
		if err := writeFile(path, fn); err != nil {
			return err
		}
		written = append(written, path)
		return nil
	}
	if want["json"] {
		if err := out("scan.json", func(f *os.File) error { return report.JSON(f, s) }); err != nil {
			return err
		}
	}
	if want["html"] {
		if err := out("report.html", func(f *os.File) error { return report.HTML(f, s, *lang) }); err != nil {
			return err
		}
	}
	if want["xlsx"] || want["md"] || want["doc"] {
		sp := view.Scope{Kind: "all"}
		var scope map[string]bool
		if *program != "" {
			sp = view.Scope{Kind: "program", Program: *program, Env: *env}
			scope, _ = view.Scoped(s, sp)
		}
		name := *title
		if name == "" && len(s.Accounts) > 0 {
			name = s.Accounts[0].ID
			if s.Accounts[0].Alias != "" {
				name = s.Accounts[0].Alias
			}
		}
		meta := export.Meta{Project: name, Scope: export.ScopeLabel(s, sp), Lang: i18n.Pick(*lang), Version: version, Generated: time.Now()}
		if want["xlsx"] {
			if err := out("architecture.xlsx", func(f *os.File) error { return export.XLSX(f, s, scope, meta) }); err != nil {
				return err
			}
		}
		if want["md"] {
			v := view.Build(s, view.Options{Level: 1, Scope: sp})
			if err := out("architecture.md", func(f *os.File) error { return export.Markdown(f, s, scope, v, meta) }); err != nil {
				return err
			}
		}
		if want["doc"] {
			if err := out("architecture.html", func(f *os.File) error { return export.HTML(f, s, scope, meta) }); err != nil {
				return err
			}
		}
	}
	sum := engine.Summarize(s)
	fmt.Fprintf(os.Stderr, "Account %s, %d region(s). Done in %d s: %d resources, %d links, %d programs, %d flows, %d findings, %d refused action(s), %d other error(s).\nFiles: %s\n",
		sum.Account, len(sum.Regions), sum.Seconds, sum.Resources, sum.Links, len(sum.Programs), sum.Flows, len(s.Findings), sum.Denied, sum.Errors, strings.Join(written, ", "))
	return nil
}

func writeFile(path string, fn func(*os.File) error) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	if err := fn(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func permissions(args []string) error {
	fs := flag.NewFlagSet("permissions", flag.ExitOnError)
	format := fs.String("format", "policy", "policy (JSON of every action used) or cloudformation (read-only role)")
	_ = fs.Parse(args)
	switch *format {
	case "policy":
		fmt.Println(catalog.PolicyJSON(catalog.AllActions()))
	case "cloudformation":
		fmt.Print(catalog.RoleTemplate("", ""))
	default:
		return fmt.Errorf("unknown format %q", *format)
	}
	return nil
}
