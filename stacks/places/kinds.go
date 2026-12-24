package places

import (
	"slices"
	"strings"
	"unicode"
)

// kind is one thing a person can look for. Its words are what people call it; its match is a closed list of the map's own classes, so neither the owner nor a
// model ever writes a query.
type kind struct {
	id, label string
	// group is the heading the page lists the kind under.
	group string
	// unnamed keeps places that have no name: a toilet or a car park is useful without one.
	unnamed bool
	// famous puts the best known first; the others are listed nearest first.
	famous bool
	words  []string
	// match lists "class" or "class/subclass" of the map's points of interest.
	match []string
	// tags are what OpenStreetMap calls a thing the map's tiles leave out, "key:value"; those come from the name search (tagged). It lists only what has a name.
	tags []string
}

// The headings of the kinds, in the order the page shows them.
const (
	groupSee    = "See and do"
	groupEat    = "Food and drink"
	groupShops  = "Shops"
	groupDrive  = "Car"
	groupTravel = "Getting around"
	groupPost   = "Post and parcels"
	groupNeeds  = "Everyday"
)

// firstQuick are the quick searches of an owner who chose none.
var firstQuick = []string{kindInteresting, "food", "cafes", "outdoors", "groceries", "parking"}

// kindInteresting is what "around me" means when nothing else is asked.
const kindInteresting = "interesting"

// worldFamous is the number of languages from which a place that is not usually a sight (a church, a cemetery, a library) counts as one.
const worldFamous = 5

var sights = []string{"attraction", "museum", "castle", "monument", "art_gallery/gallery", "zoo", "aquarium", "theme_park", "park", "stadium"}

// mayBeSights are of interest only when they are well known.
var mayBeSights = []string{"place_of_worship", "cemetery", "garden", "art_gallery", "theatre", "library/library", "college", "town_hall", "music"}

