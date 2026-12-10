package graphql

import (
	"context"
	"errors"
	"testing"

	"github.com/overmindv/api-gateway/internal/apperror"
	"github.com/overmindv/api-gateway/internal/client/users"
	"github.com/overmindv/api-gateway/internal/graphql/model"
	"github.com/overmindv/api-gateway/internal/middleware"
)

type userServiceStub struct {
	register    users.RegisterInput
	login       users.LoginInput
	getID       string
	getUsername string
	listSearch  string
	listLimit   int
	listOffset  int
	updateID    string
	update      users.UpdateUserInput
	deleteID    string
}

func upstreamUser() *users.User {
	return &users.User{
		ID:        testUserID,
		Email:     "user@example.com",
		Username:  testSearch,
		FirstName: "First",
	}
}

func (s *userServiceStub) Register(_ context.Context, input users.RegisterInput) (*users.AuthPayload, error) {
	s.register = input

	return &users.AuthPayload{
		User:      upstreamUser(),
		Token:     "token",
		ExpiresAt: "tomorrow",
	}, nil
}

func (s *userServiceStub) Login(_ context.Context, input users.LoginInput) (*users.AuthPayload, error) {
	s.login = input

	return &users.AuthPayload{
		User:      upstreamUser(),
		Token:     "token",
		ExpiresAt: "tomorrow",
	}, nil
}

func (s *userServiceStub) GetUser(_ context.Context, id string) (*users.User, error) {
	s.getID = id

	return upstreamUser(), nil
}

func (s *userServiceStub) GetUserByUsername(_ context.Context, username string) (*users.User, error) {
	s.getUsername = username

	return upstreamUser(), nil
}

func (s *userServiceStub) ListUsers(_ context.Context, search string, limit, offset int) ([]*users.User, error) {
	s.listSearch, s.listLimit, s.listOffset = search, limit, offset

	return []*users.User{upstreamUser()}, nil
}

func (s *userServiceStub) UpdateUser(_ context.Context, id string, input users.UpdateUserInput) (*users.User, error) {
	s.updateID, s.update = id, input

	return upstreamUser(), nil
}

func (s *userServiceStub) DeleteUser(_ context.Context, id string) (bool, error) {
	s.deleteID = id

	return true, nil
}

func (s *userServiceStub) SetUserAdmin(_ context.Context, id string, admin bool) (*users.User, error) {
	user := upstreamUser()
	user.ID = id
	user.IsAdmin = admin

	return user, nil
}

func (s *userServiceStub) SetUserAdminByUsername(_ context.Context, username string, admin bool) (*users.User, error) {
	user := upstreamUser()
	user.Username = username
	user.IsAdmin = admin

	return user, nil
}

func (s *userServiceStub) SetMyAvatar(_ context.Context, fileID *string) (*users.User, error) {
	user := upstreamUser()
	user.AvatarFileID = fileID

	return user, nil
}

func (s *userServiceStub) GetPublicUser(_ context.Context, id string) (*users.PublicUser, error) {
	return &users.PublicUser{
		ID:        id,
		Username:  testSearch,
		FirstName: "First",
		LastName:  "Last",
		IsAdmin:   false,
		CreatedAt: "now",
	}, nil
}

func (s *userServiceStub) ListPublicUsers(_ context.Context, search string, limit, offset int) ([]*users.PublicUser, error) {
	return []*users.PublicUser{{
		ID:        testUserID,
		Username:  testSearch,
		FirstName: "First",
		LastName:  "Last",
		IsAdmin:   false,
		CreatedAt: "now",
	}}, nil
}

func TestPublicResolversMapRequests(t *testing.T) {
	t.Parallel()

	stub := &userServiceStub{}
	resolver := &mutationResolver{
		Resolver: &Resolver{
			Users: stub,
		},
	}
	firstName := "First"

	registered, err := resolver.Register(context.Background(), model.RegisterInput{
		Email:     "user@example.com",
		Password:  "password",
		Username:  testSearch,
		FirstName: &firstName,
	})
	if err != nil {
		t.Fatal(err)
	}

	if stub.register.Email != "user@example.com" || stub.register.FirstName != firstName || registered.Token != "token" {
		t.Fatalf("registration mapping failed: %+v %+v", stub.register, registered)
	}

	if _, err := resolver.Login(context.Background(), model.LoginInput{
		Email:    "user@example.com",
		Password: "password",
	}); err != nil {
		t.Fatal(err)
	}

	if stub.login.Password != "password" {
		t.Fatalf("login mapping failed: %+v", stub.login)
	}
}

