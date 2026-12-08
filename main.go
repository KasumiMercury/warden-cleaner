package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/KasumiMercury/warden-cleaner/internal/dedup"
	"github.com/KasumiMercury/warden-cleaner/internal/tui"
	"github.com/KasumiMercury/warden-cleaner/internal/vault"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	serveURL := flag.String("url", "", "URL of an already running `bw serve` (default: start one on a random localhost port)")
	threshold := flag.Duration("threshold", 5*time.Second, "treat an item as edited after import when revisionDate - creationDate exceeds this")
	flag.Parse()

	ctx := context.Background()
	var src *vault.BWServe
	if *serveURL != "" {
		src = &vault.BWServe{BaseURL: *serveURL, HTTP: http.DefaultClient}
		if err := src.CheckUnlocked(ctx); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(os.Stderr, "starting bw serve...")
		s, err := vault.StartBWServe(ctx)
		if err != nil {
			return err
		}
		defer s.Close()
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGTERM, syscall.SIGHUP)
		go func() {
			<-sig
			s.Close()
			os.Exit(1)
		}()
		src = s
	}

	fmt.Fprintln(os.Stderr, "syncing and listing items...")
	items, err := src.List(ctx)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(tui.New(src, dedup.Find(items, *threshold))).Run()
	return err
}
