package tui

import (
	"strings"
	"testing"

	"github.com/yteraoka/sbottui/internal/api"
	"github.com/yteraoka/sbottui/internal/domain"
)

func TestNewOverlayDispatch(t *testing.T) {
	_, client := newFakeAPI(t)

	tests := []struct {
		item    domain.ListItem
		want    string
		wantCmd bool
	}{
		{domain.ListItem{Kind: domain.KindPhysical, DeviceType: "Color Bulb"}, "*tui.bulbOverlay", true},
		{domain.ListItem{Kind: domain.KindPhysical, DeviceType: "Strip Light"}, "*tui.bulbOverlay", true},
		{domain.ListItem{Kind: domain.KindPhysical, DeviceType: "Plug Mini (JP)"}, "*tui.plugMiniOverlay", true},
		{domain.ListItem{Kind: domain.KindIR, RemoteType: "Air Conditioner"}, "*tui.acOverlay", false},
		{domain.ListItem{Kind: domain.KindIR, RemoteType: "TV"}, "*tui.tvOverlay", false},
		{domain.ListItem{Kind: domain.KindIR, RemoteType: "DIY Light"}, "*tui.irLightOverlay", false},
		{domain.ListItem{Kind: domain.KindPhysical, DeviceType: "Hub Mini"}, "*tui.genericOverlay", false},
		{domain.ListItem{Kind: domain.KindIR, RemoteType: "Others"}, "*tui.genericOverlay", false},
	}
	for _, tt := range tests {
		o, cmd := NewOverlay(tt.item, client)
		if got := typeName(o); got != tt.want {
			t.Errorf("NewOverlay(%s) = %s, want %s", tt.item.TypeLabel(), got, tt.want)
		}
		if (cmd != nil) != tt.wantCmd {
			t.Errorf("NewOverlay(%s) cmd != nil is %v, want %v", tt.item.TypeLabel(), cmd != nil, tt.wantCmd)
		}
	}
}

func typeName(o Overlay) string {
	switch o.(type) {
	case *bulbOverlay:
		return "*tui.bulbOverlay"
	case *plugMiniOverlay:
		return "*tui.plugMiniOverlay"
	case *acOverlay:
		return "*tui.acOverlay"
	case *tvOverlay:
		return "*tui.tvOverlay"
	case *irLightOverlay:
		return "*tui.irLightOverlay"
	case *genericOverlay:
		return "*tui.genericOverlay"
	}
	return "unknown"
}

func TestGenericOverlay(t *testing.T) {
	item := domain.ListItem{Name: "Hub", Kind: domain.KindPhysical, DeviceType: "Hub Mini"}
	o := newGenericOverlay(item)
	if o.Title() != "Hub" {
		t.Errorf("Title = %q", o.Title())
	}
	if !strings.Contains(o.View(), "No controls available for Hub Mini") {
		t.Errorf("View = %q", o.View())
	}
	if _, cmd := o.Update(keyEnter, nil); cmd != nil {
		t.Error("generic overlay should not issue commands")
	}
}

func TestACOverlayAdjust(t *testing.T) {
	o := newACOverlay(domain.ListItem{ID: "ac", Name: "Aircon"})
	if o.Title() != "Air Conditioner: Aircon" {
		t.Errorf("Title = %q", o.Title())
	}

	// Power toggles both ways.
	o.Update(keyLeft, nil)
	if o.power != "off" {
		t.Errorf("power = %q, want off", o.power)
	}
	o.Update(keyRight, nil)
	if o.power != "on" {
		t.Errorf("power = %q, want on", o.power)
	}

	// Temperature is clamped to 16-30.
	o.Update(keyDown, nil)
	for i := 0; i < 20; i++ {
		o.Update(keyRight, nil)
	}
	if o.temp != 30 {
		t.Errorf("temp = %d, want 30", o.temp)
	}
	for i := 0; i < 20; i++ {
		o.Update(keyLeft, nil)
	}
	if o.temp != 16 {
		t.Errorf("temp = %d, want 16", o.temp)
	}

	// Mode index is clamped.
	o.Update(keyDown, nil)
	for i := 0; i < 10; i++ {
		o.Update(keyRight, nil)
	}
	if acModes[o.modeIdx] != "heat" {
		t.Errorf("mode = %q, want heat", acModes[o.modeIdx])
	}
	for i := 0; i < 10; i++ {
		o.Update(keyLeft, nil)
	}
	if acModes[o.modeIdx] != "auto" {
		t.Errorf("mode = %q, want auto", acModes[o.modeIdx])
	}

	// Fan index is clamped, and focus stops at the last row.
	o.Update(keyDown, nil)
	o.Update(keyDown, nil)
	if o.focus != acRowFan {
		t.Errorf("focus = %d, want fan row", o.focus)
	}
	for i := 0; i < 10; i++ {
		o.Update(keyRight, nil)
	}
	if acFanSpeeds[o.fanIdx] != "high" {
		t.Errorf("fan = %q, want high", acFanSpeeds[o.fanIdx])
	}

	for i := 0; i < 10; i++ {
		o.Update(keyUp, nil)
	}
	if o.focus != acRowPower {
		t.Errorf("focus = %d, want power row", o.focus)
	}
}

