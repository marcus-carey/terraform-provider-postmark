package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/echoprovider"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

const (
	testAccountToken = "account-token-for-test"
	testServerToken  = "server-token-for-test"
	testServerID     = 4242
)

// newFakePostmark serves the account-level /servers endpoints with one server, the way
// Postmark does: creating a server also creates its first API token.
func newFakePostmark(t *testing.T) *httptest.Server {
	t.Helper()

	var (
		mu     sync.Mutex
		server map[string]any
	)
	path := fmt.Sprintf("/servers/%d", testServerID)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("X-Postmark-Account-Token") != testAccountToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ErrorCode":10,"Message":"Bad or missing account API token"}`))
			return
		}

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/servers":
			server = map[string]any{}
			if err := json.NewDecoder(r.Body).Decode(&server); err != nil {
				t.Errorf("decoding create body: %s", err)
			}
			server["ID"] = testServerID
			server["ApiTokens"] = []string{testServerToken}
			server["ServerLink"] = fmt.Sprintf("https://account.postmarkapp.com/servers/%d/streams", testServerID)
			server["InboundAddress"] = "inbound-hash@inbound.postmarkapp.com"
			server["InboundHash"] = "inbound-hash"
		case r.Method == http.MethodPut && r.URL.Path == path && server != nil:
			edits := map[string]any{}
			if err := json.NewDecoder(r.Body).Decode(&edits); err != nil {
				t.Errorf("decoding edit body: %s", err)
			}
			for k, v := range edits {
				server[k] = v
			}
		case r.Method == http.MethodGet && r.URL.Path == path && server != nil:
		case r.Method == http.MethodDelete && r.URL.Path == path && server != nil:
			server = nil
			_, _ = w.Write([]byte(`{"ErrorCode":0,"Message":"Server removed."}`))
			return
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ErrorCode":404,"Message":"Not found"}`))
			return
		}

		_ = json.NewEncoder(w).Encode(server)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func testProviderFactories(baseURL string) map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"postmark": providerserver.NewProtocol6WithError(&postmarkProvider{version: "test", baseURL: baseURL}),
		"echo":     echoprovider.NewProviderServer(),
	}
}

// checkTokenNotInState fails if the server token appears in any attribute of any resource
// in state other than the echo resource, which exists only to expose the ephemeral value.
func checkTokenNotInState(s *terraform.State) error {
	for name, rs := range s.RootModule().Resources {
		if name == "echo.token" {
			continue
		}
		for attr, value := range rs.Primary.Attributes {
			if strings.Contains(value, testServerToken) {
				return fmt.Errorf("%s.%s holds the server token", name, attr)
			}
		}
	}
	return nil
}

func serverConfig(storeAPITokens string) string {
	store := ""
	if storeAPITokens != "" {
		store = "store_api_tokens = " + storeAPITokens
	}

	return fmt.Sprintf(`
provider "postmark" {
  account_token = %q
}

resource "postmark_server" "app" {
  name        = "app"
  track_opens = false
  track_links = "None"
  %s
}
`, testAccountToken, store)
}

func TestServerTokenEphemeralKeepsTokenOutOfState(t *testing.T) {
	srv := newFakePostmark(t)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV6ProviderFactories: testProviderFactories(srv.URL),
		Steps: []resource.TestStep{
			{
				Config: serverConfig("false") + `
ephemeral "postmark_server_token" "app" {
  server_id = postmark_server.app.id
}

provider "echo" {
  data = ephemeral.postmark_server_token.app.token
}

resource "echo" "token" {}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("postmark_server.app", tfjsonpath.New("id"), knownvalue.StringExact(fmt.Sprint(testServerID))),
					statecheck.ExpectKnownValue("postmark_server.app", tfjsonpath.New("api_tokens"), knownvalue.Null()),
					statecheck.ExpectKnownValue("echo.token", tfjsonpath.New("data"), knownvalue.StringExact(testServerToken)),
				},
				Check: checkTokenNotInState,
			},
		},
	})
}

func TestServerStoreAPITokensSwitch(t *testing.T) {
	srv := newFakePostmark(t)

	tokensStored := statecheck.ExpectKnownValue(
		"postmark_server.app",
		tfjsonpath.New("api_tokens"),
		knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact(testServerToken)}),
	)
	tokensDropped := statecheck.ExpectKnownValue("postmark_server.app", tfjsonpath.New("api_tokens"), knownvalue.Null())

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(srv.URL),
		Steps: []resource.TestStep{
			{
				// Unset keeps the behavior of earlier versions: tokens in state.
				Config:            serverConfig(""),
				ConfigStateChecks: []statecheck.StateCheck{tokensStored},
			},
			{
				// Turning it off on an existing server drops the stored tokens.
				Config:            serverConfig("false"),
				ConfigStateChecks: []statecheck.StateCheck{tokensDropped},
				Check:             checkTokenNotInState,
			},
			{
				Config:            serverConfig("true"),
				ConfigStateChecks: []statecheck.StateCheck{tokensStored},
			},
		},
	})
}

func TestServerStoreAPITokensFalseFromCreate(t *testing.T) {
	srv := newFakePostmark(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(srv.URL),
		Steps: []resource.TestStep{
			{
				Config: serverConfig("false"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("postmark_server.app", tfjsonpath.New("api_tokens"), knownvalue.Null()),
				},
				Check: checkTokenNotInState,
			},
			{
				ResourceName:            "postmark_server.app",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_tokens", "store_api_tokens"},
			},
		},
	})
}
