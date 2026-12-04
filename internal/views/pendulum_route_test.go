package views

import (
	"os"
	"slices"
	"testing"
)

func TestPendulumControlLoopRoutesKeepClearWithoutExtraBends(t *testing.T) {
	const root = "../../examples/inverted-pendulum/models/control/"
	const loop = "PendulumControl::ControlLoop::"
	source, err := os.ReadFile(root + "PendulumControl.sysml")
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := os.ReadFile(root + ".PendulumControl.views.json")
	if err != nil {
		t.Fatal(err)
	}
	config, err := Parse(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	view, err := config.Find("control-loop")
	if err != nil {
		t.Fatal(err)
	}
	scene, err := BuildScene(string(source), view)
	if err != nil {
		t.Fatal(err)
	}
	parents := viewParentIndex(view)
	for _, connection := range []struct {
		name, source, sourcePort, target, targetPort string
	}{
		{"externalForce", "disturbance", "force", "sum", "disturbance"},
		{"trueState", "plant", "motion", "encoders", "motion"},
	} {
		t.Run(connection.name, func(t *testing.T) {
			anchor := func(nodeName, portName string) routePoint {
				t.Helper()
				for _, node := range scene.Nodes {
					if node.Key == loop+nodeName {
						for _, port := range node.Ports {
							if port.Name == portName {
								return routePoint{node.X + node.Width, node.Y + port.Y}
							}
						}
					}
				}
				t.Fatalf("missing native port %s.%s", nodeName, portName)
				return routePoint{}
			}
			index := slices.IndexFunc(scene.Edges, func(edge SceneEdge) bool { return edge.Key == loop+connection.name })
			if index < 0 {
				t.Fatal("missing connection")
			}
			edge := scene.Edges[index]
			points := edge.Points
			if edge.Unrouted || len(points) != 4 ||
				!clearSavedRoute(points, savedObstacles(view, parents, edge), edge) {
				t.Fatalf("expected a clear route with two bends, got %v", points)
			}
			start, end := anchor(connection.source, connection.sourcePort), anchor(connection.target, connection.targetPort)
			if points[0] != start || points[3] != end {
				t.Fatalf("route detached from native ports at %v and %v: %v", start, end, points)
			}
			if points[1] != (routePoint{start[0] + savedConnectorStub, start[1]}) ||
				points[2] != (routePoint{end[0] + savedConnectorStub, end[1]}) {
				t.Fatalf("expected the shortest route around the native port stubs, got %v", points)
			}
		})
	}
}
