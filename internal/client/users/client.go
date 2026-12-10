package users

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/overmindv/api-gateway/internal/client/httpx"
	"github.com/overmindv/api-gateway/internal/config"
	"github.com/overmindv/api-gateway/internal/middleware"
)

const (
	codeInternalServerError = "INTERNAL_SERVER_ERROR"
	codeBadGateway          = "BAD_GATEWAY"
	codeUnauthenticated     = "UNAUTHENTICATED"
	codeServiceUnavailable  = "SERVICE_UNAVAILABLE"
	codeDeadlineExceeded    = "DEADLINE_EXCEEDED"
	codeRateLimited         = "RATE_LIMITED"
)

const userFields = `id leaderboardVisible email username firstName lastName birthDate phone avatarFileId roles isAdmin isSuperuser createdAt updatedAt`
const publicUserFields = `id username firstName lastName avatarFileId isAdmin createdAt`

type Client struct {
	loginContextSecret string
	url                string
	healthURL          string
	timeout            time.Duration
	http               *http.Client
	log                *slog.Logger
}

func New(cfg config.Users, log *slog.Logger) *Client {
	return &Client{
		loginContextSecret: cfg.LoginContextSecret,
		url:                cfg.GraphQLURL,
		healthURL:          cfg.HealthURL,
		timeout:            cfg.Timeout,
		http:               httpx.NewHTTPClient("users", 0),
		log:                log,
	}
}

func (c *Client) Register(ctx context.Context, input RegisterInput) (*AuthPayload, error) {
	var data struct {
		Register *AuthPayload `json:"register"`
	}

	err := c.call(ctx, "Register", `mutation Register($input: RegisterInput!) { register(input: $input) { token expiresAt refreshToken refreshExpiresAt user { `+userFields+` } } }`, map[string]any{inputVariable: input}, false, &data)
	if err != nil {
		return nil, err
	}

	if data.Register == nil {
		return nil, &Error{
			Code:    codeBadGateway,
			Message: "users returned an empty registration response",
		}
	}

	return data.Register, nil
}

func (c *Client) Login(ctx context.Context, input LoginInput) (*AuthPayload, error) {
	var data struct {
		Login *AuthPayload `json:"login"`
	}

	err := c.call(ctx, "Login", `mutation Login($input: LoginInput!) { login(input: $input) { token expiresAt refreshToken refreshExpiresAt user { `+userFields+` } } }`, map[string]any{inputVariable: input}, false, &data)
	if err != nil {
		return nil, err
	}

	if data.Login == nil {
		return nil, &Error{
			Code:    codeBadGateway,
			Message: "users returned an empty login response",
		}
	}

	return data.Login, nil
}

func (c *Client) GetUser(ctx context.Context, id string) (*User, error) {
	var data struct {
		User *User `json:"user"`
	}

	err := c.call(ctx, "GetUser", `query GetUser($id: ID!) { user(id: $id) { `+userFields+` } }`, map[string]any{idVariable: id}, true, &data)
	if err != nil {
		return nil, err
	}

	if data.User == nil {
		return nil, &Error{
			Code:    codeBadGateway,
			Message: emptyUserResponse,
		}
	}

	return data.User, nil
}

func (c *Client) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	var data struct {
		UserByUsername *User `json:"userByUsername"`
	}

	err := c.call(ctx, "UserByUsername", `query UserByUsername($username: String!) { userByUsername(username: $username) { `+userFields+` } }`, map[string]any{usernameVariable: username}, true, &data)
	if err != nil {
		return nil, err
	}

	if data.UserByUsername == nil {
		return nil, &Error{
			Code:    codeBadGateway,
			Message: emptyUserResponse,
		}
	}

	return data.UserByUsername, nil
}

func (c *Client) ListUsers(ctx context.Context, search string, limit, offset int) ([]*User, error) {
	var data struct {
		Users []*User `json:"users"`
	}

	err := c.call(ctx, "ListUsers", `query ListUsers($search: String, $limit: Int, $offset: Int) { users(search: $search, limit: $limit, offset: $offset) { `+userFields+` } }`, map[string]any{searchVariable: search, limitVariable: limit, offsetVariable: offset}, true, &data)

	return data.Users, err
}

