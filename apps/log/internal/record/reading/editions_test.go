package reading

import "testing"

func TestReleaseTitleDropsTrailingEditionMarks(t *testing.T) {
	for title, want := range map[string]string{
		"Master of Puppets (Remastered)":                                     "Master of Puppets",
		"Master of Puppets":                                                  "Master of Puppets",
		"The Number of the Beast (1998 Remastered Edition)":                  "The Number of the Beast",
		"The Number of the Beast (2015 Remaster)":                            "The Number of the Beast",
		"In Utero - 20th Anniversary - Deluxe Edition":                       "In Utero",
		"Nevermind [Deluxe Edition]":                                         "Nevermind",
		"Abbey Road (Super Deluxe Edition) [Bonus Tracks]":                   "Abbey Road",
		"Halo (Urbandawn Remix)":                                             "Halo (Urbandawn Remix)",
		"Crystal Castles (II)":                                               "Crystal Castles (II)",
		"Nirvana (International Version)":                                    "Nirvana (International Version)",
		"American Idiot - The Original Broadway Cast Recording":              "American Idiot - The Original Broadway Cast Recording",
		"Alive (Live Edition)":                                               "Alive (Live Edition)",
		"Tron: Legacy (Original Motion Picture Soundtrack) (Deluxe Edition)": "Tron: Legacy (Original Motion Picture Soundtrack)",
		"(Deluxe Edition)":                                                   "(Deluxe Edition)",
		"Delivered (Remastered)":                                             "Delivered",
	} {
		if got := ReleaseTitle(title); got != want {
			t.Errorf("ReleaseTitle(%q) = %q, want %q", title, got, want)
		}
	}
}
