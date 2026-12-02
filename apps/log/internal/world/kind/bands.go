package kind

type Band int

const (
	Acute Band = iota
	OldFaithful
	Visiting
	Sometimes
	Seldom
	Noise
)

const (
	BandsWithFloors = int(Noise)
	BandCount       = BandsWithFloors + 1
)

type Window string

const (
	LastNinetyDays Window = "last-90-days"
	InTotal        Window = "in-total"
)

var BandWindows = [BandsWithFloors]Window{LastNinetyDays, InTotal, LastNinetyDays, InTotal, InTotal}

type BandFloors [BandsWithFloors]float64

type Listens struct {
	Recent, Total float64
}

func (l Listens) in(w Window) float64 {
	if w == LastNinetyDays {
		return l.Recent
	}
	return l.Total
}

func (f BandFloors) BandOf(l Listens) Band {
	for i, floor := range f {
		if l.in(BandWindows[i]) >= floor {
			return Band(i)
		}
	}
	return Noise
}
