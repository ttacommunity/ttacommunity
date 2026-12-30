// Package ttacards holds the canonical Through the Ages leaders and wonders and validates seat logs.
package ttacards

import (
	"fmt"
	"slices"
)

// Kind distinguishes leaders from wonders.
type Kind string

const (
	KindLeader Kind = "leader"
	KindWonder Kind = "wonder"
)

// Age is a card's Through the Ages era.
type Age string

const (
	AgeA   Age = "A"
	AgeI   Age = "I"
	AgeII  Age = "II"
	AgeIII Age = "III"
)

// Card is one canonical leader or wonder.
type Card struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Age  Age    `json:"age"`
	Kind Kind   `json:"kind"`
}

var ageOrder = map[Age]int{AgeA: 0, AgeI: 1, AgeII: 2, AgeIII: 3}

var catalog = []Card{
	// Age A leaders (12)
	{ID: "alexander_the_great", Name: "Alexander the Great", Age: AgeA, Kind: KindLeader},
	{ID: "aristotle", Name: "Aristotle", Age: AgeA, Kind: KindLeader},
	{ID: "ashoka", Name: "Ashoka", Age: AgeA, Kind: KindLeader},
	{ID: "boudica", Name: "Boudica", Age: AgeA, Kind: KindLeader},
	{ID: "cleopatra", Name: "Cleopatra", Age: AgeA, Kind: KindLeader},
	{ID: "confucius", Name: "Confucius", Age: AgeA, Kind: KindLeader},
	{ID: "hammurabi", Name: "Hammurabi", Age: AgeA, Kind: KindLeader},
	{ID: "hippocrates", Name: "Hippocrates", Age: AgeA, Kind: KindLeader},
	{ID: "homer", Name: "Homer", Age: AgeA, Kind: KindLeader},
	{ID: "julius_caesar", Name: "Julius Caesar", Age: AgeA, Kind: KindLeader},
	{ID: "moses", Name: "Moses", Age: AgeA, Kind: KindLeader},
	{ID: "sun_tzu", Name: "Sun Tzu", Age: AgeA, Kind: KindLeader},

	// Age I leaders (12)
	{ID: "christopher_columbus", Name: "Christopher Columbus", Age: AgeI, Kind: KindLeader},
	{ID: "eleanor_of_aquitaine", Name: "Eleanor of Aquitaine", Age: AgeI, Kind: KindLeader},
	{ID: "frederick_barbarossa", Name: "Frederick Barbarossa", Age: AgeI, Kind: KindLeader},
	{ID: "genghis_khan", Name: "Genghis Khan", Age: AgeI, Kind: KindLeader},
	{ID: "isabella_of_castile", Name: "Isabella of Castile", Age: AgeI, Kind: KindLeader},
	{ID: "jan_zizka", Name: "Jan Žižka", Age: AgeI, Kind: KindLeader},
	{ID: "joan_of_arc", Name: "Joan of Arc", Age: AgeI, Kind: KindLeader},
	{ID: "johannes_gutenberg", Name: "Johannes Gutenberg", Age: AgeI, Kind: KindLeader},
	{ID: "leonardo_da_vinci", Name: "Leonardo da Vinci", Age: AgeI, Kind: KindLeader},
	{ID: "michelangelo", Name: "Michelangelo", Age: AgeI, Kind: KindLeader},
	{ID: "nostradamus", Name: "Nostradamus", Age: AgeI, Kind: KindLeader},
	{ID: "saladin", Name: "Saladin", Age: AgeI, Kind: KindLeader},

	// Age II leaders (12)
	{ID: "alfred_nobel", Name: "Alfred Nobel", Age: AgeII, Kind: KindLeader},
	{ID: "antoni_gaudi", Name: "Antoni Gaudí", Age: AgeII, Kind: KindLeader},
	{ID: "catherine_the_great", Name: "Catherine the Great", Age: AgeII, Kind: KindLeader},
	{ID: "charles_darwin", Name: "Charles Darwin", Age: AgeII, Kind: KindLeader},
	{ID: "isaac_newton", Name: "Isaac Newton", Age: AgeII, Kind: KindLeader},
	{ID: "james_cook", Name: "James Cook", Age: AgeII, Kind: KindLeader},
	{ID: "james_watt", Name: "James Watt", Age: AgeII, Kind: KindLeader},
	{ID: "johann_sebastian_bach", Name: "Johann Sebastian Bach", Age: AgeII, Kind: KindLeader},
	{ID: "maria_theresa", Name: "Maria Theresa", Age: AgeII, Kind: KindLeader},
	{ID: "maximilien_robespierre", Name: "Maximilien Robespierre", Age: AgeII, Kind: KindLeader},
	{ID: "napoleon_bonaparte", Name: "Napoleon Bonaparte", Age: AgeII, Kind: KindLeader},
	{ID: "william_shakespeare", Name: "William Shakespeare", Age: AgeII, Kind: KindLeader},

	// Age III leaders (12)
	{ID: "albert_einstein", Name: "Albert Einstein", Age: AgeIII, Kind: KindLeader},
	{ID: "bill_gates", Name: "Bill Gates", Age: AgeIII, Kind: KindLeader},
	{ID: "charlie_chaplin", Name: "Charlie Chaplin", Age: AgeIII, Kind: KindLeader},
	{ID: "ian_fleming", Name: "Ian Fleming", Age: AgeIII, Kind: KindLeader},
	{ID: "mahatma_gandhi", Name: "Mahatma Gandhi", Age: AgeIII, Kind: KindLeader},
	{ID: "marie_curie", Name: "Marie Curie", Age: AgeIII, Kind: KindLeader},
	{ID: "marlene_dietrich", Name: "Marlene Dietrich", Age: AgeIII, Kind: KindLeader},
	{ID: "nelson_mandela", Name: "Nelson Mandela", Age: AgeIII, Kind: KindLeader},
	{ID: "pierre_de_coubertin", Name: "Pierre de Coubertin", Age: AgeIII, Kind: KindLeader},
	{ID: "sid_meier", Name: "Sid Meier", Age: AgeIII, Kind: KindLeader},
	{ID: "steve_jobs", Name: "Steve Jobs", Age: AgeIII, Kind: KindLeader},
	{ID: "winston_churchill", Name: "Winston Churchill", Age: AgeIII, Kind: KindLeader},

	// Age A wonders (8)
	{ID: "acropolis", Name: "Acropolis", Age: AgeA, Kind: KindWonder},
	{ID: "colosseum", Name: "Colosseum", Age: AgeA, Kind: KindWonder},
	{ID: "colossus", Name: "Colossus", Age: AgeA, Kind: KindWonder},
	{ID: "hanging_gardens", Name: "Hanging Gardens", Age: AgeA, Kind: KindWonder},
	{ID: "library_of_alexandria", Name: "Library of Alexandria", Age: AgeA, Kind: KindWonder},
	{ID: "pyramids", Name: "Pyramids", Age: AgeA, Kind: KindWonder},
	{ID: "roman_roads", Name: "Roman Roads", Age: AgeA, Kind: KindWonder},
	{ID: "stonehenge", Name: "Stonehenge", Age: AgeA, Kind: KindWonder},

	// Age I wonders (8)
	{ID: "forbidden_city", Name: "Forbidden City", Age: AgeI, Kind: KindWonder},
	{ID: "great_wall", Name: "Great Wall", Age: AgeI, Kind: KindWonder},
	{ID: "himeji_castle", Name: "Himeji Castle", Age: AgeI, Kind: KindWonder},
	{ID: "machu_picchu", Name: "Machu Picchu", Age: AgeI, Kind: KindWonder},
	{ID: "silk_road", Name: "Silk Road", Age: AgeI, Kind: KindWonder},
	{ID: "st_peters_basilica", Name: "St. Peter's Basilica", Age: AgeI, Kind: KindWonder},
	{ID: "taj_mahal", Name: "Taj Mahal", Age: AgeI, Kind: KindWonder},
	{ID: "universitas_carolina", Name: "Universitas Carolina", Age: AgeI, Kind: KindWonder},

	// Age II wonders (8)
	{ID: "eiffel_tower", Name: "Eiffel Tower", Age: AgeII, Kind: KindWonder},
	{ID: "harvard_college", Name: "Harvard College", Age: AgeII, Kind: KindWonder},
	{ID: "kremlin", Name: "Kremlin", Age: AgeII, Kind: KindWonder},
	{ID: "louvre", Name: "Louvre", Age: AgeII, Kind: KindWonder},
	{ID: "ocean_liner_service", Name: "Ocean Liner Service", Age: AgeII, Kind: KindWonder},
	{ID: "statue_of_liberty", Name: "Statue of Liberty", Age: AgeII, Kind: KindWonder},
	{ID: "suez_canal", Name: "Suez Canal", Age: AgeII, Kind: KindWonder},
	{ID: "transcontinental_railroad", Name: "Transcontinental Railroad", Age: AgeII, Kind: KindWonder},

	// Age III wonders (8)
	{ID: "empire_state_building", Name: "Empire State Building", Age: AgeIII, Kind: KindWonder},
	{ID: "fast_food_chains", Name: "Fast Food Chains", Age: AgeIII, Kind: KindWonder},
	{ID: "hollywood", Name: "Hollywood", Age: AgeIII, Kind: KindWonder},
	{ID: "international_red_cross", Name: "International Red Cross", Age: AgeIII, Kind: KindWonder},
	{ID: "internet", Name: "Internet", Age: AgeIII, Kind: KindWonder},
	{ID: "manhattan_project", Name: "Manhattan Project", Age: AgeIII, Kind: KindWonder},
	{ID: "space_flight", Name: "Space Flight", Age: AgeIII, Kind: KindWonder},
	{ID: "united_nations", Name: "United Nations", Age: AgeIII, Kind: KindWonder},
}

