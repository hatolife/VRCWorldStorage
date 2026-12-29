package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/thumbnails"
)

func main() { os.Exit(run()) }

func run() (code int) {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	c, args, err := app.Parse(os.Args[1:], exe)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	flags := flag.NewFlagSet("fetch-thumbnails", flag.ContinueOnError)
	apply := flags.Bool("apply", false, "explicitly enable unauthenticated public image requests")
	limit := flags.Int("limit", 20, "maximum requests in this run (1-400)")
	var ids []string
	flags.Func("world-id", "restrict preview, requests and icon repair to one classified world", func(id string) error {
		if ids != nil || !favorites.ValidID(id) {
			return fmt.Errorf("expected one VRChat world ID")
		}
		ids = []string{id}
		return nil
	})
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *limit < 1 || *limit > 400 {
		return 2
	}
	l, err := c.Logger("vrcws-fetch-thumbnails", os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "WARN:", err)
	}
	if l == nil {
		return 1
	}
	start := time.Now()
	defer func() {
		l.Log(diagnostic.Info, "exit=%d elapsed=%s", code, time.Since(start))
		if err := l.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r, err := thumbnails.Run(ctx, c.Root, thumbnails.Options{Apply: *apply, Limit: *limit, IDs: ids, Log: l.Log})
	if err != nil {
		r.Stopped = err.Error()
		l.Log(diagnostic.Error, "%v", err)
	}
	if e := json.NewEncoder(os.Stdout).Encode(r); e != nil {
		return 1
	}
	if err != nil {
		return 1
	}
	return 0
}
