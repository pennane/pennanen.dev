package timeline

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"
)

const Top = 10
const QuietBelow = 30

const playsShownPer = 100

const nowPlaysWindow = 30 * 24 * time.Hour

const monthLayout = "2006-01"
const yearLayout = "2006"

type Play struct {
	Tally int64
	At    time.Time
	Plays float64
}

type Scoring func(tallies map[int64]float64) map[int64]float64

func TalliedByItem(tallies map[int64]float64) map[int64]float64 { return tallies }

type Listening struct {
	Plays  []Play
	Scores Scoring
}

type Input struct {
	Listening
	Every    []time.Time
	HalfLife time.Duration
	Now      time.Time
	Ranks    func(itemID int64) Eligibility
}

type Eligibility int

const (
	Ranked Eligibility = iota
	Unranked
)

type Standing struct {
	ItemID int64   `json:"item"`
	Plays  float64 `json:"plays"`
}

type Quietness string

const (
	Heard Quietness = "heard"
	Quiet Quietness = "quiet"
)

type Month struct {
	At    string     `json:"at"`
	Quiet Quietness  `json:"quietness"`
	Top   []Standing `json:"top"`
}

type Year struct {
	Year string     `json:"year"`
	Top  []Standing `json:"top"`
}

type Timeline struct {
	Months []Month          `json:"months"`
	Years  []Year           `json:"years"`
	Peaks  map[int64]string `json:"-"`
}

type monthEnd struct {
	label      string
	at         time.Time
	through    time.Time
	playsSince time.Time
}

type heardMonth struct {
	label  string
	scores map[int64]float64
}

type peak struct {
	label string
	score float64
}

func Build(in Input) Timeline {
	plays := playedBy(in.Plays, in.Now)
	if len(plays) == 0 {
		return Timeline{Months: []Month{}, Years: []Year{}, Peaks: map[int64]string{}}
	}
	ranks := eligibilityOf(in.Ranks)
	ends := monthEnds(plays[0].At, in.Now)
	quietness := quietnessOf(in.Every, ends)

	tallies := map[int64]float64{}
	var months []Month
	var heards []heardMonth
	var held []Standing
	next := 0
	previous := ends[0].at
	for _, end := range ends {
		fade := faded(end.at.Sub(previous), in.HalfLife)
		for tally := range tallies {
			tallies[tally] *= fade
		}
		for ; next < len(plays) && plays[next].At.Before(end.through); next++ {
			p := plays[next]
			tallies[p.Tally] += p.Plays * faded(end.at.Sub(p.At), in.HalfLife)
		}
		previous = end.at
		switch quietness[end.label] {
		case Quiet:
			if held != nil {
				months = append(months, Month{At: end.label, Quiet: Quiet, Top: held})
			}
		case Heard:
			eligible := eligibleOf(in.Scores(tallies), ranks)
			held = ranked(eligible, in.Scores(playsBetween(plays, end.playsSince, end.through)))
			months = append(months, Month{At: end.label, Quiet: Heard, Top: held})
			heards = append(heards, heardMonth{label: end.label, scores: eligible})
		}
	}
	years := yearsOf(heards, plays, in.Scores)
	return Timeline{
		Months: months,
		Years:  years,
		Peaks:  peaksOf(heards, months, years),
	}
}

func playedBy(plays []Play, now time.Time) []Play {
	sorted := slices.DeleteFunc(slices.Clone(plays), func(p Play) bool { return p.At.After(now) })
	slices.SortStableFunc(sorted, func(a, b Play) int { return a.At.Compare(b.At) })
	return sorted
}

func eligibilityOf(ranks func(int64) Eligibility) func(int64) Eligibility {
	known := map[int64]Eligibility{}
	return func(itemID int64) Eligibility {
		if e, seen := known[itemID]; seen {
			return e
		}
		e := ranks(itemID)
		known[itemID] = e
		return e
	}
}

