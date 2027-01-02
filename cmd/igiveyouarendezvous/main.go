// Command igiveyouarendezvous plans interviews over a period, from a problem
// file in YAML or JSON, which describes the recruiters, the candidates with
// the recruiters they must meet, the availabilities and the settings (see
// package config and the schema directory).
//
//	igiveyouarendezvous [flags] problem.yaml
//
// One run plans one period, from -from to -to (or the from and to of the
// file; -date for a single day; one day without date when availabilities are
// not given by date). With -rest, the problem file of what is left is
// written: the same, without the candidates served:
//
//	igiveyouarendezvous -from 2026-11-02 -to 2026-11-06 -rest week2.yaml week1.yaml
//	igiveyouarendezvous -from 2026-11-09 -to 2026-11-13 -rest week3.yaml week2.yaml
//
// The command uses a local search in pure Go, which improves the schedule
// until -timeout (or -patience without improvement). Ctrl+C stops it early
// and prints the best schedule found so far. With -out, the schedule is also
// written to a plan file (YAML, or JSON for a .json name), and -start resumes
// the search from such a file:
//
//	igiveyouarendezvous -timeout 10m -out plan.yaml day1.yaml
//	igiveyouarendezvous -timeout 10m -start plan.yaml -out plan.yaml day1.yaml
//
// In that file, each candidate is "fixed" or not: the appointments of a
// fixed candidate, already convened, are kept exactly as they are; -fix-all
// fixes everybody, the usual case once the convocations are sent. The fixed
// plans are added one by one, in the order of the file: one that no longer
// holds (a new meeting, an absence, an overlap...) is an alert, and that
// candidate is planned again from scratch. The command exits with code 2
// when there are alerts, 130 when Ctrl+C stopped the search (the best
// schedule is written all the same), 1 on an error.
//
// To plan again in the middle of the period, on the same period, -not-before
// keeps the fixed appointments of the days before and plans nothing new
// then:
//
//	igiveyouarendezvous -start plan.yaml -not-before 2026-11-04 -out plan.yaml week1.yaml
//
// On the day itself, -late sets the day of the plan again after a delay, in
// the same order, and tells who has a new time:
//
//	igiveyouarendezvous -start plan.yaml -late 20m -out plan.yaml week1.yaml
//
// And when a recruiter does not come, -away gives their appointments to those
// who may stand in for them, at the times told:
//
//	igiveyouarendezvous -start plan.yaml -away Ada -out plan.yaml week1.yaml
//
// And when a candidate is not received, -why tells what would be enough:
//
//	igiveyouarendezvous -start plan.yaml -why Zoe week1.yaml
//
// With -import, nothing is planned: the people of a table, from a
// spreadsheet, a form or a poll of dates, are put in the problem file.
//
//	igiveyouarendezvous -import answers.csv -into problem.yaml settings.yaml
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const (
	// maxListed bounds the names listed in a note.
	maxListed = 10
	// maxDropped bounds the dropped interviews listed when resuming.
	maxDropped = 20
)

// errAlerts tells that the schedule is written but that fixed appointments
// no longer hold: the command exits with code 2.
var errAlerts = errors.New("fixed appointments to look into")

// exitCode returns the exit code of the command after run returned err, and
// what is left to say of it: 0 when all is well; 2 for alerts or doubts,
// reported with the schedule or the check; 130 when interrupted, said
// above unless no schedule was found; 1 on any other error, said here, and
// on -h, whose help is printed already.
func exitCode(err error) (int, string) {
	switch {
	case err == nil:
		return 0, ""
	case errors.Is(err, errAlerts), errors.Is(err, errDoubts):
		return 2, ""
	case errors.Is(err, errInterrupted) && err == errInterrupted: //nolint:errorlint // the bare one is said with the schedule
		return 130, ""
	case errors.Is(err, errInterrupted):
		return 130, err.Error()
	case errors.Is(err, flag.ErrHelp):
		return 1, ""
	}

	return 1, err.Error()
}

// errInterrupted tells that the search was stopped (Ctrl+C, SIGTERM) before
// its timeout or its patience: the best schedule found so far is printed and
// written, and the command exits with code 130, as a program a Ctrl+C
// stops does.
var errInterrupted = errors.New("interrupted")

// files reaches the files the command reads (-start) and writes (-out,
// -rest): the disk, or the memory of the browser for the online demo
// (demo.go).
type files struct {
	read  func(path string) ([]byte, error)
	write func(path string, write func(io.Writer) error) error
	// best, when set (online demo), receives every better schedule found:
	// as printed, and as a plan file in JSON.
	best func(text, plan, table, page string)
	// folder makes the directory of -ics and lists the calendars it holds;
	// nil in the demo, where a name with its directory is a name.
	folder func(path string) ([]string, error)
}

// disk is the file system of the computer.
var disk = files{read: os.ReadFile, write: writeDiskFile, folder: makeFolder}

