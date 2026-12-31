package planning

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// A Profile is how the search searches: which moves it draws, how often,
// and how it accepts, shakes and rebuilds. The default one, DefaultProfile,
// is what the search does without a profile; the others, built in (see
// Profiles) or written in a file, are for whoever measures whether a kind
// of problem, such as those of a benchmark of the literature, calls for
// other moves.
//
// A profile changes how the schedule is searched for, never what it must
// hold: the rules and the objectives are the problem's and the options'.
//
// It is a setting for whoever measures, and may change before v1.
type Profile struct {
	// Name names the profile, as Profiles and ProfileNamed know it, or as
	// its file says.
	Name string
	// Retime is the share of the moves that re-time a whole day (see
	// SearchOptions.Retime); negative, the yields of the moves choose it.
	Retime float64
	// Wave is the share of the rebuilds that put an interview back with its
	// neighbours pushed apart (see wave), the others being cuts and ruins;
	// negative, the yields of the moves choose it.
	Wave float64
	// Exact is the share of the moves that re-time one recruiter's day to
	// the fewest breaks (see SearchOptions.Exact).
	Exact float64
	// Kempe is the share of the moves that exchange two times along a
	// chain of interviews (see SearchOptions.Kempe).
	Kempe float64
	// KempePairs is the share used in place of Kempe on the problems made
	// of meetings of two recruiters, as at a business forum, once who is
	// met is settled (see paceKempe): one day, interviews of one length, and two recruiters at once for each candidate, without
	// a choice or a team (see ofPairs). Nought is Kempe there too, and a Kempe of
	// nought turns the exchanges off everywhere. SearchOptions.Kempe, when
	// it is given, goes over both.
	KempePairs float64
	// Swap is the share of the moves that exchange the choices of two
	// candidates (see swapChoices), on a problem with scores or a least or
	// most of meetings.
	Swap float64
	// Reassign is the share of what the exchanges of choices leave to
	// giving a few recruiters' interviews again at once, the best way, on
	// a problem with scores (see reassign).
	Reassign float64
	// Chain is the share of what the other exchanges leave to the chains
	// of places, on a problem with scores and a maximum of meetings (see
	// robin).
	Chain float64
	// Recompose is one in how many moves tries to change the members of a
	// team interview; nought never does.
	Recompose int
	// CutFrom is the interviews a candidate needs for the cuts (see
	// SearchOptions.CutFrom): nought for no cuts, or at least 2.
	CutFrom int
	// History is the length of the late acceptance history: a move is kept
	// when it is no worse than the schedule of History moves ago, or than
	// the current one.
	History int
	// HistoryShare, when positive, bounds the history of a search by a
	// share of the moves it makes, a hundred moves at least and never more
	// than History. Nought is no share; three hundredths is the default.
	//
	// A search that is given a number of moves knows them: its history
	// is their share from its first move, and nothing depends on the
	// machine — one seed, one schedule, as long as neither a time limit
	// nor a patience ends the search before its moves. The share is that
	// of the moves given, made or not.
	//
	// A search with a time limit and no number of moves starts with
	// History and, when a twentieth of the time it has left has passed
	// and twenty moves are made, counts the moves it will make at the
	// pace of those it made; when that share of them is less than
	// History, the history is made again that long, from the current
	// schedule. A search long enough keeps History. The length then
	// depends on the pace measured: two searches with one seed that the
	// share shortens do not make the same moves.
	//
	// Each search a worker makes counts for itself, with the moves or
	// the time it is given: a phase of a fine grid, a combination of
	// links. The turns before the changes of a replanning, whose moves
	// are their own, keep History, and so does a search with a patience
	// and neither moves nor a time limit.
	// SearchOptions.HistoryChanged is told each history made shorter.
	HistoryShare float64
	// Stall is the moves without a new best schedule after which the search
	// shakes the current one, with Shake moves kept whatever they cost.
	Stall, Shake int
	// Noise is one in how many candidates a rebuild puts back at a random
	// place rather than the best one; nought never does (a candidate
	// needed and left out may still be put back at random, in place of
	// another one, see eject).
	Noise int
	// Ruin is the most candidates a ruin drawn at random takes out, or a
	// ruin of the candidates who share a recruiter; a ruin of a time window
	// of a recruiter, or of the day of a recruiter with a break, takes
	// everybody in it, whatever it is.
	Ruin int
	// LongStart makes the search start, from an empty schedule, as if
	// every meeting lasted as long as the longest one of the problem: a
	// greedy plans the candidates so, on the grid of the problem, and the
	// construction, in its usual order, gives each of them the starts it
	// found, with the lengths the meetings really have, when their plan
	// holds; when the interviews, now further apart, break the maximum gap
	// of the candidates, each is brought forward to the latest start that
	// gap allows, the same day. A candidate whose plan holds neither way
	// is placed as usual, at their turn, and so are the required ones,
	// first and whatever plan they had; the usual refinement follows. It
	// does nothing when every meeting lasts the same, or when the search
	// keeps an interview of a schedule to start from, fixed or not.
	LongStart bool
	// Compound is the share of what the moves drawn before it leave (the
	// exchanges of choices, the recruiters given again, the chains) to
	// bringing a candidate left out in by freeing a place: another
	// candidate, who holds an interview by a choice with a recruiter the
	// first needs, meets another recruiter of that choice instead (see
	// compound). Nought never does; it is for the problems with choices
	// that leave candidates out.
	Compound float64
	// Block is the share of what the moves drawn before it leave to moving
	// a block of interviews together (see shiftBlock): those that touch,
	// from one to the next, each beginning when somebody they share comes
	// out of the one before. It is for the days without a wait in the wrong
	// place, which no single interview leaves without opening a wait.
	// Nought never does.
	Block float64
	// GoBack is how many times a search goes back to its best schedule on
	// the way, at equal parts of its moves or of its time, and forgets the
	// history of the acceptance (see goBack): it then keeps nothing worse
	// than that schedule, but for a shake (see Stall) and by Deviation.
	// Nought never does, nor does a search given neither moves nor a time
	// limit. A search that ends before its moves or its time, by its
	// patience for one, may go back less often, or not at all.
	GoBack int
	// Deviation, when positive, accepts a move by its distance to the best
	// schedule found, in place of the history, from the first return to
	// that schedule on (see GoBack) and once it is proven the best there is
	// on the first objective: everybody served, for instance. A move worse
	// than the current schedule is then kept when it is not worse than the
	// best one by more than a deviation, one of the last worsenings the
	// search met, by its rank among them in the order of the objectives
	// (see paceDeviation). Deviation is that rank, a share of them, which
	// shrinks evenly along the moves or the time, from the start of the
	// search, to nothing at its end. A search that never goes back, or
	// whose first objective never reaches its bound, keeps the history.
	// Nought is the history all along; a fifth is the default.
	Deviation float64
	// GrowStart makes the search start, from an empty schedule, with half
	// of the candidates, in the order of the construction: they are placed
	// and refined, and the search moves them alone for a stage, the others
	// being held out. Half of those held out then come in, each at the
	// first place found, for another stage, and so on; all of them once
	// fewer than a tenth of the candidates are held out. The stages take
	// the first quarter of the budget of the search that starts from the
	// empty schedule, its moves or its time, shared equally between them:
	// the whole search, or its first phase when it has several (a coarse
	// grid, a replanning). With neither moves nor time, a stage lasts a
	// hundred moves for each candidate in play. A stage ends sooner when
	// the search makes no progress for the time of its patience, or when
	// the schedule of those in play is at every bound. Everybody is in
	// play before the search returns, whatever ends it; nothing is told
	// nor proven before. With fewer than twenty candidates to place, or
	// when the search keeps an interview of a schedule to start from,
	// fixed or not, the setting does nothing; where it applies, the long
	// start, asked too, is not made.
	GrowStart bool
}

