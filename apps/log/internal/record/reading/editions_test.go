package reading

import "testing"

func TestReleaseTitleDropsTrailingEditionMarks(t *testing.T) {
	for title, want := range map[string]string{
		"Master of Puppets (Remastered)":                                     "Master of Puppets",
		"Master of Puppets":                                                  "Master of Puppets",
		"Blue Lines (2012 Mix/Master)":                                       "Blue Lines",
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
		"Fearless (Taylor's Version)":                                        "Fearless (Taylor's Version)",
		"Unplugged (Acoustic Version)":                                       "Unplugged (Acoustic Version)",
		"Unplugged (Instrumental Version)":                                   "Unplugged (Instrumental Version)",
		"Unplugged (Demo Version)":                                           "Unplugged (Demo Version)",
		"Unplugged (Orchestral Version)":                                     "Unplugged (Orchestral Version)",
		"Unplugged (A Cappella Version)":                                     "Unplugged (A Cappella Version)",
		"Unplugged (Karaoke Version)":                                        "Unplugged (Karaoke Version)",
		"Unplugged (Session Version)":                                        "Unplugged (Session Version)",
		"Unplugged (Commentary Version)":                                     "Unplugged (Commentary Version)",
		"Hamilton (Original Cast Version)":                                   "Hamilton (Original Cast Version)",
		"Delivered (Remastered)":                                             "Delivered",
	} {
		if got := ReleaseTitle(title); got != want {
			t.Errorf("ReleaseTitle(%q) = %q, want %q", title, got, want)
		}
	}
}