// options holds the command-line flags.
type options struct {
	from, to, date, notBefore    string
	objectives                   string
	restPath, outPath, startPath string
	csvPath                      string
	csvSeparator                 rune
	page                         pageOptions // the page of the schedule (see -page)
	callBack                     callBack    // how many may be called back (see -call-back)
	imported                     importOptions
	late                         lateOptions // the delay of the day (see -late)
	away                         awayOptions // who does not come (see -away)
	why                          []string    // the candidates whose absence is to be explained
	different                    int         // how many schedules to choose from (see -different)
	ics                          icsOptions  // the calendars of the schedule (see -ics)
	timeout, patience            time.Duration
	seed                         uint64
	retime                       float64
	exact                        float64
	kempe                        float64
	cutFrom                      int
	workers, iterations          int
	progress, progressJSON       bool
	moves                        bool // print what each kind of move did (see -moves)
	// profileName and profileFile choose the profile of the search (see
	// -move-profile), which prof is once read; set holds the flags given.
	profileName, profileFile     string
	prof                         *planning.Profile
	set                          map[string]bool
	list, fixAll, check, version bool
	// scores shows what the candidates think of what they get: on the
	// screen, in the table of -csv, or both (see -show-scores).
	scoresShown, scoresInCSV bool
	problem                  string // the problem file, or "" for stdin
	stdinGiven               bool   // the problem file is "-", or the text of the demo
	files                    files
	// cpuProfile and memProfile are the files of the profiles of the run,
	// for go tool pprof; none in the demo (see profileFlags).
	cpuProfile, memProfile string
}