func TestProtectedResolversRequireJWT(t *testing.T) {
	t.Parallel()

	stub := &userServiceStub{}

	resolver := &queryResolver{
		Resolver: &Resolver{
			Users: stub,
		},
	}
	if _, err := resolver.GetUser(context.Background(), testUserID); !errors.Is(err, apperror.ErrUnauthenticated) {
		t.Fatalf("expected unauthenticated, got %v", err)
	}

	if stub.getID != "" {
		t.Fatal("upstream called without authentication")
	}
}

func TestProtectedResolversMapRequests(t *testing.T) {
	t.Parallel()

	stub := &userServiceStub{}
	root := &Resolver{
		Users: stub,
	}
	query, mutation := &queryResolver{
		Resolver: root,
	}, &mutationResolver{
		Resolver: root,
	}

	ctx := middleware.ContextWithAuth(context.Background(), middleware.AuthInfo{
		UserID: testUserID,
		Token:  "jwt",
		Roles:  []string{"admin"},
	})
	if user, err := query.GetUser(ctx, testUserID); err != nil || user.ID != testUserID {
		t.Fatalf("GetUser() = %+v, %v", user, err)
	}

	limit, offset := 10, 2
	search := testSearch
	if users, err := query.Users(ctx, &search, &limit, &offset); err != nil || len(users) != 1 {
		t.Fatalf("Users() = %+v, %v", users, err)
	}
	if stub.listSearch != testSearch || stub.listLimit != 10 || stub.listOffset != 2 {
		t.Fatalf("list mapping failed")
	}

	username, clear := "updated", true
	if _, err := mutation.UpdateUser(ctx, testUserID, model.UpdateUserInput{
		Username:       &username,
		ClearBirthDate: &clear,
	}); err != nil {
		t.Fatal(err)
	}

	if stub.updateID != testUserID || stub.update.Username == nil || *stub.update.Username != username || !stub.update.ClearBirthDate {
		t.Fatalf("update mapping failed: %+v", stub.update)
	}

	deleted, err := mutation.DeleteUser(ctx, testUserID)
	if err != nil || !deleted || stub.deleteID != testUserID {
		t.Fatalf("DeleteUser() = %v, %v", deleted, err)
	}
}

// TestGetUserIDOR запрещает не-админу получать полный профиль другого пользователя.
func TestGetUserIDOR(t *testing.T) {
	t.Parallel()

	root := &Resolver{
		Users: &userServiceStub{},
	}
	query := &queryResolver{
		Resolver: root,
	}

	// Владелец запрашивает свой профиль — разрешено.
	ownerCtx := middleware.ContextWithAuth(context.Background(), middleware.AuthInfo{
		UserID: testUserID,
		Token:  "jwt",
		Roles:  []string{testSearch},
	})
	if _, err := query.GetUser(ownerCtx, testUserID); err != nil {
		t.Fatalf("owner GetUser() unexpected error: %v", err)
	}

	// Админ запрашивает чужой профиль — разрешено.
	adminCtx := middleware.ContextWithAuth(context.Background(), middleware.AuthInfo{
		UserID: "admin-id",
		Token:  "jwt",
		Roles:  []string{"admin"},
	})
	if _, err := query.GetUser(adminCtx, testUserID); err != nil {
		t.Fatalf("admin GetUser() unexpected error: %v", err)
	}

	// Обычный пользователь запрашивает чужой профиль — запрещено (IDOR).
	attackerCtx := middleware.ContextWithAuth(context.Background(), middleware.AuthInfo{
		UserID: "attacker-id",
		Token:  "jwt",
		Roles:  []string{testSearch},
	})
	if _, err := query.GetUser(attackerCtx, testUserID); !errors.Is(err, apperror.ErrPermissionDenied) {
		t.Fatalf("expected ErrPermissionDenied for foreign user, got %v", err)
	}
}
