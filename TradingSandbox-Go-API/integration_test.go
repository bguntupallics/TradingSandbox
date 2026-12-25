//go:build integration

package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// ---------------------------------------------------------------------------
// Config: override via env vars if your dev setup differs
// ---------------------------------------------------------------------------

var (
	baseURL = envOr("TEST_API_URL", "http://localhost:8080")
	dbDSN   = envOr("TEST_DB_DSN", "postgres://postgres:postgres@localhost:5432/tradingsandbox?sslmode=disable")

	testEmail     = fmt.Sprintf("inttest_%d@test.com", time.Now().UnixNano())
	testPassword  = fmt.Sprintf("Int-Test-%d", time.Now().UnixNano())
	testFirstName = "IntTest"
	testLastName  = "User"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

type testClient struct {
	http *http.Client
	t    *testing.T
}

func newTestClient(t *testing.T) *testClient {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &testClient{
		http: &http.Client{
			Jar:     jar,
			Timeout: 30 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse // don't follow redirects
			},
		},
		t: t,
	}
}

func (c *testClient) do(method, path string, body interface{}) *http.Response {
	c.t.Helper()
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body: %v", err)
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, baseURL+path, reqBody)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp
}

func (c *testClient) get(path string) *http.Response { return c.do("GET", path, nil) }
func (c *testClient) post(path string, body interface{}) *http.Response {
	return c.do("POST", path, body)
}
func (c *testClient) delete(path string) *http.Response { return c.do("DELETE", path, nil) }

func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return b
}

func readJSON(t *testing.T, resp *http.Response) map[string]interface{} {
	t.Helper()
	b := readBody(t, resp)
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal JSON: %v\nbody: %s", err, string(b))
	}
	return m
}

func readJSONArray(t *testing.T, resp *http.Response) []interface{} {
	t.Helper()
	b := readBody(t, resp)
	var a []interface{}
	if err := json.Unmarshal(b, &a); err != nil {
		t.Fatalf("unmarshal JSON array: %v\nbody: %s", err, string(b))
	}
	return a
}

func requireStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("status = %d, want %d; body: %s", resp.StatusCode, want, string(b))
	}
}

func requireField(t *testing.T, m map[string]interface{}, key string) interface{} {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Fatalf("missing field %q in %v", key, m)
	}
	return v
}

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dbDSN)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	return db
}

// ---------------------------------------------------------------------------
// Tests — executed in order via a single top-level test
// ---------------------------------------------------------------------------

