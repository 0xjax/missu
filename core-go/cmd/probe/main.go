package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/engine"
	"app.missu/core/pkg/netx"
)

type probeTarget struct {
	group       string
	id          string
	displayName string
	run         func(ctx context.Context) (int, error)
}

type probeResult struct {
	target   probeTarget
	category string
	status   string
	items    int
	elapsed  time.Duration
	detail   string
}

func main() {
	sourceFlag := flag.String("source", "all", "target sources: all|missav|comic|novel|video|<id> (comma-separated supported)")
	timeoutFlag := flag.Duration("timeout", 10*time.Second, "per-source probe timeout")
	concurrencyFlag := flag.Int("concurrency", 4, "max concurrent source probes")
	proxyFlag := flag.String("proxy", "", "optional explicit proxy URL override (e.g. http://127.0.0.1:7890)")
	flag.Parse()

	if *timeoutFlag <= 0 {
		fmt.Fprintln(os.Stderr, "error: -timeout must be > 0")
		os.Exit(2)
	}
	if *concurrencyFlag <= 0 {
		*concurrencyFlag = 1
	}

	proxySummary := configureProxyOverride(*proxyFlag)

	tempDir, err := os.MkdirTemp("", "missu-probe-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: create temp dir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tempDir)

	eng, err := engine.New(engine.Options{
		DataDir: tempDir,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: init engine: %v\n", err)
		os.Exit(1)
	}
	defer eng.Close()

	allTargets := buildTargets(eng)
	selected, unknown := selectTargets(allTargets, *sourceFlag)
	if len(unknown) > 0 {
		fmt.Fprintf(os.Stderr, "error: unknown -source selector(s): %s\n", strings.Join(unknown, ", "))
		fmt.Fprintln(os.Stderr, "valid groups: all, missav, video, comic, novel")
		fmt.Fprintf(os.Stderr, "valid ids: %s\n", strings.Join(listTargetIDs(allTargets), ", "))
		os.Exit(2)
	}
	if len(selected) == 0 {
		fmt.Fprintln(os.Stderr, "error: no sources matched")
		os.Exit(2)
	}

	fmt.Printf("Missu Live Source Probe | targets=%d | timeout=%s | concurrency=%d | proxy=%s\n\n",
		len(selected), *timeoutFlag, *concurrencyFlag, proxySummary)

	results := runProbes(selected, *timeoutFlag, *concurrencyFlag)
	printReport(results)
}

func configureProxyOverride(rawProxy string) string {
	p := strings.TrimSpace(rawProxy)
	if p != "" {
		if !strings.Contains(p, "://") {
			p = "http://" + p
		}
		_ = os.Setenv("HTTP_PROXY", p)
		_ = os.Setenv("HTTPS_PROXY", p)
		return p + " (flag)"
	}

	sampleReq, _ := http.NewRequest(http.MethodGet, "https://example.com/", nil)
	detected, err := netx.DefaultProxy(sampleReq)
	if err != nil {
		return fmt.Sprintf("error(%v)", err)
	}
	if detected == nil {
		return "direct"
	}
	if os.Getenv("HTTPS_PROXY") != "" || os.Getenv("https_proxy") != "" ||
		os.Getenv("HTTP_PROXY") != "" || os.Getenv("http_proxy") != "" {
		return detected.String() + " (env)"
	}
	return detected.String() + " (system)"
}

func buildTargets(eng *engine.Engine) []probeTarget {
	targets := make([]probeTarget, 0, 30)

	targets = append(targets, probeTarget{
		group:       "missav",
		id:          string(contract.VideoSourceMissAV),
		displayName: "MissAV",
		run: func(ctx context.Context) (int, error) {
			sections, err := eng.Missav.GetHome(ctx)
			if err != nil {
				return 0, err
			}
			total := 0
			for _, sec := range sections {
				total += len(sec.Videos)
			}
			return total, nil
		},
	})

	for _, api := range eng.Videos.Available() {
		src := api
		meta := src.Meta()
		targets = append(targets, probeTarget{
			group:       "video",
			id:          string(meta.ID),
			displayName: meta.DisplayName,
			run: func(ctx context.Context) (int, error) {
				page, err := src.GetVideos(ctx, 1, nil)
				if err != nil {
					return 0, err
				}
				if page == nil {
					return 0, nil
				}
				return len(page.Items), nil
			},
		})
	}

	for _, api := range eng.Comics.Available() {
		src := api
		meta := src.Meta()
		targets = append(targets, probeTarget{
			group:       "comic",
			id:          string(meta.ID),
			displayName: meta.DisplayName,
			run: func(ctx context.Context) (int, error) {
				page, err := src.GetComics(ctx, contract.ComicFeedPopular, 1, nil)
				if err != nil {
					return 0, err
				}
				if page == nil {
					return 0, nil
				}
				return len(page.Items), nil
			},
		})
	}

	for _, api := range eng.Novels.Available() {
		src := api
		meta := src.Meta()
		targets = append(targets, probeTarget{
			group:       "novel",
			id:          string(meta.ID),
			displayName: meta.DisplayName,
			run: func(ctx context.Context) (int, error) {
				page, err := src.GetNovels(ctx, contract.NovelFeedPopular, 1, nil)
				if err != nil {
					return 0, err
				}
				if page == nil {
					return 0, nil
				}
				return len(page.Items), nil
			},
		})
	}

	return targets
}

func selectTargets(all []probeTarget, rawSelector string) ([]probeTarget, []string) {
	tokens := strings.Split(rawSelector, ",")
	seen := make(map[string]bool, len(all))
	selected := make([]probeTarget, 0, len(all))
	unknown := make([]string, 0)

	add := func(t probeTarget) {
		key := t.group + ":" + t.id
		if !seen[key] {
			seen[key] = true
			selected = append(selected, t)
		}
	}

	for _, raw := range tokens {
		sel := strings.ToLower(strings.TrimSpace(raw))
		if sel == "" {
			continue
		}
		if sel == "all" {
			for _, t := range all {
				add(t)
			}
			continue
		}

		matched := false
		for _, t := range all {
			if sel == t.group ||
				sel == strings.ToLower(t.id) ||
				sel == t.group+":"+strings.ToLower(t.id) ||
				sel == t.group+"/"+strings.ToLower(t.id) {
				add(t)
				matched = true
			}
		}
		if !matched {
			unknown = append(unknown, raw)
		}
	}

	return selected, unknown
}

func listTargetIDs(all []probeTarget) []string {
	ids := make([]string, 0, len(all))
	for _, t := range all {
		ids = append(ids, t.group+":"+t.id)
	}
	return ids
}

func runProbes(targets []probeTarget, timeout time.Duration, concurrency int) []probeResult {
	results := make([]probeResult, len(targets))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for i, target := range targets {
		wg.Add(1)
		go func(idx int, t probeTarget) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()

			start := time.Now()
			count, err := t.run(ctx)
			elapsed := time.Since(start)

			results[idx] = classifyResult(t, ctx, count, elapsed, err)
		}(i, target)
	}
	wg.Wait()
	return results
}

func classifyResult(t probeTarget, ctx context.Context, count int, elapsed time.Duration, err error) probeResult {
	res := probeResult{
		target:  t,
		items:   count,
		elapsed: elapsed,
	}

	if err == nil {
		if count > 0 {
			res.category = "OK"
			res.status = fmt.Sprintf("OK (%d items, %dms)", count, elapsed.Milliseconds())
			return res
		}
		res.category = "PARSE_EMPTY"
		res.status = "PARSE_EMPTY"
		res.detail = fmt.Sprintf("0 items in %dms", elapsed.Milliseconds())
		return res
	}

	if contract.HasCode(err, contract.ErrChallengeRequired) || contract.HasCode(err, contract.ErrChallengeCancelled) {
		res.category = "CHALLENGE"
		res.status = "CHALLENGE"
		res.detail = compactDetail(err.Error())
		return res
	}

	if isTimeoutError(ctx, err) {
		res.category = "TIMEOUT"
		res.status = "TIMEOUT"
		res.detail = fmt.Sprintf("%dms: %s", elapsed.Milliseconds(), compactDetail(err.Error()))
		return res
	}

	var apiErr *contract.APIError
	if errors.As(err, &apiErr) {
		if apiErr.Code == contract.ErrParseEmpty {
			res.category = "PARSE_EMPTY"
			res.status = "PARSE_EMPTY"
			res.detail = compactDetail(apiErr.Detail)
			return res
		}
		if apiErr.HTTPStatus > 0 {
			code := fmt.Sprintf("HTTP_%d", apiErr.HTTPStatus)
			res.category = code
			res.status = code
			res.detail = compactDetail(apiErr.Detail)
			return res
		}
	}

	res.category = "NET_ERR"
	res.status = "NET_ERR"
	res.detail = compactDetail(err.Error())
	return res
}

func isTimeoutError(ctx context.Context, err error) bool {
	if ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	return false
}

func compactDetail(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	const maxLen = 88
	if len(s) > maxLen {
		return s[:maxLen-3] + "..."
	}
	return s
}

func printReport(results []probeResult) {
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "GROUP\tID\tNAME\tSTATUS\tELAPSED\tDETAIL")
	fmt.Fprintln(tw, "-----\t--\t----\t------\t-------\t------")

	counts := make(map[string]int)
	for _, r := range results {
		counts[r.category]++
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%dms\t%s\n",
			r.target.group,
			r.target.id,
			r.target.displayName,
			r.status,
			r.elapsed.Milliseconds(),
			r.detail,
		)
	}
	_ = tw.Flush()

	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[k]))
	}
	fmt.Printf("\nSummary (%d total): %s\n", len(results), strings.Join(parts, "  "))
}
