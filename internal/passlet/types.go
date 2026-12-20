package passlet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
)

const ServerDeadline = 120 * time.Second
const ClientDeadline = 130 * time.Second
const ConnectDeadline = 5 * time.Second

type Request struct {
	Provider     string            `json:"provider,omitempty"`
	Zones        []string          `json:"zones,omitempty"`
	Agent        string            `json:"agent,omitempty"`
	Organization string            `json:"organization,omitempty"`
	Account      string            `json:"account,omitempty"`
	Repositories []string          `json:"repositories"`
	Permissions  map[string]string `json:"permissions"`
}
type Caller struct {
	Transport string   `json:"transport"`
	KeyID     string   `json:"key_id,omitempty"`
	NodeID    string   `json:"node_id"`
	Name      string   `json:"name"`
	User      string   `json:"user,omitempty"`
	Tags      []string `json:"tags,omitempty"`
}
type Grant struct {
	ZoneIDs           []string          `json:"zone_ids,omitempty"`
	CloudflareTokenID string            `json:"cloudflare_token_id,omitempty"`
	Provider          string            `json:"provider,omitempty"`
	Zones             []string          `json:"zones,omitempty"`
	Organization      string            `json:"organization,omitempty"`
	Account           string            `json:"account,omitempty"`
	ID                string            `json:"grant_id"`
	Token             string            `json:"token"`
	ExpiresAt         time.Time         `json:"expires_at"`
	Repositories      []string          `json:"repositories"`
	Permissions       map[string]string `json:"permissions"`
	User              string            `json:"user"`
}

func (g Grant) ResolvedZoneIDs() []string {
	if len(g.ZoneIDs) > 0 {
		return g.ZoneIDs
	}
	return g.Zones
}

var component = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
var githubHandle = regexp.MustCompile(`^[a-zA-Z0-9]+(-[a-zA-Z0-9]+)*$`)

func (r *Request) Validate() error {
	if len(r.Agent) > 40 || r.Agent != strings.TrimSpace(r.Agent) || r.Agent != safeLabel(r.Agent) {
		return errors.New("invalid_agent_label")
	}
	if r.Provider == "cloudflare" {
		return r.validateCloudflare()
	}
	if r.Provider != "" || len(r.Zones) != 0 {
		return errors.New("invalid_provider")
	}
	if len(r.Repositories) > 100 || len(r.Permissions) < 1 || len(r.Permissions) > 9 {
		return errors.New("invalid_request")
	}
	scope := "repository"
	if r.Organization != "" {
		scope = "organization"
	}
	if r.Account != "" {
		scope = "account"
	}
	if (r.Organization != "" && r.Account != "") || (scope != "repository" && len(r.Repositories) != 0) || (scope == "repository" && len(r.Repositories) == 0) {
		return errors.New("choose_one_scope_repositories_organization_or_account")
	}
	if scope != "repository" {
		target := r.Organization
		if scope == "account" {
			target = r.Account
		}
		if !githubHandle.MatchString(target) || len(target) > 39 {
			return errors.New("invalid_scope_target")
		}
		r.Organization = strings.ToLower(r.Organization)
		r.Account = strings.ToLower(r.Account)
	}
	seen := map[string]bool{}
	owner := ""
	for i, repo := range r.Repositories {
		pieces := strings.Split(repo, "/")
		if len(pieces) != 2 || !component.MatchString(pieces[0]) || !component.MatchString(pieces[1]) {
			return errors.New("invalid_repository")
		}
		repo = strings.ToLower(repo)
		if seen[repo] {
			return errors.New("duplicate_repository")
		}
		seen[repo] = true
		if owner != "" && owner != strings.ToLower(pieces[0]) {
			return errors.New("one_owner_per_request")
		}
		owner = strings.ToLower(pieces[0])
		r.Repositories[i] = repo
	}
	if _, hasMetadata := r.Permissions["metadata"]; !hasMetadata && len(r.Permissions) > 8 {
		return errors.New("invalid_request")
	}
	for k, v := range r.Permissions {
		if !validPermission(k, v) {
			return errors.New("invalid_permission")
		}
	}
	repositoryPermissions := 0
	for name := range r.Permissions {
		if name == "metadata" {
			continue
		}
		s := permissionCatalog[name].Scope
		if s == "repository" {
			repositoryPermissions++
		}
		// A repository grant may add the organization permissions in
		// repositoryOrganizationPermissions for the organization that owns its
		// repositories, e.g. issues together with that organization's projects.
		if s != scope && (scope != "repository" || permissionLevel(r.Permissions[name]) > permissionLevel(repositoryOrganizationPermissions[name])) {
			return errors.New("permission_requires_" + s + "_scope")
		}
	}
	// Organization permissions alone belong in an organization grant.
	if r.hasOrganizationPermissions() && repositoryPermissions == 0 {
		return errors.New("permission_requires_organization_scope")
	}
	// Metadata read is intrinsic to GitHub repository tokens.
	r.Permissions["metadata"] = "read"
	sort.Strings(r.Repositories)
	return nil
}

