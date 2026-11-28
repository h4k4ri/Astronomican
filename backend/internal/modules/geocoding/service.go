package geocoding

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type Service struct {
	mu              sync.RWMutex
	citiesByCountry map[string]*countryIndex
	hintsByName     map[string][]City
	aliases         map[string]string
	codeToName      map[string]string
	countryCodes    []string
	loaded          bool
}

type countryIndex struct {
	list   []City
	lookup map[string]City
}

//go:embed data/cities/*.json
var citiesFS embed.FS

//go:embed data/countries.json
var countriesData []byte

//go:embed data/cities-hints.json
var hintsData []byte

//go:embed data/cities-index.json
var citiesIndexData []byte

func NewService() *Service {
	return &Service{}
}

func (s *Service) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.loaded {
		return nil
	}

	countries, err := parseCountries(countriesData)
	if err != nil {
		return fmt.Errorf("parse countries: %w", err)
	}
	s.codeToName = countries
	s.aliases = buildCountryAliases(countries)

	hints, err := parseHints(hintsData)
	if err != nil {
		return fmt.Errorf("parse hints: %w", err)
	}
	s.hintsByName = hints

	index, err := parseCitiesIndex(citiesIndexData)
	if err != nil {
		return fmt.Errorf("parse cities index: %w", err)
	}
	s.countryCodes = index

	s.citiesByCountry = make(map[string]*countryIndex, len(index))

	for _, code := range index {
		path := "data/cities/" + code + ".json"
		data, err := citiesFS.ReadFile(path)
		if err != nil {
			continue
		}
		var cities []City
		if err := json.Unmarshal(data, &cities); err != nil {
			continue
		}
		lookup := make(map[string]City, len(cities))
		for _, c := range cities {
			key := normalize(c.Name)
			if _, exists := lookup[key]; !exists {
				lookup[key] = c
			}
		}
		s.citiesByCountry[code] = &countryIndex{list: cities, lookup: lookup}
	}

	s.loaded = true
	return nil
}

func (s *Service) ListCountries() []Country {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Country, 0, len(s.codeToName))
	for _, code := range s.countryCodes {
		name, ok := s.codeToName[code]
		if !ok {
			name = code
		}
		out = append(out, Country{Code: code, Name: name})
	}
	return out
}

func (s *Service) CountryName(code string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if name, ok := s.codeToName[strings.ToUpper(code)]; ok {
		return name
	}
	return code
}

func (s *Service) ResolveCountryCode(value string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if value == "" {
		return ""
	}
	upper := buildAliasKey(value)
	if code, ok := s.aliases[upper]; ok {
		return code
	}
	stripped := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, normalize(value))
	if stripped != "" {
		upper := strings.ToUpper(stripped)
		for key, code := range s.aliases {
			if strings.ReplaceAll(key, "_", "") == upper {
				return code
			}
		}
	}
	return ""
}

func (s *Service) Lookup(city, country string) (*LookupResponse, error) {
	if err := s.Load(); err != nil {
		return nil, err
	}

	city = strings.TrimSpace(city)
	country = strings.TrimSpace(country)
	if city == "" {
		return &LookupResponse{Found: false}, nil
	}

	normalizedCity := normalize(city)

	s.mu.RLock()
	defer s.mu.RUnlock()

	if country != "" {
		code := s.ResolveCountryCode(country)
		if code == "" {
			code = strings.ToUpper(country)
		}
		if idx, ok := s.citiesByCountry[code]; ok {
			if match := findInCountry(idx, normalizedCity); match != nil {
				return cityResult(*match, "exact", code), nil
			}
		}
		return &LookupResponse{Found: false}, nil
	}

	if matches, ok := s.hintsByName[normalizedCity]; ok && len(matches) > 0 {
		best := pickBestHint(matches)
		if best != nil {
			return cityResult(*best, "approximate", best.Country), nil
		}
	}

	if idx, ok := s.citiesByCountry["BR"]; ok {
		if match := findInCountry(idx, normalizedCity); match != nil {
			return cityResult(*match, "approximate", "BR"), nil
		}
	}

	for _, code := range s.countryCodes {
		if code == "BR" {
			continue
		}
		idx, ok := s.citiesByCountry[code]
		if !ok {
			continue
		}
		if match := findInCountry(idx, normalizedCity); match != nil {
			return cityResult(*match, "approximate", code), nil
		}
	}

	return &LookupResponse{Found: false}, nil
}

func (s *Service) ResolveConnection(item ResolveItem) ResolvedConnection {
	if item.Latitude != nil && item.Longitude != nil {
		label := item.LocationName
		if label == "" {
			label = item.Name
		}
		return ResolvedConnection{
			ConnectionID: item.ID,
			Found:        true,
			Latitude:     item.Latitude,
			Longitude:    item.Longitude,
			Label:        label,
			Source:       "exact",
		}
	}
	if item.LocationName == "" {
		return ResolvedConnection{ConnectionID: item.ID, Found: false}
	}
	resp, err := s.Lookup(item.LocationName, "")
	if err != nil || !resp.Found {
		return ResolvedConnection{ConnectionID: item.ID, Found: false, Label: item.LocationName}
	}
	lat, lng := resp.Latitude, resp.Longitude
	return ResolvedConnection{
		ConnectionID: item.ID,
		Found:        true,
		Latitude:     &lat,
		Longitude:    &lng,
		Label:        resp.City + ", " + resp.Country,
		Source:       resp.Source,
	}
}

