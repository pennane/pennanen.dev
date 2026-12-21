package timeline

import (
	"math"
	"reflect"
	"slices"
	"testing"
	"time"
)

const thirtyDays = 30 * 24 * time.Hour

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func played(itemID int64, when string, count int) []Play {
	plays := make([]Play, count)
	for i := range plays {
		plays[i] = Play{Tally: itemID, At: at(when), Plays: 1}
	}
	return plays
}

func everyRanks(int64) Eligibility { return Ranked }

func heard(now string, groups ...[]Play) Input {
	in := Input{Listening: Listening{Scores: TalliedByItem}, HalfLife: thirtyDays, Now: at(now), Ranks: everyRanks}
	for _, g := range groups {
		in.Plays = append(in.Plays, g...)
		for _, p := range g {
			in.Every = append(in.Every, p.At)
		}
	}
	return in
}

func ids(top []Standing) []int64 {
	out := make([]int64, len(top))
	for i, s := range top {
		out[i] = s.ItemID
	}
	return out
}

func plays(top []Standing) []float64 {
	out := make([]float64, len(top))
	for i, s := range top {
		out[i] = s.Plays
	}
	return out
}

func TestBuildScoresDecayToEachMonthEnd(t *testing.T) {
	got := Build(heard("2020-02-29T00:00:00Z",
		played(1, "2020-01-01T00:00:00Z", 40),
		played(2, "2020-01-31T00:00:00Z", 30),
	))
	if got.Months[0].At != "2020-01" {
		t.Fatalf("first month = %q, want 2020-01", got.Months[0].At)
	}
	top := got.Months[0].Top
	if !slices.Equal(ids(top), []int64{2, 1}) {
		t.Fatalf("top = %v, want [2 1]", ids(top))
	}
	if !slices.Equal(plays(top), []float64{30, 40}) {
		t.Fatalf("plays = %v, want [30 40]", plays(top))
	}
}

func TestBuildQuietMonthHoldsThePreviousTop(t *testing.T) {
	got := Build(heard("2020-03-31T12:00:00Z",
		played(1, "2020-01-10T00:00:00Z", 30),
		played(2, "2020-02-10T00:00:00Z", 5),
		played(2, "2020-03-10T00:00:00Z", 30),
	))
	if len(got.Months) != 3 {
		t.Fatalf("months = %d, want 3", len(got.Months))
	}
	if got.Months[0].Quiet != Heard || got.Months[1].Quiet != Quiet || got.Months[2].Quiet != Heard {
		t.Fatalf("quietness = %s %s %s, want heard quiet heard", got.Months[0].Quiet, got.Months[1].Quiet, got.Months[2].Quiet)
	}
	if !slices.Equal(got.Months[1].Top, got.Months[0].Top) {
		t.Fatalf("quiet top = %v, want %v", got.Months[1].Top, got.Months[0].Top)
	}
}

func TestBuildStartsAtTheFirstHeardMonth(t *testing.T) {
	got := Build(heard("2020-01-31T00:00:00Z",
		played(1, "2019-12-10T00:00:00Z", 3),
		played(1, "2020-01-10T00:00:00Z", 30),
	))
	if got.Months[0].At != "2020-01" {
		t.Fatalf("first month = %q, want 2020-01", got.Months[0].At)
	}
}

func TestBuildLastPointIsNowAndNeverQuiet(t *testing.T) {
	got := Build(heard("2020-02-10T00:00:00Z",
		played(1, "2020-01-01T00:00:00Z", 30),
		played(2, "2020-02-09T00:00:00Z", 2),
	))
	last := got.Months[len(got.Months)-1]
	if last.At != "2020-02" || last.Quiet != Heard {
		t.Fatalf("last = %s %s, want 2020-02 heard", last.At, last.Quiet)
	}
	if !slices.Equal(ids(last.Top), []int64{1, 2}) {
		t.Fatalf("last top = %v, want [1 2]", ids(last.Top))
	}
	if !slices.Equal(plays(last.Top), []float64{0, 2}) {
		t.Fatalf("last plays = %v, want [0 2]", plays(last.Top))
	}
}

func TestBuildLastPointLeavesOutPlaysAfterNow(t *testing.T) {
	got := Build(heard("2020-01-20T00:00:00Z",
		played(1, "2020-01-10T00:00:00Z", 30),
		played(2, "2020-01-25T00:00:00Z", 40),
	))
	if !slices.Equal(ids(got.Months[0].Top), []int64{1}) {
		t.Fatalf("top = %v, want [1]", ids(got.Months[0].Top))
	}
}

