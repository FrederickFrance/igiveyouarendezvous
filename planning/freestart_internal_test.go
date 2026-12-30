package planning

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The slots of a set taken by words of sixty-four are those taken one by
// one, whatever the ends of the window: the next one, the last one, and how
// many there are.
func TestASetIsReadByWords(t *testing.T) {
	t.Parallel()

	const slots = 200

	rnd := rand.New(rand.NewPCG(1, 77))

	for _, share := range []float64{0, 0.02, 0.5, 1} {
		b := newBitset(slots)

		var in []int

		for t := range slots {
			if rnd.Float64() < share {
				b.set(t, t+1, true)

				in = append(in, t)
			}
		}

		for from := range slots + 1 {
			for to := range slots + 1 {
				inside := slices.Clone(in)
				inside = slices.DeleteFunc(inside, func(t int) bool { return t < from || t >= to })

				next, prev := -1, -1
				if len(inside) > 0 {
					next, prev = inside[0], inside[len(inside)-1]
				}

				require.Equal(t, next, b.next(from, to), "from %d to %d", from, to)
				require.Equal(t, prev, b.prev(from, to), "from %d to %d", from, to)
				require.Equal(t, len(inside), b.countIn(from, to), "from %d to %d", from, to)
			}
		}
	}
}

// The first free start of an option is the one a search of its starts one
// by one finds, for the same work, on problems of every kind and whoever is
// busy: with gaps, journeys, rooms, sittings, precedences, and while the
// placements ignore the others.
func TestTheFirstFreeStartIsTheOneFoundOneByOne(t *testing.T) {
	t.Parallel()

	found, skipped := 0, 0

	for seed := range uint64(80) {
		p, given := tightChoices(rand.New(rand.NewPCG(seed, 77)))

		o, err := p.withDefaults(given)
		if err != nil {
			continue
		}

		in, err := newInstance(p, o)
		if err != nil {
			continue
		}

		s := newSearcher(in, seed)
		s.apply(prepare(in, nil))
		s.greedy()

		rnd := rand.New(rand.NewPCG(seed, 78))

		for range 60 {
			s.log = s.log[:0]
			s.move()

			s.ignoreBusy = rnd.IntN(4) == 0
			opt := rnd.IntN(len(in.options))
			from, latest := rnd.IntN(in.g.slots), rnd.IntN(in.g.slots)

			s.work = 0
			want, ok := 0, false

			for _, st := range in.options[opt].starts {
				if st >= from && st <= latest && s.free(opt, st) {
					want, ok = st, true

					break
				}
			}

			work := s.work
			s.work = 0
			got, gotOK := s.earliestFree(opt, from, latest)

			require.Equal(t, ok, gotOK, "seed %d", seed)
			require.Equal(t, want, got, "seed %d", seed)
			require.Equal(t, work, s.work, "seed %d: the work is that of the starts one by one", seed)

			if ok {
				found++
			}

			if work > 1 {
				skipped++
			}
		}

		s.ignoreBusy = false
	}

	require.Greater(t, found, 200)
	require.Greater(t, skipped, 200)
}

// The starts of an option are the same as a list and as a set.
func TestTheStartsOfAnOptionAreASet(t *testing.T) {
	t.Parallel()

	p, given := tightChoices(rand.New(rand.NewPCG(5, 77)))

	o, err := p.withDefaults(given)
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)
	require.NotEmpty(t, in.options)

	for _, opt := range in.options {
		for t2 := range in.g.slots {
			require.Equal(t, slices.Contains(opt.starts, t2), opt.open.has(t2))
		}
	}
}