// repositoryOrganizationPermissions are the organization permissions, with
// their highest level, that a repository grant may include for the
// organization that owns its repositories. Other organization permissions and
// higher levels need an organization grant.
var repositoryOrganizationPermissions = map[string]string{"organization_projects": "write"}

// hasOrganizationPermissions reports whether a repository request also asks
// for permissions on the organization that owns its repositories.
func (r Request) hasOrganizationPermissions() bool {
	return len(r.Repositories) > 0 && hasOrganizationPermission(r.Permissions)
}

func hasOrganizationPermission(permissions map[string]string) bool {
	for name := range permissions {
		if permissionCatalog[name].Scope == "organization" {
			return true
		}
	}
	return false
}

func safeLabel(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c >= 32 && c <= 126 {
			b.WriteRune(c)
		}
	}
	s = b.String()
	if len(s) > 100 {
		s = s[:100]
	}
	return s
}
func (c Caller) displayName() string {
	return safeLabel(c.Name)
}

var cloudflareID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var cloudflareDomain = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var cloudflarePermission = regexp.MustCompile(`^[a-z][a-z0-9_]{0,79}$`)

func (r *Request) validateCloudflare() error {
	if r.Organization != "" || len(r.Repositories) != 0 || (r.Account == "") == (len(r.Zones) == 0) || len(r.Zones) > 3 || len(r.Permissions) < 1 || len(r.Permissions) > 4 {
		return errors.New("cloudflare_requires_account_or_zones_and_permissions")
	}
	if r.Account != "" && !cloudflareID.MatchString(r.Account) {
		return errors.New("invalid_cloudflare_account")
	}
	seen := map[string]bool{}
	for i, zone := range r.Zones {
		zone = strings.ToLower(zone)
		r.Zones[i] = zone
		if (!cloudflareID.MatchString(zone) && (len(zone) > 253 || !cloudflareDomain.MatchString(zone))) || seen[zone] {
			return errors.New("invalid_cloudflare_zone")
		}
		seen[zone] = true
	}
	for name, level := range r.Permissions {
		if !cloudflarePermission.MatchString(name) || (level != "read" && level != "write" && level != "run" && level != "revoke") || strings.Contains(name, "api_tokens") {
			return errors.New("invalid_cloudflare_permission")
		}
	}
	sort.Strings(r.Zones)
	return nil
}

func (r Request) Prompt(c Caller) string {
	if r.Provider == "cloudflare" {
		return r.cloudflarePrompt(c)
	}
	keys := make([]string, 0, len(r.Permissions))
	for k := range r.Permissions {
		if k != "metadata" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	agent := r.Agent
	if agent == "" {
		agent = "Shell"
	}
	location := c.displayName()
	if c.Transport == "unix" {
		location = "local"
	}
	lines := []string{fmt.Sprintf("grant access to GitHub for:\n• %s from %s\n• 8 hours", agent, location), ""}
	switch {
	case r.Organization != "":
		lines = append(lines, "Organization: "+r.Organization, "", "Repositories:", "• all")
	case r.Account != "":
		lines = append(lines, "Account: "+r.Account, "", "Repositories:", "• all")
	case r.hasOrganizationPermissions():
		// The owner's account type is only known after approval, when Mint
		// can query the installation, so the prompt does not call it an
		// organization.
		owner, _, _ := strings.Cut(r.Repositories[0], "/")
		lines = append(lines, "Owner: "+owner, "", "Repositories:")
	default:
		lines = append(lines, "Repositories:")
	}
	var suffix []string
	if len(keys) > 0 {
		suffix = []string{"", "Permissions:"}
	}
	for _, k := range keys {
		suffix = append(suffix, "• "+k+": "+r.Permissions[k])
	}
	for shown := len(r.Repositories); ; shown-- {
		body := append([]string(nil), lines...)
		for _, repo := range r.Repositories[:shown] {
			body = append(body, "• "+repo)
		}
		if remaining := len(r.Repositories) - shown; remaining > 0 {
			if shown == 0 && !r.hasOrganizationPermissions() {
				owner, _, _ := strings.Cut(r.Repositories[0], "/")
				body = append(body, "Owner: "+owner)
			}
			body = append(body, fmt.Sprintf("and %d additional repositories", remaining))
		}
		prompt := strings.Join(append(body, suffix...), "\n")
		if len(prompt) <= 650 || shown == 0 {
			return prompt
		}
	}
}

func strictJSON(data []byte, v any) error {
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return errors.New("invalid_json")
	}
	if d.More() {
		return errors.New("invalid_json")
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return errors.New("invalid_json")
	}
	return nil
}
