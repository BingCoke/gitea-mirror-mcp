package gitea

import (
	"context"
	"encoding/json"
	"fmt"
)

// EnsureOrg ensures the given organization exists, creating it if necessary.
// If a user with the same name exists, falls back to the current user's namespace.
func (g *GiteaClient) EnsureOrg(ctx context.Context, name string) (string, error) {
	// Check if already an organization
	_, err := g.doRequest(ctx, "GET", fmt.Sprintf("/orgs/%s", name), nil)
	if err == nil {
		return name, nil
	}

	// Try to create the organization
	body := map[string]string{"username": name}
	_, err = g.doRequest(ctx, "POST", "/orgs", body)
	if err == nil {
		return name, nil
	}

	// Check if a user with the same name exists (conflict)
	_, userErr := g.doRequest(ctx, "GET", fmt.Sprintf("/users/%s", name), nil)
	if userErr != nil {
		return "", fmt.Errorf("create org %s: %w", name, err)
	}

	// Same-name user exists, fall back to current user namespace
	currentUser, err := g.getCurrentUser(ctx)
	if err != nil {
		return "", fmt.Errorf("get current user: %w", err)
	}
	return currentUser, nil
}

// getCurrentUser returns the login name of the authenticated user.
func (g *GiteaClient) getCurrentUser(ctx context.Context) (string, error) {
	data, err := g.doRequest(ctx, "GET", "/user", nil)
	if err != nil {
		return "", err
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(data, &user); err != nil {
		return "", fmt.Errorf("unmarshal user: %w", err)
	}
	return user.Login, nil
}
