// Package e2e starts the whole platform with Docker Compose and buys something
// through the gateway. It runs with E2E=1 and in GitHub Actions.
package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

var env = append(os.Environ(),
	"COMPOSE_PROJECT_NAME=ecommerce-e2e",
	"JWT_SECRET=e2e-access", "JWT_REFRESH_SECRET=e2e-refresh",
	"ADMIN_EMAIL=admin@example.com", "ADMIN_PASSWORD=e2e-admin",
	"PAYMENT_SIMULATION=true",
)

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = "../..", env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		if ok() {
			return
		}
	}
	t.Errorf("timed out: %s", what)
}

type queue struct {
	Name      string `json:"name"`
	Messages  int    `json:"messages"`
	Consumers int    `json:"consumers"`
}

func queues(t *testing.T) map[string]queue {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:15672/api/queues", nil)
	req.SetBasicAuth("guest", "guest")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	var list []queue
	_ = json.NewDecoder(resp.Body).Decode(&list)
	byName := map[string]queue{}
	for _, q := range list {
		byName[q.Name] = q
	}
	return byName
}

func TestBuyingSomething(t *testing.T) {
	if os.Getenv("E2E") == "" && os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("set E2E=1 to start the platform with Docker Compose")
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(run(t, "docker", "compose", "logs", "--no-color", "--tail=60"))
		}
		run(t, "docker", "compose", "down", "--volumes")
	})
	run(t, "docker", "compose", "up", "--build", "--detach", "--wait", "--wait-timeout", "240")

	mails := func(kind string) int {
		return strings.Count(run(t, "docker", "compose", "logs", "--no-color", "notification-service"), kind)
	}
	connected := func() bool {
		q := queues(t)
		return q["order.payment_events"].Consumers == 1 && q["notification.order.confirmed"].Consumers == 1 &&
			q["notification.payment.succeeded"].Consumers == 1
	}

	// The second round follows a restart of the broker: everybody has to notice
	// and connect again.
	for round := 1; round <= 2; round++ {
		eventually(t, "services connected to RabbitMQ", connected)
		t.Log(run(t, "scripts/smoke.sh"))
		for _, kind := range []string{"Order confirmation sent", "Order cancellation sent", "Payment confirmation sent"} {
			eventually(t, kind, func() bool { return mails(kind) == round })
		}
		eventually(t, "all queues are empty", func() bool {
			for _, q := range queues(t) {
				if q.Messages != 0 {
					return false
				}
			}
			return true
		})
		if round == 1 {
			run(t, "docker", "compose", "restart", "rabbitmq")
			time.Sleep(5 * time.Second)
		}
	}
}
