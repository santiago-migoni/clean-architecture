package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	customersinput "example.com/shop/internal/modules/customers/application/ports/input"
	loyaltydomain "example.com/shop/internal/modules/loyalty/domain"
	loyaltyinmemory "example.com/shop/internal/modules/loyalty/infrastructure/gateways/inmemory"
	ordersinmemory "example.com/shop/internal/modules/orders/infrastructure/gateways/inmemory"
	"example.com/shop/internal/platform/events"
)

// The same HTTP scenarios against the PRODUCTION composition root (SQLite) and the TEST one (in-memory).
func roots(t *testing.T) map[string]http.Handler {
	production, err := New(Config{DatabaseDSN: ":memory:", AuditLog: func(string) {}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { production.DB.Close() })
	return map[string]http.Handler{"production": production.Handler, "in-memory": NewForTest().Handler}
}

func call(h http.Handler, method, path, body string) (int, map[string]any) {
	return callIn(h, "", method, path, body)
}

// callIn sends the request with an Accept-Language header (none when it is empty).
func callIn(h http.Handler, acceptLanguage, method, path, body string) (int, map[string]any) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if acceptLanguage != "" {
		req.Header.Set("Accept-Language", acceptLanguage)
	}
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestHTTP(t *testing.T) {
	for name, h := range roots(t) {
		t.Run(name, func(t *testing.T) {
			status, created := call(h, "POST", "/customers", `{"name":"Ada","email":"ADA@example.com"}`)
			id, _ := created["customerId"].(string)
			if status != 201 || id == "" {
				t.Fatalf("register: %d %v", status, created)
			}
			if status, found := call(h, "GET", "/customers/"+id, ""); status != 200 || found["email"] != "ada@example.com" {
				t.Fatalf("get: %d %v", status, found)
			}
			if status, _ := call(h, "GET", "/customers/ghost", ""); status != 404 {
				t.Fatalf("unknown customer: %d", status)
			}
			if status, body := call(h, "POST", "/customers", `{"name":"Other","email":"ada@example.com"}`); status != 409 || body["code"] != "EMAIL_ALREADY_REGISTERED" || body["message"] != "Email ada@example.com is already registered" {
				t.Fatalf("duplicate email: %d %v", status, body)
			}
			if status, _ := call(h, "GET", "/customers/"+id, ""); status != 200 {
				t.Fatal("the first customer did not survive the duplicate")
			}
			if status, body := call(h, "POST", "/customers", `{"name":"Ada","email":"nope"}`); status != 400 || body["code"] != "INVALID_CUSTOMER" || body["message"] != "Customer email is not valid" {
				t.Fatalf("invalid customer: %d %v", status, body)
			}
			items := `[{"productId":"p1","quantity":3,"unitPriceCents":250},{"productId":"p2","quantity":1,"unitPriceCents":1000}]`
			if status, body := call(h, "POST", "/orders", `{"customerId":"`+id+`","items":`+items+`}`); status != 201 || body["statusLabel"] != "Pending" || body["total"] != "$17.50" {
				t.Fatalf("place order: %d %v", status, body)
			}
			if status, body := call(h, "POST", "/orders", `{"customerId":"ghost","items":`+items+`}`); status != 404 || body["code"] != "CUSTOMER_NOT_FOUND" {
				t.Fatalf("unknown customer order: %d %v", status, body)
			}
			if status, body := call(h, "POST", "/orders", `{"customerId":"`+id+`","items":[]}`); status != 400 || body["code"] != "INVALID_ORDER" {
				t.Fatalf("invalid order: %d %v", status, body)
			}
			if status, body := call(h, "POST", "/orders", `{`); status != 400 || body["code"] != "MALFORMED_JSON" || body["message"] != "Malformed JSON" {
				t.Fatalf("malformed JSON: %d %v", status, body)
			}
		})
	}
}

func TestAnswersInTheLanguageOfAcceptLanguageAndInEnglishWhenItIsNotSpoken(t *testing.T) {
	const es = "es-AR,es;q=0.9,en;q=0.5"
	for name, h := range roots(t) {
		t.Run(name, func(t *testing.T) {
			_, created := call(h, "POST", "/customers", `{"name":"Ada","email":"ada@example.com"}`)
			id, _ := created["customerId"].(string)
			cases := []struct {
				language, method, path, body string
				status                       int
				code, message                string
			}{
				{es, "POST", "/customers", `{"name":"Ada","email":"nope"}`, 400, "INVALID_CUSTOMER", "El email del cliente no es válido"},
				{es, "POST", "/customers", `{`, 400, "MALFORMED_JSON", "JSON mal formado"},
				{es, "GET", "/customers/ghost", "", 404, "CUSTOMER_NOT_FOUND", "No existe el cliente ghost"},
				{es, "POST", "/orders", `{"customerId":"` + id + `","items":[]}`, 400, "INVALID_ORDER", "El pedido debe tener al menos una línea"},
				{es, "POST", "/orders", `{`, 400, "MALFORMED_JSON", "JSON mal formado"},
				{"fr-FR,de;q=0.8", "GET", "/customers/ghost", "", 404, "CUSTOMER_NOT_FOUND", "Customer ghost not found"},
			}
			for _, tc := range cases {
				if status, body := callIn(h, tc.language, tc.method, tc.path, tc.body); status != tc.status || body["code"] != tc.code || body["message"] != tc.message {
					t.Errorf("%s %s %s [%s]: got %d %v", tc.method, tc.path, tc.body, tc.language, status, body)
				}
			}
			items := `[{"productId":"p1","quantity":1,"unitPriceCents":250}]`
			if status, body := callIn(h, es, "POST", "/orders", `{"customerId":"`+id+`","items":`+items+`}`); status != 201 || body["statusLabel"] != "Pendiente" || body["total"] != "$2.50" {
				t.Errorf("place order in Spanish: %d %v", status, body)
			}
		})
	}
}

func TestLoyaltyGivesAWelcomeBonusAndAwardsPointsForEachPlacedOrderThroughThePublishedEvents(t *testing.T) {
	for name, h := range roots(t) {
		t.Run(name, func(t *testing.T) {
			_, created := call(h, "POST", "/customers", `{"name":"Ada","email":"ada@example.com"}`)
			id, _ := created["customerId"].(string)
			if status, body := call(h, "GET", "/loyalty/"+id, ""); status != 200 || body["customerId"] != id || body["points"] != 10.0 {
				t.Fatalf("after registering (welcome bonus): %d %v", status, body)
			}
			item := func(quantity, cents int) string {
				return fmt.Sprintf(`{"productId":"p1","quantity":%d,"unitPriceCents":%d}`, quantity, cents)
			}
			call(h, "POST", "/orders", `{"customerId":"`+id+`","items":[`+item(3, 250)+`,`+item(1, 1000)+`]}`) // $17.50 → 17
			if _, body := call(h, "GET", "/loyalty/"+id, ""); body["points"] != 27.0 {
				t.Fatalf("after a $17.50 order: %v", body)
			}
			call(h, "POST", "/orders", `{"customerId":"`+id+`","items":[`+item(2, 250)+`]}`) // $5.00 → 5
			call(h, "POST", "/orders", `{"customerId":"`+id+`","items":[]}`)                 // not placed: no points
			if status, body := call(h, "GET", "/loyalty/"+id, ""); status != 200 || body["points"] != 32.0 {
				t.Fatalf("after the orders: %d %v", status, body)
			}
			if _, body := call(h, "GET", "/loyalty/ghost", ""); body["points"] != 0.0 {
				t.Fatalf("a customer loyalty never heard of: %v", body)
			}
		})
	}
}

// flakyAwards is loyalty's repository failing while down: loyalty breaks, and neither customers nor orders notice.
type flakyAwards struct {
	*loyaltyinmemory.AwardRepository
	down bool
}

func (f *flakyAwards) Add(ctx context.Context, a *loyaltydomain.PointsAward) (bool, error) {
	if f.down {
		return false, errors.New("loyalty is down")
	}
	return f.AwardRepository.Add(ctx, a)
}

// The production wiring on in-memory gateways and a broken loyalty: the customer and the order are stored, the
// failures reported, and once loyalty is back a later drain delivers the events the outboxes kept (at least once).
func TestAFailingSubscriberNeverFailsTheOrderAndALaterDrainDeliversItsEvent(t *testing.T) {
	var reported []string
	awards := &flakyAwards{AwardRepository: loyaltyinmemory.NewAwardRepository(), down: true}
	app := newTestApp(awards, func(err error, e events.Event, gaveUp bool) {
		reported = append(reported, fmt.Sprintf("%s gaveUp=%v: %v", e.EventType(), gaveUp, err))
	})
	h := app.Handler

	_, created := call(h, "POST", "/customers", `{"name":"Ada","email":"ada@example.com"}`)
	id := created["customerId"].(string)
	status, body := call(h, "POST", "/orders", `{"customerId":"`+id+`","items":[{"productId":"p1","quantity":3,"unitPriceCents":250},{"productId":"p2","quantity":1,"unitPriceCents":1000}]}`)
	if status != 201 || body["statusLabel"] != "Pending" || app.Orders.Count() != 1 {
		t.Fatalf("the order was not placed: %d %v", status, body)
	}
	// Every commit drains every outbox: the order's drain retried the customer's event as well.
	want := []string{"customers.customer-registered.v1", "customers.customer-registered.v1", "orders.order-placed.v1"}
	if len(reported) != len(want) {
		t.Fatalf("reported %q", reported)
	}
	for i, r := range reported {
		if !strings.HasPrefix(r, want[i]+" gaveUp=false: ") || !strings.HasSuffix(r, "loyalty is down") {
			t.Fatalf("reported %q", reported)
		}
	}
	if _, body := call(h, "GET", "/loyalty/"+id, ""); body["points"] != 0.0 {
		t.Fatalf("loyalty was down, yet: %v", body)
	}

	awards.down = false
	app.Drain(context.Background())
	if _, body := call(h, "GET", "/loyalty/"+id, ""); body["points"] != 27.0 {
		t.Fatalf("after the retry: %v", body)
	}
	app.Drain(context.Background()) // nothing left: delivered once more would still count once
	if _, body := call(h, "GET", "/loyalty/"+id, ""); body["points"] != 27.0 || len(reported) != 3 {
		t.Fatalf("after another drain: %v, reported %q", body, reported)
	}
}

func TestAnEventThatKeepsFailingIsGivenUpAndReportedAfterOutboxMaxAttempts(t *testing.T) {
	var gaveUp []string
	attempts := 0
	app := newTestApp(&flakyAwards{AwardRepository: loyaltyinmemory.NewAwardRepository(), down: true}, func(_ error, e events.Event, giveUp bool) {
		attempts++
		if giveUp {
			gaveUp = append(gaveUp, e.EventType())
		}
	})
	call(app.Handler, "POST", "/customers", `{"name":"Ada","email":"ada@example.com"}`) // attempt 1, after the commit
	for range OutboxMaxAttempts {
		app.Drain(context.Background()) // attempts 2..10, then nothing left to try
	}
	if OutboxMaxAttempts != 10 || attempts != 10 || !slices.Equal(gaveUp, []string{"customers.customer-registered.v1"}) {
		t.Fatalf("%d attempts, gave up on %v", attempts, gaveUp)
	}
}

func TestTheAuditLogRecordsEveryIntegrationEvent(t *testing.T) {
	var lines []string
	app, err := New(Config{DatabaseDSN: ":memory:", AuditLog: func(l string) { lines = append(lines, l) }})
	if err != nil {
		t.Fatal(err)
	}
	defer app.DB.Close()
	_, created := call(app.Handler, "POST", "/customers", `{"name":"Ada","email":"ada@example.com"}`)
	id := created["customerId"].(string)
	_, placed := call(app.Handler, "POST", "/orders", `{"customerId":"`+id+`","items":[{"productId":"p1","quantity":1,"unitPriceCents":250}]}`)
	want := []string{
		`customers.customer-registered.v1 {"customerId":"` + id + `"}`,
		`orders.order-placed.v1 {"orderId":"` + placed["orderId"].(string) + `","customerId":"` + id + `","totalCents":250}`,
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("got %q, want %q", lines, want)
	}
}

func TestEachEventIsPublishedOnceAndOnlyForWhatWasStored(t *testing.T) {
	app := NewForTest()
	_, created := call(app.Handler, "POST", "/customers", `{"name":"Ada","email":"ada@example.com"}`)
	call(app.Handler, "POST", "/customers", `{"name":"Other","email":"ada@example.com"}`) // a duplicate: not registered
	call(app.Handler, "POST", "/orders", `{"customerId":"ghost","items":[{"productId":"p","quantity":1,"unitPriceCents":1}]}`)
	call(app.Handler, "POST", "/orders", `{"customerId":"`+created["customerId"].(string)+`","items":[{"productId":"p","quantity":1,"unitPriceCents":1}]}`)
	app.Drain(context.Background()) // nothing left to publish
	var types []string
	for _, e := range *app.Published {
		types = append(types, e.EventType())
	}
	if !slices.Equal(types, []string{"customers.customer-registered.v1", "orders.order-placed.v1"}) || app.Orders.Count() != 1 {
		t.Fatalf("published %v for %d orders", types, app.Orders.Count())
	}
}

// Presenters hold the view model, so composeOrders must build a NEW one per call. Tested on the factory
// itself: requests over this synchronous stack never interleave, so a concurrency test could not see sharing.
func TestEachRequestGetsItsOwnPresenter(t *testing.T) {
	make := composeOrders(ordersinmemory.NewOrderRepository(nil, nil), func() string { return "o-1" }, noCustomers{}, "en")
	a, b := make("en"), make("en")
	if a.Presenter == b.Presenter {
		t.Fatal("two requests share a presenter")
	}
	_ = a.Controller.Handle(t.Context(), bytes.NewBufferString(`{"customerId":"ghost","items":[{"productId":"p","quantity":1,"unitPriceCents":1}]}`))
	if !a.Presenter.HasError() || b.Presenter.HasError() || b.Presenter.ViewModel != nil {
		t.Fatal("the state of one request leaked into the other")
	}
}

type noCustomers struct{}

func (noCustomers) Execute(context.Context, string) (*customersinput.CustomerView, error) {
	return nil, nil
}