func parseFlags(args []string, stderr io.Writer) (*options, error) {
	var o options

	fs := flag.NewFlagSet("igiveyouarendezvous", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.from, "from", "", "first day of the period to plan, such as 2026-11-02 (overrides the problem file)")
	fs.StringVar(&o.to, "to", "", "last day of the period, such as 2026-11-06 (overrides the problem file; default: the first day)")
	fs.StringVar(&o.date, "date", "", "one day to plan: -from and -to at once")
	fs.StringVar(&o.notBefore, "not-before", "", "to plan again in the middle of the period: no new interview before this date; the fixed ones of -start stay (overrides the problem file)")
	fs.StringVar(&o.objectives, "objectives", "", "comma-separated objectives, by priority (overrides the problem file)")
	fs.DurationVar(&o.timeout, "timeout", time.Minute, "maximum computing time")
	fs.DurationVar(&o.patience, "patience", 30*time.Second, "search: stop after this long without improvement (0: run until the timeout)")
	fs.Uint64Var(&o.seed, "seed", 1, "search: random seed, to reproduce a result")
	fs.IntVar(&o.iterations, "iterations", 0, "search: maximum moves per worker (0: no limit)")
	fs.Float64Var(&o.retime, "retime", -1, "search, for measurements: share of the moves that re-time a whole day, from 0 to 1, or negative for the search's own choice (default: the profile's, the search's own choice in the default profile)")
	fs.Float64Var(&o.exact, "exact", 0, "search, experimental: share of the moves that re-time one recruiter's day to the fewest breaks, from 0 to 1")
	fs.Float64Var(&o.kempe, "kempe", planning.DefaultKempe, "search, for measurements: share of the moves that exchange two times of the schedule along a chain of interviews, from 0 (never) to 1; not given, 0.8 for the meetings of two recruiters at once of a business forum, once the objectives on who is met that come first are proven")
	fs.IntVar(&o.cutFrom, "cut-from", planning.DefaultCutFrom, "search, for measurements: interviews a candidate needs for the moves that cut a piece of their plan and rebuild it (0: never)")
	fs.IntVar(&o.workers, "workers", runtime.NumCPU(), "search: number of searches run in parallel")
	fs.BoolVar(&o.moves, "moves", false, "search, for measurements: once it is over, print what each kind of move did")
	fs.StringVar(&o.profileName, "move-profile", "default", "search, for measurements: the profile of the moves built in, such as default (see the README)")
	fs.StringVar(&o.profileFile, "move-profile-file", "", "search, for measurements: a profile of the moves in a file, YAML or JSON (see the README)")
	fs.BoolVar(&o.progress, "progress", false, "search: print every improvement")
	fs.BoolVar(&o.progressJSON, "progress-json", false, "search: print every improvement as one JSON object per line, for a program to read")
	fs.StringVar(&o.restPath, "rest", "", "write the problem file of what is left, without the candidates served, to this file (.yaml or .json)")
	fs.StringVar(&o.outPath, "out", "", "write the schedule to this plan file (.yaml or .json), to resume from with -start")
	fs.StringVar(&o.startPath, "start", "", "resume from the schedule of this plan file (written by -out)")
	back := fs.String("call-back", "", "with -start: how many candidates may be called back, their appointments changed, at most (2), or what each call brings, from nobody (0-3; with -out plan.yaml, a plan for each: plan-0.yaml, plan-1.yaml…)")
	fs.IntVar(&o.different, "different", 0, "how many schedules to choose from, 2 to 6: each serves as well as the best, and receives about half of the candidates at other times than those before (with -out plan.yaml, a plan for each: plan-1.yaml, plan-2.yaml…)")
	fs.StringVar(&o.late.text, "late", "", "with -start, on the day itself: the interviews under way end this much late (20m), or the next ones start late; the rest of the day waits as little as it can, in the same order, and the new times are told; nothing else is planned")
	fs.StringVar(&o.late.who, "late-for", "", "with -late: the one who is late, a recruiter or a candidate (default: everybody)")
	fs.StringVar(&o.late.now, "now", "", `with -late: the time it is, "10:20" or "2026-11-03 10:20" (default: the clock of the computer)`)
	fs.Func("away", "with -start: this recruiter does not come; those who may stand in for them (stand-ins, in the problem file) hold their appointments at the times told, and nothing else is planned (give it once for each who is away)", func(name string) error {
		o.away.who = append(o.away.who, name)

		return nil
	})
	fs.Func("why", "with -start: tell why this candidate is not received, and what would be enough to receive them, the least change first; nothing else is planned (give it once for each)", func(name string) error {
		o.why = append(o.why, name)

		return nil
	})
	fs.StringVar(&o.away.on, "away-on", "", `with -away: when they are away, "2026-11-03" or "2026-11-03 10:20-18:00" (default: the whole period)`)
	fs.BoolVar(&o.away.what, "if-away", false, "with -start: for each recruiter, how many of their appointments would be held all the same if they did not come, and by whom")
	fs.StringVar(&o.csvPath, "csv", "", "write the schedule as a table to this file, one row per interview, for a spreadsheet")

	fs.StringVar(&o.page.path, "page", "", "write the schedule day by day to this file, a page to read on a phone, print or save as a PDF (.html)")
	fs.StringVar(&o.page.who, "page-for", "", "with -page: the page of one person alone, a recruiter or a candidate, to send them (default: everybody, each person's page one choice away)")
	fs.StringVar(&o.page.title, "page-title", "", `with -page: its title (default: "Schedule")`)
	fs.StringVar(&o.page.lang, "page-lang", "en", `with -page: the language of its words, "en" or "fr"`)
	fs.StringVar(&o.ics.path, "ics", "", "write the appointments as calendars: in this directory, one file for each recruiter and each candidate, to send them; or, for a name in .ics, everybody's in one file")
	fs.StringVar(&o.imported.table, "import", "", "read the people of this table, a CSV file from a spreadsheet, a form or a poll of dates, and put them in the problem file, which may hold the settings alone or not be given; nothing is planned (needs -into)")
	fs.StringVar(&o.imported.into, "into", "", "with -import: the problem file to write (.yaml or .json); never one that is there already")
	fs.StringVar(&o.imported.dates, "import-dates", "", `with -import: how its dates read, "dmy" (02/11 is in November) or "mdy" (in February), when the table does not tell`)
	separator := fs.String("csv-separator", ",", `with -csv: the separator of the columns, "," or ";" (Excel in French, among others) or "tab"`)
	shown := fs.String("show-scores", "", `show the scores the candidates give what they get (choose): "screen", "csv" (with -csv) or "both"; none by default, they are the candidates' own`)
	fs.BoolVar(&o.fixAll, "fix-all", false, "with -start: keep every appointment of the file as it is (once they are announced)")
	fs.BoolVar(&o.check, "check", false, "read the problem file and say what looks wrong in it, without planning anything")
	fs.BoolVar(&o.list, "list-objectives", false, "list the objectives")
	fs.BoolVar(&o.version, "version", false, "print the version of the program and exit")
	profileFlags(fs, &o)

	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: igiveyouarendezvous [flags] problem.yaml (or problem.json; standard input without a file)")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	o.set = map[string]bool{}
	fs.Visit(func(f *flag.Flag) { o.set[f.Name] = true })
	o.page.alone = o.set["page-for"]
	o.late.given, o.late.named = o.set["late"], o.set["late-for"]
	o.away.onGiven = o.set["away-on"]

	if o.workers < 1 {
		return nil, errors.New("-workers must be at least 1")
	}
	if o.iterations < 0 {
		return nil, errors.New("-iterations must be non-negative")
	}

	var err error
	if o.csvSeparator, err = config.ParseSeparator(*separator); err != nil {
		return nil, fmt.Errorf("-csv-separator: %w", err)
	}

	if o.callBack, err = parseCallBack(*back); err != nil {
		return nil, err
	}

	if err := o.checkCallBack(); err != nil {
		return nil, err
	}

	if err := o.checkLate(); err != nil {
		return nil, err
	}

	if err := o.checkAway(); err != nil {
		return nil, err
	}

	if err := o.checkWhy(); err != nil {
		return nil, err
	}

	if err := o.checkDifferent(); err != nil {
		return nil, err
	}

	if err := o.page.check(); err != nil {
		return nil, err
	}

	if err := o.imported.check(); err != nil {
		return nil, err
	}

	switch *shown {
	case "":
	case "screen":
		o.scoresShown = true
	case "csv":
		o.scoresInCSV = true
	case "both":
		o.scoresShown, o.scoresInCSV = true, true
	default:
		return nil, fmt.Errorf(`-show-scores: %q is "screen", "csv" or "both"`, *shown)
	}

	if o.scoresInCSV && o.csvPath == "" {
		return nil, errors.New("-show-scores: the scores go in the table of -csv, which is not asked for")
	}

	switch fs.NArg() {
	case 0:
	case 1:
		if o.problem = fs.Arg(0); o.problem == "-" {
			o.problem, o.stdinGiven = "", true
		}
	default:
		return nil, fmt.Errorf("one problem file is expected, not %d (the flags go before it)", fs.NArg())
	}

	if err := o.checkOutputs(); err != nil {
		return nil, err
	}

	return &o, nil
}

