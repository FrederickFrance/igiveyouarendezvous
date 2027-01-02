package main

import (
	"errors"
	"fmt"
	"html"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// This file writes the page of -page: the schedule day by day, to read on a
// phone, to print, or to save as a PDF from the browser. It is one HTML file
// that loads nothing: it opens without a network, and goes by mail.

// freeFrom is the shortest free time the page tells between two
// appointments, the journey taken out: a shorter one is no time to do
// something else.
const freeFrom = 30 * time.Minute

// pageOptions is what the flags of the page ask for.
type pageOptions struct {
	path  string // where it is written; "" for no page
	alone bool   // it is the page of one person
	who   string // whose, then
	title string // "" for the word of the language
	lang  string // "en" or "fr"
}

// check refuses flags that ask for nothing: a language the page does not
// speak, or a setting of a page that is not asked for.
func (o pageOptions) check() error {
	if o.lang != "en" && o.lang != "fr" {
		return fmt.Errorf(`-page-lang: %q is "en" or "fr"`, o.lang)
	}

	if o.path == "" && (o.alone || o.title != "" || o.lang != "en") {
		return errors.New("-page-for, -page-title and -page-lang are of the page of -page, which is not asked for")
	}

	// An empty name, as of a variable a script never set, would otherwise
	// give everybody's page to somebody who was to have theirs alone.
	if o.alone && config.NormalizeName(o.who) == "" {
		return errors.New("-page-for: whose page? a recruiter or a candidate")
	}

	return nil
}

// words are those of the page in one language.
type words struct {
	title, everybody, whose, print string
	recruiters, candidates         string
	with, journey, free, nothing   string
	left, guests, teams, members   string
	oneOf, or, several, desk       string
	from                           string // before the first day, when there are several
	to                             string // between the first and the last day
	days                           [7]string
	months                         [12]string
	date                           func(w *words, d time.Time) string
}

// wordsOf returns the words of a language of the page.
func wordsOf(lang string) *words {
	if lang == "fr" {
		return &words{
			title: "Planning", everybody: "Tout le monde", whose: "La page de", print: "Imprimer",
			recruiters: "Recruteurs", candidates: "Candidats", //nolint:misspell // French
			with: "avec", journey: "Trajet", free: "Temps libre", nothing: "Aucun rendez-vous.",
			left: "Pas planifié", guests: "Invités absents",
			teams: "Réunions d'équipe facultatives, non tenues", members: "Membres d'équipe absents",
			oneOf: "un parmi", or: "et", several: "au choix", desk: "bureau", from: "du ", to: "au",
			days:   [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"},
			months: [12]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"},
			date: func(w *words, d time.Time) string {
				day := strconv.Itoa(d.Day())
				if d.Day() == 1 {
					day = "1er"
				}

				return fmt.Sprintf("%s %s %s %d", w.days[d.Weekday()], day, w.months[d.Month()-1], d.Year())
			},
		}
	}

	return &words{
		title: "Schedule", everybody: "Everybody", whose: "The page of", print: "Print",
		recruiters: "Recruiters", candidates: "Candidates",
		with: "with", journey: "Journey", free: "Free time", nothing: "No appointment.",
		left: "Not planned", guests: "Guests who are not there",
		teams: "Optional meetings with a team, not held", members: "Team members who are not there",
		oneOf: "one of", or: "or", several: "one of several", desk: "desk", to: "to",
		date: func(_ *words, d time.Time) string { return d.Format("Monday 2 January 2006") },
	}
}

// day writes a day of the period, "Monday 2 November 2026", or "" for a
// day without date.
func (w *words) day(pe period, d int) string {
	if d < 0 || d >= len(pe.dates) {
		return ""
	}

	date, err := time.Parse(time.DateOnly, pe.dates[d])
	if err != nil {
		return pe.dates[d]
	}

	return w.date(w, date)
}

// view is the page of somebody, a recruiter, a candidate or both under one
// name, or of everybody: both are then below zero.
type view struct {
	name                 string
	recruiter, candidate int
}

func (v view) of(iv planning.Interview) bool {
	return v.recruiter < 0 && v.candidate < 0 || iv.Candidate == v.candidate || slices.Contains(iv.Recruiters, v.recruiter)
}

func (v view) asked(req *planning.Request) bool {
	return v.recruiter < 0 && v.candidate < 0 || req.Candidate == v.candidate || req.Recruiter == v.recruiter || slices.Contains(req.With, v.recruiter)
}

// viewOf finds whose page -page-for asks for, a recruiter, a candidate, or
// somebody who is both: the names are one person's.
func viewOf(p *planning.Problem, name string) (view, error) {
	name = config.NormalizeName(name)
	v := view{
		name:      name,
		recruiter: slices.IndexFunc(p.Recruiters, func(r planning.Recruiter) bool { return r.Name == name }),
		candidate: slices.IndexFunc(p.Candidates, func(c planning.Candidate) bool { return c.Name == name }),
	}

	if v.recruiter >= 0 || v.candidate >= 0 {
		return v, nil
	}

	return view{}, fmt.Errorf("-page-for: nobody is called %s, neither a recruiter nor a candidate", name)
}

// viewsOf returns the view of everyone: the recruiters, then the candidates
// who are not recruiters too.
func viewsOf(p *planning.Problem) []view {
	views := make([]view, 0, len(p.Recruiters)+len(p.Candidates))

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		v, _ := viewOf(p, r.Name) // of the problem: found
		views = append(views, v)
	}

	for c := range p.Candidates {
		if !slices.ContainsFunc(views, func(v view) bool { return v.candidate == c }) { // a recruiter too, and theirs already
			views = append(views, view{p.Candidates[c].Name, -1, c})
		}
	}

	return views
}

// known tells whether -page-for names somebody of the problem.
func (o pageOptions) known(p *planning.Problem) error {
	if !o.alone {
		return nil
	}

	_, err := viewOf(p, o.who)

	return err
}

// page writes the pages of one schedule.
type page struct {
	p    *planning.Problem
	s    *planning.Schedule
	pe   period
	w    *words
	ways func(from, to string) time.Duration
	rest leftover // what the schedule leaves, worked out once for every page
	out  strings.Builder
}

// writePage writes the page of schedule s that o asks for. With everybody's,
// the file holds that of each recruiter and of each candidate too, chosen
// at its top; with somebody's, it holds theirs and says nothing of the
// others but whom they meet: it may be sent to them.
func writePage(w io.Writer, p *planning.Problem, s *planning.Schedule, pe period, o pageOptions) error {
	pg := &page{p: p, s: s, pe: pe, w: wordsOf(o.lang), ways: p.Ways(), rest: leftOf(p, s)}

	views := []view{{pg.w.everybody, -1, -1}}

	if o.alone {
		v, err := viewOf(p, o.who)
		if err != nil {
			return err
		}

		views[0] = v
	} else {
		views = append(views, viewsOf(p)...)
	}

	title := strings.TrimSpace(o.title)
	if title == "" {
		title = pg.w.title
	}

	pg.tag(`<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>`, o.lang)
	pg.text(title)
	pg.raw("</title>\n<style>" + pageStyle + "</style>\n</head>\n<body>\n<header>\n<h1>")
	pg.text(title)
	pg.raw("</h1>\n")

	if n := len(pe.dates); n > 0 {
		pg.raw(`<p class="period">`)

		if n > 1 {
			pg.text(pg.w.from + pg.w.day(pe, 0) + " " + pg.w.to + " " + pg.w.day(pe, n-1))
		} else {
			pg.text(pg.w.day(pe, 0))
		}

		pg.raw("</p>\n")
	}

	pg.raw("</header>\n")
	pg.choice(views)

	for i, v := range views {
		pg.view(i, v, o.alone)
	}

	if len(views) > 1 {
		pg.raw("<script>" + pageScript + "</script>\n")
	}

	pg.raw("</body>\n</html>\n")

	_, err := io.WriteString(w, pg.out.String())

	return err
}

func (pg *page) raw(s string)                   { pg.out.WriteString(s) }
func (pg *page) tag(format string, args ...any) { fmt.Fprintf(&pg.out, format, args...) }

// text writes what the file of the user holds, a name or a place: as text,
// whatever it looks like.
func (pg *page) text(s string) { pg.out.WriteString(html.EscapeString(s)) }

// choice writes the list of the pages of the file, for the screen only.
func (pg *page) choice(views []view) {
	if len(views) < 2 {
		return
	}

	pg.raw(`<nav hidden><label>`)
	pg.text(pg.w.whose)
	pg.raw(` <select id="who" autocomplete="off">` + "\n")

	group := func(label string) {
		pg.raw(`<optgroup label="`)
		pg.text(label)
		pg.raw(`">` + "\n")
	}

	for i, v := range views {
		switch {
		case i == 0:
		case i == 1 && v.recruiter >= 0:
			group(pg.w.recruiters)
		case i == 1:
			group(pg.w.candidates)
		case v.recruiter < 0 && views[i-1].recruiter >= 0:
			pg.raw("</optgroup>\n")
			group(pg.w.candidates)
		}

		pg.tag(`<option value="v%d">`, i)
		pg.text(v.name)
		pg.raw("</option>\n")
	}

	pg.raw(`</optgroup>` + "\n" + `</select></label> <button type="button" id="print">`)
	pg.text(pg.w.print)
	pg.raw("</button></nav>\n")
}

// view writes one page, the first being the one shown.
func (pg *page) view(i int, v view, alone bool) {
	hidden := ""
	if i > 0 {
		hidden = " hidden"
	}

	pg.tag("<main id=\"v%d\"%s>\n", i, hidden)

	if i > 0 || alone {
		pg.raw(`<h2 class="who">`)
		pg.text(v.name)
		pg.raw("</h2>\n")
	}

	var own []planning.Interview

	for _, iv := range pg.s.Interviews {
		if v.of(iv) {
			own = append(own, iv)
		}
	}

	if len(own) == 0 {
		pg.raw("<p>")
		pg.text(pg.w.nothing)
		pg.raw("</p>\n")
	}

	for from := 0; from < len(own); {
		d := dayOf(own[from])
		to := from

		for to < len(own) && dayOf(own[to]) == d {
			to++
		}

		pg.day(v, d, own[from:to])
		from = to
	}

	pg.left(v)
	pg.raw("</main>\n")
}

func dayOf(iv planning.Interview) int { return planning.Interval{Start: iv.Start, End: iv.End}.Day() }

// day writes the appointments of one day. Between two of them, the journey
// and the free time are those of the person whose page it is; on that of
// everybody, those of a recruiter who holds every appointment of the
// schedule, such as the people of a trip, and there are none without one.
func (pg *page) day(v view, d int, own []planning.Interview) {
	pg.raw("<section>\n")

	if name := pg.w.day(pg.pe, d); name != "" {
		pg.raw("<h2>")
		pg.text(name)
		pg.raw("</h2>\n")
	}

	pg.raw("<ul>\n")

	follow := v.recruiter >= 0 || v.candidate >= 0 || pg.oneForAll()

	last := own[0] // the one that ends last of those before: two may be held at once, at two desks

	for i, iv := range own {
		if i > 0 && follow {
			pg.between(last, iv)
		}

		pg.appointment(v, iv)

		if iv.End > last.End {
			last = iv
		}
	}

	pg.raw("</ul>\n</section>\n")
}

// oneForAll tells whether some recruiter holds every appointment.
func (pg *page) oneForAll() bool {
	if len(pg.s.Interviews) == 0 {
		return false
	}

	return slices.ContainsFunc(pg.s.Interviews[0].Recruiters, func(h int) bool {
		return !slices.ContainsFunc(pg.s.Interviews, func(iv planning.Interview) bool { return !slices.Contains(iv.Recruiters, h) })
	})
}

// between writes the journey from one appointment to the next, and the
// free time beside it.
func (pg *page) between(a, b planning.Interview) {
	gap := b.Start - a.End
	if gap < 0 {
		return // held at once, at two desks
	}

	var parts []string

	way := pg.ways(pg.p.PlaceOf(a), pg.p.PlaceOf(b))
	if way > 0 {
		parts = append(parts, pg.w.journey+" "+hours(int(way/time.Minute)))
	}

	if free := gap - way; free >= freeFrom {
		parts = append(parts, pg.w.free+" "+hours(int(free/time.Minute)))
	}

	if len(parts) == 0 {
		return
	}

	pg.raw(`<li class="way">`)
	pg.text(strings.Join(parts, " · "))
	pg.raw("</li>\n")
}

// appointment writes one: when, with whom and where. The page of a
// candidate names whom they meet, the others name the candidate first.
func (pg *page) appointment(v view, iv planning.Interview) {
	var with []string

	for _, h := range iv.Recruiters {
		if h != v.recruiter {
			with = append(with, pg.p.Recruiters[h].Name)
		}
	}

	names := strings.Join(with, ", ")
	if iv.Desk > 0 {
		names = strings.TrimSpace(names + fmt.Sprintf(" (%s %d)", pg.w.desk, iv.Desk))
	}

	pg.raw(`<li><span class="time">`)
	pg.text(planning.Interval{Start: iv.Start, End: iv.End}.String())
	pg.raw(`</span><span class="what"><strong>`)

	if iv.Candidate == v.candidate {
		pg.text(names)
		pg.raw("</strong>")
	} else {
		pg.text(pg.p.Candidates[iv.Candidate].Name)
		pg.raw("</strong>")

		if names != "" {
			pg.raw(` <span class="with">`)

			if len(with) > 0 {
				pg.text(pg.w.with + " ")
			}

			pg.text(names)
			pg.raw("</span>")
		}
	}

	place := whereIs(pg.p, iv)
	if place != "" {
		pg.raw(` <span class="place">`)
		pg.text(place)
		pg.raw("</span>")
	}

	pg.raw("</span></li>\n")
}

// left writes what the schedule leaves of the meetings of the page: those
// to plan later, the guests and the members of the teams who are not there,
// and the optional meetings with a team that were not held.
func (pg *page) left(v view) {
	for _, part := range []struct {
		title    string
		requests []planning.Request
	}{{pg.w.left, pg.rest.later}, {pg.w.guests, pg.rest.guests}, {pg.w.teams, pg.rest.teams}, {pg.w.members, pg.rest.members}} {
		lines := pg.leftLines(v, part.requests)
		if len(lines) == 0 {
			continue
		}

		pg.raw(`<section class="left">` + "\n<h2>")
		pg.text(part.title)
		pg.raw("</h2>\n<ul>\n")

		for _, line := range lines {
			pg.raw("<li><strong>")
			pg.text(line.who)
			pg.raw("</strong>")

			if len(line.with) > 0 {
				pg.raw(` <span class="with">`)
				pg.text(strings.Join(line.with, ", "))
				pg.raw("</span>")
			}

			pg.raw("</li>\n")
		}

		pg.raw("</ul>\n</section>\n")
	}
}

// leftLines are those of requests that the page of v holds. On that of a
// recruiter each candidate is named once, and nobody they ask for besides:
// the other alternatives of a choice are no business of theirs, but that
// there are some is told.
func (pg *page) leftLines(v view, requests []planning.Request) []asked {
	if v.recruiter < 0 {
		return grouped(pg.p, slices.DeleteFunc(slices.Clone(requests), func(req planning.Request) bool { return !v.asked(&req) }), pg.w.oneOf, pg.w.or)
	}

	var own, due, chosen []planning.Request

	for i := range requests {
		switch req := requests[i]; {
		case req.Candidate == v.candidate:
			own = append(own, req)
		case !v.asked(&req):
		case req.Choice > 0:
			chosen = append(chosen, req)
		default:
			due = append(due, req)
		}
	}

	lines := grouped(pg.p, own, pg.w.oneOf, pg.w.or)

	for _, line := range grouped(pg.p, due, pg.w.oneOf, pg.w.or) {
		lines = append(lines, asked{who: line.who})
	}

	for _, line := range grouped(pg.p, chosen, pg.w.oneOf, pg.w.or) {
		if !slices.ContainsFunc(lines, func(l asked) bool { return l.who == line.who }) {
			lines = append(lines, asked{who: line.who, with: []string{pg.w.several}})
		}
	}

	return lines
}

const pageStyle = `
:root{color-scheme:light}
body{font:11pt/1.45 system-ui,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;color:#1b1b1b;background:#fff;max-width:46rem;margin:0 auto;padding:1.5rem 1rem}
h1{font-size:1.7rem;line-height:1.2;margin:0}
.period{margin:.2rem 0 0;color:#555}
h2.who{font-size:1.2rem;margin:1rem 0 0;padding:0;border:0}
nav{margin:1rem 0 0;padding:.6rem .8rem;background:#f2f2f2;border-radius:.4rem}
nav[hidden]{display:none}
select,button{font:inherit;max-width:100%}
h2{font-size:1.05rem;margin:1.5rem 0 .3rem;padding-bottom:.2rem;border-bottom:2px solid #1b1b1b;break-after:avoid}
h2::first-letter,.period::first-letter{text-transform:uppercase}
h2.who::first-letter{text-transform:none}
ul{list-style:none;margin:0;padding:0}
li{display:flex;gap:1rem;padding:.4rem 0;border-bottom:1px solid #ddd;break-inside:avoid}
.time{flex:0 0 6.6rem;font-variant-numeric:tabular-nums;white-space:nowrap}
.what{flex:1;min-width:0;overflow-wrap:anywhere}
.with{color:#444}
.place{display:block;color:#444}
.way{padding:.15rem 0 .15rem 7.6rem;color:#666;font-size:.92em}
.left li{display:block}
@page{margin:15mm}
@media print{body{max-width:none;margin:0;padding:0}nav{display:none}}
`

// pageScript shows the page chosen. The list is hidden until it runs: with
// no script, the page is that of everybody.
const pageScript = `
(function(){
var who=document.getElementById("who"),pages=document.querySelectorAll("main");
function show(){pages.forEach(function(m){m.hidden=m.id!==who.value})}
who.addEventListener("change",show);
document.getElementById("print").addEventListener("click",function(){window.print()});
document.querySelector("nav").hidden=false;
show();
})();
`
