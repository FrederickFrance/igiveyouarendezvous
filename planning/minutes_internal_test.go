package planning

import (
	"math/big"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The sum of minutes is the sum in nanoseconds, divided by a minute and
// rounded toward zero, for durations of either sign and sums no
// time.Duration holds: it is checked against the exact sum.
func TestASumOfMinutesIsTheSumInNanoseconds(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(5, 50))

	for range 2000 {
		var m minuteSum

		exact := new(big.Int)
		n := rnd.IntN(400)
		huge := rnd.IntN(2) == 0

		for range n {
			d := time.Duration(rnd.Int64N(int64(3 * time.Hour)))
			if huge {
				d = time.Duration(rnd.Int64N(int64(MaxDays) * int64(DayLength)))
			}

			if rnd.IntN(4) == 0 {
				d = -d
			}

			m.add(d)
			exact.Add(exact, big.NewInt(int64(d)))
		}

		want := new(big.Int).Quo(exact, big.NewInt(int64(time.Minute))) // rounded toward zero
		require.Equal(t, want.Int64(), int64(m.minutes()), "%d durations", n)
	}
}