// checkOutputs refuses a file written over the problem file or the plan to
// start from, or written twice: the problem would be lost, or one output
// would be the other. The plan of -start may be written again with -out: it
// is how a search goes on. Two names are one file when they are one path,
// or, the file being there, one file on the disk: another case of the
// letters, a link.
func (o *options) checkOutputs() error {
	same := func(a, b string) bool {
		if a == "" || b == "" {
			return false
		}

		x, errA := filepath.Abs(a)
		y, errB := filepath.Abs(b)

		if errA == nil && errB == nil && x == y {
			return true
		}

		fa, errA := os.Stat(a)
		fb, errB := os.Stat(b)

		return errA == nil && errB == nil && os.SameFile(fa, fb)
	}

	outputs := []struct{ flag, path string }{
		{"-out", o.outPath}, {"-csv", o.csvPath}, {"-rest", o.restPath}, {"-page", o.page.path},
		{"-ics", o.ics.path}, {"-into", o.imported.into},
		{"-cpuprofile", o.cpuProfile}, {"-memprofile", o.memProfile},
	}

	for i, out := range outputs {
		if same(out.path, o.problem) {
			return fmt.Errorf("%s %s would write over the problem file", out.flag, out.path)
		}

		if out.flag != "-out" && same(out.path, o.startPath) {
			return fmt.Errorf("%s %s would write over the plan to start from", out.flag, out.path)
		}

		for _, other := range outputs[:i] {
			if same(out.path, other.path) {
				return fmt.Errorf("%s and %s write the same file, %s", other.flag, out.flag, out.path)
			}
		}
	}

	return nil
}

// run is the command; canceling ctx stops the computation early.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	return runOn(ctx, disk, args, stdin, stdout, stderr)
}

// withProfiles returns err, the error of a run, after failed, that of the
// writing of its profiles: failed when the run went well, and err itself
// otherwise, whose exit code stays (exitCode tells some errors by their
// value, and says nothing of alerts, doubts or an interruption), failed
// being said on stderr.
func withProfiles(err, failed error, stderr io.Writer) error {
	switch {
	case failed == nil:
		return err
	case err == nil:
		return failed
	}

	fmt.Fprintln(stderr, "error:", failed)

	return err
}