// DefaultProfile returns the profile of the search when none is given.
func DefaultProfile() Profile {
	return Profile{
		Name:         "default",
		Retime:       -1,
		Wave:         -1,
		Exact:        0,
		Kempe:        DefaultKempe,
		KempePairs:   kempePairs,
		Swap:         swapShare,
		Reassign:     reassignShare,
		Chain:        robinShare,
		Recompose:    recomposeEvery,
		CutFrom:      DefaultCutFrom,
		History:      lahcHistory,
		HistoryShare: historyShare,
		GoBack:       goBackTimes,
		Deviation:    deviationShare,
		Stall:        stallMoves,
		Shake:        kickMoves,
		Noise:        noiseRate,
		Ruin:         maxRuin,
	}
}

// Profiles returns the profiles built in the search, the default one
// first.
func Profiles() []Profile {
	return []Profile{DefaultProfile()}
}

// ProfileNamed returns the profile built in of that name.
func ProfileNamed(name string) (Profile, error) {
	var names []string

	profiles := Profiles()
	for i := range profiles {
		if profiles[i].Name == name {
			return profiles[i], nil
		}

		names = append(names, profiles[i].Name)
	}

	return Profile{}, fmt.Errorf("%w: %q; the profiles are %s", errNoProfile, name, strings.Join(names, ", "))
}

// maxHistory bounds the late acceptance history, which holds that many
// scores for each worker; maxShake the moves of a shake, kept whatever
// they cost; maxGoBack the returns to the best schedule.
const (
	maxHistory = 1_000_000
	maxShake   = 1000
	maxGoBack  = 1000
)

