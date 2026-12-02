package kind

import "testing"

func TestBandsFollowTheFirstFloorThatHolds(t *testing.T) {
	artist := BandFloors{20, 300, 3, 30, 5}
	album := BandFloors{2, 10, 0.5, 2, 0.5}
	for _, c := range []struct {
		floors BandFloors
		l      Listens
		want   Band
	}{
		{artist, Listens{20, 20}, Acute}, {artist, Listens{19, 300}, OldFaithful}, {artist, Listens{3, 10}, Visiting},
		{artist, Listens{0, 30}, Sometimes}, {artist, Listens{0, 5}, Seldom}, {artist, Listens{2, 4}, Noise},
		{album, Listens{2, 2}, Acute}, {album, Listens{0.5, 0.5}, Visiting}, {album, Listens{0, 0.4}, Noise},
	} {
		if got := c.floors.BandOf(c.l); got != c.want {
			t.Errorf("%v of %+v = %v, want %v", c.floors, c.l, got, c.want)
		}
	}
}

func TestMusicKindsHaveDefaultBandFloors(t *testing.T) {
	for name, want := range map[string]BandFloors{Artist: {20, 300, 3, 30, 5}, Album: {2, 10, 0.5, 2, 0.5}} {
		k, _ := Get(name)
		if got := k.DefaultListening.BandFloors; got != want {
			t.Errorf("%s floors = %v, want %v", name, got, want)
		}
	}
}