// runOn runs the command with the files of fsys, and writes the profiles
// of the run it asks for (see profileFlags) at the end, whatever the end.
func runOn(ctx context.Context, fsys files, args []string, stdin io.Reader, stdout, stderr io.Writer) (err error) {
	o, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}

	o.files = fsys

	// The profile of the search first, so that a wrong one is told before
	// anything is read, with -check too.
	prof, err := moveProfile(o)
	if err != nil {
		return err
	}

	o.prof = &prof

	stop, err := startProfiles(o)
	if err != nil {
		return err
	}

	defer func() { err = withProfiles(err, stop(), stderr) }()

	if o.version || o.list {
		o.printAbout(stdout)

		return nil
	}

	if o.imported.table != "" {
		return o.importTable(stdin, stdout)
	}

	f, p, opts, pe, err := loadProblem(o, stdin, stderr)
	if err != nil {
		return err
	}

	if err := o.checkFor(p, pe); err != nil {
		return err
	}

	if o.check {
		return checkProblem(stdout, f, p, opts, pe)
	}

	if run := o.aboutStart(); run != nil { // nothing is planned
		return run(ctx, stdout, stderr, p, opts, pe)
	}

	start, plan, rejected, err := loadStart(o, p, opts, pe, stderr)
	if err != nil {
		return err
	}

	// The schedule of -start is also the one changes and changed-agendas
	// compare with, as it was written, before the cleaning took out what no
	// longer fits.
	if plan != nil {
		opts.Previous = plan.Schedule
	}

	replanningNotes(stderr, opts.Objectives, plan != nil)

	limited, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	so := searchOptions(o, start, stderr)
	if o.files.best != nil {
		so.Progress = bestReporter(o, p, pe, so.Progress)
	}

	if o.callBack.list || o.different > 0 {
		if err := o.runList(limited, stdout, p, opts, so, pe, plan); err != nil {
			return err
		}

		if ctx.Err() != nil {
			return errInterrupted
		}

		return withAlerts(stdout, p, start, pe, rejected)
	}

	s, err := o.plan(limited, p, opts, so, plan)
	interrupted := ctx.Err() != nil

	switch {
	case interrupted && err != nil:
		return fmt.Errorf("%w before any schedule was found", errInterrupted)
	case err != nil:
		// The appointments left out before the search may be why it has no
		// answer: they are told with the schedule, and there is none.
		if len(rejected) > 0 {
			fmt.Fprintln(stderr, "fixed appointments that no longer hold, left out before the search:")

			for _, a := range rejected {
				fmt.Fprintf(stderr, "  %s: %s\n", a.Name, a.Reason)
			}
		}

		return err
	case interrupted:
		fmt.Fprintln(stderr, "interrupted: here is the best schedule found so far")
	}

	if len(rejected) > 0 {
		printAlerts(stdout, p, s, pe, rejected)
	}

	printSchedule(stdout, p, s, pe, o.scoresShown)

	printUncovered(stdout, p, opts, s, pe)

	if o.callBack.given {
		back := p.Called(plan.Written.Schedule, s)
		fmt.Fprintf(stdout, "\n%s called back\n", count(len(back), "candidate"))
		printCalled(stdout, p, plan.Written, s, back, pe)
	}

	if err := o.writeFiles(f, p, s, pe, stderr); err != nil {
		return err
	}

	if len(rejected) > 0 {
		fmt.Fprintf(stderr, "warning: %d fixed plans no longer hold, listed at the top of the schedule\n", len(rejected))
	}

	// A schedule cut short is written all the same, and said to be one: a
	// script that goes on to send it should not take it for the search's
	// last word. It comes before the alerts, which are of that schedule.
	switch {
	case interrupted:
		return errInterrupted
	case len(rejected) > 0:
		return errAlerts
	}

	return nil
}

// checkFor refuses the outputs the problem cannot give, before the search
// rather than at its end: the page of a name nobody has, calendars without
// dates. The demo asks for a calendar whatever the file: none, then.
func (o *options) checkFor(p *planning.Problem, pe period) error {
	err := o.ics.dated(pe)
	if err != nil && o.files.folder != nil {
		return err
	}

	if err != nil {
		o.ics.path = ""
	}

	return o.page.known(p)
}

// printAbout prints what the command says of itself: its version, or the
// list of the objectives.
func (o *options) printAbout(w io.Writer) {
	if o.version {
		fmt.Fprintln(w, release())

		return
	}

	for _, obj := range planning.AllObjectives() {
		fmt.Fprintf(w, "%-20s %s\n", obj, obj.Description())
	}
}

// runList prints several schedules to choose from: what each call back
// brings, or different ones.
func (o *options) runList(ctx context.Context, w io.Writer, p *planning.Problem, opts planning.Options, so planning.SearchOptions, pe period, start *config.Plan) error {
	if o.different > 0 {
		return o.runDifferent(ctx, w, p, opts, so, pe)
	}

	return o.runCallBacks(ctx, w, p, opts, so, pe, start.Written)
}

// plan searches for the schedule, within the calls of -call-back when it is
// given.
func (o *options) plan(ctx context.Context, p *planning.Problem, opts planning.Options, so planning.SearchOptions, start *config.Plan) (*planning.Schedule, error) {
	if !o.callBack.given {
		return planning.Search(ctx, p, opts, so)
	}

	opts.Previous = start.Written.Schedule // what people were told, those who are gone included

	back, err := planning.CallBackAtMost(ctx, p, opts, so, o.callBack.most)

	return back.Schedule, err
}

// withAlerts prints the fixed appointments that no longer hold, and returns
// the error that tells there are some; nil without any.
func withAlerts(w io.Writer, p *planning.Problem, s *planning.Schedule, pe period, gone []rejected) error {
	if len(gone) == 0 {
		return nil
	}

	fmt.Fprintln(w)
	printAlerts(w, p, s, pe, gone)

	return errAlerts
}

