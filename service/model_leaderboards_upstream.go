package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	table "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

const leaderboardEndpoint = "https://aihot.news/leaderboard"

var leaderboardMarkdown = goldmark.New(goldmark.WithExtensions(extension.Table))

func fetchModelLeaderboards(ctx context.Context, client *http.Client, endpoint string) (map[string][]model.ModelLeaderboardEntry, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	boards := make(map[string][]model.ModelLeaderboardEntry, len(model.ModelLeaderboardKinds))
	// Avoid sending a burst of requests to the same public site.
	for _, kind := range model.ModelLeaderboardKinds {
		path := ""
		if kind != model.ModelLeaderboardOverall {
			path = "/category/" + kind
		}
		entries, err := fetchLeaderboard(ctx, client, endpoint+path+".md", path)
		if err != nil {
			return nil, fmt.Errorf("AIHOT %s leaderboard: %w", kind, err)
		}
		boards[kind] = entries
	}
	return boards, nil
}

func fetchLeaderboard(ctx context.Context, client *http.Client, url, path string) ([]model.ModelLeaderboardEntry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/markdown")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	// A public Markdown page can transiently return 403. Never retry past an
	// explicit backoff instruction or restart the other boards.
	if resp.StatusCode == http.StatusForbidden && resp.Header.Get("Retry-After") == "" {
		resp.Body.Close()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
		resp, err = client.Do(req.Clone(ctx))
		if err != nil {
			return nil, err
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return nil, errors.New("上游拒绝访问（HTTP 403），榜单未更新，请稍后再试")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(http.MaxBytesReader(nil, resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(data, []byte("网页版："+leaderboardEndpoint+path+"\n")) {
		return nil, errors.New("unexpected leaderboard page")
	}
	return parseLeaderboard(data)
}

// Only the declared ranking table counts. The page also lists models with
// provisional scores that have not earned a rank.
func parseLeaderboard(data []byte) ([]model.ModelLeaderboardEntry, error) {
	doc := leaderboardMarkdown.Parser().Parse(text.NewReader(data))
	var total int
	var ranking ast.Node
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		if node.Kind() != ast.KindHeading {
			continue
		}
		if _, err := fmt.Sscanf(string(node.Text(data)), "排名（共 %d 个模型）", &total); err == nil {
			ranking = node.NextSibling()
			break
		}
	}
	if total <= 0 || ranking == nil || ranking.Kind() != table.KindTable || ranking.ChildCount() != total+1 {
		return nil, errors.New("missing or incomplete ranking table")
	}
	header := ranking.FirstChild()
	cell := header.FirstChild()
	for _, label := range []string{"名次", "模型", "厂商", "AIHOT 评分", "上线日期"} {
		if cell == nil || string(cell.Text(data)) != label {
			return nil, errors.New("unexpected ranking columns")
		}
		cell = cell.NextSibling()
	}
	entries := make([]model.ModelLeaderboardEntry, 0, total)
	seen := make(map[string]bool, total)
	for row := header.NextSibling(); row != nil; row = row.NextSibling() {
		if row.ChildCount() < 5 {
			return nil, errors.New("incomplete ranking row")
		}
		rankCell := row.FirstChild()
		modelCell := rankCell.NextSibling()
		scoreCell := modelCell.NextSibling().NextSibling()
		rank, rankErr := strconv.Atoi(string(rankCell.Text(data)))
		name := strings.TrimSpace(string(modelCell.Text(data)))
		score, scoreErr := strconv.ParseFloat(string(scoreCell.Text(data)), 64)
		if rankErr != nil || rank < 1 || (len(entries) > 0 && rank < entries[len(entries)-1].Rank) ||
			name == "" || seen[name] || scoreErr != nil || math.IsNaN(score) || math.IsInf(score, 0) {
			return nil, fmt.Errorf("invalid ranking row %d", len(entries)+1)
		}
		seen[name] = true
		entry := model.ModelLeaderboardEntry{ModelName: name, Rank: rank, Score: score}
		releaseDate := strings.TrimSpace(string(scoreCell.NextSibling().Text(data)))
		if _, err := time.Parse(time.DateOnly, releaseDate); err == nil {
			entry.ReleaseDate = releaseDate
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
