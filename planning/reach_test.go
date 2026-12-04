package planning

import (
	"math/bits"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestFitsInTime checks the two bounds of fitsInTime on windows in minutes.
func TestFitsInTime(t *testing.T) {
	t.Parallel()

	minutes := func(m int64) int64 { return m * shareScale }

	for _, tc := range []struct {
		name  string
		spans []span
		fits  bool
	}{
		{"nothing left", nil, true},
		{"one request", []span{{0, 30, minutes(30)}}, true},
		{"two in their window", []span{{0, 60, minutes(30)}, {0, 60, minutes(30)}}, true},
		{"two in too short a window", []span{{0, 45, minutes(30)}, {0, 45, minutes(30)}}, false},
		{"the earliest deadline first", []span{{0, 30, minutes(30)}, {0, 90, minutes(60)}}, true},
		// Only the deadlines tell: the two first must be over by 40.
		{"too much before a deadline", []span{{0, 40, minutes(30)}, {0, 40, minutes(30)}, {0, 100, minutes(10)}}, false},
		// Only the starts tell: the two first may not begin before 60.
		{"too much after a start", []span{{60, 100, minutes(30)}, {60, 100, minutes(30)}, {0, 100, minutes(10)}}, false},
		{"shares that add up exactly", []span{{0, 60, minutes(60) / 2}, {0, 60, minutes(60) / 2}}, true},
	} {
		require.Equal(t, tc.fits, fitsInTime(tc.spans), tc.name)
	}
}

// TestTheTimeLeftCountsFromTheLastInterview asks reachable about a
// candidate who meets three recruiters for half an hour each, all three
// there in the morning only: after a first meeting from 8:00 to 8:30, the
// two others need an hour from 8:30. Until 9:00 each of them alone fits,
// not both; until 9:30 both do.
func TestTheTimeLeftCountsFromTheLastInterview(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		until time.Duration
		fits  bool
	}{{9 * time.Hour, false}, {9*time.Hour + 30*time.Minute, true}} {
		morning := []Interval{{Start: 8 * time.Hour, End: tc.until}}
		p := &Problem{
			Recruiters: []Recruiter{{Name: "A", Availability: morning}, {Name: "B", Availability: morning}, {Name: "C", Availability: morning}},
			Candidates: []Candidate{{Name: "c", Duration: 30 * time.Minute}},
			Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 0, Recruiter: 2}},
		}
		o := Options{
			Day:        []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}},
			MaxGap:     Gap{Duration: NoLimit},
			Objectives: []Objective{MaxCompleteCandidates},
		}

		s := gatherer(t, p, o, 1)
		start, ok := s.in.g.slot(8 * time.Hour)
		require.True(t, ok)

		op := s.optionsOf[0][0]
		require.Equal(t, 1, bits.OnesCount64(s.optMask[op]))

		end := start + s.in.options[op].length
		require.Equal(t, tc.fits, s.reachable(0, s.optMask[op], start, end), "until %v", tc.until)
	}
}

// TestTheLastMeetingMustStillFit asks reachable about a candidate who meets
// two recruiters for half an hour, after a first meeting from 8:00 to 8:30:
// the second recruiter, there until 8:30, is out of reach; there until
// 9:00, not.
func TestTheLastMeetingMustStillFit(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		until time.Duration
		fits  bool
	}{{8*time.Hour + 30*time.Minute, false}, {9 * time.Hour, true}} {
		p := &Problem{
			Recruiters: []Recruiter{{Name: "A"}, {Name: "B", Availability: []Interval{{Start: 8 * time.Hour, End: tc.until}}}},
			Candidates: []Candidate{{Name: "c", Duration: 30 * time.Minute}},
			Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
		}
		o := Options{
			Day:        []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}},
			MaxGap:     Gap{Duration: NoLimit},
			Objectives: []Objective{MaxCompleteCandidates},
		}

		s := gatherer(t, p, o, 1)
		start, ok := s.in.g.slot(8 * time.Hour)
		require.True(t, ok)

		for _, op := range s.optionsOf[0] {
			if s.in.options[op].recruiters[0] != 0 || bits.OnesCount64(s.optMask[op]) != 1 {
				continue // the meeting with A only
			}

			end := start + s.in.options[op].length
			require.Equal(t, tc.fits, s.reachable(0, s.optMask[op], start, end), "until %v", tc.until)
		}
	}
}