var skippedCatalog = []Card{
	{ID: "none_leader_a", Name: "No Age A Leader", Age: AgeA, Kind: KindLeader},
	{ID: "none_leader_i", Name: "No Age I Leader", Age: AgeI, Kind: KindLeader},
	{ID: "none_leader_ii", Name: "No Age II Leader", Age: AgeII, Kind: KindLeader},
	{ID: "none_leader_iii", Name: "No Age III Leader", Age: AgeIII, Kind: KindLeader},
	{ID: "none_wonder_a", Name: "No Age A Wonder", Age: AgeA, Kind: KindWonder},
	{ID: "none_wonder_i", Name: "No Age I Wonder", Age: AgeI, Kind: KindWonder},
	{ID: "none_wonder_ii", Name: "No Age II Wonder", Age: AgeII, Kind: KindWonder},
	{ID: "none_wonder_iii", Name: "No Age III Wonder", Age: AgeIII, Kind: KindWonder},
}

var byID = func() map[string]Card {
	m := make(map[string]Card, len(catalog))
	for _, c := range catalog {
		m[c.ID] = c
	}
	return m
}()

var skippedByID = func() map[string]Card {
	m := make(map[string]Card, len(skippedCatalog))
	for _, c := range skippedCatalog {
		m[c.ID] = c
	}
	return m
}()

