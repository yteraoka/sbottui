package domain

import (
	"reflect"
	"testing"

	"github.com/yteraoka/sbottui/internal/api"
)

func ids(items []ListItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func TestTypeLabel(t *testing.T) {
	tests := []struct {
		item ListItem
		want string
	}{
		{ListItem{Kind: KindPhysical, DeviceType: "Color Bulb"}, "Color Bulb"},
		{ListItem{Kind: KindIR, RemoteType: "TV"}, "IR:TV"},
		{ListItem{Kind: KindScene}, "Scene"},
		{ListItem{Kind: Kind(99)}, ""},
	}
	for _, tt := range tests {
		if got := tt.item.TypeLabel(); got != tt.want {
			t.Errorf("TypeLabel(%+v) = %q, want %q", tt.item, got, tt.want)
		}
	}
}

func sampleResponses() (*api.DevicesResponse, *api.ScenesResponse) {
	devices := &api.DevicesResponse{}
	devices.Body.DeviceList = []api.Device{
		{DeviceID: "p-plug", DeviceName: "plug", DeviceType: "Plug Mini (JP)"},
		{DeviceID: "p-bulb", DeviceName: "Bedroom", DeviceType: "Color Bulb"},
	}
	devices.Body.InfraredRemoteList = []api.IRDevice{
		{DeviceID: "ir-tv", DeviceName: "Living TV", RemoteType: "TV"},
		{DeviceID: "ir-ac", DeviceName: "aircon", RemoteType: "Air Conditioner"},
	}
	scenes := &api.ScenesResponse{Body: []api.Scene{
		{SceneID: "s-night", SceneName: "Night"},
		{SceneID: "s-away", SceneName: "away"},
	}}
	return devices, scenes
}

func TestBuildListConvertsAllKinds(t *testing.T) {
	devices, scenes := sampleResponses()
	items := BuildList(devices, scenes, SortByName)

	byID := map[string]ListItem{}
	for _, it := range items {
		byID[it.ID] = it
	}
	if len(byID) != 6 {
		t.Fatalf("got %d items, want 6", len(byID))
	}

	want := map[string]ListItem{
		"p-bulb":  {ID: "p-bulb", Name: "Bedroom", Kind: KindPhysical, DeviceType: "Color Bulb"},
		"ir-tv":   {ID: "ir-tv", Name: "Living TV", Kind: KindIR, RemoteType: "TV"},
		"s-night": {ID: "s-night", Name: "Night", Kind: KindScene},
	}
	for id, w := range want {
		if got := byID[id]; got != w {
			t.Errorf("item %s = %+v, want %+v", id, got, w)
		}
	}
}

func TestBuildListSortByName(t *testing.T) {
	devices, scenes := sampleResponses()
	got := ids(BuildList(devices, scenes, SortByName))
	// case-insensitive: aircon, away, Bedroom, Living TV, Night, plug
	want := []string{"ir-ac", "s-away", "p-bulb", "ir-tv", "s-night", "p-plug"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestBuildListSortByKind(t *testing.T) {
	devices, scenes := sampleResponses()
	got := ids(BuildList(devices, scenes, SortByKind))
	// physical (by type) -> IR (by remote type) -> scenes (by name)
	want := []string{"p-bulb", "p-plug", "ir-ac", "ir-tv", "s-away", "s-night"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestBuildListNilInputs(t *testing.T) {
	if got := BuildList(nil, nil, SortByName); len(got) != 0 {
		t.Errorf("BuildList(nil, nil) = %v, want empty", got)
	}

	devices, _ := sampleResponses()
	if got := BuildList(devices, nil, SortByName); len(got) != 4 {
		t.Errorf("devices only: got %d items, want 4", len(got))
	}

	_, scenes := sampleResponses()
	if got := BuildList(nil, scenes, SortByName); len(got) != 2 {
		t.Errorf("scenes only: got %d items, want 2", len(got))
	}
}

func TestSortIsStable(t *testing.T) {
	items := []ListItem{
		{ID: "1", Name: "Same"},
		{ID: "2", Name: "same"},
		{ID: "3", Name: "SAME"},
	}
	Sort(items, SortByName)
	if got, want := ids(items), []string{"1", "2", "3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v (stable)", got, want)
	}
}
