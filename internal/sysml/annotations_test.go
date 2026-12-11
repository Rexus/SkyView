package sysml

import (
	"strings"
	"testing"
)

const annotationFixture = `package System {
    metadata def Reviewed;
    part target;
    part 'service test';
    comment <'C'> review about target, 'service test' locale "en_US" /* First review. */
    metadata mark : Reviewed about target;
    part after;
}
`

func TestSourceAnnotationsPreserveNamesAndResolveTargets(t *testing.T) {
	model := Parse(annotationFixture)
	comment := model.Element("System::review")
	if comment == nil || comment.ShortName != "C" || comment.Annotation == nil ||
		comment.Annotation.Locale != "en_US" || comment.Annotation.Text != "First review." {
		t.Fatalf("comment identity or text was lost: %+v", comment)
	}
	if targets := comment.Annotation.Targets; len(targets) != 2 || targets[0].ID != "System::target" ||
		targets[1].ID != "System::service test" || targets[1].Reference != "'service test'" {
		t.Fatalf("comment about targets were lost: %+v", targets)
	}
	if annotation := model.Element("System::mark"); annotation == nil || annotation.TypeID != "System::Reviewed" ||
		annotation.Annotation.Targets[0].ID != "System::target" || !model.Owns("System::after") {
		t.Fatalf("metadata declaration or following sibling was lost: %+v", annotation)
	}
	renamed, err := RenameElement(annotationFixture, model, "System::target", "receiver")
	if err != nil || !strings.Contains(renamed, "review about receiver, 'service test'") ||
		!strings.Contains(renamed, "Reviewed about receiver;") {
		t.Fatalf("rename did not update only resolved annotation targets: %s (%v)", renamed, err)
	}
	edited, err := SetCommentText(renamed, Parse(renamed), comment.ID, "Revised review")
	expected := strings.Replace(renamed, "/* First review. */", "/* Revised review */", 1)
	if err != nil || edited != expected || Parse(edited).Element(comment.ID).Annotation.Text != "Revised review" {
		t.Fatalf("edit did not preserve the comment identity, locale or targets: %s (%v)", edited, err)
	}
	for _, target := range []string{"System::review", "System::after"} {
		if _, err := SetCommentText(edited, Parse(edited), target, "escape */"); err == nil {
			t.Errorf("accepted invalid comment edit on %s", target)
		}
	}
}

func TestCreateNativeAnnotationOwnershipAndTypeGuards(t *testing.T) {
	const owner = "System"
	const source = `package System {
    doc myComment1 /* Reserve this native member name. */
    metadata def Reviewed;
    metadata def RequiredFields { attribute score; }
    part target;
    part rack { part nested; }
}
`
	model := Parse(source)
	updated, after, id, err := CreateElement(source, model, owner, ElementDeclaration{Kind: "comment", About: "System::target"})
	if err != nil || id != "System::myComment2" || after.Element(id).Annotation.Targets[0].ID != "System::target" ||
		!strings.Contains(updated, "comment myComment2 about target") {
		t.Fatalf("creation did not choose the first free native name or resolve its target: %s (%v)", updated, err)
	}
	for _, request := range []ElementDeclaration{
		{Kind: "comment", About: "System::rack::nested"},
		{Kind: "comment", CommentText: "escape */"},
		{Kind: "metadata", Type: "RequiredFields", About: "System::target"},
		{Kind: "metadata", Type: "target", About: "System::target"},
		{Kind: "metadata"},
		{Kind: "part", About: "System::target"},
	} {
		if _, _, _, err := CreateElement(source, model, owner, request); err == nil {
			t.Errorf("accepted an unsafe or unsupported annotation request: %+v", request)
		}
	}
}

func TestUnresolvedAnnotationPreservesNativeSource(t *testing.T) {
	const source = `package System { comment note about unresolved /* Retained. */ part nextPart; }`
	model := Parse(source)
	note := model.Element("System::note")
	if note == nil || model.Content != source || !model.Owns("System::nextPart") {
		t.Fatal("an unresolved annotation changed source or consumed its following declaration")
	}
	if targets := note.Annotation.Targets; len(targets) != 1 || targets[0].ID != "" || targets[0].Reference != "unresolved" {
		t.Fatalf("unresolved annotation received an invented target: %+v", targets)
	}
	for _, diagnostic := range model.Diagnostics {
		if diagnostic.ElementID == note.ID && strings.Contains(diagnostic.Message, "Unresolved annotation target") {
			return
		}
	}
	t.Fatal("unresolved annotation target did not receive a diagnostic")
}

func TestSetMetadataTypePreservesAuthoredBody(t *testing.T) {
	const source = `package Example {
		metadata def Detail { attribute score; }
		metadata def Marker;
		metadata detail : Detail { attribute :>> score = 2; }
		metadata marker : Marker;
	}`
	model := Parse(source)
	if next, err := SetType(source, model, "Example::detail", "Marker"); err == nil || next != "" {
		t.Fatalf("accepted replacing a metadata type with owned body members: %s (%v)", next, err)
	}
	if next, err := SetType(source, model, "Example::marker", "Example::Marker"); err != nil ||
		next != strings.Replace(source, "marker : Marker;", "marker : Example::Marker;", 1) {
		t.Fatalf("could not edit a bodyless marker application: %s (%v)", next, err)
	}
}
