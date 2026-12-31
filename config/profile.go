package config

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// profileKeys are the keys of a profile file (see ReadProfile).
var profileKeys = shape{
	"name": nil, "base": nil,
	"retime": nil, "wave": nil, "exact": nil, "kempe": nil, "kempe-pairs": nil, "swap": nil, "reassign": nil, "chain": nil,
	"recompose": nil, "cut-from": nil,
	"history": nil, "stall": nil, "shake": nil, "noise": nil, "ruin": nil,
	"long-start": nil,
	"grow-start": nil,
	"compound":   nil,
	"block":      nil,
	// a share of the moves for the history
	"history-share": nil,
	"go-back":       nil,
	"deviation":     nil,
}

// profileFile is a profile file: the settings it changes on its base.
type profileFile struct {
	Name       *string  `yaml:"name"`
	Base       *string  `yaml:"base"`
	Retime     *float64 `yaml:"retime"`
	Wave       *float64 `yaml:"wave"`
	Exact      *float64 `yaml:"exact"`
	Kempe      *float64 `yaml:"kempe"`
	KempePairs *float64 `yaml:"kempe-pairs"`
	Swap       *float64 `yaml:"swap"`
	Reassign   *float64 `yaml:"reassign"`
	Chain      *float64 `yaml:"chain"`
	Recompose  *int     `yaml:"recompose"`
	CutFrom    *int     `yaml:"cut-from"`
	History    *int     `yaml:"history"`
	Stall      *int     `yaml:"stall"`
	Shake      *int     `yaml:"shake"`
	Noise      *int     `yaml:"noise"`
	Ruin       *int     `yaml:"ruin"`
	LongStart  *bool    `yaml:"long-start"`
	GrowStart  *bool    `yaml:"grow-start"`
	Compound   *float64 `yaml:"compound"`
	Block      *float64 `yaml:"block"`

	HistoryShare *float64 `yaml:"history-share"`
	GoBack       *int     `yaml:"go-back"`
	Deviation    *float64 `yaml:"deviation"`
}

// ReadProfile reads a profile of the search (see planning.Profile), in
// YAML or JSON: the settings it changes on its base, a profile built in
// (base, "default" when it is left out), under the name it gives, or name
// otherwise. For instance:
//
//	base: default
//	exact: 0.05     # a share, from 0 to 1
//	kempe: 0
//	kempe-pairs: 0.5 # in its place for the meetings of two recruiters; 0: kempe there too
//	history: 2000   # moves
//	long-start: true # start as if every meeting lasted the longest one
//	grow-start: true # start with half of the candidates, then half of the rest
//	compound: 0.05  # a share: a candidate left out comes in where another gives way
//	block: 0.05     # a share: interviews that touch move together
//	history-share: 0 # a share of the moves of a search bounds its history; 0: none does
//	go-back: 0      # how many times the search goes back to its best schedule; 0: never
//	deviation: 0.05 # a share: how far from its best schedule the search strays, once that one is the best there is on the first objective; 0: by its history
func ReadProfile(data []byte, name string) (planning.Profile, error) {
	doc, err := parse(data)
	if err != nil {
		return planning.Profile{}, err
	}

	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return planning.Profile{}, fmt.Errorf("line %d: keys are expected, such as base and history", root.Line)
	}

	if len(root.Content) == 0 {
		return planning.Profile{}, errors.New("the file is empty: write at least its base, such as base: default")
	}

	if err := checkKeys(root, profileKeys, ""); err != nil {
		return planning.Profile{}, err
	}

	var f profileFile
	if err := root.Decode(&f); err != nil {
		return planning.Profile{}, err
	}

	base := "default"
	if f.Base != nil {
		base = *f.Base
	}

	pr, err := planning.ProfileNamed(base)
	if err != nil {
		return planning.Profile{}, err
	}

	pr.Name = name
	if f.Name != nil {
		pr.Name = *f.Name
	}

	for _, s := range []struct {
		to   *float64
		from *float64
	}{{&pr.Retime, f.Retime}, {&pr.Wave, f.Wave}, {&pr.Exact, f.Exact}, {&pr.Kempe, f.Kempe}, {&pr.KempePairs, f.KempePairs}, {&pr.Swap, f.Swap}, {&pr.Reassign, f.Reassign}, {&pr.Chain, f.Chain}, {&pr.Compound, f.Compound}, {&pr.Block, f.Block}, {&pr.HistoryShare, f.HistoryShare}, {&pr.Deviation, f.Deviation}} {
		if s.from != nil {
			*s.to = *s.from
		}
	}

	for _, s := range []struct {
		to   *int
		from *int
	}{{&pr.Recompose, f.Recompose}, {&pr.CutFrom, f.CutFrom}, {&pr.History, f.History}, {&pr.Stall, f.Stall}, {&pr.Shake, f.Shake}, {&pr.Noise, f.Noise}, {&pr.Ruin, f.Ruin}, {&pr.GoBack, f.GoBack}} {
		if s.from != nil {
			*s.to = *s.from
		}
	}

	if f.LongStart != nil {
		pr.LongStart = *f.LongStart
	}

	if f.GrowStart != nil {
		pr.GrowStart = *f.GrowStart
	}

	if err := pr.Validate(); err != nil {
		return planning.Profile{}, err
	}

	return pr, nil
}
