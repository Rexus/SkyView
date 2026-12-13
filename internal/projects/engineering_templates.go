package projects

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Rexus/SkyView/internal/views"
)

// EngineeringTemplate describes a first-party starting point in the project wizard.
type EngineeringTemplate struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type templatePart struct {
	name    string
	purpose string
}

type engineeringRecipe struct {
	EngineeringTemplate
	packages    []string
	parts       []templatePart
	sourceGuide string
}

var engineeringRecipes = []engineeringRecipe{
	{
		EngineeringTemplate: EngineeringTemplate{
			ID: "guided-mbse", Name: "Guided MBSE",
			Description: "Start with stakeholders, requirements and a system overview.",
		},
		packages: []string{"Operational", "Requirements", "Logical"},
		parts: []templatePart{
			{"coreCapability", "Replace this starter usage with the part that owns the primary capability."},
			{"boundaryAdapter", "Replace this starter usage with the part that handles an external interaction."},
		},
	},
	{
		EngineeringTemplate: EngineeringTemplate{
			ID: "professional-mbse", Name: "Professional MBSE",
			Description: "Plan the system across operational, design, analysis and verification concerns.",
		},
		packages: []string{"Operational", "Requirements", "Functional", "Logical", "Physical", "Verification", "Analysis", "Libraries", "Views"},
		parts: []templatePart{
			{"coreCapability", "Model the primary system responsibility here."},
			{"integration", "Model how the system interacts with neighboring systems here."},
		},
	},
	{
		EngineeringTemplate: EngineeringTemplate{
			ID: "software-architecture", Name: "Software architecture",
			Description: "Separate software responsibilities, integration, and implementation evidence.",
		},
		packages: []string{"Operational", "Requirements", "Functional", "Logical", "Solution", "Verification", "Libraries", "Views"},
		parts: []templatePart{
			{"application", "Refine the application responsibility before choosing an implementation."},
			{"integration", "Describe the services, clients or data exchanges at the system boundary."},
		},
		sourceGuide: "Keep implementation code here. Link module and interface decisions to their native\n" +
			"architecture owners in the model. Record deployment choices under Solution when selected.",
	},
	{
		EngineeringTemplate: EngineeringTemplate{
			ID: "cyber-physical", Name: "Cyber-physical system",
			Description: "Start with sensing, control and actuation, then allocate equipment and software.",
		},
		packages: []string{"Operational", "Requirements", "Functional", "Logical", "Physical", "Verification", "Analysis", "Libraries", "Views"},
		parts: []templatePart{
			{"sensing", "Describe the conditions and signals the system must observe."},
			{"control", "Describe the decisions and commands the system must produce."},
			{"actuation", "Describe the physical effects needed to carry out those commands."},
		},
		sourceGuide: "Keep implementation code, such as control software, here. Link allocations\n" +
			"to their native owners. Record tangible equipment and physical interconnections under Physical.",
	},
}

var engineeringPackageGuides = map[string]string{
	"Operational":  "Record actors, operating situations and the system boundary.",
	"Requirements": "Record agreed obligations and acceptance criteria.",
	"Functional":   "Describe the behavior needed to fulfill the requirements.",
	"Logical":      "Describe system responsibilities and interfaces before selecting implementations.",
	"Physical":     "Describe tangible equipment, physical interconnections and their allocations.",
	"Solution":     "Record selected software components, deployment choices and their allocations.",
	"Verification": "Plan how to check requirements and link observed evidence when it exists.",
	"Analysis":     "Record assumptions, methods and studies used to evaluate a design.",
	"Libraries":    "Keep project-owned reusable definitions here.",
	"Views":        "Keep native view declarations here. SkyView saved layouts live beside the model.",
}

// EngineeringPackage describes a guided native package from the project templates.
type EngineeringPackage struct {
	Concern string `json:"concern"`
	Guide   string `json:"guide"`
}

func EngineeringPackages() []EngineeringPackage {
	names := []string{"Operational", "Requirements", "Functional", "Logical", "Physical", "Solution", "Verification", "Analysis", "Libraries", "Views"}
	packages := make([]EngineeringPackage, 0, len(names))
	for _, name := range names {
		packages = append(packages, EngineeringPackage{Concern: name, Guide: engineeringPackageGuides[name]})
	}
	return packages
}