var kinds = []kind{
	{id: kindInteresting, group: groupSee, label: "Interesting", famous: true, match: sights,
		words: []string{"interesting", "interesting place", "thing to do", "thing to see", "place to visit", "place", "sight", "sightseeing", "attraction", "tourist attraction", "landmark", "highlight", "anything", "everything", "what is interesting", "what is around", "fun", "poi", "point of interest"}},
	{id: "outdoors", group: groupSee, label: "Parks and outdoors", match: []string{"park", "garden", "attraction/viewpoint", "playground", "campsite/picnic_site", "picnic_site", "nature_reserve"},
		words: []string{"outdoor", "parks and outdoors", "nature", "green space", "walk"}},
	{id: "culture", group: groupSee, label: "Museums and culture", match: []string{"museum", "art_gallery/gallery", "theatre", "cinema", "music", "library/library", "castle", "monument"},
		words: []string{"culture", "museums and culture", "art", "history", "historic", "historic place"}},
	{id: "food", group: groupEat, label: "Food", match: []string{"restaurant", "fast_food"},
		words: []string{"food", "restaurant", "place to eat", "eat", "lunch", "dinner", "takeaway", "fast food"}},
	{id: "cafes", group: groupEat, label: "Cafés and bakeries", match: []string{"cafe", "bakery", "ice_cream"},
		words: []string{"cafe", "café", "coffee", "coffee shop", "tea", "bakery", "breakfast", "cafés and bakeries", "ice cream"}},
	{id: "drinks", group: groupEat, label: "Pubs and bars", match: []string{"beer", "bar"},
		words: []string{"pub", "bar", "beer", "drink", "nightlife", "pubs and bar"}},
	{id: "groceries", group: groupShops, label: "Groceries", match: []string{"grocery", "shop/convenience", "butcher", "shop/greengrocer"},
		words: []string{"grocery", "supermarket", "convenience store", "food shop"}},
	{id: "handy", group: groupNeeds, label: "Handy", unnamed: true, match: []string{"toilets", "atm", "drinking_water", "pharmacy", "post/post_office", "fuel"},
		words: []string{"handy", "practical", "useful"}},

	{id: "museum", group: groupSee, label: "Museum", match: []string{"museum"}, words: []string{"museum"}},
	{id: "gallery", group: groupSee, label: "Gallery", match: []string{"art_gallery"}, words: []string{"gallery", "art gallery", "artwork", "street art"}},
	{id: "theatre", group: groupSee, label: "Theatre", match: []string{"theatre", "music"}, words: []string{"theatre", "theater", "concert hall", "live music"}},
	{id: "cinema", group: groupSee, label: "Cinema", match: []string{"cinema"}, words: []string{"cinema", "movie", "movie theater", "film"}},
	{id: "castle", group: groupSee, label: "Castle", match: []string{"castle"}, words: []string{"castle", "ruin", "fort", "palace"}},
	{id: "monument", group: groupSee, label: "Monument", match: []string{"monument"}, words: []string{"monument", "memorial", "statue"}},
	{id: "park", group: groupSee, label: "Park", match: []string{"park"}, words: []string{"park"}},
	{id: "garden", group: groupSee, label: "Garden", match: []string{"garden"}, words: []string{"garden"}},
	{id: "viewpoint", group: groupSee, label: "Viewpoint", unnamed: true, match: []string{"attraction/viewpoint"}, words: []string{"viewpoint", "view", "lookout"}},
	{id: "playground", group: groupSee, label: "Playground", unnamed: true, match: []string{"playground"}, words: []string{"playground", "kids", "for children"}},
	{id: "zoo", group: groupSee, label: "Zoo", match: []string{"zoo", "aquarium"}, words: []string{"zoo", "aquarium"}},
	{id: "worship", group: groupSee, label: "Place of worship", match: []string{"place_of_worship"}, words: []string{"church", "mosque", "synagogue", "temple", "cathedral", "place of worship"}},
	{id: "library", group: groupSee, label: "Library", match: []string{"library/library"}, words: []string{"library"}},
	{id: "books", group: groupShops, label: "Bookshop", match: []string{"library/books"}, words: []string{"bookshop", "book shop", "bookstore", "book"}},
	{id: "hotel", group: groupSee, label: "Place to stay", match: []string{"lodging", "campsite"}, words: []string{"hotel", "hostel", "guest house", "accommodation", "place to stay", "campsite", "camping"}},
	{id: "pharmacy", group: groupNeeds, label: "Pharmacy", match: []string{"pharmacy"}, words: []string{"pharmacy", "chemist", "drugstore"}},
	{id: "health", group: groupNeeds, label: "Health", match: []string{"hospital", "doctors", "dentist"}, words: []string{"hospital", "doctor", "dentist", "clinic", "gp"}},
	{id: "money", group: groupNeeds, label: "Bank or cash machine", unnamed: true, match: []string{"atm", "bank"}, words: []string{"atm", "bank", "cash", "cash machine", "cashpoint"}},
	{id: "post", group: groupPost, label: "Post office", match: []string{"post/post_office"}, words: []string{"post office"}},
	{id: "toilets", group: groupNeeds, label: "Toilets", unnamed: true, match: []string{"toilets"}, words: []string{"toilet", "wc", "restroom", "bathroom"}},
	{id: "water", group: groupNeeds, label: "Drinking water", unnamed: true, match: []string{"drinking_water"}, words: []string{"drinking water", "water fountain", "water"}},
	{id: "parking", group: groupDrive, label: "Parking", unnamed: true, match: []string{"parking"}, words: []string{"parking", "car park"}},
	{id: "fuel", group: groupDrive, label: "Fuel", unnamed: true, match: []string{"fuel/fuel"}, words: []string{"fuel", "petrol", "petrol station", "gas station"}},
	{id: "charging", group: groupDrive, label: "Charging", unnamed: true, match: []string{"fuel/charging_station"}, words: []string{"charging", "charging station", "charging point", "ev charger", "charger"}},
	{id: "station", group: groupTravel, label: "Station", match: []string{"railway"}, words: []string{"station", "train", "train station", "railway station", "metro", "subway", "tram", "underground"}},
	{id: "bus", group: groupTravel, label: "Bus stop", match: []string{"bus"}, words: []string{"bus", "bus stop", "bus station"}},
	{id: "bikes", group: groupTravel, label: "Bike rental", unnamed: true, match: []string{"bicycle_rental", "bicycle"}, words: []string{"bike", "bike rental", "bike shop", "bicycle"}},
	{id: "sport", group: groupSee, label: "Sport", match: []string{"sports_centre", "stadium", "swimming_pool", "swimming", "pitch", "golf", "ice_rink"}, words: []string{"sport", "gym", "sports centre", "swimming", "swimming pool", "pool", "stadium", "tennis"}},
	{id: "shops", group: groupShops, label: "Shop", match: []string{"shop", "clothing_store", "alcohol_shop", "grocery", "butcher", "library/books"}, words: []string{"shop", "store", "shopping", "clothes"}},
	{id: "hairdresser", group: groupNeeds, label: "Hairdresser", match: []string{"hairdresser"}, words: []string{"hairdresser", "barber"}},
	{id: "garage", group: groupDrive, label: "Car repair", match: []string{"car/car_repair"}, words: []string{"garage", "car repair", "mechanic", "mot", "car service", "car garage"}},
	{id: "tyres", group: groupDrive, label: "Tyres", tags: []string{"shop:tyres"}, words: []string{"tyre", "tire", "tyre shop", "tire shop", "tyre garage", "car tyre", "car tyres garage", "puncture"}},
	{id: "parts", group: groupDrive, label: "Car parts", match: []string{"car/car_parts"}, words: []string{"part", "car part", "car accessory"}},
	{id: "carwash", group: groupDrive, label: "Car wash", tags: []string{"amenity:car_wash"}, words: []string{"car wash", "hand car wash"}},
	{id: "postbox", group: groupPost, label: "Post boxes", unnamed: true, match: []string{"post/post_box"}, words: []string{"post box", "postbox", "letter box", "letterbox", "mailbox", "mail box", "post drop box", "pillar box"}},
	{id: "lockers", group: groupPost, label: "Parcel lockers", unnamed: true, match: []string{"post/parcel_locker"}, words: []string{"parcel locker", "locker", "drop box", "parcel drop box", "parcel box", "parcel drop", "pickup locker", "collection point"}},
	{id: "depot", group: groupPost, label: "Parcel depots", tags: []string{"amenity:post_depot"}, words: []string{"parcel depot", "post depot", "depot", "delivery office", "sorting office", "courier"}},
	{id: "recycling", group: groupNeeds, label: "Recycling", unnamed: true, match: []string{"recycling"}, words: []string{"recycling", "recycling centre", "recycling bin", "tip", "bottle bank"}},
	{id: "vet", group: groupNeeds, label: "Vets", match: []string{"veterinary"}, words: []string{"vet", "veterinary", "animal hospital"}},
	{id: "laundry", group: groupNeeds, label: "Laundry", match: []string{"laundry"}, words: []string{"laundry", "launderette", "laundrette", "dry cleaner", "dry cleaning"}},
	{id: "police", group: groupNeeds, label: "Police", match: []string{"police"}, words: []string{"police", "police station"}},
	{id: "diy", group: groupShops, label: "DIY and hardware", match: []string{"shop/doityourself", "shop/hardware", "shop/paint"}, words: []string{"diy", "hardware", "hardware store", "hardware shop", "diy and hardware", "tool shop"}},
	{id: "phones", group: groupShops, label: "Phones and electronics", match: []string{"shop/mobile_phone", "shop/electronics", "shop/computer"}, words: []string{"electronic", "phone", "phone shop", "phone repair", "computer shop", "phones and electronic"}},
}

