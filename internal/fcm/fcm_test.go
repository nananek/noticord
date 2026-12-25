package fcm

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func writeCredentials(t *testing.T, projectID string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	sa := map[string]any{
		"type":         "service_account",
		"project_id":   projectID,
		"private_key":  string(pemBytes),
		"client_email": "noticord@test-project.iam.gserviceaccount.com",
		"token_uri":    "https://oauth2.googleapis.com/token",
	}
	raw, err := json.Marshal(sa)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sa.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadCredentials(t *testing.T) {
	creds, err := LoadCredentials(writeCredentials(t, "test-project"))
	if err != nil {
		t.Fatal(err)
	}
	if creds.ProjectID != "test-project" || creds.ClientEmail == "" || creds.PrivateKey == nil {
		t.Fatalf("unexpected credentials: %+v", creds)
	}
	if _, err := LoadCredentials(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("missing file should fail")
	}
}

func TestLoadCredentialsRejectsNonServiceAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sa.json")
	if err := os.WriteFile(path, []byte(`{"type":"authorized_user","project_id":"p"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCredentials(path); err == nil {
		t.Fatal("non service account should fail")
	}
}

func TestSendUsesOAuthAndFCMv1(t *testing.T) {
	creds, err := LoadCredentials(writeCredentials(t, "test-project"))
	if err != nil {
		t.Fatal(err)
	}
	var tokenCalls atomic.Int32
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenCalls.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "grant_type=urn") || !strings.Contains(string(body), "assertion=") {
			t.Errorf("unexpected token request: %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3600}`))
	}))
	defer tokenSrv.Close()

	var gotAuth, gotPath string
	var mu sync.Mutex
	var gotBodies []string
	sendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotBodies = append(gotBodies, string(body))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/test-project/messages/1"}`))
	}))
	defer sendSrv.Close()

	s := New(creds, Options{TokenURL: tokenSrv.URL, SendBase: sendSrv.URL, Client: http.DefaultClient})
	results := s.Send(context.Background(), []string{"fcm-token-1", "fcm-token-2"}, Message{
		Title: "タイトル", Body: "本文", Data: map[string]string{"url": "/?c=1"},
	})
	if len(results) != 2 {
		t.Fatalf("results = %d", len(results))
	}
	for _, res := range results {
		if res.Err != nil || res.Status != http.StatusOK || res.Unregistered {
			t.Fatalf("unexpected result: %+v", res)
		}
	}
	if gotAuth != "Bearer ya29.test" {
		t.Errorf("authorization = %q", gotAuth)
	}
	if gotPath != "/v1/projects/test-project/messages:send" {
		t.Errorf("path = %q", gotPath)
	}
	// 送信は並列に行われるため、届いた順序ではなく中身の集合で確かめる。
	joined := strings.Join(gotBodies, "\n")
	if len(gotBodies) != 2 ||
		!strings.Contains(joined, `"token":"fcm-token-1"`) ||
		!strings.Contains(joined, `"token":"fcm-token-2"`) ||
		!strings.Contains(joined, `"title":"タイトル"`) ||
		!strings.Contains(joined, `"priority":"HIGH"`) {
		t.Errorf("unexpected send bodies: %s", joined)
	}
	if tokenCalls.Load() != 1 {
		t.Errorf("token endpoint calls = %d, want 1 (cached)", tokenCalls.Load())
	}
}

func TestSendDataOnlyOmitsNotification(t *testing.T) {
	creds, err := LoadCredentials(writeCredentials(t, "test-project"))
	if err != nil {
		t.Fatal(err)
	}
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3600}`))
	}))
	defer tokenSrv.Close()
	var mu sync.Mutex
	var got string
	sendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = string(body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/test-project/messages/1"}`))
	}))
	defer sendSrv.Close()

	s := New(creds, Options{TokenURL: tokenSrv.URL, SendBase: sendSrv.URL, Client: http.DefaultClient})
	results := s.Send(context.Background(), []string{"fcm-token-1"}, Message{
		Title:    "Title",
		Body:     "Body",
		Data:     map[string]string{"type": "message", "channel_id": "c1"},
		DataOnly: true,
	})
	if len(results) != 1 || results[0].Err != nil || results[0].Status != http.StatusOK {
		t.Fatalf("unexpected results: %+v", results)
	}
	var payload struct {
		Message struct {
			Notification map[string]string `json:"notification"`
			Data         map[string]string `json:"data"`
		} `json:"message"`
	}
	mu.Lock()
	raw := got
	mu.Unlock()
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Message.Notification != nil {
		t.Fatalf("data-only message has notification: %s", raw)
	}
	for key, want := range map[string]string{
		"title": "Title", "body": "Body", "type": "message", "channel_id": "c1",
	} {
		if payload.Message.Data[key] != want {
			t.Errorf("data[%s] = %q, want %q (%s)", key, payload.Message.Data[key], want, raw)
		}
	}
}

func TestSendMarksUnregistered(t *testing.T) {
	creds, err := LoadCredentials(writeCredentials(t, "test-project"))
	if err != nil {
		t.Fatal(err)
	}
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3600}`))
	}))
	defer tokenSrv.Close()
	sendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`))
	}))
	defer sendSrv.Close()

	s := New(creds, Options{TokenURL: tokenSrv.URL, SendBase: sendSrv.URL, Client: http.DefaultClient})
	results := s.Send(context.Background(), []string{"dead-token"}, Message{Title: "t", Body: "b"})
	if len(results) != 1 || !results[0].Unregistered {
		t.Fatalf("expected unregistered result: %+v", results)
	}
	_ = time.Now
}
