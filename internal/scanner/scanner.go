// Package scanner runs scans in the background and stores their results.
package scanner

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"

	"archanalyser/internal/analyze"
	"archanalyser/internal/awsx"
	"archanalyser/internal/engine"
	"archanalyser/internal/graph"
	"archanalyser/internal/secret"
	"archanalyser/internal/store"
)

// Policy says which connection methods the server accepts.
type Policy struct {
	AllowProfiles bool // named profiles of the server's AWS config
	AllowServer   bool // the server's own identity
}

// Runner executes queued scans with a bounded number of workers.
type Runner struct {
	Store    *store.Store
	Box      *secret.Box
	Policy   func() Policy
	Workers  func() int
	OnFinish func(sc *store.Scan, sum *engine.Summary, err error)
	// CostClient replaces the Cost Explorer client (tests).
	CostClient func(aws.Config) CostAPI

	queue   chan string
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	cache   *cache
}

// New returns a runner; call Start to process the queue.
func New(st *store.Store, box *secret.Box) *Runner {
	return &Runner{Store: st, Box: box, queue: make(chan string, 1000), cancels: map[string]context.CancelFunc{}, cache: newCache(6),
		Policy: func() Policy { return Policy{} }, Workers: func() int { return 2 }}
}

// Start launches the workers and fails scans interrupted by a previous stop.
func (r *Runner) Start(ctx context.Context) {
	if ids, err := r.Store.FailInterrupted(); err == nil && len(ids) > 0 {
		slog.Warn("scans interrupted by a restart marked as failed", "count", len(ids))
	}
	n := r.Workers()
	if n < 1 {
		n = 1
	}
	for i := 0; i < n; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case id := <-r.queue:
					r.run(ctx, id)
				}
			}
		}()
	}
}

// Enqueue schedules a queued scan.
func (r *Runner) Enqueue(id string) error {
	select {
	case r.queue <- id:
		return nil
	default:
		return errors.New("the scan queue is full")
	}
}

// Cancel stops a running scan.
func (r *Runner) Cancel(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.cancels[id]; ok {
		c()
		return true
	}
	return false
}

func (r *Runner) run(parent context.Context, id string) {
	sc, err := r.Store.GetScan(id)
	if err != nil || sc.Status != store.ScanQueued {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Hour)
	r.mu.Lock()
	r.cancels[id] = cancel
	r.mu.Unlock()
	defer func() {
		cancel()
		r.mu.Lock()
		delete(r.cancels, id)
		r.mu.Unlock()
	}()

	r.Store.ScanStarted(id)
	sum, err := r.execute(ctx, sc)
	if err != nil {
		msg := CleanError(err)
		if errors.Is(err, context.Canceled) {
			msg = "cancelled"
		}
		r.Store.ScanFinished(id, store.ScanFailed, msg, nil)
		slog.Warn("scan failed", "scan", id, "error", msg)
	} else {
		r.Store.ScanFinished(id, store.ScanDone, "", sum)
		slog.Info("scan done", "scan", id, "resources", sum.Resources, "seconds", sum.Seconds)
	}
	if r.OnFinish != nil {
		if done, e := r.Store.GetScan(id); e == nil {
			r.OnFinish(done, sum, err)
		}
	}
}

func (r *Runner) execute(ctx context.Context, sc *store.Scan) (*engine.Summary, error) {
	conn, err := r.Store.GetConnection(sc.ConnectionID)
	if err != nil {
		return nil, errors.New("the connection of this project no longer exists")
	}
	rec := awsx.NewRecorder()
	cfg, err := r.Config(ctx, conn, rec)
	if err != nil {
		return nil, err
	}
	var last time.Time
	var mu sync.Mutex
	s, err := engine.Run(ctx, cfg, rec, engine.Options{Regions: SplitRegions(conn.Regions), Parallel: 8, OnProgress: func(p engine.Progress) {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(last) > 700*time.Millisecond || p.Phase != "collect" {
			last = time.Now()
			r.Store.ScanProgress(sc.ID, p)
		}
	}})
	if err != nil {
		return nil, err
	}
	if err := r.Save(sc.ID, s); err != nil {
		return nil, err
	}
	sum := engine.Summarize(s)
	return &sum, nil
}

