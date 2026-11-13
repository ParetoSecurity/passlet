package passlet

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (r Request) cloudflarePrompt(c Caller) string {
	catalog := loadCloudflareCatalog()
	agent := r.Agent
	if agent == "" {
		agent = "Shell"
	}
	location := c.displayName()
	if c.Transport == "unix" {
		location = "local"
	}
	lines := []string{fmt.Sprintf("grant access to Cloudflare for:\n• %s from %s\n• 1 hour", agent, location), ""}
	if r.Account != "" {
		lines = append(lines, "Account: "+cloudflareResourceLabel(r.Account, catalog.Accounts))
	} else {
		lines = append(lines, "Zones:")
		for _, zone := range r.Zones {
			lines = append(lines, "• "+cloudflareResourceLabel(zone, catalog.Zones))
		}
	}
	lines = append(lines, "", "Permissions:")
	for _, name := range slices.Sorted(maps.Keys(r.Permissions)) {
		lines = append(lines, "• "+name+": "+r.Permissions[name])
	}
	return strings.Join(lines, "\n")
}

type cloudflareCatalog struct {
	Accounts map[string]string `json:"accounts"`
	Zones    map[string]string `json:"zones"`
}

func cloudflareCatalogPath() string {
	return filepath.Join(StateDir(), "cloudflare-resources.json")
}

func loadCloudflareCatalog() cloudflareCatalog {
	var catalog cloudflareCatalog
	file, err := os.Open(cloudflareCatalogPath())
	if err != nil {
		return catalog
	}
	defer func() { _ = file.Close() }()
	if json.NewDecoder(io.LimitReader(file, 1048576)).Decode(&catalog) != nil {
		return cloudflareCatalog{}
	}
	return catalog
}

func cloudflareResourceLabel(id string, names map[string]string) string {
	name := strings.TrimSpace(safeLabel(names[id]))
	if name == "" {
		return id
	}
	if len(name) > 64 {
		name = name[:61] + "..."
	}
	return id + " (" + name + ", cached)"
}
