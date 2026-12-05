package standards

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const ProjectPinFile = "skyview.standards.json"

type ProjectPin struct {
	Release string `json:"release"`
	Lock    string `json:"lockSHA256"`
}

func ReadProjectPin(read func(string, int64) ([]byte, error)) (ProjectPin, error) {
	data, err := read(ProjectPinFile, 4096)
	if os.IsNotExist(err) {
		return ProjectPin{}, nil
	}
	if err != nil {
		return ProjectPin{}, err
	}
	var pin ProjectPin
	if json.Unmarshal(data, &pin) != nil || (pin.Release == "") != (pin.Lock == "") ||
		len(pin.Release) > 32 || (pin.Lock != "" && (len(pin.Lock) != 64 || strings.Trim(pin.Lock, "0123456789abcdef") != "")) {
		return ProjectPin{}, fmt.Errorf("invalid project standards pin")
	}
	return pin, nil
}
