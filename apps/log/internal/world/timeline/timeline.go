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

type Scored struct {
	ItemID int64   `json:"item"`
	Score  float64 `json:"score"`
	Plays  float64 `json:"plays"`
}

type MonthScores struct {
	At     string
	Quiet  Quietness
	Scored []Scored
}

type YearScores struct {
	Year   string
	Scored []Scored
}

type Scores struct {
	Months []MonthScores
	Years  []YearScores
	Peaks  map[int64]string
}

type ScoreInput struct {
	Listening
	Every      []time.Time
	HalfLife   time.Duration
	Now        time.Time
	Candidates func(itemID int64) Eligibility
}

const KeptBeyondTop = 20

type peak struct {
	label string
	score float64
}

type yearSums struct {
	heardMonths int
	byItem      map[int64]float64
}

func Build(in Input) Timeline {
	return Rank(Score(ScoreInput{Listening: in.Listening, Every: in.Every, HalfLife: in.HalfLife, Now: in.Now, Candidates: in.Ranks}), in.Ranks)
}

func Score(in ScoreInput) Scores {
	plays := playedBy(in.Plays, in.Now)
	if len(plays) == 0 {
		return Scores{Months: []MonthScores{}, Years: []YearScores{}, Peaks: map[int64]string{}}
	}
	candidates := eligibilityOf(in.Candidates)
	ends := monthEnds(plays[0].At, in.Now)
	quietness := quietnessOf(in.Every, ends)

	tallies := map[int64]float64{}
	months := make([]MonthScores, 0, len(ends))
	best := map[int64]peak{}
	years := map[string]*yearSums{}
	var yearOrder []string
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
		if quietness[end.label] == Quiet {
			months = append(months, MonthScores{At: end.label, Quiet: Quiet})
			continue
		}
		scores := positiveOf(in.Scores(tallies))
		months = append(months, MonthScores{At: end.label, Quiet: Heard, Scored: kept(scores, in.Scores(playsBetween(plays, end.playsSince, end.through)), candidates)})
		year := end.label[:len(yearLayout)]
		sums, seen := years[year]
		if !seen {
			sums = &yearSums{byItem: map[int64]float64{}}
			years[year] = sums
			yearOrder = append(yearOrder, year)
		}
		sums.heardMonths++
		for item, score := range scores {
			sums.byItem[item] += score
			if score > best[item].score {
				best[item] = peak{label: end.label, score: score}
			}
		}
	}
	scored := Scores{Months: months, Years: yearScoresOf(yearOrder, years, plays, in.Scores, candidates)}
	scored.Peaks = peaksOfKept(scored, best)
	return scored
}

func Rank(s Scores, ranks func(itemID int64) Eligibility) Timeline {
	ranks = eligibilityOf(ranks)
	months := make([]Month, 0, len(s.Months))
	var held []Standing
	for _, m := range s.Months {
		switch m.Quiet {
		case Quiet:
			if held != nil {
				months = append(months, Month{At: m.At, Quiet: Quiet, Top: held})
			}
		case Heard:
			held = topOf(m.Scored, ranks)
			months = append(months, Month{At: m.At, Quiet: Heard, Top: held})
		}
	}
	years := make([]Year, 0, len(s.Years))
	for _, y := range s.Years {
		years = append(years, Year{Year: y.Year, Top: topOf(y.Scored, ranks)})
	}
	peaks := map[int64]string{}
	for _, m := range months {
		namePeaks(peaks, m.Top, s.Peaks)
	}
	for _, y := range years {
		namePeaks(peaks, y.Top, s.Peaks)
	}
	return Timeline{Months: months, Years: years, Peaks: peaks}
}

func namePeaks(peaks map[int64]string, top []Standing, labels map[int64]string) {
	for _, s := range top {
		peaks[s.ItemID] = labels[s.ItemID]
	}
}

func topOf(scored []Scored, ranks func(int64) Eligibility) []Standing {
	top := make([]Standing, 0, min(len(scored), Top))
	for _, s := range scored {
		if len(top) == Top {
			break
		}
		if ranks(s.ItemID) == Ranked {
			top = append(top, Standing{ItemID: s.ItemID, Plays: s.Plays})
		}
	}
	return top
}

func positiveOf(scores map[int64]float64) map[int64]float64 {
	positive := make(map[int64]float64, len(scores))
	for item, score := range scores {
		if score > 0 {
			positive[item] = score
		}
	}
	return positive
}

func kept(scores, plays map[int64]float64, candidates func(int64) Eligibility) []Scored {
	items := slices.SortedFunc(maps.Keys(scores), func(a, b int64) int {
		return cmp.Or(cmp.Compare(scores[b], scores[a]), cmp.Compare(b, a))
	})
	var scored []Scored
	ranking := 0
	for _, item := range items {
		if ranking == Top+KeptBeyondTop {
			break
		}
		if candidates(item) == Ranked {
			ranking++
		}
		scored = append(scored, Scored{ItemID: item, Score: scores[item], Plays: inHundredths(plays[item])})
	}
	return scored
}

func yearScoresOf(order []string, years map[string]*yearSums, plays []Play, scores Scoring, candidates func(int64) Eligibility) []YearScores {
	yearPlays := map[string]map[int64]float64{}
	for _, p := range plays {
		year := p.At.UTC().Format(yearLayout)
		if yearPlays[year] == nil {
			yearPlays[year] = map[int64]float64{}
		}
		yearPlays[year][p.Tally] += p.Plays
	}
	scored := make([]YearScores, 0, len(order))
	for _, year := range order {
		sums := years[year]
		means := make(map[int64]float64, len(sums.byItem))
		for item, sum := range sums.byItem {
			means[item] = sum / float64(sums.heardMonths)
		}
		scored = append(scored, YearScores{Year: year, Scored: kept(means, scores(yearPlays[year]), candidates)})
	}
	return scored
}

func peaksOfKept(s Scores, best map[int64]peak) map[int64]string {
	peaks := map[int64]string{}
	for _, m := range s.Months {
		for _, item := range m.Scored {
			peaks[item.ItemID] = best[item.ItemID].label
		}
	}
	for _, y := range s.Years {
		for _, item := range y.Scored {
			peaks[item.ItemID] = best[item.ItemID].label
		}
	}
	return peaks
}

func playedBy(plays []Play, now time.Time) []Play {
	byTime := func(a, b Play) int { return a.At.Compare(b.At) }
	if slices.IsSortedFunc(plays, byTime) {
		heard, _ := slices.BinarySearchFunc(plays, now.Add(time.Nanosecond), func(p Play, t time.Time) int { return p.At.Compare(t) })
		return plays[:heard]
	}
	sorted := slices.DeleteFunc(slices.Clone(plays), func(p Play) bool { return p.At.After(now) })
	slices.SortStableFunc(sorted, byTime)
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
