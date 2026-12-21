package main

import "encoding/json"

// parseWingetExport reads "winget export" JSON: id → version.
func parseWingetExport(b []byte) (map[string]string, error) {
	var e struct {
		Sources []struct {
			Packages []struct {
				ID      string `json:"PackageIdentifier"`
				Version string `json:"Version"`
			} `json:"Packages"`
		} `json:"Sources"`
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	have := map[string]string{}
	for _, s := range e.Sources {
		for _, p := range s.Packages {
			if p.ID != "" {
				have[p.ID] = p.Version
			}
		}
	}
	return have, nil
}