func monthEnds(first, now time.Time) []monthEnd {
	start := monthOf(first)
	var ends []monthEnd
	for {
		end := start.AddDate(0, 1, 0)
		if end.After(now) {
			return append(ends, monthEnd{label: now.UTC().Format(monthLayout), at: now, through: now.Add(time.Nanosecond), playsSince: now.Add(-nowPlaysWindow)})
		}
		ends = append(ends, monthEnd{label: start.Format(monthLayout), at: end, through: end, playsSince: start})
		start = end
	}
}

func monthOf(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func quietnessOf(every []time.Time, ends []monthEnd) map[string]Quietness {
	counts := map[string]int{}
	for _, t := range every {
		counts[t.UTC().Format(monthLayout)]++
	}
	quietness := map[string]Quietness{}
	for _, end := range ends {
		quietness[end.label] = Quiet
		if counts[end.label] >= QuietBelow {
			quietness[end.label] = Heard
		}
	}
	quietness[ends[len(ends)-1].label] = Heard
	return quietness
}

func faded(age, halfLife time.Duration) float64 {
	return math.Pow(0.5, max(age, 0).Hours()/halfLife.Hours())
}

func eligibleOf(scores map[int64]float64, ranks func(int64) Eligibility) map[int64]float64 {
	eligible := map[int64]float64{}
	for item, score := range scores {
		if score > 0 && ranks(item) == Ranked {
			eligible[item] = score
		}
	}
	return eligible
}

func ranked(scores, plays map[int64]float64) []Standing {
	items := slices.SortedFunc(maps.Keys(scores), func(a, b int64) int {
		return cmp.Or(cmp.Compare(scores[b], scores[a]), cmp.Compare(b, a))
	})
	top := make([]Standing, 0, min(len(items), Top))
	for _, item := range items[:min(len(items), Top)] {
		top = append(top, Standing{ItemID: item, Plays: inHundredths(plays[item])})
	}
	return top
}

func yearsOf(heards []heardMonth, plays []Play, scores Scoring) []Year {
	sums := map[string]map[int64]float64{}
	counts := map[string]int{}
	for _, h := range heards {
		year := h.label[:len(yearLayout)]
		if sums[year] == nil {
			sums[year] = map[int64]float64{}
		}
		for item, score := range h.scores {
			sums[year][item] += score
		}
		counts[year]++
	}
	yearPlays := map[string]map[int64]float64{}
	for _, p := range plays {
		year := p.At.UTC().Format(yearLayout)
		if yearPlays[year] == nil {
			yearPlays[year] = map[int64]float64{}
		}
		yearPlays[year][p.Tally] += p.Plays
	}
	years := []Year{}
	for _, year := range slices.Sorted(maps.Keys(sums)) {
		means := map[int64]float64{}
		for item, sum := range sums[year] {
			means[item] = sum / float64(counts[year])
		}
		years = append(years, Year{Year: year, Top: ranked(means, scores(yearPlays[year]))})
	}
	return years
}

func peaksOf(heards []heardMonth, months []Month, years []Year) map[int64]string {
	best := map[int64]peak{}
	for _, h := range heards {
		for item, score := range h.scores {
			if score > best[item].score {
				best[item] = peak{label: h.label, score: score}
			}
		}
	}
	peaks := map[int64]string{}
	tops := make([][]Standing, 0, len(months)+len(years))
	for _, m := range months {
		tops = append(tops, m.Top)
	}
	for _, y := range years {
		tops = append(tops, y.Top)
	}
	for _, top := range tops {
		for _, s := range top {
			peaks[s.ItemID] = best[s.ItemID].label
		}
	}
	return peaks
}

func inHundredths(plays float64) float64 {
	return math.Round(plays*playsShownPer) / playsShownPer
}

func playsBetween(plays []Play, since, through time.Time) map[int64]float64 {
	byTime := func(p Play, t time.Time) int { return p.At.Compare(t) }
	from, _ := slices.BinarySearchFunc(plays, since, byTime)
	to, _ := slices.BinarySearchFunc(plays, through, byTime)
	between := map[int64]float64{}
	for _, p := range plays[from:max(from, to)] {
		between[p.Tally] += p.Plays
	}
	return between
}
