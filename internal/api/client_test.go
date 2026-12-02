package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type recordedRequest struct {
	Method string
	Path   string
	Header http.Header
	Body   []byte
}

// newTestServer starts a server that records the request and responds with
// the given status and body.
func newTestServer(t *testing.T, status int, body string) (*Client, *recordedRequest) {
	t.Helper()
	rec := &recordedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.Method = r.Method
		rec.Path = r.URL.Path
		rec.Header = r.Header.Clone()
		rec.Body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return NewClient("tok", "sec", WithBaseURL(srv.URL)), rec
}

func TestNewClientDefaults(t *testing.T) {
	c := NewClient("tok", "sec")
	if c.baseURL != DefaultBaseURL {
		t.Errorf("baseURL = %q, want %q", c.baseURL, DefaultBaseURL)
	}
	if c.httpClient == nil || c.httpClient.Timeout == 0 {
		t.Errorf("httpClient should have a timeout")
	}

	hc := &http.Client{}
	c = NewClient("tok", "sec", WithHTTPClient(hc), WithBaseURL("http://example.test"))
	if c.httpClient != hc {
		t.Errorf("WithHTTPClient was not applied")
	}
	if c.baseURL != "http://example.test" {
		t.Errorf("WithBaseURL was not applied")
	}
}

func TestGetDevices(t *testing.T) {
	c, rec := newTestServer(t, http.StatusOK, `{
		"statusCode": 100,
		"message": "success",
		"body": {
			"deviceList": [
				{"deviceId": "D1", "deviceName": "Bulb", "deviceType": "Color Bulb", "enableCloudService": true, "hubDeviceId": "H1"}
			],
			"infraredRemoteList": [
				{"deviceId": "I1", "deviceName": "Aircon", "remoteType": "Air Conditioner", "hubDeviceId": "H1"}
			]
		}
	}`)

	resp, err := c.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices: %v", err)
	}
	if rec.Method != http.MethodGet || rec.Path != "/devices" {
		t.Errorf("request = %s %s, want GET /devices", rec.Method, rec.Path)
	}
	for _, h := range []string{"Authorization", "Sign", "T", "Nonce"} {
		if rec.Header.Get(h) == "" {
			t.Errorf("missing header %s", h)
		}
	}
	if rec.Header.Get("Authorization") != "tok" {
		t.Errorf("Authorization = %q", rec.Header.Get("Authorization"))
	}
	if len(resp.Body.DeviceList) != 1 || resp.Body.DeviceList[0].DeviceType != "Color Bulb" {
		t.Errorf("unexpected deviceList: %+v", resp.Body.DeviceList)
	}
	if !resp.Body.DeviceList[0].EnableCloudService {
		t.Errorf("enableCloudService should be true")
	}
	if len(resp.Body.InfraredRemoteList) != 1 || resp.Body.InfraredRemoteList[0].RemoteType != "Air Conditioner" {
		t.Errorf("unexpected infraredRemoteList: %+v", resp.Body.InfraredRemoteList)
	}
}

func TestGetScenes(t *testing.T) {
	c, rec := newTestServer(t, http.StatusOK, `{
		"statusCode": 100, "message": "success",
		"body": [{"sceneId": "S1", "sceneName": "Good night"}]
	}`)

	resp, err := c.GetScenes()
	if err != nil {
		t.Fatalf("GetScenes: %v", err)
	}
	if rec.Method != http.MethodGet || rec.Path != "/scenes" {
		t.Errorf("request = %s %s, want GET /scenes", rec.Method, rec.Path)
	}
	if len(resp.Body) != 1 || resp.Body[0].SceneName != "Good night" {
		t.Errorf("unexpected scenes: %+v", resp.Body)
	}
}

func TestGetDeviceStatus(t *testing.T) {
	c, rec := newTestServer(t, http.StatusOK, `{
		"statusCode": 100, "message": "success",
		"body": {"deviceId": "D1", "deviceType": "Color Bulb", "power": "on",
		         "brightness": 80, "colorTemperature": 3000, "version": "V1.0",
		         "voltage": 100.5, "weight": 12.3}
	}`)

	st, err := c.GetDeviceStatus("D1")
	if err != nil {
		t.Fatalf("GetDeviceStatus: %v", err)
	}
	if rec.Path != "/devices/D1/status" {
		t.Errorf("path = %q", rec.Path)
	}
	if st.Power != "on" || st.Brightness != 80 || st.ColorTemp != 3000 || st.Version != "V1.0" {
		t.Errorf("unexpected status: %+v", st)
	}
	if st.Voltage != 100.5 || st.Weight != 12.3 {
		t.Errorf("unexpected voltage/weight: %+v", st)
	}
}

