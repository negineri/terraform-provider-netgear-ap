package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

const systemNameField = "cbid.system.system.SystemName"

var (
	reSystemNameChars  = regexp.MustCompile(`^[A-Za-z0-9-]{1,15}$`)
	reSystemNameLetter = regexp.MustCompile(`[A-Za-z]`)
)

// ValidateSystemName applies the same checks as the web UI to an AP name.
func ValidateSystemName(name string) error {
	switch {
	case !reSystemNameChars.MatchString(name):
		return errors.New("the AP name must be 1-15 letters, digits or hyphens")
	case strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-"):
		return errors.New("the AP name cannot begin or end with a hyphen")
	case !reSystemNameLetter.MatchString(name):
		return errors.New("the AP name must contain at least one letter")
	}
	return nil
}

func (c *Client) getSystemName(ctx context.Context) (string, error) {
	page, err := c.do(ctx, http.MethodGet, wirelessPath, nil)
	if err != nil {
		return "", err
	}
	name, ok := ParseForm(page, "cbi").Get(systemNameField)
	if !ok {
		return "", fmt.Errorf("unexpected response from the device: AP name not found: %s", truncate(page, 300))
	}
	return name, nil
}

// GetSystemName reads the AP name. It is not the host name of the operating
// system, which cannot be changed in the web UI.
func (c *Client) GetSystemName(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.getSystemName(ctx)
}

// UpdateSystemName changes the AP name and applies it.
func (c *Client) UpdateSystemName(ctx context.Context, name string) error {
	if err := ValidateSystemName(name); err != nil {
		return err
	}
	if err := c.stageAndApply(ctx, func() error {
		f, err := c.wirelessForm(ctx, nil)
		if err != nil {
			return err
		}
		f.Set(systemNameField, name)
		return c.submit(ctx, wirelessPath, f)
	}); err != nil {
		return err
	}
	got, err := c.GetSystemName(ctx)
	if err != nil {
		return err
	}
	if got != name {
		return fmt.Errorf("the device did not save the AP name: got %q, want %q", got, name)
	}
	return nil
}
