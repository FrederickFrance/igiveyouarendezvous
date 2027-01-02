package config

import (
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Rooms is the key rooms of the problem file: how many interviews can be
// held at once, or the rooms by name.
type Rooms struct {
	// Count is the most interviews held at once (see
	// planning.Options.Rooms); nought for no limit, or with Named.
	Count int
	// Named are the rooms by name (see planning.Problem.Rooms).
	Named Named[Room]
}

// Room is a room of the problem file.
type Room struct {
	// Seats is how many people it holds, the recruiters included; nought,
	// not given, for no limit.
	Seats int
	// Availability is when it may be used: every day, or by date.
	Availability Availability
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (rs *Rooms) UnmarshalYAML(n *yaml.Node) error { return own(rs.unmarshal(n)) }

func (rs *Rooms) unmarshal(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.ShortTag() == "!!null" {
			return nil
		}

		if err := n.Decode(&rs.Count); err != nil {
			return fmt.Errorf("line %d: rooms: how many there are, or their names, is expected, not %q", n.Line, n.Value)
		}

		return nil
	case yaml.SequenceNode: // names alone
		named := mapping()

		for _, item := range n.Content {
			if item.Kind != yaml.ScalarNode {
				return fmt.Errorf("line %d: rooms: a list holds names only; to give the seats, write {Hopper: 4, Monet: 2}", item.Line)
			}

			named.Content = append(named.Content, item, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Line: item.Line})
		}

		named.Line = n.Line

		return named.Decode(&rs.Named)
	case yaml.MappingNode:
		return n.Decode(&rs.Named)
	default:
		return fmt.Errorf("line %d: rooms: how many there are, or their names, is expected", n.Line)
	}
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (r *Room) UnmarshalYAML(n *yaml.Node) error { return own(r.unmarshal(n)) }

func (r *Room) unmarshal(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode { // the seats alone
		if err := n.Decode(&r.Seats); err != nil || r.Seats < 1 {
			return fmt.Errorf("line %d: how many people the room holds is expected, 1 or more, not %q", n.Line, n.Value)
		}

		return nil
	}

	var raw struct {
		Seats        *int         `yaml:"seats"`
		Availability Availability `yaml:"availability"`
	}

	if err := n.Decode(&raw); err != nil {
		return err
	}

	if raw.Seats != nil {
		if *raw.Seats < 1 {
			return fmt.Errorf("line %d: a room holds 1 person or more; leave seats out for no limit", n.Line)
		}

		r.Seats = *raw.Seats
	}

	r.Availability = raw.Availability

	return nil
}

// rooms returns the named rooms, with their hours on the days of dates.
func (rs Rooms) rooms(dates []string) ([]planning.Room, error) {
	var out []planning.Room

	for _, e := range rs.Named {
		spans, set, err := on(e.Value.Availability, dates)
		if err != nil {
			return nil, fmt.Errorf("line %d: room %s: %w", e.Line, e.Name, err)
		}

		r := planning.Room{Name: e.Name, Seats: e.Value.Seats}
		if set {
			r.Availability = spans
		}

		out = append(out, r)
	}

	return out, nil
}

// roomOf returns the room called name, from 1, 0 for no name or without named
// rooms (a plan written when they had names), and -1 for one that is not in
// the problem.
func roomOf(p *planning.Problem, name string) int {
	name = NormalizeName(name)
	if name == "" || len(p.Rooms) == 0 {
		return 0
	}

	for r := range p.Rooms {
		if p.Rooms[r].Name == name {
			return r + 1
		}
	}

	return -1
}

// goneRooms tells which of the interviews of candidate name were held in a
// room that is not in the problem any more.
func goneRooms(p *planning.Problem, name string, pis []planInterview) []string {
	var gone []string

	for i := range pis {
		pi := &pis[i]

		if roomOf(p, pi.Room) < 0 {
			gone = append(gone, fmt.Sprintf("%s, %s: %s is not a room of the problem file any more, another one is given", name, pi.Time, NormalizeName(pi.Room)))
		}
	}

	return gone
}