// All returns a copy of the canonical leader and wonder catalog.
func All() []Card {
	return slices.Clone(catalog)
}

// SkippedCards returns a copy of the synthetic "no card of this type and age" entries used in stats.
func SkippedCards() []Card {
	return slices.Clone(skippedCatalog)
}

// Lookup finds a real card by its canonical ID.
func Lookup(id string) (Card, bool) {
	c, ok := byID[id]
	return c, ok
}

// LookupStatCard finds a real or synthetic skipped card by ID for stats and detail queries.
func LookupStatCard(id string) (Card, bool) {
	if c, ok := byID[id]; ok {
		return c, true
	}
	c, ok := skippedByID[id]
	return c, ok
}

// IsSkipped reports whether id is a synthetic "no card of this type and age" stats entry.
func IsSkipped(id string) bool {
	_, ok := skippedByID[id]
	return ok
}

// AgeRank returns the chronological order of age (A=0, I=1, II=2, III=3).
func AgeRank(age Age) int {
	return ageOrder[age]
}

// ValidateLeaders checks that every ID is a known leader with at most one per age, and returns them ordered by age.
func ValidateLeaders(ids []string) ([]string, error) {
	seen := map[string]bool{}
	ages := map[Age]string{}
	out := make([]Card, 0, len(ids))
	for _, id := range ids {
		c, ok := byID[id]
		if !ok || c.Kind != KindLeader {
			return nil, fmt.Errorf("unknown leader %q", id)
		}
		if seen[id] {
			return nil, fmt.Errorf("duplicate leader %q", id)
		}
		if prev, taken := ages[c.Age]; taken {
			return nil, fmt.Errorf("two Age %s leaders (%s, %s)", c.Age, prev, c.ID)
		}
		seen[id] = true
		ages[c.Age] = c.ID
		out = append(out, c)
	}
	return sortedIDs(out), nil
}

// ValidateWonders checks that every ID is a known wonder without duplicates, and returns them ordered by age then name.
func ValidateWonders(ids []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]Card, 0, len(ids))
	for _, id := range ids {
		c, ok := byID[id]
		if !ok || c.Kind != KindWonder {
			return nil, fmt.Errorf("unknown wonder %q", id)
		}
		if seen[id] {
			return nil, fmt.Errorf("duplicate wonder %q", id)
		}
		seen[id] = true
		out = append(out, c)
	}
	return sortedIDs(out), nil
}

func sortedIDs(cards []Card) []string {
	slices.SortFunc(cards, func(a, b Card) int {
		if ageOrder[a.Age] != ageOrder[b.Age] {
			return ageOrder[a.Age] - ageOrder[b.Age]
		}
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	ids := make([]string, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
	}
	return ids
}
