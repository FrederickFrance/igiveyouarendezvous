package planning

// shareNet is a network of capacities that leaves the times aside: units
// asked by holders (the meetings a candidate asks for, counted as
// MaxMeetings counts them), each unit held by one of the servers allowed it
// (a recruiter), a holder holding at most hold units, a server serving at
// most serve and, when rooms is not nought, all the servers together at most
// rooms. Every schedule holds of each holder what some flow of the network
// does, so the most even shares the network allows are at least as even as
// those of any schedule (see fairest).
type shareNet struct {
	units  [][]int // [unit]: the servers that may hold it
	holder []int   // [unit]: who asks for it
	hold   []int   // [holder]: the most units they can hold, those given included
	serve  []int   // [server]: the most units they can serve
	asked  []int   // [holder]: the units they ask for, of which the share is
	rooms  int     // the most units all the servers together serve, 0 for no limit
	given  []int   // [holder]: those they hold already, not among units; nil for none
}

// flowNet is a network of integer capacities, with residual arcs; from
// and queue are the buffers of augment, kept from one call to the next.
type flowNet struct {
	head, next, to, capa []int
	from, queue          []int
}

func newFlowNet(nodes int) *flowNet {
	f := &flowNet{head: make([]int, nodes)}
	for i := range f.head {
		f.head[i] = -1
	}

	return f
}

// arc adds an arc of capacity c from a to b, and its residual.
func (f *flowNet) arc(a, b, c int) int {
	f.to = append(f.to, b, a)
	f.capa = append(f.capa, c, 0)
	f.next = append(f.next, f.head[a], f.head[b])
	f.head[a], f.head[b] = len(f.to)-2, len(f.to)-1

	return len(f.to) - 2
}

// augment sends one unit from s to t along a shortest path, if there is
// one.
func (f *flowNet) augment(s, t int) bool {
	if len(f.from) != len(f.head) {
		f.from = make([]int, len(f.head))
	}

	from := f.from // the arc each node is reached by
	for i := range from {
		from[i] = -1
	}

	queue := f.queue[:0]
	queue = append(queue, s)
	from[s] = -2

	for i := 0; i < len(queue) && from[t] == -1; i++ {
		v := queue[i]

		for e := f.head[v]; e >= 0; e = f.next[e] {
			if w := f.to[e]; f.capa[e] > 0 && from[w] == -1 {
				from[w] = e
				queue = append(queue, w)
			}
		}
	}

	f.queue = queue

	if from[t] == -1 {
		return false
	}

	for v := t; v != s; v = f.to[from[v]^1] {
		f.capa[from[v]]--
		f.capa[from[v]^1]++
	}

	return true
}

// fairest returns the units each holder holds in the evenest sharing of
// the network: the least share as great as can be, then the next, and so
// on. One unit at a time goes to the holder with the least share who can
// still get one, the one whose share it raises the most first: a holder who
// cannot is left, as later units only take more of the network.
//
// References:
//
//   - Federgruen, A., & Groenevelt, H. (1986). Optimal flows in networks with
//     multiple sources and sinks, with applications to oil and gas lease
//     investment programs. Operations Research, 34(2), 218–225.
//     https://doi.org/10.1287/opre.34.2.218
//   - Fujishige, S. (1980). Lexicographically optimal base of a polymatroid with
//     respect to a weight vector. Mathematics of Operations Research, 5(2),
//     186–196. https://doi.org/10.1287/moor.5.2.186
//   - Megiddo, N. (1974). Optimal flows in networks with multiple sources and
//     sinks. Mathematical Programming, 7, 97–107.
//     https://doi.org/10.1007/BF01585506
func (n *shareNet) fairest() []int {
	holders, servers := len(n.hold), len(n.serve)
	src, sink := 0, 1
	f := newFlowNet(3 + holders + len(n.units) + servers)

	end := sink // where the servers flow: the rooms, when they are few
	if n.rooms > 0 {
		end = 2 + holders + len(n.units) + servers
		f.arc(end, sink, n.rooms)
	}
	holderNode := func(h int) int { return 2 + h }
	serverNode := func(r int) int { return 2 + holders + len(n.units) + r }

	in := make([]int, holders) // the arc from the source to each holder
	for h := range holders {
		in[h] = f.arc(src, holderNode(h), 0)
	}

	for u, servers := range n.units {
		node := 2 + holders + u
		f.arc(holderNode(n.holder[u]), node, 1)

		for _, r := range servers {
			f.arc(node, serverNode(r), 1)
		}
	}

	for r := range servers {
		f.arc(serverNode(r), end, n.serve[r])
	}

	got := make([]int, holders)
	open := make([]bool, holders)

	copy(got, n.given)

	for h := range holders {
		open[h] = got[h] < n.asked[h] && got[h] < n.hold[h]
	}

	for {
		best := -1

		for h := range holders {
			if !open[h] {
				continue
			}

			// The least share first; of the same, the one a unit raises the
			// most: the fewest asked.
			if best < 0 || got[h]*n.asked[best] < got[best]*n.asked[h] ||
				got[h]*n.asked[best] == got[best]*n.asked[h] && n.asked[h] < n.asked[best] {
				best = h
			}
		}

		if best < 0 {
			return got
		}

		f.capa[in[best]]++

		if f.augment(src, sink) {
			got[best]++
			open[best] = got[best] < n.asked[best] && got[best] < n.hold[best]

			continue
		}

		f.capa[in[best]]--
		open[best] = false
	}
}
