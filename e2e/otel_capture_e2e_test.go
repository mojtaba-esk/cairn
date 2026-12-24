//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestOTelDemoPaymentFailureCapture(t *testing.T) {
	if os.Getenv("CAIRN_OTEL_DEMO_URL") == "" && !frontendUp() {
		t.Skip("OpenTelemetry Demo is not running on localhost:8080")
	}
	base := os.Getenv("CAIRN_OTEL_DEMO_URL")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	compose := os.Getenv("CAIRN_OTEL_COMPOSE")
	if compose == "" {
		compose = "/home/moji/Moji/opentelemetry-demo/compose.yaml"
	}
	if _, err := os.Stat(compose); err != nil {
		t.Skip("OTel compose file not found")
	}
	setPaymentFailure(t, base, "100%")
	t.Cleanup(func() { setPaymentFailure(t, base, "off") })
	placeFailingOrder(t, base)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ctr, err := postgres.Run(ctx,
		"pgvector/pgvector:pg16",
		postgres.WithDatabase("cairn"),
		postgres.WithUsername("cairn"),
		postgres.WithPassword("cairn"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctr.Terminate(context.Background()) })
	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	root := repoRoot(t)
	bin := filepath.Join(t.TempDir(), "cairn")
	build := exec.Command("go", "build", "-o", bin, "./cmd/cairn")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	env := append(os.Environ(), "CAIRN_DATABASE_URL="+url)
	cfg := filepath.Join(t.TempDir(), "missing-cairn.yaml")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"--config", cfg}, args...)...)
		cmd.Dir = root
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	snapDir := t.TempDir()
	snap := filepath.Join(snapDir, "otel.md")
	since := time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339)
	until := time.Now().UTC().Add(time.Minute).Format(time.RFC3339)
	run("capture", "--system", "opentelemetry-demo", "--symptom", "checkout PAYMENT_FAILED",
		"--since", since, "--until", until, "--compose", compose,
		"--compose-service", "payment", "--compose-service", "checkout", "--out", snap)
	body, err := os.ReadFile(snap)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(bytes.ToLower(body), []byte("payment request failed")) {
		t.Fatalf("snapshot missing payment failure: %s", body)
	}
	run("migrate", "up")
	run("ingest", snapDir)
	ask := run("ask", "Why did checkout payment fail?")
	if !bytes.Contains(bytes.ToLower([]byte(ask)), []byte("payment")) && !bytes.Contains(bytes.ToLower([]byte(ask)), []byte("token")) {
		t.Fatalf("ask: %s", ask)
	}
}

func frontendUp() bool {
	client := &http.Client{
		Timeout: 2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get("http://127.0.0.1:8080/feature/api/read")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return false
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return false
	}
	_, ok := body["flags"]
	return ok
}

func setPaymentFailure(t *testing.T, base, variant string) {
	t.Helper()
	resp, err := http.Get(base + "/feature/api/read")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	flags := body["flags"].(map[string]any)
	flag := flags["paymentFailure"].(map[string]any)
	flag["defaultVariant"] = variant
	payload, _ := json.Marshal(map[string]any{"data": body})
	wresp, err := http.Post(base+"/feature/api/write", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, wresp.Body)
	_ = wresp.Body.Close()
	time.Sleep(2 * time.Second)
}

func placeFailingOrder(t *testing.T, base string) {
	t.Helper()
	user := "cairn-otel-e2e"
	cart, _ := json.Marshal(map[string]any{"userId": user, "item": map[string]any{"productId": "0PUK6V6EV0", "quantity": 1}})
	resp, err := http.Post(base+"/api/cart", "application/json", bytes.NewReader(cart))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	order := map[string]any{
		"userId": user, "userCurrency": "USD",
		"email": "cypress-test@example.com",
		"address": map[string]string{
			"streetAddress": "1600 Amphitheatre Parkway", "city": "Mountain View",
			"state": "CA", "country": "USA", "zipCode": "94043",
		},
		"creditCard": map[string]any{
			"creditCardNumber": "4432801561520454", "creditCardCvv": 123,
			"creditCardExpirationYear": 2028, "creditCardExpirationMonth": 1,
		},
	}
	b, _ := json.Marshal(order)
	oresp, err := http.Post(base+"/api/checkout?currencyCode=USD", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer oresp.Body.Close()
	if oresp.StatusCode != 422 {
		raw, _ := io.ReadAll(oresp.Body)
		t.Fatalf("expected payment failure 422, got %d %s", oresp.StatusCode, raw)
	}
	time.Sleep(time.Second)
}
