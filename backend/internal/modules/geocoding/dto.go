package geocoding

type City struct {
	Name    string  `json:"name"`
	Country string  `json:"country"`
	Admin1  string  `json:"admin1,omitempty"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	Level   int     `json:"level,omitempty"`
	Pop     int     `json:"pop,omitempty"`
}

type Country struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type LookupRequest struct {
	City    string `json:"city"`
	Country string `json:"country"`
}

type LookupResponse struct {
	Found     bool    `json:"found"`
	City      string  `json:"city,omitempty"`
	Country   string  `json:"country,omitempty"`
	Admin1    string  `json:"admin1,omitempty"`
	Latitude  float64 `json:"latitude,omitempty"`
	Longitude float64 `json:"longitude,omitempty"`
	Source    string  `json:"source,omitempty"`
}

type CountriesResponse struct {
	Countries []Country `json:"countries"`
	Total     int       `json:"total"`
}

type ResolveRequest struct {
	LocationName string `json:"location_name"`
}

type ResolvedConnection struct {
	ConnectionID string   `json:"connection_id"`
	Found        bool     `json:"found"`
	Latitude     *float64 `json:"latitude,omitempty"`
	Longitude    *float64 `json:"longitude,omitempty"`
	Label        string   `json:"label,omitempty"`
	Source       string   `json:"source,omitempty"`
}

type ResolveBatchRequest struct {
	Connections []ResolveItem `json:"connections"`
}

type ResolveItem struct {
	ID           string   `json:"id"`
	Latitude     *float64 `json:"latitude,omitempty"`
	Longitude    *float64 `json:"longitude,omitempty"`
	LocationName string   `json:"location_name,omitempty"`
	Name         string   `json:"name,omitempty"`
}