func TestSendCommand(t *testing.T) {
	c, rec := newTestServer(t, http.StatusOK, `{"statusCode": 100, "message": "success"}`)

	resp, err := c.SendCommand("D1", CommandRequest{Command: "setBrightness", Parameter: "50", CommandType: "command"})
	if err != nil {
		t.Fatalf("SendCommand: %v", err)
	}
	if resp.StatusCode != 100 {
		t.Errorf("StatusCode = %d", resp.StatusCode)
	}
	if rec.Method != http.MethodPost || rec.Path != "/devices/D1/commands" {
		t.Errorf("request = %s %s", rec.Method, rec.Path)
	}

	var got CommandRequest
	if err := json.Unmarshal(rec.Body, &got); err != nil {
		t.Fatalf("request body is not JSON: %v (%s)", err, rec.Body)
	}
	want := CommandRequest{Command: "setBrightness", Parameter: "50", CommandType: "command"}
	if got != want {
		t.Errorf("body = %+v, want %+v", got, want)
	}
}

func TestSendCommandOmitsEmptyParameter(t *testing.T) {
	c, rec := newTestServer(t, http.StatusOK, `{"statusCode": 100, "message": "success"}`)

	if _, err := c.SendCommand("D1", CommandRequest{Command: "turnOn", CommandType: "command"}); err != nil {
		t.Fatalf("SendCommand: %v", err)
	}
	if strings.Contains(string(rec.Body), "parameter") {
		t.Errorf("empty parameter should be omitted, body = %s", rec.Body)
	}
}

func TestSendIRCommandForcesCommandType(t *testing.T) {
	c, rec := newTestServer(t, http.StatusOK, `{"statusCode": 100, "message": "success"}`)

	if _, err := c.SendIRCommand("I1", CommandRequest{Command: "turnOn", CommandType: "customize"}); err != nil {
		t.Fatalf("SendIRCommand: %v", err)
	}
	var got CommandRequest
	if err := json.Unmarshal(rec.Body, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.CommandType != "command" {
		t.Errorf("CommandType = %q, want command", got.CommandType)
	}
}

func TestExecuteScene(t *testing.T) {
	c, rec := newTestServer(t, http.StatusOK, `{"statusCode": 100, "message": "success"}`)

	if _, err := c.ExecuteScene("S1"); err != nil {
		t.Fatalf("ExecuteScene: %v", err)
	}
	if rec.Method != http.MethodPost || rec.Path != "/scenes/S1/execute" {
		t.Errorf("request = %s %s", rec.Method, rec.Path)
	}
	if len(rec.Body) != 0 {
		t.Errorf("body should be empty, got %s", rec.Body)
	}
}

func TestAPIStatusCodeError(t *testing.T) {
	body := `{"statusCode": 161, "message": "device offline"}`
	calls := map[string]func(c *Client) error{
		"GetDevices":      func(c *Client) error { _, err := c.GetDevices(); return err },
		"GetScenes":       func(c *Client) error { _, err := c.GetScenes(); return err },
		"GetDeviceStatus": func(c *Client) error { _, err := c.GetDeviceStatus("D1"); return err },
		"SendCommand":     func(c *Client) error { _, err := c.SendCommand("D1", CommandRequest{Command: "turnOn"}); return err },
		"ExecuteScene":    func(c *Client) error { _, err := c.ExecuteScene("S1"); return err },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			c, _ := newTestServer(t, http.StatusOK, body)
			err := call(c)
			var apiErr *ErrAPI
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v, want *ErrAPI", err)
			}
			if apiErr.StatusCode != 161 || apiErr.Message != "device offline" {
				t.Errorf("unexpected ErrAPI: %+v", apiErr)
			}
		})
	}
}

func TestHTTPError(t *testing.T) {
	c, _ := newTestServer(t, http.StatusUnauthorized, `{"message":"Unauthorized"}`)

	_, err := c.GetDevices()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "HTTP 401") || !strings.Contains(err.Error(), "Unauthorized") {
		t.Errorf("err = %v", err)
	}
}

func TestInvalidJSON(t *testing.T) {
	c, _ := newTestServer(t, http.StatusOK, `not json`)

	_, err := c.GetDevices()
	if err == nil || !strings.Contains(err.Error(), "unmarshal devices") {
		t.Errorf("err = %v, want unmarshal error", err)
	}
}

func TestConnectionError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()

	c := NewClient("tok", "sec", WithBaseURL(url))
	_, err := c.GetScenes()
	if err == nil || !strings.Contains(err.Error(), "http request") {
		t.Errorf("err = %v, want http request error", err)
	}
}