func (s *Service) ResolveBatch(items []ResolveItem) []ResolvedConnection {
	if err := s.Load(); err != nil {
		out := make([]ResolvedConnection, len(items))
		for i, it := range items {
			out[i] = ResolvedConnection{ConnectionID: it.ID, Found: false}
		}
		return out
	}
	out := make([]ResolvedConnection, len(items))
	for i, it := range items {
		out[i] = s.ResolveConnection(it)
	}
	return out
}

func pickBestHint(matches []City) *City {
	if len(matches) == 0 {
		return nil
	}
	sorted := make([]City, len(matches))
	copy(sorted, matches)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Level != sorted[j].Level {
			return sorted[i].Level > sorted[j].Level
		}
		return sorted[i].Pop > sorted[j].Pop
	})
	return &sorted[0]
}

func findInCountry(idx *countryIndex, normalizedCity string) *City {
	if idx == nil {
		return nil
	}
	if c, ok := idx.lookup[normalizedCity]; ok {
		return &c
	}
	var prefix *City
	for k, v := range idx.lookup {
		if strings.HasPrefix(k, normalizedCity) {
			if prefix == nil || len(v.Name) < len(prefix.Name) {
				vc := v
				prefix = &vc
			}
			if prefix != nil && len(prefix.Name) == len(normalizedCity) {
				break
			}
		}
	}
	if prefix != nil {
		return prefix
	}
	for i := range idx.list {
		if strings.Contains(normalize(idx.list[i].Name), normalizedCity) {
			vc := idx.list[i]
			return &vc
		}
	}
	return nil
}

func cityResult(c City, source, country string) *LookupResponse {
	lat, lng := c.Lat, c.Lng
	if c.Country != "" {
		country = c.Country
	}
	return &LookupResponse{
		Found:     true,
		City:      c.Name,
		Country:   country,
		Admin1:    c.Admin1,
		Latitude:  lat,
		Longitude: lng,
		Source:    source,
	}
}

func normalize(text string) string {
	text = strings.TrimSpace(strings.ToLower(text))
	if text == "" {
		return ""
	}
	// Match the frontend: NFD decompose then drop combining marks (Mn).
	decomposed := norm.NFD.String(text)
	var b strings.Builder
	b.Grow(len(decomposed))
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func buildAliasKey(value string) string {
	normalized := normalize(value)
	return strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(normalized, " ", "_"), "-", "_"))
}

func parseCountries(data []byte) (map[string]string, error) {
	type entry struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	var list []entry
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(list))
	for _, e := range list {
		if e.Code == "" {
			continue
		}
		out[strings.ToUpper(e.Code)] = e.Name
	}
	return out, nil
}

func buildCountryAliases(codeToName map[string]string) map[string]string {
	aliases := make(map[string]string, len(codeToName)*3)
	for code, name := range codeToName {
		upper := strings.ToUpper(code)
		aliases[upper] = upper
		aliases[buildAliasKey(name)] = upper
		words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
			return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
		})
		if len(words) > 1 {
			aliases[buildAliasKey(strings.Join(words, " "))] = upper
		}
	}
	extras := map[string]string{
		"BRASIL": "BR", "BRAZIL": "BR",
		"EUA": "US", "ESTADOS UNIDOS": "US", "UNITED STATES": "US", "USA": "US",
		"REINO UNIDO": "GB", "UNITED KINGDOM": "GB", "UK": "GB",
		"ALEMANHA": "DE", "GERMANY": "DE",
		"FRANCA": "FR", "FRANCE": "FR",
		"ESPANHA": "ES", "SPAIN": "ES",
		"ITALIA": "IT", "ITALY": "IT",
		"JAPAO": "JP", "JAPAN": "JP",
		"COREIA": "KR", "SOUTH KOREA": "KR",
		"SUICA": "CH", "SWITZERLAND": "CH",
		"HOLANDA": "NL", "NETHERLANDS": "NL",
		"BELGICA": "BE", "BELGIUM": "BE",
		"NOVA ZELANDIA": "NZ", "NEW ZEALAND": "NZ",
		"RUSSIA": "RU", "INDIA": "IN", "CHINA": "CN",
		"ARABIA SAUDITA": "SA", "SAUDI ARABIA": "SA",
		"EMIRADOS": "AE", "EMIRADOS ARABES UNIDOS": "AE", "UNITED ARAB EMIRATES": "AE",
		"AFRICA": "ZA", "SOUTH AFRICA": "ZA",
		"EGITO": "EG", "EGYPT": "EG",
	}
	for k, v := range extras {
		aliases[buildAliasKey(k)] = v
	}
	return aliases
}

func parseHints(data []byte) (map[string][]City, error) {
	raw := make(map[string][]City)
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func parseCitiesIndex(data []byte) ([]string, error) {
	index := make(map[string]int)
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(index))
	for code := range index {
		out = append(out, code)
	}
	sort.Strings(out)
	return out, nil
}
