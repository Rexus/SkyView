package server

import (
	_ "embed"
	"strings"
)

const requirementsPracticeModel = `package System {
    doc /* A room ventilation system supplies fresh air to an occupied room. */

    part def RoomVentilation {
        doc /* The ventilation equipment includes a fan. The room and its occupants
               are outside that equipment boundary. */
        part fan;
    }

    part roomVentilation : RoomVentilation;
}
`

//go:embed practice/architecture.sysml
var architecturePracticeModel string

//go:embed practice/detailed-design.sysml
var detailedDesignPracticeModel string

//go:embed practice/context.sysml
var contextPracticeModel string

//go:embed practice/verification.sysml
var verificationPracticeModel string

func practiceProjectSource(checkpoint string) string {
	switch checkpoint {
	case "requirements":
		return requirementsPracticeModel
	case "context":
		return strings.ReplaceAll(contextPracticeModel, "\r\n", "\n")
	case "architecture":
		return strings.ReplaceAll(architecturePracticeModel, "\r\n", "\n")
	case "detailed-design":
		return strings.ReplaceAll(detailedDesignPracticeModel, "\r\n", "\n")
	case "verification":
		return strings.ReplaceAll(verificationPracticeModel, "\r\n", "\n")
	default:
		return ""
	}
}
