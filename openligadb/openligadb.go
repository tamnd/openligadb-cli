// Package openligadb is the library behind the openligadb command line:
// the HTTP client, request shaping, and the typed data models for the
// OpenLigaDB API (German football statistics).
//
// The Client is the spine every command shares. It sets a real User-Agent,
// paces requests so a busy session stays polite, and retries the transient
// failures (429 and 5xx) that any public API throws under load.
package openligadb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// DefaultUserAgent identifies the client to OpenLigaDB.
const DefaultUserAgent = "openligadb-cli/0.1.0 (github.com/tamnd/openligadb-cli)"

// Host is the API host this client talks to.
const Host = "api.openligadb.de"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Config holds all tunable parameters for the client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns sensible defaults for the client.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to OpenLigaDB over HTTP.
type Client struct {
	HTTP      *http.Client
	BaseURL   string
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client with sensible defaults.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		HTTP:      &http.Client{Timeout: cfg.Timeout},
		BaseURL:   cfg.BaseURL,
		UserAgent: cfg.UserAgent,
		Rate:      cfg.Rate,
		Retries:   cfg.Retries,
	}
}

// NewClientFromConfig returns a Client configured from cfg.
func NewClientFromConfig(cfg Config) *Client {
	c := NewClient()
	if cfg.BaseURL != "" {
		c.BaseURL = cfg.BaseURL
	}
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	return c
}

// get fetches url and returns the response body. It paces and retries according
// to the client's settings. The caller owns nothing extra; the body is read
// fully and closed here.
func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- Data models ---

// League represents an available league in OpenLigaDB.
type League struct {
	ID       int    `json:"leagueId"`
	Name     string `json:"leagueName"`
	Shortcut string `json:"leagueShortcut"`
	Season   string `json:"leagueSeason"`
}

// rawMatch is the wire format from the API.
type rawMatch struct {
	MatchID       int    `json:"matchID"`
	MatchDateTime string `json:"matchDateTime"`
	Team1         struct {
		TeamID   int    `json:"teamId"`
		TeamName string `json:"teamName"`
	} `json:"team1"`
	Team2 struct {
		TeamID   int    `json:"teamId"`
		TeamName string `json:"teamName"`
	} `json:"team2"`
	Group struct {
		GroupName    string `json:"groupName"`
		GroupOrderID int    `json:"groupOrderID"`
	} `json:"group"`
	MatchResults []struct {
		ResultName  string `json:"resultName"`
		ResultTypeID int   `json:"resultTypeID"`
		PointsTeam1 int    `json:"pointsTeam1"`
		PointsTeam2 int    `json:"pointsTeam2"`
	} `json:"matchResults"`
	MatchIsFinished bool `json:"matchIsFinished"`
}

// Match is the flattened match record we emit.
type Match struct {
	ID         int    `json:"match_id"`
	DateTime   string `json:"match_datetime"`
	Home       string `json:"home_team"`
	Away       string `json:"away_team"`
	Group      string `json:"group"`
	ScoreHalf  string `json:"score_halftime,omitempty"`
	ScoreFinal string `json:"score_final,omitempty"`
	Finished   bool   `json:"finished"`
}

// Group represents a match day / group in a league season.
type Group struct {
	Name    string `json:"name"`
	OrderID int    `json:"order_id"`
}

// flattenMatch converts a rawMatch to a Match, extracting halftime and final scores.
func flattenMatch(r rawMatch) Match {
	m := Match{
		ID:       r.MatchID,
		DateTime: r.MatchDateTime,
		Home:     r.Team1.TeamName,
		Away:     r.Team2.TeamName,
		Group:    r.Group.GroupName,
		Finished: r.MatchIsFinished,
	}
	for _, res := range r.MatchResults {
		score := fmt.Sprintf("%d:%d", res.PointsTeam1, res.PointsTeam2)
		switch res.ResultTypeID {
		case 1:
			m.ScoreHalf = score
		case 2:
			m.ScoreFinal = score
		}
	}
	return m
}

// --- API methods ---

// Leagues returns all available leagues.
func (c *Client) Leagues(ctx context.Context, limit int) ([]League, error) {
	body, err := c.get(ctx, c.BaseURL+"/getavailableleagues")
	if err != nil {
		return nil, err
	}
	var leagues []League
	if err := json.Unmarshal(body, &leagues); err != nil {
		return nil, fmt.Errorf("decode leagues: %w", err)
	}
	if limit > 0 && len(leagues) > limit {
		leagues = leagues[:limit]
	}
	return leagues, nil
}

// Matches returns matches for a league season. If day > 0, only that match day is returned.
func (c *Client) Matches(ctx context.Context, league, season string, day, limit int) ([]Match, error) {
	var url string
	if day > 0 {
		url = fmt.Sprintf("%s/getmatchdata/%s/%s/%d", c.BaseURL, league, season, day)
	} else {
		url = fmt.Sprintf("%s/getmatchdata/%s/%s", c.BaseURL, league, season)
	}

	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var raw []rawMatch
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode matches: %w", err)
	}

	matches := make([]Match, 0, len(raw))
	for _, r := range raw {
		matches = append(matches, flattenMatch(r))
	}
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	return matches, nil
}

// Groups returns all match days/groups for a league season.
func (c *Client) Groups(ctx context.Context, league, season string) ([]Group, error) {
	url := fmt.Sprintf("%s/getavailablegroups/%s/%s", c.BaseURL, league, season)
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}

	var raw []struct {
		GroupName    string `json:"groupName"`
		GroupOrderID int    `json:"groupOrderID"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode groups: %w", err)
	}

	groups := make([]Group, 0, len(raw))
	for _, r := range raw {
		groups = append(groups, Group{Name: r.GroupName, OrderID: r.GroupOrderID})
	}
	return groups, nil
}