func (c *Client) UpdateUser(ctx context.Context, id string, input UpdateUserInput) (*User, error) {
	var data struct {
		UpdateUser *User `json:"updateUser"`
	}

	err := c.call(ctx, "UpdateUser", `mutation UpdateUser($id: ID!, $input: UpdateUserInput!) { updateUser(id: $id, input: $input) { `+userFields+` } }`, map[string]any{idVariable: id, inputVariable: input}, true, &data)
	if err != nil {
		return nil, err
	}

	if data.UpdateUser == nil {
		return nil, &Error{
			Code:    codeBadGateway,
			Message: "users returned an empty update response",
		}
	}

	return data.UpdateUser, nil
}

// SetMyAvatar устанавливает или очищает avatar_file_id текущего пользователя.
func (c *Client) SetMyAvatar(ctx context.Context, fileID *string) (*User, error) {
	var data struct {
		User *User `json:"setMyAvatar"`
	}
	err := c.call(ctx, "SetMyAvatar", `mutation SetMyAvatar($fileId: ID) { setMyAvatar(fileId: $fileId) { `+userFields+` } }`, map[string]any{"fileId": fileID}, true, &data)
	if err != nil {
		return nil, err
	}
	if data.User == nil {
		return nil, &Error{
			Code:    codeBadGateway,
			Message: "users returned an empty avatar response",
		}
	}

	return data.User, nil
}

// GetPublicUser получает безопасный профиль без приватных полей.
func (c *Client) GetPublicUser(ctx context.Context, id string) (*PublicUser, error) {
	var data struct {
		User *PublicUser `json:"publicUser"`
	}
	err := c.call(ctx, "PublicUser", `query PublicUser($id: ID!) { publicUser(id: $id) { `+publicUserFields+` } }`, map[string]any{idVariable: id}, true, &data)
	if err != nil {
		return nil, err
	}

	return data.User, nil
}

// ListPublicUsers выполняет безопасный поиск пользователей.
func (c *Client) ListPublicUsers(ctx context.Context, search string, limit, offset int) ([]*PublicUser, error) {
	var data struct {
		Users []*PublicUser `json:"publicUsers"`
	}
	err := c.call(ctx, "PublicUsers", `query PublicUsers($search: String!, $limit: Int, $offset: Int) { publicUsers(search: $search, limit: $limit, offset: $offset) { `+publicUserFields+` } }`, map[string]any{searchVariable: search, limitVariable: limit, offsetVariable: offset}, true, &data)
	if err != nil {
		return nil, err
	}

	return data.Users, nil
}

func (c *Client) DeleteUser(ctx context.Context, id string) (bool, error) {
	var data struct {
		DeleteUser bool `json:"deleteUser"`
	}

	err := c.call(ctx, "DeleteUser", `mutation DeleteUser($id: ID!) { deleteUser(id: $id) }`, map[string]any{idVariable: id}, true, &data)

	return data.DeleteUser, err
}

func (c *Client) SetUserAdmin(ctx context.Context, id string, admin bool) (*User, error) {
	var data struct {
		SetUserAdmin *User `json:"setUserAdmin"`
	}

	err := c.call(ctx, "SetUserAdmin", `mutation SetUserAdmin($id: ID!, $admin: Boolean!) { setUserAdmin(id: $id, admin: $admin) { `+userFields+` } }`, map[string]any{idVariable: id, adminVariable: admin}, true, &data)
	if err != nil {
		return nil, err
	}

	if data.SetUserAdmin == nil {
		return nil, &Error{
			Code:    codeBadGateway,
			Message: emptyAdminResponse,
		}
	}

	return data.SetUserAdmin, nil
}

