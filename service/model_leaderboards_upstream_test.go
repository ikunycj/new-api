package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const rankingDocument = `## 排名（共 2 个模型）

| 名次 | 模型 | 厂商 | AIHOT 评分 | 上线日期 | 官方 API 价格（每百万 Token，输入 / 输出） |
| --- | --- | --- | --- | --- | --- |
| 1 | [Claude Fable 5.2](https://aihot.news/leaderboard/claude-fable-5-2) | Anthropic | 76.9 | 2026-11-09 | ¥53.44 / ¥267.22 |
| 2 | [GPT-6.2 Astra](https://aihot.news/leaderboard/gpt-6-2-astra) | OpenAI | 72.6 | 2026-11-17 | ¥53.44 / ¥267.22 |

## 有成绩、暂不排名

| 模型 | 厂商 | AIHOT 评分 |
| --- | --- | --- |
| Other | Vendor | 78.4 |
`

func TestFetchModelLeaderboards(t *testing.T) {
	paths := map[string]string{"/leaderboard.md": "overall", "/leaderboard/category/coding.md": "coding", "/leaderboard/category/reasoning.md": "reasoning", "/leaderboard/category/professional.md": "professional", "/leaderboard/category/knowledge.md": "knowledge"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, ok := paths[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, "- 网页版：https://aihot.news%s\n\n%s", strings.TrimSuffix(r.URL.Path, ".md"), strings.Replace(rankingDocument, "Claude Fable 5.2", kind+" model", 1))
	}))
	defer server.Close()
	boards, err := fetchModelLeaderboards(t.Context(), server.Client(), server.URL+"/leaderboard")
	require.NoError(t, err)
	require.Len(t, boards, len(paths))
	for _, kind := range paths {
		assert.Equal(t, []model.ModelLeaderboardEntry{
			{ModelName: kind + " model", Rank: 1, Score: 76.9, ReleaseDate: "2026-11-09"},
			{ModelName: "GPT-6.2 Astra", Rank: 2, Score: 72.6, ReleaseDate: "2026-11-17"},
		}, boards[kind], kind)
	}
}

type leaderboardTestTransport func(*http.Request) *http.Response

func (transport leaderboardTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req), nil
}

func TestFetchModelLeaderboardsForbidden(t *testing.T) {
	for _, tc := range []struct {
		name       string
		recover    bool
		retryAfter string
		attempts   int
	}{
		{name: "transient", recover: true, attempts: 2},
		{name: "persistent", attempts: 2},
		{name: "explicit backoff", retryAfter: "60", attempts: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const professional = "/leaderboard/category/professional.md"
				calls := make(map[string]int)
				client := &http.Client{Transport: leaderboardTestTransport(func(req *http.Request) *http.Response {
					w := httptest.NewRecorder()
					path := req.URL.Path
					calls[path]++
					if path == professional && (!tc.recover || calls[path] == 1) {
						if tc.retryAfter != "" {
							w.Header().Set("Retry-After", tc.retryAfter)
						}
						w.WriteHeader(http.StatusForbidden)
					} else {
						fmt.Fprintf(w, "- 网页版：%s\n\n%s", strings.TrimSuffix(req.URL.String(), ".md"), rankingDocument)
					}
					return w.Result()
				})}

				boards, err := fetchModelLeaderboards(t.Context(), client, leaderboardEndpoint)
				assert.Equal(t, tc.attempts, calls[professional])
				assert.Equal(t, 1, calls["/leaderboard.md"])
				if tc.recover {
					require.NoError(t, err)
					assert.Len(t, boards, len(model.ModelLeaderboardKinds))
					assert.Len(t, boards["professional"], 2)
				} else {
					require.ErrorContains(t, err, "professional")
					assert.ErrorContains(t, err, "HTTP 403")
					assert.Nil(t, boards)
				}
			})
		})
	}
}

func TestParseLeaderboardMissingReleaseDate(t *testing.T) {
	entries, err := parseLeaderboard([]byte(strings.Replace(rankingDocument, "2026-11-09", "—", 1)))
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Empty(t, entries[0].ReleaseDate)
	assert.Equal(t, 76.9, entries[0].Score)
}

func TestParseLeaderboardRejectsInvalidRankings(t *testing.T) {
	for _, tc := range []struct{ name, from, to string }{
		{"truncated", "共 2", "共 3"},
		{"wrong column", "AIHOT 评分", "覆盖率"},
		{"wrong date column", "上线日期", "更新日期"},
		{"invalid rank", "| 2 |", "| 0 |"},
		{"duplicate", "GPT-6.2 Astra", "Claude Fable 5.2"},
		{"no score", "72.6", "—"},
		{"non-finite score", "72.6", "NaN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, err := parseLeaderboard([]byte(strings.Replace(rankingDocument, tc.from, tc.to, 1)))
			require.Error(t, err)
			assert.Nil(t, entries)
		})
	}
}