func TestACOverlaySendCommand(t *testing.T) {
	f, client := newFakeAPI(t)
	o := newACOverlay(domain.ListItem{ID: "ac1"})
	o.temp = 22
	o.modeIdx = 4 // heat
	o.fanIdx = 2  // medium
	o.power = "off"

	_, cmd := o.Update(keyEnter, client)
	msg := runCmd(t, cmd)
	if done, ok := msg.(MsgCommandDone); !ok || done.Err != nil {
		t.Fatalf("msg = %#v", msg)
	}

	call := f.lastCall(t)
	if call.Path != "/devices/ac1/commands" {
		t.Errorf("path = %q", call.Path)
	}
	want := api.CommandRequest{Command: "setAll", Parameter: "22,5,3,off", CommandType: "command"}
	if call.Body != want {
		t.Errorf("body = %+v, want %+v", call.Body, want)
	}
}

func TestACOverlayView(t *testing.T) {
	o := newACOverlay(domain.ListItem{ID: "ac1"})
	o.statusMsg = "hello status"
	out := stripANSI(o.View())
	for _, want := range []string{"Power", "26°C", "cool", "auto", "hello status", "send setAll"} {
		if !strings.Contains(out, want) {
			t.Errorf("view missing %q:\n%s", want, out)
		}
	}
}

func TestBulbOverlay(t *testing.T) {
	f, client := newFakeAPI(t)
	f.responses["/devices/b1/status"] = `{"statusCode":100,"message":"success",
		"body":{"deviceId":"b1","power":"off","brightness":30,"colorTemperature":3000,"version":"V2"}}`

	o, cmd := newBulbOverlay(domain.ListItem{ID: "b1", Name: "Bulb"}, client)
	if !strings.Contains(o.View(), "Loading") {
		t.Errorf("should show loading before status arrives: %q", o.View())
	}

	msg, ok := runCmd(t, cmd).(MsgDeviceStatus)
	if !ok || msg.Err != nil {
		t.Fatalf("status msg = %#v", msg)
	}
	o.ApplyStatus(msg.Status)
	if o.loading || o.power != "off" || o.brightness != 30 || o.colorTemp != 3000 || o.version != "V2" {
		t.Errorf("unexpected state after ApplyStatus: %+v", o)
	}
	if !strings.Contains(stripANSI(o.View()), "Version: V2") {
		t.Errorf("view should show version:\n%s", o.View())
	}

	// Power row: toggle and send.
	o.Update(keyRight, client)
	_, cmd = o.Update(keyEnter, client)
	runCmd(t, cmd)
	if got := f.lastCall(t).Body; got.Command != "turnOn" {
		t.Errorf("command = %+v, want turnOn", got)
	}

	// Brightness row: clamped to 1-100, step 5.
	o.Update(keyDown, client)
	for i := 0; i < 30; i++ {
		o.Update(keyRight, client)
	}
	if o.brightness != 100 {
		t.Errorf("brightness = %d, want 100", o.brightness)
	}
	for i := 0; i < 30; i++ {
		o.Update(keyLeft, client)
	}
	if o.brightness != 1 {
		t.Errorf("brightness = %d, want 1", o.brightness)
	}
	_, cmd = o.Update(keyEnter, client)
	runCmd(t, cmd)
	if got := f.lastCall(t).Body; got.Command != "setBrightness" || got.Parameter != "1" {
		t.Errorf("command = %+v, want setBrightness 1", got)
	}

	// Color temperature row: clamped to 2700-6500, step 100.
	o.Update(keyDown, client)
	for i := 0; i < 50; i++ {
		o.Update(keyLeft, client)
	}
	if o.colorTemp != 2700 {
		t.Errorf("colorTemp = %d, want 2700", o.colorTemp)
	}
	for i := 0; i < 50; i++ {
		o.Update(keyRight, client)
	}
	if o.colorTemp != 6500 {
		t.Errorf("colorTemp = %d, want 6500", o.colorTemp)
	}
	_, cmd = o.Update(keyEnter, client)
	runCmd(t, cmd)
	if got := f.lastCall(t).Body; got.Command != "setColorTemperature" || got.Parameter != "6500" {
		t.Errorf("command = %+v, want setColorTemperature 6500", got)
	}
}

