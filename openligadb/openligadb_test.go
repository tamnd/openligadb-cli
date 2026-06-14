package openligadb_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/openligadb-cli/openligadb"
)

func TestLeagues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/getavailableleagues" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"leagueId":1,"leagueName":"1. Bundesliga","leagueShortcut":"bl1","leagueSeason":"2023"},
			{"leagueId":2,"leagueName":"2. Bundesliga","leagueShortcut":"bl2","leagueSeason":"2023"},
			{"leagueId":3,"leagueName":"DFB Pokal","leagueShortcut":"dfb","leagueSeason":"2023"}
		]`))
	}))
	defer srv.Close()

	c := openligadb.NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0

	leagues, err := c.Leagues(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(leagues) != 3 {
		t.Fatalf("got %d leagues, want 3", len(leagues))
	}
	if leagues[0].Shortcut != "bl1" {
		t.Errorf("leagues[0].Shortcut = %q, want bl1", leagues[0].Shortcut)
	}
	if leagues[0].ID != 1 {
		t.Errorf("leagues[0].ID = %d, want 1", leagues[0].ID)
	}
}

func TestLeaguesLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"leagueId":1,"leagueName":"A","leagueShortcut":"a","leagueSeason":"2023"},
			{"leagueId":2,"leagueName":"B","leagueShortcut":"b","leagueSeason":"2023"},
			{"leagueId":3,"leagueName":"C","leagueShortcut":"c","leagueSeason":"2023"}
		]`))
	}))
	defer srv.Close()

	c := openligadb.NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0

	leagues, err := c.Leagues(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(leagues) != 2 {
		t.Fatalf("got %d leagues, want 2", len(leagues))
	}
}

func TestMatchesAllSeason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/getmatchdata/bl1/2023" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"matchID": 12345,
				"matchDateTime": "2023-05-27T15:30:00",
				"team1": {"teamId": 100, "teamName": "FC Bayern München"},
				"team2": {"teamId": 200, "teamName": "Borussia Dortmund"},
				"group": {"groupName": "34. Spieltag", "groupOrderID": 34},
				"matchResults": [
					{"resultName": "Halbzeitergebnis", "resultTypeID": 1, "pointsTeam1": 1, "pointsTeam2": 0},
					{"resultName": "Endergebnis", "resultTypeID": 2, "pointsTeam1": 3, "pointsTeam2": 0}
				],
				"matchIsFinished": true
			}
		]`))
	}))
	defer srv.Close()

	c := openligadb.NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0

	matches, err := c.Matches(context.Background(), "bl1", "2023", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	m := matches[0]
	if m.ID != 12345 {
		t.Errorf("ID = %d, want 12345", m.ID)
	}
	if m.Home != "FC Bayern München" {
		t.Errorf("Home = %q, want FC Bayern München", m.Home)
	}
	if m.Away != "Borussia Dortmund" {
		t.Errorf("Away = %q, want Borussia Dortmund", m.Away)
	}
	if m.ScoreHalf != "1:0" {
		t.Errorf("ScoreHalf = %q, want 1:0", m.ScoreHalf)
	}
	if m.ScoreFinal != "3:0" {
		t.Errorf("ScoreFinal = %q, want 3:0", m.ScoreFinal)
	}
	if !m.Finished {
		t.Error("Finished = false, want true")
	}
	if m.Group != "34. Spieltag" {
		t.Errorf("Group = %q, want 34. Spieltag", m.Group)
	}
}

func TestMatchesSpecificDay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/getmatchdata/bl1/2023/1" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"matchID": 111,
				"matchDateTime": "2023-08-18T20:30:00",
				"team1": {"teamId": 10, "teamName": "Eintracht Frankfurt"},
				"team2": {"teamId": 20, "teamName": "RB Leipzig"},
				"group": {"groupName": "1. Spieltag", "groupOrderID": 1},
				"matchResults": [],
				"matchIsFinished": false
			}
		]`))
	}))
	defer srv.Close()

	c := openligadb.NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0

	matches, err := c.Matches(context.Background(), "bl1", "2023", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	m := matches[0]
	if m.Home != "Eintracht Frankfurt" {
		t.Errorf("Home = %q, want Eintracht Frankfurt", m.Home)
	}
	if m.ScoreHalf != "" {
		t.Errorf("ScoreHalf = %q, want empty", m.ScoreHalf)
	}
	if m.ScoreFinal != "" {
		t.Errorf("ScoreFinal = %q, want empty", m.ScoreFinal)
	}
}

func TestGroups(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/getavailablegroups/bl1/2023" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"groupName": "1. Spieltag", "groupOrderID": 1},
			{"groupName": "2. Spieltag", "groupOrderID": 2},
			{"groupName": "34. Spieltag", "groupOrderID": 34}
		]`))
	}))
	defer srv.Close()

	c := openligadb.NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0

	groups, err := c.Groups(context.Background(), "bl1", "2023")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 3 {
		t.Fatalf("got %d groups, want 3", len(groups))
	}
	if groups[0].Name != "1. Spieltag" {
		t.Errorf("groups[0].Name = %q, want 1. Spieltag", groups[0].Name)
	}
	if groups[0].OrderID != 1 {
		t.Errorf("groups[0].OrderID = %d, want 1", groups[0].OrderID)
	}
	if groups[2].OrderID != 34 {
		t.Errorf("groups[2].OrderID = %d, want 34", groups[2].OrderID)
	}
}

func TestRetryOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"leagueId":1,"leagueName":"Test","leagueShortcut":"t1","leagueSeason":"2023"}]`))
	}))
	defer srv.Close()

	c := openligadb.NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0
	c.Retries = 5

	leagues, err := c.Leagues(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(leagues) != 1 {
		t.Fatalf("got %d leagues, want 1", len(leagues))
	}
	if hits != 3 {
		t.Errorf("server hit %d times, want 3", hits)
	}
}
