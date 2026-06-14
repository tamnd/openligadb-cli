package openligadb

import (
	"context"
	"fmt"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes openligadb as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/openligadb-cli/openligadb"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then
// dereferences openligadb:// URIs by routing to the operations Register
// installs.
func init() { kit.Register(Domain{}) }

// Domain is the OpenLigaDB driver.
type Domain struct{}

// Info describes the scheme, hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "openligadb",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "openligadb",
			Short:  "German football statistics from OpenLigaDB.",
			Long: `A command line for OpenLigaDB — German football (soccer) data.

openligadb reads public OpenLigaDB data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools.
No API key, nothing to run alongside it.

Common league shortcuts: bl1 (1st Bundesliga), bl2 (2nd Bundesliga), dfb (DFB Pokal).`,
			Site: "openligadb.de",
			Repo: "https://github.com/tamnd/openligadb-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// leagues: list all available leagues
	kit.Handle(app, kit.OpMeta{
		Name:    "leagues",
		Group:   "read",
		List:    true,
		Summary: "List all available leagues",
		Args:    []kit.Arg{},
	}, listLeagues)

	// matches: get matches for a league season (optionally a specific match day)
	kit.Handle(app, kit.OpMeta{
		Name:    "matches",
		Group:   "read",
		List:    true,
		Summary: "List matches for a league season",
		Args: []kit.Arg{
			{Name: "league", Help: "league shortcut (e.g. bl1, bl2, dfb)"},
			{Name: "season", Help: "season year (e.g. 2023)"},
		},
	}, listMatches)

	// groups: list match days/groups for a league season
	kit.Handle(app, kit.OpMeta{
		Name:    "groups",
		Group:   "read",
		List:    true,
		Summary: "List match days (groups) for a league season",
		Args: []kit.Arg{
			{Name: "league", Help: "league shortcut (e.g. bl1, bl2, dfb)"},
			{Name: "season", Help: "season year (e.g. 2023)"},
		},
	}, listGroups)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type leaguesIn struct {
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type matchesIn struct {
	League string  `kit:"arg" help:"league shortcut (e.g. bl1, bl2, dfb)"`
	Season string  `kit:"arg" help:"season year (e.g. 2023)"`
	Day    int     `kit:"flag" help:"specific match day (Spieltag)"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type groupsIn struct {
	League string  `kit:"arg" help:"league shortcut (e.g. bl1, bl2, dfb)"`
	Season string  `kit:"arg" help:"season year (e.g. 2023)"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func listLeagues(ctx context.Context, in leaguesIn, emit func(*League) error) error {
	leagues, err := in.Client.Leagues(ctx, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range leagues {
		if err := emit(&leagues[i]); err != nil {
			return err
		}
	}
	return nil
}

func listMatches(ctx context.Context, in matchesIn, emit func(*Match) error) error {
	matches, err := in.Client.Matches(ctx, in.League, in.Season, in.Day, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for i := range matches {
		if err := emit(&matches[i]); err != nil {
			return err
		}
	}
	return nil
}

func listGroups(ctx context.Context, in groupsIn, emit func(*Group) error) error {
	groups, err := in.Client.Groups(ctx, in.League, in.Season)
	if err != nil {
		return mapErr(err)
	}
	for i := range groups {
		if err := emit(&groups[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: the URI-native string functions, pure and network-free ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("openligadb: empty reference")
	}
	return "league", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "league":
		return fmt.Sprintf("https://openligadb.de/league/%s", id), nil
	case "match":
		return fmt.Sprintf("https://openligadb.de/match/%s", id), nil
	default:
		return "", errs.Usage("openligadb has no resource type %q", uriType)
	}
}

// mapErr converts a library error into the appropriate kit error kind.
func mapErr(err error) error {
	return err
}
