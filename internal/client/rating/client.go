package rating

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/overmindv/api-gateway/internal/client/httpx"
)

var (
	ErrInvalidPage = errors.New("invalid rating page")
	ErrUnavailable = errors.New("rating unavailable")
)

type Balance struct {
	Total        int64 `json:"total"`
	Learning     int64 `json:"learning"`
	Contribution int64 `json:"contribution"`
}

type Score struct {
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
	Points      int64  `json:"points"`
}

type Entry struct {
	ID         string    `json:"id"`
	Track      string    `json:"track"`
	Reason     string    `json:"reason"`
	Points     int64     `json:"points"`
	OccurredAt time.Time `json:"occurredAt"`
}

type Page[T any] struct {
	Entries    []T     `json:"entries"`
	NextCursor *string `json:"nextCursor"`
}

type Service interface {
	Leaderboard(context.Context, string, int, string) (Page[Score], error)
	MyRating(context.Context, string) (Balance, error)
	History(context.Context, string, int, string) (Page[Entry], error)
}

type Client struct{ hx *httpx.Client }

func New(baseURL, token string, timeout time.Duration, log *slog.Logger) *Client {
	httpClient := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	client := httpx.New("rating", baseURL, httpClient, log, func(status int) error {
		if status == http.StatusBadRequest {
			return ErrInvalidPage
		}

		return ErrUnavailable
	}, httpx.Header{Name: "Authorization", Value: "Bearer " + token})

	return &Client{hx: client}
}

func (c *Client) Leaderboard(ctx context.Context, mode string, limit int, cursor string) (Page[Score], error) {
	query := pageQuery(limit, cursor)
	query.Set("mode", mode)

	return httpx.DoJSON[Page[Score]](c.hx, ctx, http.MethodGet, "/v1/leaderboard?"+query.Encode(), nil, httpx.Actor{})
}

func (c *Client) MyRating(ctx context.Context, actor string) (Balance, error) {
	return httpx.DoJSON[Balance](c.hx, ctx, http.MethodGet, "/v1/me/rating", nil, httpx.Actor{UserID: actor})
}

func (c *Client) History(ctx context.Context, actor string, limit int, cursor string) (Page[Entry], error) {
	return httpx.DoJSON[Page[Entry]](c.hx, ctx, http.MethodGet, "/v1/me/ledger?"+pageQuery(limit, cursor).Encode(), nil, httpx.Actor{UserID: actor})
}

func pageQuery(limit int, cursor string) url.Values {
	query := url.Values{"limit": {strconv.Itoa(limit)}}
	if cursor != "" {
		query.Set("cursor", cursor)
	}

	return query
}
