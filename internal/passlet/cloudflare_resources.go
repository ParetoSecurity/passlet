//go:build !agentonly

package passlet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type cloudflareResource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c *Cloudflare) RefreshResources(ctx context.Context, credentials Credentials) error {
	if credentials.Provider != "cloudflare" || credentials.Validate() != nil {
		return errors.New("invalid_cloudflare_credentials")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	accounts, err := c.discoverResources(ctx, credentials, "com.cloudflare.api.account", "Account Settings Read", "/accounts")
	if err != nil {
		return err
	}
	zones, err := c.discoverResources(ctx, credentials, "com.cloudflare.api.account.zone", "Zone Read", "/zones")
	if err != nil {
		return err
	}
	data, _ := json.Marshal(cloudflareCatalog{Accounts: accounts, Zones: zones})
	return writePairingKey(cloudflareCatalogPath(), data, true)
}

func (c *Cloudflare) discoverResources(ctx context.Context, credentials Credentials, scope, permission, path string) (_ map[string]string, err error) {
	var groups []cloudflareGroup
	if err := c.call(ctx, credentials.AccessToken, "GET", "/user/tokens/permission_groups", nil, &groups); err != nil {
		return nil, err
	}
	selected := []cloudflareGroup{}
	for _, group := range groups {
		if group.Name == permission && slices.Contains(group.Scopes, scope) && cloudflareID.MatchString(group.ID) {
			selected = append(selected, cloudflareGroup{ID: group.ID})
		}
	}
	if len(selected) != 1 {
		return nil, errors.New("cloudflare_resource_discovery_permission_unavailable")
	}
	policies := []cloudflarePolicy{{Effect: "allow", Resources: map[string]string{scope + ".*": "*"}, Groups: selected}}
	expiry := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Second)
	body := struct {
		Name      string             `json:"name"`
		Policies  []cloudflarePolicy `json:"policies"`
		ExpiresAt time.Time          `json:"expires_on"`
	}{"Passlet resource discovery", policies, expiry}
	var issued cloudflareToken
	if err := c.call(ctx, credentials.AccessToken, "POST", "/user/tokens", body, &issued); err != nil {
		return nil, err
	}
	if issued.ID == credentials.CloudflareTokenID || issued.Value == credentials.AccessToken {
		return nil, errors.New("unexpected_cloudflare_token_identity")
	}
	if cloudflareID.MatchString(issued.ID) {
		defer func() {
			if revokeErr := c.revoke(ctx, credentials.AccessToken, issued.ID); revokeErr != nil {
				err = errors.New("cloudflare_discovery_token_revocation_failed")
			}
		}()
	}
	if !cloudflareID.MatchString(issued.ID) || issued.Value == "" || issued.Status != "active" || !issued.ExpiresAt.After(time.Now()) || issued.ExpiresAt.After(expiry) || !sameCloudflarePolicies(issued.Policies, policies) {
		return nil, errors.New("unexpected_cloudflare_token_scope_or_expiry")
	}
	resources := map[string]string{}
	for page := 1; ; page++ {
		var items []cloudflareResource
		if err := c.call(ctx, issued.Value, "GET", fmt.Sprintf("%s?per_page=50&page=%d", path, page), nil, &items); err != nil {
			return nil, err
		}
		for _, item := range items {
			if !cloudflareID.MatchString(item.ID) || item.Name == "" || resources[item.ID] != "" {
				return nil, errors.New("invalid_cloudflare_resource")
			}
			resources[item.ID] = item.Name
		}
		if len(items) < 50 {
			return resources, nil
		}
	}
}

var errZoneNotFound = errors.New("cloudflare_zone_not_found")

func resolveZoneIDs(zones []string, catalog map[string]string) ([]string, error) {
	var ids []string
	for _, zone := range zones {
		id := zone
		if !cloudflareID.MatchString(zone) {
			id = ""
			for candidate, name := range catalog {
				if cloudflareID.MatchString(candidate) && strings.EqualFold(name, zone) {
					if id != "" {
						return nil, errors.New("ambiguous_cloudflare_zone_use_zone_id")
					}
					id = candidate
				}
			}
			if id == "" {
				return nil, errZoneNotFound
			}
		}
		if slices.Contains(ids, id) {
			return nil, errors.New("duplicate_cloudflare_zone")
		}
		ids = append(ids, id)
	}
	return ids, nil
}