func TestBulbOverlayApplyStatusKeepsDefaultsForZero(t *testing.T) {
	o := &bulbOverlay{brightness: 50, colorTemp: 4000}
	o.ApplyStatus(&api.DeviceStatus{Power: "on"})
	if o.brightness != 50 || o.colorTemp != 4000 {
		t.Errorf("zero values should not overwrite defaults: %+v", o)
	}
}

func TestPlugMiniOverlay(t *testing.T) {
	f, client := newFakeAPI(t)
	o, cmd := newPlugMiniOverlay(domain.ListItem{ID: "p1", Name: "Plug"}, client)
	if cmd == nil {
		t.Fatal("expected status fetch cmd")
	}
	if o.Title() != "Plug Mini: Plug" {
		t.Errorf("Title = %q", o.Title())
	}

	o.ApplyStatus(&api.DeviceStatus{Power: "on", Version: "V1", Voltage: 100, Weight: 5})
	if o.focus != plugMiniRowOff {
		t.Errorf("power on should focus Off, got %d", o.focus)
	}
	o.ApplyStatus(&api.DeviceStatus{Power: "off"})
	if o.focus != plugMiniRowOn {
		t.Errorf("power off should focus On, got %d", o.focus)
	}

	_, cmd = o.Update(keyEnter, client)
	runCmd(t, cmd)
	if got := f.lastCall(t); got.Path != "/devices/p1/commands" || got.Body.Command != "turnOn" {
		t.Errorf("call = %+v", got)
	}

	o.Update(keyDown, client)
	o.Update(keyDown, client) // clamped
	_, cmd = o.Update(keyEnter, client)
	runCmd(t, cmd)
	if got := f.lastCall(t).Body.Command; got != "turnOff" {
		t.Errorf("command = %q, want turnOff", got)
	}
}

func TestIRLightOverlay(t *testing.T) {
	f, client := newFakeAPI(t)
	o := newIRLightOverlay(domain.ListItem{ID: "l1", Name: "Ceiling"})
	if o.Title() != "Light: Ceiling" {
		t.Errorf("Title = %q", o.Title())
	}

	_, cmd := o.Update(keyEnter, client)
	runCmd(t, cmd)
	if got := f.lastCall(t).Body; got.Command != "turnOn" || got.CommandType != "command" {
		t.Errorf("body = %+v", got)
	}

	o.Update(keyRune('j'), client)
	_, cmd = o.Update(keyEnter, client)
	runCmd(t, cmd)
	if got := f.lastCall(t).Body.Command; got != "turnOff" {
		t.Errorf("command = %q, want turnOff", got)
	}

	o.Update(keyRune('k'), client)
	if o.focus != irLightRowOn {
		t.Errorf("focus = %d, want On", o.focus)
	}
}

func TestTVOverlay(t *testing.T) {
	f, client := newFakeAPI(t)
	o := newTVOverlay(domain.ListItem{ID: "tv1", Name: "TV"})

	send := func() string {
		t.Helper()
		_, cmd := o.Update(keyEnter, client)
		runCmd(t, cmd)
		return f.lastCall(t).Body.Command
	}

	if got := send(); got != "turnOn" {
		t.Errorf("got %q, want turnOn", got)
	}
	o.Update(keyRight, client)
	o.Update(keyRight, client) // clamped
	if got := send(); got != "turnOff" {
		t.Errorf("got %q, want turnOff", got)
	}

	o.Update(keyDown, client) // Volume, col stays 1
	if got := send(); got != "volumeAdd" {
		t.Errorf("got %q, want volumeAdd", got)
	}
	o.Update(keyLeft, client)
	o.Update(keyLeft, client) // clamped
	if got := send(); got != "volumeSub" {
		t.Errorf("got %q, want volumeSub", got)
	}

	o.Update(keyDown, client)
	o.Update(keyRight, client)
	if got := send(); got != "channelAdd" {
		t.Errorf("got %q, want channelAdd", got)
	}

	// Mute row has only one button: column is clamped to 0.
	o.Update(keyDown, client)
	if o.focusCol != 0 {
		t.Errorf("focusCol = %d, want 0", o.focusCol)
	}
	if got := send(); got != "setMute" {
		t.Errorf("got %q, want setMute", got)
	}
	o.Update(keyDown, client) // clamped
	if o.focusRow != tvRowMute {
		t.Errorf("focusRow = %d, want mute", o.focusRow)
	}

	if !strings.Contains(stripANSI(o.View()), "Vol+") {
		t.Errorf("view missing buttons:\n%s", o.View())
	}
}