func kindByID(id string) (kind, bool) {
	at := slices.IndexFunc(kinds, func(k kind) bool { return k.id == id })
	if at < 0 {
		return kind{}, false
	}
	return kinds[at], true
}

// has says whether the kind covers a place of the map.
func (k kind) has(p poi) bool {
	if p.Name == "" && !k.unnamed {
		return false
	}
	if matches(k.match, p) {
		return true
	}
	return k.id == kindInteresting && p.Languages >= worldFamous && matches(mayBeSights, p)
}

// covers says the same of a place found by its name, which has OpenStreetMap's own word and not the map's class.
func (k kind) covers(f Found) bool {
	if slices.ContainsFunc(k.tags, func(t string) bool { return strings.HasSuffix(t, ":"+f.value) }) {
		return true
	}
	return slices.ContainsFunc(k.match, func(m string) bool {
		class, subclass, _ := strings.Cut(m, "/")
		return f.value == class || f.value == subclass || (class == "beer" && f.value == "pub")
	})
}

func matches(list []string, p poi) bool {
	return slices.Contains(list, p.Class) || slices.Contains(list, p.Class+"/"+p.Subclass)
}

// wanted says whether any kind could ever show p, so the many bins, bollards and gates of a city tile are not kept.
func wanted(p poi) bool { return slices.ContainsFunc(kinds, func(k kind) bool { return k.has(p) }) }

