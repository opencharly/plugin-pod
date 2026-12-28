package pod

import (
	"reflect"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/spec/spec"
)

func TestTheRowTakesTheFieldsOfAMachineAndNothingElse(t *testing.T) {
	const host = `"host":{"device":{"fuse":{},"tun":{}},"isolation":{"userns":{}}}`
	row := func(create string) string { return `{"create":` + create + `,` + host + `}` }
	plugintest.Schema(t, map[string]map[string]bool{"#PodKind": {
		row(`{"from":"web"}`):                                    true,
		row(`{"from":"debian.base"}`):                            true,
		row(`{"from":"web","publish":{"http":{"port":8080}}}`):   true,
		row(`{"from":"web","mount":{"data":{"type":"volume"}}}`): true,
		row(`{"from":"web","config":{"any":[1]}}`):               true,
		row(`{}`):                                                           false,
		row(`{"from":"Web"}`):                                               false,
		row(`{"from":"web","image":"web"}`):                                 false,
		row(`{"from":"web","driver":"podman"}`):                             false,
		row(`{"from":"web","mount":["data"]}`):                              false,
		`{"create":{"from":"web"},"top":["connect"],` + host + `}`:          false,
		`{"create":{"from":"web"},"top":["create","connect"],` + host + `}`: false,
		`{"create":{"from":"web"},"connect":["shell"],` + host + `}`:        false,
		`{"create":{"from":"web"},"admit":["pod"],` + host + `}`:            false,
		`{"create":{"from":"web"},"host":{"device":{"kvm":{}}}}`:            false,
	}})
}

// TestAPodResolvesToWhatItWrites: the kind adds nothing and refuses nothing of its own.
func TestAPodResolvesToWhatItWrites(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", nil)
	body := spec.Opaque{"description": "The shop.", "from": "web", "mount": map[string]any{"data": map[string]any{"type": "volume"}}}
	got, failed := plugintest.Resolve(t.Context(), t, plugin, "pod", spec.NodeInput{Identity: "shop", Body: body})
	if failed != "" {
		t.Fatal(failed)
	}
	if !reflect.DeepEqual(got.Value, body) {
		t.Errorf("it resolves to %v, want %v", got.Value, body)
	}
}