// loadProblem reads the problem file, for the period of the flags or of the
// file; it sets o.from and o.to to the period planned.
func loadProblem(o *options, stdin io.Reader, stderr io.Writer) (*config.File, *planning.Problem, planning.Options, period, error) {
	var (
		f   *config.File
		err error
	)

	if o.problem == "" {
		var data []byte
		if data, err = io.ReadAll(stdin); err == nil {
			f, err = config.Parse(data)
		}
	} else {
		f, err = config.Load(o.problem)
	}

	if err != nil {
		return nil, nil, planning.Options{}, period{}, err
	}

	switch {
	case o.date != "" && (o.from != "" || o.to != ""):
		return nil, nil, planning.Options{}, period{}, errors.New("-date is one day: give it, or -from and -to, not both")
	case o.date != "":
		o.from, o.to = o.date, o.date
	default: // each one replaces the one of the file
		o.from, o.to = cmp.Or(o.from, string(f.From)), cmp.Or(o.to, string(f.To))
	}

	dates, err := config.Period(o.from, o.to)
	if err != nil {
		return nil, nil, planning.Options{}, period{}, err
	}

	given := f.Dates()
	if len(dates) == 0 && len(given) > 0 {
		return nil, nil, planning.Options{}, period{}, fmt.Errorf(
			"availabilities are given by date (%s): choose the period with -from and -to, or the day with -date", abbreviate(given))
	}

	if len(dates) > 0 {
		o.from, o.to = dates[0], dates[len(dates)-1]
	}

	if len(given) > 0 && !slices.ContainsFunc(dates, func(d string) bool { return slices.Contains(given, d) }) {
		absent := "the people with availabilities by date are absent"

		switch people, meetings := f.GivenByDate(); {
		case people && meetings:
			absent += ", and the meetings with times by date are not held"
		case meetings:
			absent = "the meetings with times by date are not held"
		}

		fmt.Fprintf(stderr, "note: no availability is given in %s: %s\n", strings.Join(slices.Compact([]string{o.from, o.to}), " to "), absent)
	}

	if o.notBefore != "" {
		d, err := config.ParseDate(o.notBefore)
		if err != nil {
			return nil, nil, planning.Options{}, period{}, fmt.Errorf("-not-before: %w", err)
		}

		f.NotBefore = config.Date(d)
	}

	p, opts, err := f.Problem(o.from, o.to)
	if err != nil {
		return nil, nil, planning.Options{}, period{}, err
	}

	if len(dates) > 0 && len(opts.Closed) == len(dates) {
		fmt.Fprintf(stderr, "note: no working day in %s (weekdays, closed): nothing can be planned\n",
			strings.Join(slices.Compact([]string{o.from, o.to}), " to "))
	}

	if without := f.WithoutAvailability(); len(without) > 0 {
		day := planning.Interval{Start: planning.DefaultDayStart, End: planning.DefaultDayEnd}.String() + ", by default"
		if f.Day != nil {
			day = f.Day.String()
		}

		fmt.Fprintf(stderr, "note: no availability for %s: available whenever the day allows (%s)\n", abbreviate(without), day)
	}

	if unnamed := f.PlacesWithoutJourney(); len(unnamed) > 0 {
		fmt.Fprintf(stderr, "note: no journey names %s: the default, %s, applies (a typo?)\n", abbreviate(unnamed), *f.Travel.Default)
	}

	if o.objectives != "" {
		if opts.Objectives, err = planning.ParseObjectives(o.objectives); err != nil {
			return nil, nil, planning.Options{}, period{}, err
		}
	}

	morningEnd, _ := opts.HalfDays()

	return f, p, opts, period{dates: dates, open: max(1, len(dates)) - len(opts.Closed), notBefore: opts.NotBefore, morningEnd: morningEnd}, nil
}

// rejected is a fixed plan that no longer holds: the candidate is planned
// again, from scratch, when they are still in the problem (Candidate >= 0).
type rejected struct {
	Candidate int
	Name      string
	Reason    string
}

// replanningNotes tells, on w, what the objectives that compare with the
// -start schedule do when there is none, withStart false, and when
// changed-agendas, which counts the interviews added, comes before an
// objective that adds some.
func replanningNotes(w io.Writer, objectives []planning.Objective, withStart bool) {
	if !withStart && slices.Contains(objectives, planning.MinChanges) {
		fmt.Fprintln(w, "note: changes keeps the interviews of the -start schedule where they were, and none is given: it counts nothing")
	}

	k := slices.Index(objectives, planning.MinChangedAgendas)
	if k < 0 {
		return
	}

	if !withStart {
		fmt.Fprintln(w, "note: changed-agendas counts the people whose agenda differs from the -start schedule, and none is given: it counts nothing")

		return
	}

	if i := slices.IndexFunc(objectives[k+1:], planning.Objective.Maximised); i >= 0 {
		fmt.Fprintf(w, "note: changed-agendas counts the interviews added too: before %s, it holds as few as it can; list it after\n", objectives[k+1+i])
	}
}

// readPlan reads the plan file of -start, which is of the period planned.
func (o *options) readPlan(p *planning.Problem) (*config.Plan, error) {
	data, err := o.files.read(o.startPath)
	if err != nil {
		return nil, err
	}

	plan, err := config.ReadPlan(data, p, o.fixAll)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", o.startPath, err)
	}

	if plan.From != o.from || plan.To != o.to {
		return nil, fmt.Errorf("%s is the schedule of %s, not of %s", o.startPath, periodName(plan.From, plan.To), periodName(o.from, o.to))
	}

	return plan, nil
}

