//go:build ignore

// Pgo writes the CPU profile the command is built with (profile-guided
// optimisation): five seconds of search on each example of the repository.
// From the root of the repository, after a change to the search:
//
//	go run scripts/pgo.go . cmd/igiveyouarendezvous/default.pgo
//
// then compare the speed with and without it (go build -pgo=off).
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/pprof"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: go run scripts/pgo.go <repository> <profile>")
		os.Exit(2)
	}

	root, out := os.Args[1], os.Args[2]
	names, _ := filepath.Glob(filepath.Join(root, "example", "*.yaml"))

	f, err := os.Create(out) //nolint:gosec // the profile named on the command line
	if err != nil {
		panic(err)
	}

	if err := pprof.StartCPUProfile(f); err != nil {
		panic(err)
	}

	defer func() {
		pprof.StopCPUProfile()

		if err := f.Close(); err != nil {
			panic(err)
		}
	}()

	for _, name := range names {
		file, err := config.Load(name)
		if err != nil {
			panic(err)
		}

		from, to := string(file.From), string(file.To)
		if from == "" {
			from = "2026-11-02" // a Monday, for the examples without dates
		}

		p, o, err := file.Problem(from, to)
		if err != nil {
			fmt.Println("skip", name, err)

			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		start := time.Now()
		_, err = planning.Search(ctx, p, o, planning.SearchOptions{Seed: 1, Workers: 1})
		cancel()
		fmt.Println(filepath.Base(name), time.Since(start).Round(time.Millisecond), err)
	}
}
