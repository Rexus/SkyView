package sysml

import (
	"strings"
	"testing"
)

func TestSavedViewOccurrencesRetainTheirOwnContext(t *testing.T) {
	const active = "model/Deployment.sysml"
	files := map[string]string{
		active: `package Deployment {
			private import Equipment::*;
			part clusterA : Cluster;
			part clusterB : Cluster;
			part clusterC : SpecialCluster;
		}`,
		"model/Equipment.sysml": `package Equipment {
			part def Processor;
			part def Host { part cpu : Processor; }
			part def Cluster { part primary : Host; }
			part def SpecialCluster :> Cluster { part :>> primary; }
		}`,
		"model/Inventory.sysml": `package Inventory { part <rack> host; }`,
	}
	m := ParseProject(active, files[active], files)
	first, err := m.Select("Deployment::clusterA::primary")
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.Select("Deployment::clusterB.primary")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID || first.DeclarationID == "" || first.DeclarationID != second.DeclarationID ||
		first.File != "model/Equipment.sysml" || m.Element(first.ID) != nil {
		t.Fatalf("occurrences lost context or source provenance: %+v %+v", first, second)
	}
	clusterA, _ := m.Select("Deployment::clusterA")
	clusterB, _ := m.Select("Deployment::clusterB")
	if !m.ContainsSelection(clusterA, first) || m.ContainsSelection(clusterB, first) {
		t.Fatal("occurrence belongs to the wrong usage")
	}
	cpu, err := m.Select("Deployment::clusterA.primary.cpu")
	if err != nil || cpu.DeclarationID != "Equipment::Host::cpu" || !m.ContainsSelection(first, cpu) {
		t.Fatalf("nested occurrence: %+v, %v", cpu, err)
	}
	members := m.ViewMembers(first)
	if len(members) != 1 || members[0].ID != cpu.ID {
		t.Fatalf("picker disagrees with the resolver: %+v", members)
	}
	refined, err := m.Select("Deployment::clusterC::primary")
	if err != nil || refined.DeclarationID == first.DeclarationID || refined.File != first.File {
		t.Fatalf("redefined member: %+v, %v", refined, err)
	}
	host, err := m.Select("rack")
	if err != nil || host.QName != "Inventory::host" || host.File != "model/Inventory.sysml" || m.Owns(host.ID) {
		t.Fatalf("sibling source provenance: %+v, %v", host, err)
	}
	m = ParseProject(active, files[active], files)
	for _, selection := range []*Element{first, second, cpu, refined, host} {
		got, err := m.Select(selection.ViewKey())
		if err != nil || selection.ID != got.ID {
			t.Fatalf("cannot reopen %s: %+v, %v", selection.ViewKey(), got, err)
		}
	}
	for _, key := range []string{"Deployment::clusterA::missing", "file:..%2Foutside.sysml#host", first.ViewKey() + "/missing"} {
		if _, err := m.Select(key); err == nil {
			t.Errorf("accepted missing or out-of-project identity %q", key)
		}
	}
	files["model/Another.sysml"] = `package Another { part <rack> otherHost; }`
	m = ParseProject(active, files[active], files)
	if _, err := m.Select("rack"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("accepted ambiguous short name: %v", err)
	}
	if e, err := m.Select(host.ViewKey()); err != nil || e.File != host.File {
		t.Fatalf("file qualifier did not disambiguate: %+v, %v", e, err)
	}
}