func TestBuildLeavesOutUnrankedAndBreaksTiesByHighestID(t *testing.T) {
	in := heard("2020-01-31T00:00:00Z",
		played(5, "2020-01-10T00:00:00Z", 10),
		played(6, "2020-01-10T00:00:00Z", 10),
		played(7, "2020-01-10T00:00:00Z", 10),
	)
	in.Ranks = func(itemID int64) Eligibility {
		if itemID == 6 {
			return Unranked
		}
		return Ranked
	}
	got := Build(in)
	if !slices.Equal(ids(got.Months[0].Top), []int64{7, 5}) {
		t.Fatalf("top = %v, want [7 5]", ids(got.Months[0].Top))
	}
	if _, peaked := got.Peaks[6]; peaked {
		t.Fatalf("unranked item 6 has a peak")
	}
}

func TestBuildTopHoldsAtMostTenAndFewerWhenFewerScore(t *testing.T) {
	var many [][]Play
	for id := int64(1); id <= 12; id++ {
		many = append(many, played(id, "2020-01-10T00:00:00Z", 3))
	}
	if got := Build(heard("2020-01-31T00:00:00Z", many...)); len(got.Months[0].Top) != Top {
		t.Fatalf("top of 12 = %d, want %d", len(got.Months[0].Top), Top)
	}
	few := Build(heard("2020-01-31T00:00:00Z",
		played(1, "2020-01-10T00:00:00Z", 10),
		played(2, "2020-01-10T00:00:00Z", 10),
		played(3, "2020-01-10T00:00:00Z", 10),
	))
	if len(few.Months[0].Top) != 3 {
		t.Fatalf("top of 3 = %d, want 3", len(few.Months[0].Top))
	}
}

func TestBuildYearsRankByAverageScoreOverHeardMonths(t *testing.T) {
	got := Build(heard("2020-03-31T00:00:00Z",
		played(1, "2019-12-10T00:00:00Z", 3),
		played(1, "2020-01-31T00:00:00Z", 40),
		played(2, "2020-02-15T00:00:00Z", 5),
		played(2, "2020-03-01T00:00:00Z", 30),
	))
	if !slices.Equal(ids(got.Months[len(got.Months)-1].Top), []int64{2, 1}) {
		t.Fatalf("last month top = %v, want [2 1]", ids(got.Months[len(got.Months)-1].Top))
	}
	if len(got.Years) != 1 || got.Years[0].Year != "2020" {
		t.Fatalf("years = %+v, want only 2020", got.Years)
	}
	if !slices.Equal(ids(got.Years[0].Top), []int64{1, 2}) {
		t.Fatalf("2020 top = %v, want [1 2]", ids(got.Years[0].Top))
	}
	if !slices.Equal(plays(got.Years[0].Top), []float64{40, 35}) {
		t.Fatalf("2020 plays = %v, want [40 35]", plays(got.Years[0].Top))
	}
}

func TestBuildPeakIsTheMonthOfTheHighestScore(t *testing.T) {
	got := Build(heard("2020-03-31T00:00:00Z",
		played(1, "2020-01-01T00:00:00Z", 30),
		played(1, "2020-03-01T00:00:00Z", 60),
	))
	if got.Peaks[1] != "2020-03" {
		t.Fatalf("peak = %q, want 2020-03", got.Peaks[1])
	}
}

func TestBuildAlbumPlaysAreWeighted(t *testing.T) {
	in := heard("2020-01-31T00:00:00Z", played(1, "2020-01-10T00:00:00Z", 30))
	for i := range in.Plays {
		in.Plays[i].Plays = 0.1
	}
	got := Build(in)
	if math.Abs(got.Months[0].Top[0].Plays-3) > 1e-9 {
		t.Fatalf("full listens = %v, want 3", got.Months[0].Top[0].Plays)
	}
}

func TestBuildWithoutPlaysIsEmpty(t *testing.T) {
	got := Build(Input{HalfLife: thirtyDays, Now: at("2020-01-31T00:00:00Z"), Ranks: everyRanks})
	if got.Months == nil || got.Years == nil || got.Peaks == nil || len(got.Months) != 0 {
		t.Fatalf("empty = %+v, want empty non-nil", got)
	}
}

func TestBuildRoundsPlaysToHundredths(t *testing.T) {
	in := heard("2020-01-31T00:00:00Z", played(1, "2020-01-10T00:00:00Z", 31))
	for i := range in.Plays {
		in.Plays[i].Plays = 1.0 / 3
	}
	got := Build(in)
	if month := got.Months[0].Top[0].Plays; month != 10.33 {
		t.Errorf("month plays = %v, want 10.33", month)
	}
	if year := got.Years[0].Top[0].Plays; year != 10.33 {
		t.Errorf("year plays = %v, want 10.33", year)
	}
}