// EngineeringTemplates lists the model scaffolds in wizard order. Blank projects
// and copies of existing examples are offered by the wizard independently.
func EngineeringTemplates() []EngineeringTemplate {
	templates := make([]EngineeringTemplate, 0, len(engineeringRecipes))
	for _, recipe := range engineeringRecipes {
		templates = append(templates, recipe.EngineeringTemplate)
	}
	return templates
}

// PlanEngineeringProject adds the shared methodology settings to the selected starting point.
func PlanEngineeringProject(template, rootPackage string) (map[string][]byte, *DefaultView, error) {
	if rootPackage == "" {
		rootPackage = "System"
	}
	settings := DefaultMethodology()
	settings.Template = template
	settings.RootPackage = rootPackage
	metadata, err := settings.Encode()
	if err != nil {
		return nil, nil, err
	}
	files, defaultView, err := EngineeringTemplateFiles(template, rootPackage)
	if err != nil {
		return nil, nil, err
	}
	files[MethodologyFile] = metadata
	return files, defaultView, nil
}

// EngineeringTemplateFiles prepares an editable starting point without reading or
// writing a project directory. The caller publishes the returned files together.
func EngineeringTemplateFiles(id, modelName string) (map[string][]byte, *DefaultView, error) {
	if modelName == "" {
		modelName = "System"
	}
	modelPath := "models/" + modelName + ".sysml"
	if !ValidMethodologyRootPackage(modelName) {
		return nil, nil, fmt.Errorf("model name must be an uppercase-initial SysML package name and portable filename")
	}
	if id == "blank" {
		return map[string][]byte{modelPath: []byte("package " + modelName + ";\n")}, nil, nil
	}
	for _, recipe := range engineeringRecipes {
		if recipe.ID == id {
			return recipe.files(modelName, modelPath)
		}
	}
	return nil, nil, fmt.Errorf("unknown engineering template %q", id)
}

func (recipe engineeringRecipe) files(modelName, modelPath string) (map[string][]byte, *DefaultView, error) {
	var model strings.Builder
	fmt.Fprintf(&model, "package %s {\n    doc /* %s. Replace the starting structure as the system takes shape. */\n", modelName, recipe.Name)
	for _, concern := range recipe.packages {
		fmt.Fprintf(&model, "\n    package %s {\n        doc /* %s */\n", concern, engineeringPackageGuides[concern])
		if concern == "Logical" {
			model.WriteString("\n        part system {\n            doc /* Define the system boundary and replace the starter roles below. */\n")
			for _, part := range recipe.parts {
				fmt.Fprintf(&model, "            part %s {\n                doc /* %s */\n            }\n", part.name, part.purpose)
			}
			model.WriteString("        }\n")
		}
		model.WriteString("    }\n")
	}
	model.WriteString("}\n")

	const viewID = "system-overall"
	const cardWidth = 212
	const cardGap = 24
	viewWidth := float64(104 + len(recipe.parts)*cardWidth + (len(recipe.parts)-1)*cardGap)
	system := modelName + "::Logical::system"
	nodes := []views.Node{{Element: system, X: 24, Y: 26, Width: viewWidth - 48, Height: 196}}
	for i, part := range recipe.parts {
		nodes = append(nodes, views.Node{Element: system + "::" + part.name, Parent: system,
			X: float64(52 + i*(cardWidth+cardGap)), Y: 112, Width: cardWidth, Height: 88})
	}
	view, err := json.MarshalIndent(views.Config{Version: 2, Views: []views.View{{
		ID: viewID, Title: "System overall", Owner: ".", Subject: system, Presentation: true,
		Width: viewWidth, Height: 248, Nodes: nodes, Edges: []views.Edge{},
	}}}, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	guide := fmt.Sprintf("# %s\n\n%s\n\n", modelName, recipe.Description) +
		"Open **System overall** to see the initial system and its starter roles. Edit or remove\n" +
		"those roles as you identify the real parts and their relationships.\n\n" +
		"The native SysML files in `models/` own the engineering model. The saved view beside\n" +
		"the model stores presentation. Add implementation code under `src/` when it is needed.\n" +
		"Use the model to connect requirements and verification. Record verification results\n" +
		"as evidence from the actual checks.\n"
	files := map[string][]byte{
		modelPath:                              []byte(model.String()),
		"models/." + modelName + ".views.json": append(view, '\n'),
		"README.md":                            []byte(guide),
	}
	if recipe.sourceGuide != "" {
		files["src/README.md"] = []byte("# Implementation\n\n" + recipe.sourceGuide + "\n")
	}
	return files, &DefaultView{File: modelPath, ID: viewID}, nil
}
