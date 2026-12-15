//go:build !(js && wasm)

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	tuneMemory()

	// The first Ctrl+C (or SIGTERM) stops the computation, which still
	// prints its best schedule; a second one kills the program.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ctx.Done()
		stop()
	}()

	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)

	code, said := exitCode(err)
	if said != "" {
		fmt.Fprintln(os.Stderr, "error:", said)
	}

	os.Exit(code)
}