// loadStart reads the plan file of -start and cleans it against the problem;
// it returns it cleaned, as it was read, and the fixed plans that no longer
// hold.
func loadStart(o *options, p *planning.Problem, opts planning.Options, pe period, stderr io.Writer) (*planning.Schedule, *config.Plan, []rejected, error) {
	if o.startPath == "" {
		if o.fixAll {
			return nil, nil, nil, errors.New("-fix-all fixes the appointments of the -start file: give one")
		}

		return nil, nil, nil, nil
	}

	plan, err := o.readPlan(p)
	if err != nil {
		return nil, nil, nil, err
	}

	cleaned, err := planning.Clean(p, opts, plan.Schedule)
	if err != nil {
		return nil, nil, nil, err
	}

	var alerts []rejected

	for _, r := range plan.Rejected {
		alerts = append(alerts, rejected{Candidate: r.Candidate, Name: r.Name, Reason: r.Reason})
	}

	for _, r := range cleaned.Rejected {
		alerts = append(alerts, rejected{Candidate: r.Candidate, Name: p.Candidates[r.Candidate].Name, Reason: r.Reason})
	}

	fixed := 0

	for _, iv := range cleaned.Schedule.Interviews {
		if iv.Fixed {
			fixed++
		}
	}

	for _, told := range slices.Concat(plan.Rehoused, plan.StandIns) {
		fmt.Fprintf(stderr, "note: %s\n", told)
	}

	dropped := slices.Clone(plan.Dropped)
	for _, d := range cleaned.Dropped {
		dropped = append(dropped, fmt.Sprintf("%s %s with %s: %s", pe.when(planning.Interval{Start: d.Interview.Start, End: d.Interview.End}),
			p.Candidates[d.Interview.Candidate].Name, interviewRecruiters(p, d.Interview), d.Reason))
	}

	fmt.Fprintf(stderr, "start: %s: %d interviews kept (%d fixed); fixed plans that no longer hold: %d; interviews dropped: %d, their candidates are planned again\n",
		o.startPath, len(cleaned.Schedule.Interviews), fixed, len(alerts), len(dropped))

	for i, d := range dropped {
		if i == maxDropped {
			fmt.Fprintf(stderr, "  and %d more\n", len(dropped)-maxDropped)

			break
		}

		fmt.Fprintln(stderr, "  "+d)
	}

	return cleaned.Schedule, plan, alerts, nil
}

// moveProfile returns the profile of the search: the one of
// -move-profile-file, read, or of -move-profile, built in.
func moveProfile(o *options) (planning.Profile, error) {
	if o.profileFile == "" {
		pr, err := planning.ProfileNamed(o.profileName)
		if err != nil {
			return planning.Profile{}, fmt.Errorf("-move-profile: %w", err)
		}

		return pr, nil
	}

	if o.set["move-profile"] {
		return planning.Profile{}, errors.New("-move-profile and -move-profile-file: one or the other")
	}

	data, err := o.files.read(o.profileFile)
	if err != nil {
		return planning.Profile{}, err
	}

	pr, err := config.ReadProfile(data, strings.TrimSuffix(filepath.Base(o.profileFile), filepath.Ext(o.profileFile)))
	if err != nil {
		return planning.Profile{}, fmt.Errorf("%s: %w", o.profileFile, err)
	}

	return pr, nil
}

// searchOptions returns the options of the local search.
func searchOptions(o *options, start *planning.Schedule, stderr io.Writer) planning.SearchOptions {
	so := planning.SearchOptions{Seed: o.seed, Iterations: o.iterations, Patience: o.patience, Workers: o.workers, Start: start}

	// The profile, and over it the settings given: a share out of range is
	// the search's to refuse. Nought exact re-timings, and a negative share
	// of re-timings (the search's own choice), which the options cannot
	// say, are set on a copy of the profile.
	so.Profile = o.prof

	if o.set["exact"] {
		if o.exact == 0 && so.Profile != nil {
			pr := *so.Profile
			pr.Exact = 0
			so.Profile = &pr
		} else {
			so.Exact = o.exact
		}
	}

	if o.set["retime"] {
		if o.retime < 0 {
			pr := planning.DefaultProfile()
			if so.Profile != nil {
				pr = *so.Profile
			}

			pr.Retime = -1
			so.Profile = &pr
		} else {
			so.Retime = &o.retime
		}
	}

	if o.set["kempe"] {
		so.Kempe = &o.kempe
	}

	if o.set["cut-from"] {
		so.CutFrom = &o.cutFrom
	}

	// The histories made again, shorter (see the key history-share of a
	// profile file): told as they come with the progress, and under the
	// table of the moves. The calls are serialised by the search.
	var shortened []planning.HistoryChange

	if o.moves {
		so.Moves = func(counts []planning.MoveCount) {
			printMoves(stderr, counts)

			for _, h := range shortened {
				fmt.Fprintln(stderr, historyText(h))
			}
		}

		so.HistoryChanged = func(h planning.HistoryChange) { shortened = append(shortened, h) }
	}

	switch {
	case o.progressJSON:
		so.Progress = func(pr planning.Progress) {
			line, err := progressJSON(pr)
			if err != nil { // nothing sensible to do on failure: the search goes on
				return
			}

			fmt.Fprintln(stderr, line)
		}

		so.HistoryChanged = also(so.HistoryChanged, func(h planning.HistoryChange) {
			if line, err := historyJSON(h); err == nil {
				fmt.Fprintln(stderr, line)
			}
		})
	case o.progress:
		so.Progress = func(pr planning.Progress) {
			fmt.Fprintf(stderr, "%7.1f s  %s\n", pr.Elapsed.Seconds(), progressText(pr.Scores))
		}

		so.HistoryChanged = also(so.HistoryChanged, func(h planning.HistoryChange) {
			fmt.Fprintf(stderr, "%7.1f s  %s\n", h.Elapsed.Seconds(), historyText(h))
		})
	}

	return so
}

