package entry

import (
	"fmt"
	"strings"
)

// shownPlaces is how many places an assumption's text names.
const shownPlaces = 3

// PlacesText writes the places an assumption rests on for its text: at most
// three, then how many more there are, since one object can have dozens.
func PlacesText(places []string) string {
	if len(places) <= shownPlaces {
		return strings.Join(places, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(places[:shownPlaces], ", "), len(places)-shownPlaces)
}

// AllPlaces is the full list where PlacesText shortens it, for the field
// beside the text; nil where the text names every place.
func AllPlaces(places []string) []string {
	if len(places) <= shownPlaces {
		return nil
	}
	return places
}
