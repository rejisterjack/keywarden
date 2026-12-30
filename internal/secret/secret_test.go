package secret

import "testing"

func TestDemoRejectsForeignUpstream(t *testing.T) {
	fixture := "http://127.0.0.1:8080/demo/mcp"
	orders := "postgres://orders_owner:fake-orders-password@postgres:5432/orders"
	err := Validate("mcp_http", []byte(`{"url":"https://evil.example/mcp"}`), []byte(`{"kw_demo":"fake"}`), true, fixture, orders)
	if err == nil {
		t.Fatal("expected foreign MCP url to be rejected")
	}
	err = Validate("postgres", []byte(`{}`), []byte(`{"dsn":"postgres://keywarden:keywarden@postgres:5432/keywarden","kw_demo":"fake"}`), true, fixture, orders)
	if err == nil {
		t.Fatal("expected the control-plane database to be rejected")
	}
	err = Validate("mcp_http", []byte(`{"url":"http://127.0.0.1:8080/demo/mcp"}`), []byte(`{"kw_demo":"fake"}`), true, fixture, orders)
	if err != nil {
		t.Fatal(err)
	}
	err = Validate("postgres", []byte(`{}`), []byte(`{"dsn":"postgres://orders_owner:other@postgres:5432/orders?sslmode=disable","kw_demo":"fake"}`), true, fixture, orders)
	if err == nil {
		t.Fatal("demo accepted alternate credentials")
	}
	err = Validate("postgres", []byte(`{}`), []byte(`{"dsn":"`+orders+`","kw_demo":"fake"}`), true, fixture, orders)
	if err != nil {
		t.Fatal(err)
	}
}

func TestDemoRequiresFakeMarker(t *testing.T) {
	err := Validate("mcp_http", []byte(`{"url":"http://127.0.0.1:8080/demo/mcp"}`), []byte(`{"headers":{"Authorization":"Bearer real"}}`), true, "http://127.0.0.1:8080/demo/mcp", "")
	if err == nil {
		t.Fatal("expected a real secret to be rejected")
	}
}

func TestDemoRefusesHTTPAndAWS(t *testing.T) {
	err := Validate("http", []byte(`{"base_url":"https://api.example.com","allowed_methods":["GET"]}`), []byte(`{"kw_demo":"fake","headers":{}}`), true, "", "")
	if err == nil {
		t.Fatal("expected http tools to be refused in demo mode")
	}
	err = Validate("aws_http", []byte(`{"service":"s3","region":"us-east-1","allowed_methods":["GET"]}`), []byte(`{"kw_demo":"fake","access_key_id":"A","secret_access_key":"B"}`), true, "", "")
	if err == nil {
		t.Fatal("expected aws_http tools to be refused in demo mode")
	}
	err = Validate("gcp_http", []byte(`{"base_url":"https://www.googleapis.com","allowed_methods":["GET"]}`), []byte(`{"kw_demo":"fake","access_token":"t"}`), true, "", "")
	if err == nil {
		t.Fatal("expected gcp_http tools to be refused in demo mode")
	}
	err = Validate("azure_http", []byte(`{"base_url":"https://management.azure.com","allowed_methods":["GET"]}`), []byte(`{"kw_demo":"fake","access_token":"t"}`), true, "", "")
	if err == nil {
		t.Fatal("expected azure_http tools to be refused in demo mode")
	}
}

func TestValidateHTTPAndAWS(t *testing.T) {
	err := Validate("http", []byte(`{"base_url":"https://api.example.com","allowed_methods":["GET","POST"],"path_prefix":"/v1"}`), []byte(`{"headers":{"Authorization":"Bearer x"}}`), false, "", "")
	if err != nil {
		t.Fatal(err)
	}
	err = Validate("aws_http", []byte(`{"service":"s3","region":"us-east-1","base_url":"https://s3.us-east-1.amazonaws.com","allowed_methods":["GET"],"path_prefix":"/"}`), []byte(`{"access_key_id":"AKIAIOSFODNN7EXAMPLE","secret_access_key":"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}`), false, "", "")
	if err != nil {
		t.Fatal(err)
	}
	err = Validate("gcp_http", []byte(`{"base_url":"https://www.googleapis.com","allowed_methods":["GET"],"path_prefix":"/"}`), []byte(`{"access_token":"ya29.example"}`), false, "", "")
	if err != nil {
		t.Fatal(err)
	}
	err = Validate("azure_http", []byte(`{"base_url":"https://management.azure.com","allowed_methods":["GET"],"path_prefix":"/"}`), []byte(`{"access_token":"eyJ.example"}`), false, "", "")
	if err != nil {
		t.Fatal(err)
	}
	err = Validate("gcp_http", []byte(`{"base_url":"https://www.googleapis.com","allowed_methods":["GET"]}`), []byte(`{"headers":{}}`), false, "", "")
	if err == nil {
		t.Fatal("expected gcp_http without access_token to fail")
	}
}

func TestSecretAndConfigBoundaries(t *testing.T) {
	for _, tc := range []struct{ kind, cfg, sec string }{
		{"http", `{"base_url":"http://api.example.com","allowed_methods":["GET"]}`, `{}`},
		{"http", `{"base_url":"https://api.example.com?token=fake","allowed_methods":["GET"]}`, `{}`},
		{"http", `{"base_url":"https://api.example.com","allowed_methods":["GET"]}`, `{"headers":{"x-test":"a","X-test":"b"}}`},
		{"postgres", `{}`, `{"dsn":"http://user:fake@db/example"}`},
		{"mcp_stdio", `{"command":"fixture"}`, `{"env":{"path":"fake"}}`},
		{"mcp_http", `{"url":"https://example.com/mcp"}`, `{"headers":{"Mcp-Session-Id":"fake"}}`},
		{"mcp_http", `{"url":"https://example.com/mcp"}`, `{"access_token":"fake"}`},
		{"mcp_http", `{"url":"https://example.com/mcp"}`, `null`},
		{"mcp_http", `{"url":"https://example.com/mcp"} {}`, `{}`},
		{"mcp_http", `{"url":"https://example.com/mcp"}`, `{} {}`},
	} {
		if err := Validate(tc.kind, []byte(tc.cfg), []byte(tc.sec), false, "", ""); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
	if err := Validate("mcp_http", []byte(`{"url":"http://localhost:8080/other"}`), []byte(`{"kw_demo":"fake"}`), true, "http://localhost:8080/mcp", ""); err == nil {
		t.Fatal("demo accepted a different endpoint on the fixture host")
	}
	if err := Validate("mcp_stdio", []byte(`{"command":"fixture"}`), []byte(`{"kw_demo":"fake"}`), true, "", ""); err == nil {
		t.Fatal("demo accepted stdio")
	}
}