func TestIntegration(t *testing.T) {
	client := newTestClient(t)
	db := openDB(t)
	defer db.Close()

	var testUsername string // captured after /me

	// -----------------------------------------------------------------------
	// 1. Health Check
	// -----------------------------------------------------------------------
	t.Run("HealthCheck", func(t *testing.T) {
		resp := client.get("/actuator/health")
		requireStatus(t, resp, 200)
		m := readJSON(t, resp)
		if m["status"] != "UP" {
			t.Fatalf("health status = %v, want UP", m["status"])
		}
	})

	// -----------------------------------------------------------------------
	// 2. Auth Flow
	// -----------------------------------------------------------------------
	t.Run("Auth", func(t *testing.T) {
		t.Run("Register", func(t *testing.T) {
			resp := client.post("/api/auth/register", map[string]string{
				"email":     testEmail,
				"password":  testPassword,
				"firstName": testFirstName,
				"lastName":  testLastName,
			})
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "codes")
		})

		t.Run("Login", func(t *testing.T) {
			resp := client.post("/api/auth/login", map[string]string{
				"email":    testEmail,
				"password": testPassword,
			})
			requireStatus(t, resp, 200)

			// Verify jwt cookie is set
			u, _ := url.Parse(baseURL)
			cookies := client.http.Jar.Cookies(u)
			found := false
			for _, c := range cookies {
				if c.Name == "jwt" {
					found = true
					break
				}
			}
			if !found {
				t.Fatal("jwt cookie not set after login")
			}
		})

		t.Run("Me", func(t *testing.T) {
			resp := client.get("/api/auth/me")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "username")
			requireField(t, m, "email")
			if m["email"] != testEmail {
				t.Fatalf("email = %v, want %v", m["email"], testEmail)
			}
			testUsername = m["username"].(string)
			t.Logf("test user username: %s", testUsername)
		})

		t.Run("Logout", func(t *testing.T) {
			resp := client.post("/api/auth/logout", nil)
			requireStatus(t, resp, 200)

			// Cookie should be cleared — verify by trying /me
			resp2 := client.get("/api/auth/me")
			if resp2.StatusCode != 401 {
				readBody(t, resp2) // drain
				t.Fatalf("expected 401 after logout, got %d", resp2.StatusCode)
			}
			readBody(t, resp2) // drain
		})

		t.Run("LoginAgain", func(t *testing.T) {
			resp := client.post("/api/auth/login", map[string]string{
				"email":    testEmail,
				"password": testPassword,
			})
			requireStatus(t, resp, 200)
			readBody(t, resp) // drain
		})
	})

	// -----------------------------------------------------------------------
	// 3. Account Endpoints
	// -----------------------------------------------------------------------
	t.Run("Account", func(t *testing.T) {
		t.Run("GetProfile", func(t *testing.T) {
			resp := client.get("/api/account")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "id")
			requireField(t, m, "username")
			requireField(t, m, "email")
			requireField(t, m, "firstName")
			requireField(t, m, "lastName")
			requireField(t, m, "cashBalance")
			requireField(t, m, "emailVerified")
			requireField(t, m, "themePreference")
			requireField(t, m, "authProvider")
			requireField(t, m, "profileComplete")

			if m["emailVerified"] != true {
				t.Fatalf("emailVerified = %v, want true", m["emailVerified"])
			}
		})

		t.Run("GetBalance", func(t *testing.T) {
			resp := client.get("/api/account/balance")
			requireStatus(t, resp, 200)
			b := readBody(t, resp)
			// Balance is returned as a JSON string (decimal) like "100000"
			s := string(bytes.TrimSpace(b))
			// Remove surrounding quotes if present
			s = trimQuotes(s)
			_, err := strconv.ParseFloat(s, 64)
			if err != nil {
				t.Fatalf("balance not a number: %s", string(b))
			}
		})

		t.Run("GetTheme", func(t *testing.T) {
			resp := client.get("/api/account/theme")
			requireStatus(t, resp, 200)
			b := readBody(t, resp)
			s := string(bytes.TrimSpace(b))
			s = trimQuotes(s)
			if s != "LIGHT" && s != "DARK" && s != "SYSTEM" {
				t.Fatalf("theme = %q, want LIGHT, DARK, or SYSTEM", s)
			}
		})

		t.Run("ChangeTheme", func(t *testing.T) {
			resp := client.post("/api/account/change-theme", map[string]string{"theme": "DARK"})
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			newTheme := m["themePreference"].(string)
			if newTheme != "DARK" {
				t.Fatalf("theme = %q, want DARK", newTheme)
			}
		})

		t.Run("UpdateProfile", func(t *testing.T) {
			resp := client.post("/api/account/update", map[string]string{
				"email":     testEmail,
				"firstName": "UpdatedFirst",
				"lastName":  testLastName,
			})
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			if m["firstName"] != "UpdatedFirst" {
				t.Fatalf("firstName = %v, want UpdatedFirst", m["firstName"])
			}
		})
	})

	// -----------------------------------------------------------------------
	// 4. Price Endpoints (requires live FastAPI)
	// -----------------------------------------------------------------------
	t.Run("Prices", func(t *testing.T) {
		t.Run("MarketStatus", func(t *testing.T) {
			resp := client.get("/api/prices/market-status")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "open")
			requireField(t, m, "nextOpen")
			requireField(t, m, "nextClose")
		})

		t.Run("LatestTrade", func(t *testing.T) {
			resp := client.get("/api/prices/AAPL/latest-trade")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "price")
			requireField(t, m, "timestamp")
			requireField(t, m, "volume")
		})

		t.Run("SearchStocks", func(t *testing.T) {
			resp := client.get("/api/prices/search/AAPL?limit=5")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			suggestions := requireField(t, m, "suggestions")
			arr, ok := suggestions.([]interface{})
			if !ok || len(arr) == 0 {
				t.Fatal("expected non-empty suggestions array")
			}
			first := arr[0].(map[string]interface{})
			requireField(t, first, "symbol")
			requireField(t, first, "name")
			requireField(t, first, "exchange")
		})

		t.Run("ValidateAAPL", func(t *testing.T) {
			resp := client.get("/api/prices/validate/AAPL")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			if m["valid"] != true {
				t.Fatalf("valid = %v, want true", m["valid"])
			}
			requireField(t, m, "symbol")
			requireField(t, m, "name")
			requireField(t, m, "exchange")
			requireField(t, m, "tradable")
		})

		t.Run("ValidateInvalid", func(t *testing.T) {
			resp := client.get("/api/prices/validate/ZZZZZ")
			requireStatus(t, resp, 404)
			m := readJSON(t, resp)
			if m["valid"] != false {
				t.Fatalf("valid = %v, want false", m["valid"])
			}
		})

		t.Run("CompanyInfo", func(t *testing.T) {
			resp := client.get("/api/prices/company-info/AAPL")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "symbol")
			requireField(t, m, "name")
			requireField(t, m, "sector")
		})

		t.Run("Period1W", func(t *testing.T) {
			resp := client.get("/api/prices/AAPL/period/1W")
			requireStatus(t, resp, 200)
			arr := readJSONArray(t, resp)
			if len(arr) == 0 {
				t.Fatal("expected non-empty price array for 1W")
			}
			first := arr[0].(map[string]interface{})
			requireField(t, first, "symbol")
			requireField(t, first, "timestamp")
			requireField(t, first, "dateLabel")
			requireField(t, first, "closingPrice")
		})

		t.Run("Period5Y", func(t *testing.T) {
			resp := client.get("/api/prices/AAPL/period/5Y")
			requireStatus(t, resp, 200)
			arr := readJSONArray(t, resp)
			if len(arr) == 0 {
				t.Fatal("expected non-empty price array for 5Y")
			}
		})
	})

	// -----------------------------------------------------------------------
	// 5. Trading Flow
	// -----------------------------------------------------------------------
	var tradeQueued bool
	var pendingOrderID float64

	t.Run("Trading", func(t *testing.T) {
		t.Run("ExecuteBuy", func(t *testing.T) {
			resp := client.post("/api/trade/execute", map[string]interface{}{
				"symbol":   "AAPL",
				"quantity": 1,
				"type":     "BUY",
			})
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)

			queued, _ := m["queued"].(bool)
			tradeQueued = queued

			if queued {
				t.Log("trade was queued (market closed)")
			} else {
				requireField(t, m, "tradeId")
				requireField(t, m, "pricePerShare")
				requireField(t, m, "totalCost")
				requireField(t, m, "remainingCashBalance")
				t.Logf("trade executed: price=%v", m["pricePerShare"])
			}
		})

		t.Run("GetPortfolio", func(t *testing.T) {
			resp := client.get("/api/trade/portfolio")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "cashBalance")
			requireField(t, m, "holdingsValue")
			requireField(t, m, "totalPortfolioValue")
			requireField(t, m, "holdings")
		})

		t.Run("GetPortfolioHistory", func(t *testing.T) {
			for _, days := range []int{1, 7, 30, 9999} {
				resp := client.get(fmt.Sprintf("/api/trade/portfolio/history?days=%d", days))
				requireStatus(t, resp, 200)
				var points []struct {
					Date       string  `json:"date"`
					TotalValue float64 `json:"totalValue"`
				}
				if err := json.Unmarshal(readBody(t, resp), &points); err != nil {
					t.Fatalf("days=%d: history not array: %v", days, err)
				}
				if len(points) == 0 {
					t.Fatalf("days=%d: expected at least the live value", days)
				}
				for i := 1; i < len(points); i++ {
					if points[i].Date < points[i-1].Date {
						t.Fatalf("days=%d: out of order at %d: %s after %s", days, i, points[i].Date, points[i-1].Date)
					}
				}
			}
		})

		t.Run("GetTradeHistory", func(t *testing.T) {
			resp := client.get("/api/trade/history")
			requireStatus(t, resp, 200)
			// Without pagination params, returns array
			b := readBody(t, resp)
			// Could be array or could be empty array
			var arr []interface{}
			if err := json.Unmarshal(b, &arr); err != nil {
				t.Fatalf("history not array: %v\nbody: %s", err, string(b))
			}
			if !tradeQueued && len(arr) == 0 {
				t.Fatal("expected at least 1 trade in history")
			}
		})

		t.Run("GetTradeHistoryPaginated", func(t *testing.T) {
			resp := client.get("/api/trade/history?page=0&size=10")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "content")
			requireField(t, m, "totalPages")
			requireField(t, m, "totalElements")
			requireField(t, m, "number")
			requireField(t, m, "size")
			requireField(t, m, "first")
			requireField(t, m, "last")
			requireField(t, m, "empty")
		})

		if !tradeQueued {
			t.Run("ExecuteSell", func(t *testing.T) {
				resp := client.post("/api/trade/execute", map[string]interface{}{
					"symbol":   "AAPL",
					"quantity": 1,
					"type":     "SELL",
				})
				requireStatus(t, resp, 200)
				readBody(t, resp) // drain
			})
		} else {
			t.Run("PendingOrders", func(t *testing.T) {
				resp := client.get("/api/trade/pending-orders")
				requireStatus(t, resp, 200)
				arr := readJSONArray(t, resp)
				if len(arr) == 0 {
					t.Fatal("expected at least 1 pending order")
				}
				first := arr[0].(map[string]interface{})
				pendingOrderID = first["id"].(float64)
				t.Logf("pending order id: %v", pendingOrderID)
			})

			t.Run("CancelPendingOrder", func(t *testing.T) {
				resp := client.delete(fmt.Sprintf("/api/trade/pending-orders/%d", int64(pendingOrderID)))
				requireStatus(t, resp, 204)
			})
		}
	})

	// -----------------------------------------------------------------------
	// 5b. Orders in dollars. With the market closed they are queued instead of filled.
	// -----------------------------------------------------------------------
	t.Run("DollarOrders", func(t *testing.T) {
		order := func(body map[string]interface{}) (int, map[string]interface{}) {
			body["symbol"] = "AAPL"
			resp := client.post("/api/trade/execute", body)
			status := resp.StatusCode
			return status, readJSON(t, resp)
		}
		balance := func() float64 {
			resp := client.get("/api/account/balance")
			requireStatus(t, resp, 200)
			b, err := strconv.ParseFloat(trimQuotes(strings.TrimSpace(string(readBody(t, resp)))), 64)
			if err != nil {
				t.Fatalf("balance: %v", err)
			}
			return b
		}

		before := balance()
		status, m := order(map[string]interface{}{"amount": 100, "type": "BUY"})
		if status != 200 {
			t.Fatalf("buy $100: status %d: %v", status, m)
		}
		if spent := before - balance(); math.Abs(spent-100) > 0.001 {
			t.Errorf("$100 order took $%.4f", spent)
		}

		if queued, _ := m["queued"].(bool); queued {
			resp := client.get("/api/trade/pending-orders")
			requireStatus(t, resp, 200)
			orders := readJSONArray(t, resp)
			if len(orders) != 1 {
				t.Fatalf("got %d pending orders, want only this one", len(orders))
			}
			pending := orders[0].(map[string]interface{})
			if pending["amount"] != 100.0 {
				t.Errorf("pending amount = %v", pending["amount"])
			}
			requireStatus(t, client.delete(fmt.Sprintf("/api/trade/pending-orders/%d", int64(pending["id"].(float64)))), 204)
		} else {
			resp := client.get("/api/trade/holdings/AAPL")
			requireStatus(t, resp, 200)
			held := readJSON(t, resp)["quantity"].(float64)
			if held <= 0 || held != m["quantity"].(float64) {
				t.Errorf("bought %v but hold %v", m["quantity"], held)
			}
			if status, m := order(map[string]interface{}{"amount": 40, "type": "SELL"}); status != 200 || m["totalCost"] != 40.0 {
				t.Errorf("sell $40: status %d: %v", status, m)
			}
			resp = client.get("/api/trade/holdings/AAPL")
			requireStatus(t, resp, 200)
			if status, m := order(map[string]interface{}{"quantity": readJSON(t, resp)["quantity"], "type": "SELL"}); status != 200 {
				t.Errorf("sell the rest: status %d: %v", status, m)
			}
		}

		for name, body := range map[string]map[string]interface{}{
			"under $1":          {"amount": 0.5, "type": "BUY"},
			"fraction of cent":  {"amount": 5.001, "type": "BUY"},
			"more than cash":    {"amount": 5000000, "type": "BUY"},
			"shares and amount": {"amount": 5, "quantity": 1, "type": "BUY"},
			"neither":           {"type": "BUY"},
			"not owned":         {"amount": 5, "type": "SELL"},
		} {
			if status, m := order(body); status < 400 || status >= 500 {
				t.Errorf("%s: status %d: %v", name, status, m)
			}
		}
	})

	t.Run("SearchHistory", func(t *testing.T) {
		symbols := func() string {
			resp := client.get("/api/search-history")
			requireStatus(t, resp, 200)
			var found []string
			for _, item := range readJSONArray(t, resp) {
				found = append(found, item.(map[string]interface{})["symbol"].(string))
			}
			return strings.Join(found, ",")
		}

		requireStatus(t, client.post("/api/search-history/MSFT", nil), 204)
		requireStatus(t, client.post("/api/search-history/NVDA", nil), 204)
		if got := symbols(); got != "NVDA,MSFT" {
			t.Fatalf("history = %s", got)
		}
		requireStatus(t, client.delete("/api/search-history/NVDA"), 204)
		requireStatus(t, client.delete("/api/search-history/NVDA"), 204) // already gone
		if got := symbols(); got != "MSFT" {
			t.Errorf("after removing NVDA: %s", got)
		}
		requireStatus(t, newTestClient(t).delete("/api/search-history/MSFT"), 401)

		requireStatus(t, client.post("/api/search-history/TSLA", nil), 204)
		requireStatus(t, newTestClient(t).delete("/api/search-history"), 401)
		if got := symbols(); got != "TSLA,MSFT" {
			t.Errorf("before clearing: %s", got)
		}
		requireStatus(t, client.delete("/api/search-history"), 204)
		if got := symbols(); got != "" {
			t.Errorf("after clearing: %s", got)
		}
	})

	// Cash may only change through trades and account resets
	t.Run("NoDirectBalanceChanges", func(t *testing.T) {
		for _, path := range []string{"credit", "debit"} {
			resp := client.post("/api/account/update/balance/"+path, map[string]interface{}{"amount": 1000})
			requireStatus(t, resp, 404)
		}
	})

	// -----------------------------------------------------------------------
	// 6. Notifications
	// -----------------------------------------------------------------------
	t.Run("Notifications", func(t *testing.T) {
		t.Run("GetPaginated", func(t *testing.T) {
			resp := client.get("/api/notifications?page=0&size=10")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "content")
			requireField(t, m, "totalPages")
			requireField(t, m, "totalElements")
		})

		t.Run("UnreadCount", func(t *testing.T) {
			resp := client.get("/api/notifications/unread-count")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "count")
		})

		t.Run("MarkRead", func(t *testing.T) {
			// First get notifications to find an ID
			resp := client.get("/api/notifications?page=0&size=10")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			content := m["content"].([]interface{})
			if len(content) > 0 {
				first := content[0].(map[string]interface{})
				id := int64(first["id"].(float64))
				resp2 := client.post(fmt.Sprintf("/api/notifications/%d/read", id), nil)
				requireStatus(t, resp2, 200)
				readBody(t, resp2) // drain
			} else {
				t.Log("no notifications to mark as read")
			}
		})

		t.Run("MarkAllRead", func(t *testing.T) {
			resp := client.post("/api/notifications/mark-all-read", nil)
			requireStatus(t, resp, 200)
			readBody(t, resp) // drain
		})
	})

	// -----------------------------------------------------------------------
	// 7. Watchlist
	// -----------------------------------------------------------------------
	t.Run("Watchlist", func(t *testing.T) {
		t.Run("Add", func(t *testing.T) {
			resp := client.post("/api/watchlist/AAPL", nil)
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "symbol")
			if m["symbol"] != "AAPL" {
				t.Fatalf("symbol = %v, want AAPL", m["symbol"])
			}
		})

		t.Run("StatusWatching", func(t *testing.T) {
			resp := client.get("/api/watchlist/AAPL/status")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			if m["watching"] != true {
				t.Fatalf("watching = %v, want true", m["watching"])
			}
		})

		t.Run("GetWatchlist", func(t *testing.T) {
			resp := client.get("/api/watchlist")
			requireStatus(t, resp, 200)
			arr := readJSONArray(t, resp)
			found := false
			for _, item := range arr {
				im := item.(map[string]interface{})
				if im["symbol"] == "AAPL" {
					found = true
					break
				}
			}
			if !found {
				t.Fatal("AAPL not found in watchlist")
			}
		})

		t.Run("Remove", func(t *testing.T) {
			resp := client.delete("/api/watchlist/AAPL")
			requireStatus(t, resp, 200)
			readBody(t, resp) // drain
		})

		t.Run("StatusNotWatching", func(t *testing.T) {
			resp := client.get("/api/watchlist/AAPL/status")
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			if m["watching"] != false {
				t.Fatalf("watching = %v, want false", m["watching"])
			}
		})
	})

	// -----------------------------------------------------------------------
	// 8. Error Handling
	// -----------------------------------------------------------------------
	t.Run("Errors", func(t *testing.T) {
		t.Run("UnauthenticatedAccess", func(t *testing.T) {
			// Make a request without cookies
			noAuthClient := newTestClient(t)
			resp := noAuthClient.get("/api/account")
			requireStatus(t, resp, 401)
			readBody(t, resp) // drain
		})

		t.Run("ForbiddenAdminAccess", func(t *testing.T) {
			resp := client.get("/api/admin/stats")
			requireStatus(t, resp, 403)
			readBody(t, resp) // drain
		})

		t.Run("InvalidSymbolTrade", func(t *testing.T) {
			resp := client.post("/api/trade/execute", map[string]interface{}{
				"symbol":   "lowercase",
				"quantity": 1,
				"type":     "BUY",
			})
			// lowercase fails symbol validation in the trading service or price fetch
			if resp.StatusCode != 400 && resp.StatusCode != 500 {
				b := readBody(t, resp)
				t.Fatalf("expected 400 or 500 for invalid symbol, got %d: %s", resp.StatusCode, string(b))
			}
			readBody(t, resp) // drain
		})

		t.Run("RegisterShortPassword", func(t *testing.T) {
			resp := client.post("/api/auth/register", map[string]string{
				"email":     "shortpw@test.com",
				"password":  "short",
				"firstName": "Test",
				"lastName":  "User",
			})
			requireStatus(t, resp, 400)
			m := readJSON(t, resp)
			// Should have errors field (validation) or error field
			if m["errors"] == nil && m["error"] == nil {
				t.Fatalf("expected errors or error field in response: %v", m)
			}
		})
	})

	// -----------------------------------------------------------------------
	// 9. Cleanup
	// -----------------------------------------------------------------------
	t.Run("Credentials", func(t *testing.T) {
		changed, recovered := testPassword+"-changed", testPassword+"-recovered"
		login := func(password string) int {
			resp := newTestClient(t).post("/api/auth/login", map[string]string{"email": testEmail, "password": password})
			defer resp.Body.Close()
			return resp.StatusCode
		}

		t.Run("ChangePassword", func(t *testing.T) {
			other := newTestClient(t)
			requireStatus(t, other.post("/api/auth/login", map[string]string{"email": testEmail, "password": testPassword}), 200)
			time.Sleep(1100 * time.Millisecond) // sessions are dated to the second

			requireStatus(t, client.post("/api/account/change-password", map[string]string{"currentPassword": "wrong", "newPassword": changed}), 400)
			requireStatus(t, client.post("/api/account/change-password", map[string]string{"currentPassword": testPassword, "newPassword": changed}), 200)
			requireStatus(t, client.get("/api/auth/me"), 200)
			requireStatus(t, other.get("/api/auth/me"), 401)
			if got := login(testPassword); got != 401 {
				t.Fatalf("old password: got %d", got)
			}
		})

		t.Run("RecoverAccount", func(t *testing.T) {
			resp := client.post("/api/account/recovery-codes", map[string]string{"currentPassword": changed})
			requireStatus(t, resp, 200)
			codes := readJSON(t, resp)["codes"].([]interface{})
			recover := map[string]string{"email": testEmail, "code": codes[0].(string), "newPassword": recovered}
			requireStatus(t, newTestClient(t).post("/api/auth/recover", recover), 200)
			requireStatus(t, newTestClient(t).post("/api/auth/recover", recover), 400) // codes work once
			requireStatus(t, client.post("/api/auth/login", map[string]string{"email": testEmail, "password": recovered}), 200)

			resp = client.get("/api/account/recovery-codes")
			requireStatus(t, resp, 200)
			if got := readJSON(t, resp)["remaining"]; got != float64(len(codes)-1) {
				t.Fatalf("remaining = %v, want %d", got, len(codes)-1)
			}
		})
	})

	t.Run("Cleanup", func(t *testing.T) {
		t.Run("ResetAccount", func(t *testing.T) {
			resp := client.post("/api/account/reset", nil)
			requireStatus(t, resp, 200)
			m := readJSON(t, resp)
			requireField(t, m, "message")
		})

		t.Run("DeleteTestUser", func(t *testing.T) {
			// Get user ID first
			var userID int64
			err := db.QueryRow("SELECT id FROM users WHERE email = $1", testEmail).Scan(&userID)
			if err != nil {
				t.Fatalf("find test user: %v", err)
			}

			// Clean up all related data in dependency order
			cleanupQueries := []string{
				"DELETE FROM notifications WHERE user_id = $1",
				"DELETE FROM watchlist_items WHERE user_id = $1",
				"DELETE FROM portfolio_snapshots WHERE user_id = $1",
				"DELETE FROM portfolio_value_points WHERE user_id = $1",
				"DELETE FROM search_history WHERE user_id = $1",
				"DELETE FROM pending_orders WHERE user_id = $1",
				"DELETE FROM holdings WHERE user_id = $1",
				"DELETE FROM trades WHERE user_id = $1",
				"DELETE FROM email_verification_tokens WHERE user_id = $1",
				"DELETE FROM password_reset_tokens WHERE user_id = $1",
				"DELETE FROM recovery_codes WHERE user_id = $1",
				"DELETE FROM users WHERE id = $1",
			}
			for _, q := range cleanupQueries {
				if _, err := db.Exec(q, userID); err != nil {
					t.Logf("cleanup query %q: %v (may be OK if table doesn't exist)", q, err)
				}
			}
			t.Logf("cleaned up test user %s (id=%d)", testEmail, userID)
		})
	})
}

// trimQuotes removes surrounding double quotes from a JSON-encoded string value.
func trimQuotes(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}
