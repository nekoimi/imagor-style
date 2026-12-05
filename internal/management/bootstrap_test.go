package management

import (
	"context"
	"sync"
	"testing"

	userdomain "github.com/nekoimi/imagor-style/internal/domain/user"
	"golang.org/x/crypto/bcrypt"
)

func TestGeneratedAdminCredentialsAndLoginCompatibility(t *testing.T) {
	store, router := testManagement(t, "http://localhost:8000")
	credentials, err := store.BootstrapAdmin(context.Background())
	if err != nil || credentials == nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	if credentials.Account != "admin" || len(credentials.Password) < 26 {
		t.Fatal("weak or invalid initial credentials")
	}
	var initial userdomain.User
	if err := store.DB.First(&initial).Error; err != nil {
		t.Fatal(err)
	}
	if initial.Password == credentials.Password || bcrypt.CompareHashAndPassword([]byte(initial.Password), []byte(credentials.Password)) != nil {
		t.Fatal("initial password not hashed correctly")
	}
	for _, body := range []map[string]any{
		{"account": credentials.Account, "password": credentials.Password},
		{"account": initial.Email, "password": credentials.Password},
		{"email": initial.Email, "password": credentials.Password},
	} {
		doJSON(t, router, "POST", "/v1/auth/login", "", body, 200)
	}
	doJSON(t, router, "POST", "/v1/auth/login", "", map[string]any{"account": "admin", "password": "wrong-password"}, 401)
	doJSON(t, router, "POST", "/v1/auth/login", "", map[string]any{"account": "missing", "password": credentials.Password}, 401)
	doJSON(t, router, "POST", "/v1/auth/login", "", map[string]any{"password": credentials.Password}, 422)
	if err := store.Initialize(); err != nil {
		t.Fatal(err)
	}
	if again, err := store.BootstrapAdmin(context.Background()); err != nil || again != nil {
		t.Fatal("restart regenerated credentials")
	}
	var after userdomain.User
	if err := store.DB.First(&after).Error; err != nil {
		t.Fatal(err)
	}
	if after != initial {
		t.Fatal("restart altered existing administrator")
	}
	other, _ := testManagement(t, "http://localhost:8000")
	otherCredentials, err := other.BootstrapAdmin(context.Background())
	if err != nil || otherCredentials.Password == credentials.Password {
		t.Fatal("initial passwords are not random per database")
	}
}

func TestBootstrapPreservesExistingAccounts(t *testing.T) {
	store, _ := testManagement(t, "http://localhost:8000")
	hash, _ := bcrypt.GenerateFromPassword([]byte("existing-password"), bcrypt.DefaultCost)
	user := userdomain.User{Username: "owner", Email: "owner@example.com", Password: string(hash)}
	if err := store.DB.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if credentials, err := store.BootstrapAdmin(context.Background()); err != nil || credentials != nil {
		t.Fatal("bootstrap replaced existing accounts")
	}
	var users []userdomain.User
	if err := store.DB.Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0] != user {
		t.Fatal("existing account changed")
	}
}

func TestConcurrentBootstrapOnlyReturnsCommittedCredentialsOnce(t *testing.T) {
	store, _ := testManagement(t, "http://localhost:8000")
	type result struct {
		credentials *AdminCredentials
		err         error
	}
	results := make(chan result, 4)
	var ready sync.WaitGroup
	ready.Add(4)
	start := make(chan struct{})
	for range 4 {
		go func() {
			ready.Done()
			<-start
			credentials, err := store.BootstrapAdmin(context.Background())
			results <- result{credentials, err}
		}()
	}
	ready.Wait()
	close(start)
	winners := 0
	for range 4 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.credentials != nil {
			winners++
		}
	}
	var count int64
	if err := store.DB.Model(&userdomain.User{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if winners != 1 || count != 1 {
		t.Fatalf("created %d accounts and returned credentials %d times", count, winners)
	}
}
