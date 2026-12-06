package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/cli"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/views"
)

func TestSavedCompartmentsRoundTrip(t *testing.T) {
	const file = "model/Compartments.sysml"
	const source = `package Compartments {
    port def Signal;
    part def Assembly {
        part transmitter {
            doc /* Transmitter operating instructions include a long narrative about signal timing,
                    commissioning, voltage selection, reset behavior, calibration, diagnostics,
                    maintenance, safety checks, temperature limits, and operating conditions. */
            attribute pulseCount : ScalarValues::Integer;
            port output : Signal;
            part sensor {
                doc /* Sensor verification notes. */
            }
        }
        part receiver {
            doc /* Receiver calibration instructions. */
            attribute receiveCount : ScalarValues::Integer;
            port input : Signal;
        }
        connection link connect transmitter.output to receiver.input;
    }
}`
	const transmitter = "Compartments::Assembly::transmitter"
	const sensor = transmitter + "::sensor"
	const receiver = "Compartments::Assembly::receiver"
	const relation = "Compartments::Assembly::link"
	const cardPort = `class="diagram-card-port"`
	const transmitDoc = "Transmitter operating instructions"
	const sensorDoc = "Sensor verification notes."
	const receiveDoc = "Receiver calibration instructions."

	// Use the JSON accepted by the HTTP editor, including two legacy detail values
	// and a future compartment key. Only the assembly view receives explicit options.
	config := func(options, transmitterOptions, sensorOptions, receiverOptions string, receiverHeight int) []byte {
		return []byte(fmt.Sprintf(`{"version":2,"views":[
   {"id":"assembly","title":"Assembly","owner":".","subject":"Compartments::Assembly","presentation":true,"width":1200,"height":700%s,
    "nodes":[
     {"element":"Compartments::Assembly::transmitter","x":80,"y":70,"width":380,"height":470,"detail":true%s},
     {"element":"Compartments::Assembly::transmitter::sensor","x":136,"y":320,"width":240,"height":160,"parent":"Compartments::Assembly::transmitter"%s},
     {"element":"Compartments::Assembly::receiver","x":710,"y":70,"width":340,"height":%d,"detail":false%s}
    ],
    "edges":[{"element":"Compartments::Assembly::link","from":"Compartments::Assembly::transmitter",
              "to":"Compartments::Assembly::receiver","points":[[460,180],[710,180]],"label":[585,168]}]},
   {"id":"untouched","title":"Receiver only","owner":".","subject":"Compartments::Assembly","presentation":true,"width":1200,"height":700,
    "nodes":[{"element":"Compartments::Assembly::receiver","x":710,"y":70,"width":340,"height":250}],"edges":[]}]}`,
			options, transmitterOptions, sensorOptions, receiverHeight, receiverOptions))
	}

	workspace := t.TempDir()
	server := New(workspace)
	project, err := projects.Create(server.projectRoot(), projects.Manifest{Name: "Compartments fixture"},
		map[string][]byte{file: []byte(source)})
	if err != nil {
		t.Fatal(err)
	}
	api := server.Handler()
	projectURL := "/api/projects/" + project.ID
	viewURL := projectURL + "/files/" + url.PathEscape(file) + "/views"
	request := func(method, path string, body []byte, viewRevision string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("If-Match", revisionOf(source))
		req.Header.Set("If-View-Match", viewRevision)
		res := httptest.NewRecorder()
		api.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("%s %s: %d: %s", method, path, res.Code, res.Body)
		}
		return res
	}
	preview := func(data []byte) views.Scene {
		t.Helper()
		var scene views.Scene
		res := request(http.MethodPost, viewURL+"/preview?view=assembly&format=scene", data, "")
		if err := json.Unmarshal(res.Body.Bytes(), &scene); err != nil {
			t.Fatal(err)
		}
		return scene
	}
	node := func(scene views.Scene, key string) views.SceneNode {
		t.Helper()
		for _, candidate := range scene.Nodes {
			if candidate.Key == key {
				return candidate
			}
		}
		t.Fatalf("preview did not include %s", key)
		return views.SceneNode{}
	}
	glyphContains := func(node views.SceneNode, text string, want bool) {
		t.Helper()
		if strings.Contains(node.SVG, text) != want {
			t.Errorf("glyph %s contains %q: want %t", node.Key, text, want)
		}
	}

	initial := config("", "", "", "", 250)
	oldScene := preview(initial)
	firstSave := request(http.MethodPut, viewURL, initial, "")
	untouchedSVG := request(http.MethodGet, viewURL+"/untouched", nil, "").Body.String()
	oldTransmitter, oldSensor, oldReceiver := node(oldScene, transmitter), node(oldScene, sensor), node(oldScene, receiver)
	glyphContains(oldTransmitter, transmitDoc, true)
	glyphContains(oldTransmitter, sensorDoc, false)
	glyphContains(oldTransmitter, receiveDoc, false)
	glyphContains(oldSensor, sensorDoc, true)
	glyphContains(oldSensor, transmitDoc, false)
	glyphContains(oldReceiver, receiveDoc, true)
	glyphContains(oldReceiver, transmitDoc, false)
	glyphContains(oldTransmitter, cardPort, true)
	glyphContains(oldReceiver, cardPort, true)

	const defaults = `,"compartments":{"documentation":"hide","attributes":"hide","ports":"show","future":{"mode":"later"}}`
	const transmit = `,"compartments":{"attributes":"show","ports":"hide"}`
	const sensorAuto = `,"compartments":{"documentation":"auto"}`
	const receive = `,"compartments":{"documentation":"show"}`
	explicit := config(defaults, transmit, sensorAuto, receive, 250)
	explicitScene := preview(explicit)
	sender, child, target := node(explicitScene, transmitter), node(explicitScene, sensor), node(explicitScene, receiver)
	glyphContains(sender, transmitDoc, false)
	glyphContains(sender, "pulseCount", true)
	glyphContains(sender, cardPort, false)
	glyphContains(child, sensorDoc, true)
	glyphContains(target, receiveDoc, true)
	glyphContains(target, "receiveCount", false)
	glyphContains(target, cardPort, true)
	for _, pair := range [][2]views.SceneNode{{oldTransmitter, sender}, {oldSensor, child}, {oldReceiver, target}} {
		before, after := pair[0], pair[1]
		if after.ElementID == "" || after.ElementID != before.ElementID || after.Parent != before.Parent ||
			after.X != before.X || after.Y != before.Y || after.Width != before.Width || after.Height != before.Height {
			t.Fatalf("compartment edit changed the geometry or identity of %s", before.Key)
		}
	}
	if len(sender.Ports) != 0 || len(target.Ports) != 1 || target.Ports[0].Name != "input" ||
		len(oldReceiver.Ports) != 1 || target.Ports[0].ID != oldReceiver.Ports[0].ID {
		t.Fatal("visible port handles do not match the compartment policy")
	}
	if len(oldScene.Edges) != 1 || len(explicitScene.Edges) != 1 {
		t.Fatal("hiding a port changed the number of native relationships")
	}
	edge := explicitScene.Edges[0]
	if edge.Key != relation || edge.ElementID == "" || edge.ElementID != oldScene.Edges[0].ElementID ||
		edge.From != transmitter || edge.To != receiver || !edge.SourcePort || !edge.TargetPort ||
		edge.Unrouted || len(edge.Points) < 2 ||
		!strings.Contains(edge.Label, "transmitter.output") {
		t.Fatalf("the connection lost its native identity or hidden endpoint: %+v", edge)
	}
	if edge.Points[0][0] != sender.X+sender.Width ||
		edge.Points[len(edge.Points)-1] != [2]float64{target.X, target.Y + target.Ports[0].Y} {
		t.Fatalf("the hidden port did not fall back to the card boundary, or the visible port detached: %v", edge.Points)
	}
	inherited := preview(config(defaults, transmit, "", receive, 250))
	glyphContains(node(inherited, sensor), sensorDoc, false)
	resized := config(defaults, transmit, sensorAuto, receive, 170)
	resizedScene := preview(resized)
	compactReceiver := node(resizedScene, receiver)
	if compactReceiver.Height != 170 {
		t.Fatalf("preview replaced the explicit card height: %g", compactReceiver.Height)
	}
	glyphContains(compactReceiver, receiveDoc, true)
	glyphContains(compactReceiver, "receiveCount", false)
	if saved := request(http.MethodGet, viewURL, nil, "").Body.Bytes(); !bytes.Equal(saved, initial) {
		t.Fatal("rendering visibility changes edited the published view before Save views")
	}
	request(http.MethodPut, viewURL, resized, firstSave.Header().Get("ETag"))

	assertSaved := func(h http.Handler, projectID string) {
		t.Helper()
		modelURL := "/api/projects/" + projectID + "/files/" + url.PathEscape(file)
		if got := projectCall(t, h, http.MethodGet, modelURL+"/views", nil, http.StatusOK).Body.Bytes(); !bytes.Equal(got, resized) {
			t.Fatal("saved view lost presentation options, unknown metadata, or legacy detail")
		}
		if got := projectCall(t, h, http.MethodGet, modelURL+"/views/assembly", nil, http.StatusOK).Body.String(); got != resizedScene.SVG {
			t.Fatal("saved SVG differs from the preview")
		}
		if got := projectCall(t, h, http.MethodGet, modelURL+"/views/untouched", nil, http.StatusOK).Body.String(); got != untouchedSVG {
			t.Fatal("compartment edits changed a different saved view")
		}
		if got := projectCall(t, h, http.MethodGet, modelURL+"/download", nil, http.StatusOK).Body.String(); got != source {
			t.Fatal("presentation edit changed native source bytes")
		}
	}
	assertSaved(New(workspace).Handler(), project.ID)
	archive := projectCall(t, api, http.MethodGet, projectURL+"/export", nil, http.StatusOK).Body.Bytes()
	imported := New(t.TempDir())
	importedAPI := imported.Handler()
	copy := projectUpload(t, importedAPI, archive, "Imported compartments fixture", http.StatusCreated)
	assertSaved(importedAPI, copy.ID)
	output := filepath.Join(t.TempDir(), "assembly.svg")
	var messages bytes.Buffer
	args := []string{"render", "-project-dir", filepath.Join(imported.projectRoot(), copy.ID), "-in", file, "-view", "assembly", "-out", output}
	if status := cli.Run(args, &messages, &messages); status != 0 {
		t.Fatalf("offline render failed: %s", messages.String())
	}
	if offline, err := os.ReadFile(output); err != nil || string(offline) != resizedScene.SVG {
		t.Fatalf("offline SVG differs from the imported saved view: %v", err)
	}
}