func TestBuildAnItemOnlyInAYearTopHasAPeak(t *testing.T) {
	const steady int64 = 99
	var groups [][]Play
	for id := int64(1); id <= 10; id++ {
		groups = append(groups, played(id, "2020-01-31T00:00:00Z", 10), played(id+10, "2020-02-28T00:00:00Z", 10))
	}
	groups = append(groups, played(steady, "2020-01-31T00:00:00Z", 9), played(steady, "2020-02-28T00:00:00Z", 5))
	got := Build(heard("2020-02-29T00:00:00Z", groups...))
	for _, m := range got.Months {
		if slices.Contains(ids(m.Top), steady) {
			t.Fatalf("%s top = %v, want the steady item left out", m.At, ids(m.Top))
		}
	}
	if !slices.Contains(ids(got.Years[0].Top), steady) {
		t.Fatalf("2020 top = %v, want the steady item", ids(got.Years[0].Top))
	}
	if got.Peaks[steady] != "2020-02" {
		t.Errorf("peak = %q, want 2020-02", got.Peaks[steady])
	}
}

func TestBuildNowCountsThePlaysOfTheLastThirtyDays(t *testing.T) {
	got := Build(heard("2020-02-10T00:00:00Z",
		played(1, "2020-01-05T00:00:00Z", 30),
		played(2, "2020-01-25T00:00:00Z", 40),
		played(3, "2020-02-09T00:00:00Z", 2),
	))
	last := got.Months[len(got.Months)-1]
	if !slices.Equal(ids(last.Top), []int64{2, 1, 3}) {
		t.Fatalf("now top = %v, want [2 1 3]", ids(last.Top))
	}
	if !slices.Equal(plays(last.Top), []float64{40, 0, 2}) {
		t.Errorf("now plays = %v, want [40 0 2]", plays(last.Top))
	}
	if !slices.Equal(plays(got.Months[0].Top), []float64{40, 30}) {
		t.Errorf("january plays = %v, want [40 30]", plays(got.Months[0].Top))
	}
}

func TestBuildRanksItemsScoredFromTheirTallies(t *testing.T) {
	fewest := func(tallies map[int64]float64) map[int64]float64 {
		return map[int64]float64{9: min(tallies[1], tallies[2])}
	}
	in := heard("2020-01-31T00:00:00Z", played(1, "2020-01-10T00:00:00Z", 30), played(2, "2020-01-10T00:00:00Z", 50))
	in.Scores = fewest
	got := Build(in)
	if !slices.Equal(ids(got.Months[0].Top), []int64{9}) || !slices.Equal(plays(got.Months[0].Top), []float64{30}) {
		t.Fatalf("top = %+v, want item 9 at 30 plays", got.Months[0].Top)
	}
	if !slices.Equal(plays(got.Years[0].Top), []float64{30}) {
		t.Fatalf("year top = %+v", got.Years[0].Top)
	}
}

func manyHeard(now string, when string, items int) Input {
	var groups [][]Play
	for item := 1; item <= items; item++ {
		groups = append(groups, played(int64(item), when, item))
	}
	return heard(now, groups...)
}

func scoreInputOf(in Input, candidates func(int64) Eligibility) ScoreInput {
	return ScoreInput{Listening: in.Listening, Every: in.Every, HalfLife: in.HalfLife, Now: in.Now, Candidates: candidates}
}

func allBut(hidden int64) func(int64) Eligibility {
	return func(itemID int64) Eligibility {
		if itemID == hidden {
			return Unranked
		}
		return Ranked
	}
}

func TestRankAfterAnEligibilityEditMatchesBuildWithIt(t *testing.T) {
	in := manyHeard("2020-02-29T00:00:00Z", "2020-01-15T00:00:00Z", 60)
	cases := map[string]struct{ scoredWith, rankedWith func(int64) Eligibility }{
		"hiding the top item":   {scoredWith: everyRanks, rankedWith: allBut(60)},
		"showing a hidden item": {scoredWith: allBut(60), rankedWith: everyRanks},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			edited := in
			edited.Ranks = c.rankedWith
			got := Rank(Score(scoreInputOf(in, c.scoredWith)), c.rankedWith)
			if want := Build(edited); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestScoreKeepsSomeCandidatesBeyondTheTopOfEachPeriod(t *testing.T) {
	got := Score(scoreInputOf(manyHeard("2020-01-31T00:00:00Z", "2020-01-15T00:00:00Z", 100), everyRanks))
	if n := len(got.Months[0].Scored); n != Top+KeptBeyondTop {
		t.Fatalf("month kept %d, want %d", n, Top+KeptBeyondTop)
	}
	if n := len(got.Years[0].Scored); n != Top+KeptBeyondTop {
		t.Fatalf("year kept %d, want %d", n, Top+KeptBeyondTop)
	}
}