// reachableOneByOne is reachable with the starts of each option gone
// through one by one, as they once were, and the windows it weighs, nil
// when a request has none.
func (s *searcher) reachableOneByOne(c int, mask uint64, start, end int) (bool, []span) {
	g, o := &s.in.g, &s.in.o
	rest := s.needMask[c] &^ (mask | s.anchorMask) // only what the candidate cannot do without
	day, left := g.day(start), bits.OnesCount64(rest)

	// An end kept (see bestPlacementBetween) is one more interview to reach, at
	// its own place.
	if s.anchor != nil {
		left++
	}

	from := end
	if o.MinGap.Days > 0 {
		from = max(from, (day+o.MinGap.Days)*s.perDay)
	}

	var limit time.Duration // the latest end of the last interview

	switch {
	case o.MaxGap.Days > 0:
		limit = time.Duration(day+left*o.MaxGap.Days+1) * DayLength
	case o.MaxGap.Duration == NoLimit:
		limit = time.Duration(s.days) * DayLength
	default: // the interviews left, and at most MaxGap before each
		limit = g.end(start, end-start) + time.Duration(left)*o.MaxGap.Duration
		for m := rest; m != 0; m &= m - 1 {
			limit += time.Duration(s.longest[c][bits.TrailingZeros64(m)]) * g.step
		}

		if s.anchor != nil {
			limit += time.Duration(s.in.options[s.anchor[0].option].length) * g.step
		}

		if dayOf(limit-1) == day { // all on this day, so in this session
			limit = min(limit, g.end(s.sessionEnd[start]-1, 1))
		}
	}

	latest := int(limit / time.Minute)
	perSlot := int64(g.step / time.Minute)
	spans := []span{}

	// The end kept must still be reached, and what is left must be held
	// before it begins.
	if s.anchor != nil {
		a := s.anchor[0]
		if a.start < from || s.endMinutes(a.start, s.in.options[a.option].length) > latest {
			return false, nil
		}

		latest = min(latest, s.in.minute[a.start])
	}

	for m := rest; m != 0; m &= m - 1 {
		var sp span

		found := false

		for _, op := range s.holding[c][bits.TrailingZeros64(m)] {
			opt := &s.in.options[op]
			if s.optMask[op]&mask != 0 {
				continue
			}

			k := sort.SearchInts(opt.starts, from)
			if k == len(opt.starts) || s.endMinutes(opt.starts[k], opt.length) > latest {
				continue
			}

			// the last start that still ends in time
			e := k + sort.Search(len(opt.starts)-k, func(i int) bool {
				return s.endMinutes(opt.starts[k+i], opt.length) > latest
			}) - 1

			first, last := s.in.minute[opt.starts[k]], s.endMinutes(opt.starts[e], opt.length)
			share := int64(opt.length) * perSlot * shareScale / int64(bits.OnesCount64(s.optMask[op]))

			if !found {
				sp, found = span{first, last, share}, true

				continue
			}

			sp = span{min(sp.first, first), max(sp.last, last), min(sp.share, share)}
		}

		if !found {
			return false, nil
		}

		spans = append(spans, sp)
	}

	return fitsInTime(slices.Clone(spans)), spans
}

// Whether what is left of a candidate can still be held in time is what
// the starts gone through one by one tell, from every slot, whatever is
// held already: a window a slot too long would only cost time, and show
// nowhere else.
func TestWhatCanStillBeHeldIsWhatTheStartsTell(t *testing.T) {
	t.Parallel()

	held, not := 0, 0

	for seed := range uint64(80) {
		p, given := tightChoices(rand.New(rand.NewPCG(seed, 77)))

		o, err := p.withDefaults(given)
		if err != nil {
			continue
		}

		in, err := newInstance(p, o)
		if err != nil {
			continue
		}

		s := newSearcher(in, seed)
		s.apply(prepare(in, nil))

		for opt := range in.options {
			c, mask := in.options[opt].candidate, s.optMask[opt]

			for _, start := range in.options[opt].starts {
				end := start + in.options[opt].length

				want, spans := s.reachableOneByOne(c, mask, start, end)
				require.Equal(t, want, s.reachable(c, mask, start, end), "seed %d option %d slot %d", seed, opt, start)

				if spans != nil {
					require.ElementsMatch(t, spans, s.spans, "seed %d option %d slot %d: the windows", seed, opt, start)
				}

				if want {
					held++
				} else {
					not++
				}
			}
		}
	}

	require.Greater(t, held, 200)
	require.Greater(t, not, 200)
}
