package auth

import (
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	ctx := t.Context()
	hash, err := HashPassword(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	for password, want := range map[string]bool{"correct horse battery": true, "correct horse batterY": false, "": false} {
		if ok, err := CheckPassword(ctx, hash, password); err != nil || ok != want {
			t.Errorf("CheckPassword(%q) = %v, %v", password, ok, err)
		}
	}
	if ok, err := CheckPassword(ctx, "", "anything"); ok || err != nil {
		t.Errorf("missing account: %v, %v", ok, err)
	}
}

func TestPasswordProblem(t *testing.T) {
	for password, good := range map[string]bool{
		"":                      false,
		"short":                 false,
		"aaaaaaaaaaaaaaaa":      false,
		"chris-is-my-name":      false,
		"correct horse battery": true,
	} {
		if got := PasswordProblem(password, "chris@example.com") == ""; got != good {
			t.Errorf("%q: good = %v", password, got)
		}
	}
}

func TestThrottle(t *testing.T) {
	th := NewThrottle()
	now := time.Now()
	for i := range freeFailures {
		if wait := th.Attempt("a", now); wait != 0 {
			t.Fatalf("attempt %d had to wait %v", i, wait)
		}
	}
	wait := th.Attempt("a", now)
	if wait == 0 {
		t.Fatal("guessing was not slowed")
	}
	now = now.Add(wait)
	if th.Attempt("a", now) != 0 {
		t.Fatal("refused after waiting")
	}
	if next := th.Attempt("a", now); next <= wait {
		t.Fatalf("delay did not grow: %v then %v", wait, next)
	}
	th.Succeeded("a")
	if th.Attempt("a", now) != 0 {
		t.Fatal("success did not clear the count")
	}
}