// filler are words of a request that say nothing about what is looked for.
var filler = []string{"or", "and", "the", "a", "an", "some", "any", "good", "best", "nice", "great", "popular", "me", "my", "near", "nearby", "nearest", "closest", "around", "here", "local", "find", "show", "area", "within", "walking", "distance", "are", "there", "in", "of", "please", "location"}

// spellings are names people write in another way than the map does.
var spellings = strings.NewReplacer("parcel force", "parcelforce")

// kindFor reads what a person or a model asked for. exact is true when the words are a kind's own; otherwise the kind is only the general thing the words
// contain, and rest is what is left to look for by name ("thai restaurant" is a restaurant called something with "thai").
func kindFor(what string) (k kind, rest string, exact bool) {
	words := requestWords(spellings.Replace(strings.ToLower(what)))
	if len(words) == 0 {
		k, _ = kindByID(kindInteresting)
		return k, "", true
	}
	rest = strings.Join(words, " ")
	if k, ok := kindByID(rest); ok {
		return k, rest, true
	}
	best, named := 0, []string(nil)
	for _, candidate := range kinds {
		for _, name := range append([]string{candidate.label}, candidate.words...) {
			part := requestWords(name)
			switch {
			case indexOf(words, part) < 0:
			case len(part) == len(words):
				return candidate, rest, true
			case len(part) > best:
				k, best, named = candidate, len(part), part
			}
		}
	}
	if at := indexOf(words, named); at >= 0 {
		rest = strings.Join(slices.Concat(words[:at], words[at+best:]), " ")
	}
	return k, rest, false
}

// requestWords are the words of a request in lower case and in the singular, without the filler.
func requestWords(s string) []string {
	split := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' })
	var out []string
	for _, w := range split {
		if !slices.Contains(filler, w) {
			out = append(out, singular(w))
		}
	}
	return out
}

func singular(w string) string {
	switch {
	case strings.HasSuffix(w, "ies") && len(w) > 4:
		return strings.TrimSuffix(w, "ies") + "y"
	case strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "shes") || strings.HasSuffix(w, "xes"):
		return strings.TrimSuffix(w, "es")
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") && len(w) > 3:
		return strings.TrimSuffix(w, "s")
	}
	return w
}

// indexOf is where the run of words part starts in words, or -1.
func indexOf(words, part []string) int {
	for i := 0; len(part) > 0 && i+len(part) <= len(words); i++ {
		if slices.Equal(words[i:i+len(part)], part) {
			return i
		}
	}
	return -1
}

// typeNames are the map's words that do not read as plain English.
var typeNames = map[string]string{"christian": "church", "muslim": "mosque", "jewish": "synagogue", "atm": "cash machine", "fast_food": "takeaway", "station": "station", "attraction": "sight",
	"bus_stop": "bus stop", "books": "bookshop", "convenience": "convenience store", "fuel": "petrol station", "charging_station": "charging point", "alcohol": "off-licence", "clothes": "clothes shop",
	"tyres": "tyre shop", "car_repair": "garage", "post_depot": "parcel depot", "doityourself": "DIY store"}

// typeName says what a place is, in a word or two from the map's own closed list.
func (p poi) typeName() string {
	word := p.Subclass
	if word == "" {
		word = p.Class
	}
	if plain, ok := typeNames[word]; ok {
		return plain
	}
	return oneLine(strings.ReplaceAll(word, "_", " "), maxTypeLen)
}