// also returns a function that calls first, when there is one, then next.
func also(first, next func(planning.HistoryChange)) func(planning.HistoryChange) {
	if first == nil {
		return next
	}

	return func(h planning.HistoryChange) {
		first(h)
		next(h)
	}
}

// writeFiles writes the files asked for: the plan, the table, the page, the
// calendars and what is left to plan.
func (o *options) writeFiles(f *config.File, p *planning.Problem, s *planning.Schedule, pe period, stderr io.Writer) error {
	if o.outPath != "" {
		if err := o.files.write(o.outPath, func(w io.Writer) error {
			return config.WritePlan(w, p, s, o.from, o.to, config.FormatOf(o.outPath))
		}); err != nil {
			return err
		}
	}

	if o.csvPath != "" {
		if err := o.files.write(o.csvPath, func(w io.Writer) error {
			return o.writeCSV(w, p, s)
		}); err != nil {
			return err
		}
	}

	if o.page.path != "" {
		if err := o.files.write(o.page.path, func(w io.Writer) error {
			return writePage(w, p, s, pe, o.page)
		}); err != nil {
			return err
		}
	}

	if o.ics.path != "" {
		if err := o.writeCalendars(p, s, pe, stderr); err != nil {
			return err
		}
	}

	if o.restPath != "" {
		next, err := f.Next(p, s)
		if err != nil {
			return err
		}

		if err := o.files.write(o.restPath, func(w io.Writer) error { return next.Write(w, config.FormatOf(o.restPath)) }); err != nil {
			return err
		}
	}

	return nil
}

// bestReporter returns a progress function that gives o.files.best every
// better schedule, then calls next, if any.
func bestReporter(o *options, p *planning.Problem, pe period, next func(planning.Progress)) func(planning.Progress) {
	return func(pr planning.Progress) {
		var text, plan, table, page strings.Builder

		printSchedule(&text, p, pr.Schedule, pe, o.scoresShown)

		if o.csvPath != "" { // the table too, when asked
			_ = o.writeCSV(&table, p, pr.Schedule) // to a builder: never fails
		}

		if o.page.path != "" {
			_ = writePage(&page, p, pr.Schedule, pe, o.page) // the name of -page-for was read before the search
		}

		if err := config.WritePlan(&plan, p, pr.Schedule, o.from, o.to, config.JSON); err == nil {
			o.files.best(text.String(), plan.String(), table.String(), page.String())
		}

		if next != nil {
			next(pr)
		}
	}
}

// writeDiskFile writes a file through a temporary one, so that an
// interrupted write never leaves half a file (the -start file may be the
// -out one).
func writeDiskFile(path string, write func(io.Writer) error) error {
	tmp := path + ".tmp"

	f, err := os.Create(tmp) //nolint:gosec // the user names the file to write, or its directory (see fileOf)
	if err != nil {
		return err
	}

	if err := write(f); err != nil {
		return errors.Join(err, f.Close(), os.Remove(tmp)) //nolint:gosec,nolintlint // see above; gosec sees nothing here in WebAssembly
	}

	if err := f.Close(); err != nil {
		return errors.Join(err, os.Remove(tmp)) //nolint:gosec,nolintlint // see above; gosec sees nothing here in WebAssembly
	}

	return os.Rename(tmp, path) //nolint:gosec,nolintlint // see above; gosec sees nothing here in WebAssembly
}

// periodName names a period for people: "2026-11-02 to 2026-11-06",
// "2026-11-03", or "a day without date".
func periodName(from, to string) string {
	switch from {
	case "":
		return "a day without date"
	case to:
		return from
	default:
		return from + " to " + to
	}
}

// abbreviate joins at most maxListed names.
func abbreviate(names []string) string {
	if len(names) <= maxListed {
		return strings.Join(names, ", ")
	}

	return strings.Join(names[:maxListed], ", ") + fmt.Sprintf(" and %d more", len(names)-maxListed)
}

// writeCSV writes the table of -csv, with the scores when -show-scores asks.
func (o *options) writeCSV(w io.Writer, p *planning.Problem, s *planning.Schedule) error {
	if o.scoresInCSV {
		return config.WriteCSVWithScores(w, p, s, o.from, o.csvSeparator)
	}

	return config.WriteCSV(w, p, s, o.from, o.csvSeparator)
}