// Config builds the AWS configuration of a connection.
func (r *Runner) Config(ctx context.Context, c *store.Connection, rec *awsx.Recorder) (aws.Config, error) {
	pol := r.Policy()
	o := awsx.Options{}
	switch c.Method {
	case store.MethodRole:
		if c.RoleARN == "" {
			return aws.Config{}, errors.New("the role ARN is missing")
		}
		// the role is assumed with the server identity, or with a named profile when allowed
		o.RoleARN, o.ExternalID, o.Profile = c.RoleARN, c.ExternalID, c.Profile
		if o.Profile != "" && !pol.AllowProfiles {
			return aws.Config{}, errors.New("named profiles are disabled by the administrator")
		}
	case store.MethodKeys:
		sk, err := r.Box.Open(c.SecretKey)
		if err != nil {
			return aws.Config{}, err
		}
		o.AccessKeyID, o.SecretAccessKey = c.AccessKeyID, sk
	case store.MethodProfile:
		if !pol.AllowProfiles {
			return aws.Config{}, errors.New("named profiles are disabled by the administrator")
		}
		o.Profile = c.Profile
	case store.MethodServer:
		if !pol.AllowServer {
			return aws.Config{}, errors.New("the server identity is disabled by the administrator")
		}
	default:
		return aws.Config{}, fmt.Errorf("unknown connection method %q", c.Method)
	}
	return awsx.Load(ctx, o, rec)
}

// SplitRegions parses "all" or a comma-separated list.
func SplitRegions(s string) []string {
	var out []string
	for _, r := range strings.Split(s, ",") {
		if r = strings.TrimSpace(r); r != "" {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return []string{"all"}
	}
	return out
}

// reqID matches the request IDs and HTTP status noise of SDK errors ("request id: …" in older
// releases, "https response error StatusCode: 400, RequestID: …" in newer ones).
var reqID = regexp.MustCompile(`(?i),?\s*(request ?id: [0-9a-f-]+|https response error statuscode: \d+)`)

// CleanError shortens AWS SDK errors for users.
func CleanError(err error) string {
	msg := reqID.ReplaceAllString(err.Error(), "")
	if i := strings.Index(msg, "api error "); i >= 0 {
		msg = msg[i+len("api error "):]
	}
	if len(msg) > 500 {
		msg = msg[:500]
	}
	return msg
}

func (r *Runner) path(id string) string {
	return filepath.Join(r.Store.Dir, "scans", filepath.Base(id)+".json.gz")
}

// Save writes a scan result (gzip JSON, 0600).
func (r *Runner) Save(id string, s *graph.Scan) error {
	tmp := r.path(id) + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	zw := gzip.NewWriter(f)
	if err := json.NewEncoder(zw).Encode(s); err != nil {
		f.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	r.cache.put(id, s)
	return os.Rename(tmp, r.path(id))
}

// Load reads a scan result (cached).
func (r *Runner) Load(id string) (*graph.Scan, error) {
	if s := r.cache.get(id); s != nil {
		return s, nil
	}
	f, err := os.Open(r.path(id))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	s := &graph.Scan{}
	if err := json.NewDecoder(zr).Decode(s); err != nil {
		return nil, err
	}
	r.cache.put(id, s)
	return s, nil
}

// LoadClassified reads a scan result classified with cl; key identifies the conventions behind cl
// ("": the classification made during the scan). Results are cached and must not be modified.
func (r *Runner) LoadClassified(id, key string, cl *analyze.Classifier) (*graph.Scan, error) {
	if key == "" || cl == nil {
		return r.Load(id)
	}
	if s := r.cache.get(id + "|" + key); s != nil {
		return s, nil
	}
	s, err := r.Load(id)
	if err != nil {
		return nil, err
	}
	s = analyze.Reclassify(s, cl)
	r.cache.put(id+"|"+key, s)
	return s, nil
}

// Delete removes a scan result file.
func (r *Runner) Delete(id string) {
	r.cache.drop(id)
	os.Remove(r.path(id))
}

// Purge removes finished scans older than the retention (the newest scan of each project is kept).
func (r *Runner) Purge(days int) int {
	if days <= 0 {
		return 0
	}
	ids, err := r.Store.ScansBefore(time.Now().AddDate(0, 0, -days))
	if err != nil {
		return 0
	}
	for _, id := range ids {
		r.Delete(id)
		r.Store.DeleteScan(id)
	}
	return len(ids)
}

type cache struct {
	mu    sync.Mutex
	max   int
	order []string
	items map[string]*graph.Scan
}

func newCache(max int) *cache { return &cache{max: max, items: map[string]*graph.Scan{}} }

func (c *cache) get(id string) *graph.Scan {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.items[id]
	if s != nil {
		c.touch(id)
	}
	return s
}

func (c *cache) put(id string, s *graph.Scan) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[id] = s
	c.touch(id)
	for len(c.order) > c.max {
		delete(c.items, c.order[0])
		c.order = c.order[1:]
	}
}

// drop forgets a scan and its reclassified copies ("id|key").
func (c *cache) drop(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	keep := c.order[:0]
	for _, o := range c.order {
		if o == id || strings.HasPrefix(o, id+"|") {
			delete(c.items, o)
			continue
		}
		keep = append(keep, o)
	}
	c.order = keep
}

func (c *cache) touch(id string) {
	for i, o := range c.order {
		if o == id {
			c.order = append(c.order[:i], c.order[i+1:]...)
			break
		}
	}
	c.order = append(c.order, id)
}
