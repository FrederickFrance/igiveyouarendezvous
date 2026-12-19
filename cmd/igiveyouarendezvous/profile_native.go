//go:build !(js && wasm)

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
)

// profileFlags adds the flags of the profiles: where the time and the
// memory of a run go, for `go tool pprof`. Not built for the demo, which has
// no disk to write them to.
func profileFlags(fs *flag.FlagSet, o *options) {
	fs.StringVar(&o.cpuProfile, "cpuprofile", "", "write a CPU profile of the run to this file, for go tool pprof")
	fs.StringVar(&o.memProfile, "memprofile", "", "write a profile of the memory allocated during the run to this file, for go tool pprof")
}

// startProfiles starts the profiles o asks for, and returns what writes
// them at the end of the run. The CPU profile covers the whole run, from
// the reading of the problem to the writing of the schedule; the memory
// profile counts what was allocated, after a collection, as go test
// -memprofile does. Both files are created here, before the run: a path
// that cannot be written stops it at once, rather than after the search.
func startProfiles(o *options) (func() error, error) {
	var cpu, mem *os.File

	if o.memProfile != "" {
		f, err := os.Create(o.memProfile) //nolint:gosec // the file named on the command line
		if err != nil {
			return nil, fmt.Errorf("-memprofile: %w", err)
		}

		mem = f
	}

	if o.cpuProfile != "" {
		f, err := os.Create(o.cpuProfile) //nolint:gosec // the file named on the command line
		if err != nil {
			return nil, errors.Join(fmt.Errorf("-cpuprofile: %w", err), closeFile(mem))
		}

		if err := pprof.StartCPUProfile(f); err != nil {
			return nil, errors.Join(fmt.Errorf("-cpuprofile: %w", err), f.Close(), closeFile(mem))
		}

		cpu = f
	}

	return func() error {
		var errs []error

		if cpu != nil {
			pprof.StopCPUProfile()

			if err := cpu.Close(); err != nil {
				errs = append(errs, fmt.Errorf("-cpuprofile: %w", err))
			}
		}

		if mem != nil {
			runtime.GC() // what is still in use, up to date

			if err := errors.Join(pprof.Lookup("allocs").WriteTo(mem, 0), mem.Close()); err != nil {
				errs = append(errs, fmt.Errorf("-memprofile: %w", err))
			}
		}

		return errors.Join(errs...)
	}, nil
}

// closeFile closes f, when there is one.
func closeFile(f *os.File) error {
	if f == nil {
		return nil
	}

	return f.Close()
}