func (c *Client) SetUserAdminByUsername(ctx context.Context, username string, admin bool) (*User, error) {
	var data struct {
		SetUserAdminByUsername *User `json:"setUserAdminByUsername"`
	}

	err := c.call(ctx, "SetUserAdminByUsername", `mutation SetUserAdminByUsername($username: String!, $admin: Boolean!) { setUserAdminByUsername(username: $username, admin: $admin) { `+userFields+` } }`, map[string]any{usernameVariable: username, adminVariable: admin}, true, &data)
	if err != nil {
		return nil, err
	}

	if data.SetUserAdminByUsername == nil {
		return nil, &Error{
			Code:    codeBadGateway,
			Message: emptyAdminResponse,
		}
	}

	return data.SetUserAdminByUsername, nil
}

func (c *Client) Health(ctx context.Context) error {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(httpx.WithHealthProbe(callCtx), http.MethodGet, c.healthURL, nil)
	if err != nil {
		return err
	}

	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()

	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("users health returned HTTP %d", response.StatusCode)
	}

	return nil
}

type requestEnvelope struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}
type responseEnvelope struct {
	Data   json.RawMessage `json:"data"`
	Errors []graphQLError  `json:"errors"`
}
type graphQLError struct {
	Message    string         `json:"message"`
	Extensions map[string]any `json:"extensions"`
}

func (c *Client) call(ctx context.Context, operation, query string, variables map[string]any, authenticated bool, target any) error {
	started := time.Now()
	code := "OK"

	defer func() {
		c.log.InfoContext(ctx, "users graphql call", "request_id", middleware.RequestID(ctx), "operation", operation, "status", code, "duration", time.Since(started))
	}()

	body, err := json.Marshal(requestEnvelope{
		Query:     query,
		Variables: variables,
	})
	if err != nil {
		code = codeInternalServerError

		return fmt.Errorf("encode users request: %w", err)
	}

	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(callCtx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		code = codeInternalServerError

		return fmt.Errorf("create users request: %w", err)
	}

	request.Header.Set("Content-Type", "application/json")
	if signsClientIP(operation) {
		c.signClientIP(request)
	}
	if requestID := middleware.RequestID(ctx); requestID != "" {
		request.Header.Set(middleware.RequestIDHeader, requestID)
	}

	if authenticated {
		info, authErr := middleware.RequireAuth(ctx)
		if authErr != nil {
			code = codeUnauthenticated

			return authErr
		}
		request.Header.Set("Authorization", "Bearer "+info.Token)
	}

	response, err := c.http.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			code = codeDeadlineExceeded

			return &Error{
				Code:    code,
				Message: "users request timed out",
			}
		}

		code = codeServiceUnavailable

		return &Error{
			Code:    code,
			Message: usersUnavailableMessage,
		}
	}

	defer func() { _ = response.Body.Close() }()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		code = codeBadGateway

		return &Error{
			Code:    code,
			Message: "cannot read users response",
		}
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		code = codeBadGateway

		return &Error{
			Code:    code,
			Message: fmt.Sprintf("users returned HTTP %d", response.StatusCode),
		}
	}

	var envelope responseEnvelope
	if err := json.Unmarshal(responseBody, &envelope); err != nil {
		code = codeBadGateway

		return &Error{
			Code:    code,
			Message: "users returned invalid JSON",
		}
	}

	if len(envelope.Errors) > 0 {
		message := envelope.Errors[0].Message
		code = extensionCode(envelope.Errors[0].Extensions)

		return &Error{
			Code:    code,
			Message: message,
		}
	}

	if err := json.Unmarshal(envelope.Data, target); err != nil {
		code = codeBadGateway

		return &Error{
			Code:    code,
			Message: "users returned invalid data",
		}
	}

	return nil
}

// signsClientIP перечисляет операции, для которых users применяет IP-лимиты
// к доверенному адресу браузера, а не к адресу gateway.
func signsClientIP(operation string) bool {
	switch operation {
	case "Login", "RequestAccountRecovery", "ResetAccountPassword", "VerifyAccountEmail":
		return true
	}

	return false
}

func extensionCode(extensions map[string]any) string {
	if value, ok := extensions["code"].(string); ok && value != "" {
		return value
	}

	return codeBadGateway
}