// Validate tells whether the settings of the profile hold.
func (pr Profile) Validate() error {
	share := func(name string, v float64) error {
		// Written so that NaN, which compares false with everything, is
		// refused too.
		if !(v >= 0 && v <= 1) {
			return fmt.Errorf("%w: %s is a share, between 0 and 1, not %v", errProfile, name, v)
		}

		return nil
	}

	for _, s := range []struct {
		name string
		v    float64
	}{{"retime", pr.Retime}, {"wave", pr.Wave}} {
		if math.IsNaN(s.v) || s.v > 1 {
			return fmt.Errorf("%w: %s is a share, between 0 and 1, or negative for the search to choose, not %v", errProfile, s.name, s.v)
		}
	}

	for _, s := range []struct {
		name string
		v    float64
	}{{"exact", pr.Exact}, {"kempe", pr.Kempe}, {"kempe-pairs", pr.KempePairs}, {"swap", pr.Swap}, {"reassign", pr.Reassign}, {"chain", pr.Chain}, {"compound", pr.Compound}, {"block", pr.Block}, {"history-share", pr.HistoryShare}, {"deviation", pr.Deviation}} {
		if err := share(s.name, s.v); err != nil {
			return err
		}
	}

	switch {
	case pr.Recompose < 0:
		return fmt.Errorf("%w: recompose is one in how many moves, 0 for never, not %d", errProfile, pr.Recompose)
	case pr.CutFrom < 0 || pr.CutFrom == 1:
		return fmt.Errorf("%w: cut-from is 0, for no cuts, or at least 2, not %d", errProfile, pr.CutFrom)
	case pr.History < 1 || pr.History > maxHistory:
		return fmt.Errorf("%w: history is from 1 to %d moves, not %d", errProfile, maxHistory, pr.History)
	case pr.Stall < 1:
		return fmt.Errorf("%w: stall is at least 1 move, not %d", errProfile, pr.Stall)
	case pr.Shake < 0 || pr.Shake > maxShake:
		return fmt.Errorf("%w: shake is from 0 to %d moves, not %d", errProfile, maxShake, pr.Shake)
	case pr.Noise < 0:
		return fmt.Errorf("%w: noise is one in how many candidates, 0 for never, not %d", errProfile, pr.Noise)
	case pr.GoBack < 0 || pr.GoBack > maxGoBack:
		return fmt.Errorf("%w: go-back is how many times the search goes back to its best schedule, from 0 to %d, not %d", errProfile, maxGoBack, pr.GoBack)
	case pr.Ruin < 1:
		return fmt.Errorf("%w: ruin is at least 1 candidate, not %d", errProfile, pr.Ruin)
	}

	return nil
}

var (
	errProfile   = errors.New("planning: profile")
	errNoProfile = errors.New("planning: no such profile")
)

// profile returns the profile the search goes by: SearchOptions.Profile,
// or the default one, with the settings of the options that are set over
// it, after checking them.
func (so SearchOptions) profile() (Profile, error) {
	pr := DefaultProfile()
	if so.Profile != nil {
		pr = *so.Profile
		if err := pr.Validate(); err != nil {
			return Profile{}, err
		}
	}

	// Written so that NaN, which compares false with everything, is refused
	// too.
	if so.Retime != nil {
		if !(*so.Retime >= 0 && *so.Retime <= 1) {
			return Profile{}, errRetime
		}

		pr.Retime = *so.Retime
	}

	if !(so.Exact >= 0 && so.Exact <= 1) {
		return Profile{}, errExact
	}

	if so.Exact > 0 {
		pr.Exact = so.Exact
	}

	if so.Kempe != nil {
		if !(*so.Kempe >= 0 && *so.Kempe <= 1) {
			return Profile{}, errKempe
		}

		pr.Kempe, pr.KempePairs = *so.Kempe, 0
	}

	if so.CutFrom != nil {
		if *so.CutFrom < 0 || *so.CutFrom == 1 {
			return Profile{}, errCutFrom
		}

		pr.CutFrom = *so.CutFrom
	}

	return pr, nil
}

// noise draws whether a rebuild puts a candidate back at a random place
// rather than the best one (see Profile.Noise).
func (s *searcher) noise() bool {
	return s.prof.Noise > 0 && s.rnd.IntN(s.prof.Noise) == 0
}

// waving draws whether this rebuild puts an interview back with its
// neighbours pushed apart: by the yields when the profile leaves it to
// them, against its share otherwise.
func (s *searcher) waving() bool {
	if s.prof.Wave < 0 {
		return s.draw(moveWave, moveRuin) == moveWave
	}

	return s.prof.Wave > 0 && s.rnd.Float64() < s.prof.Wave
}
