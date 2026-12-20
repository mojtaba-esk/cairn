package eval

import (
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v4"
)

// CalibrationFile is a human-labeled judge sample.
type CalibrationFile struct {
	Version   int                  `yaml:"version"`
	Threshold float64              `yaml:"threshold"`
	Examples  []CalibrationExample `yaml:"examples"`
}

// CalibrationExample pairs a human label with a judge score.
type CalibrationExample struct {
	ID    string  `yaml:"id"`
	Human bool    `yaml:"human"`
	Judge float64 `yaml:"judge"`
}

// CalibrationResult reports agreement between the judge and a human.
type CalibrationResult struct {
	N       int     `json:"n"`
	Kappa   float64 `json:"kappa"`
	Agree   int     `json:"agree"`
	Warning string  `json:"warning,omitempty"`
}

// LoadCalibration reads a calibration YAML file.
func LoadCalibration(path string) (CalibrationFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return CalibrationFile{}, err
	}
	var f CalibrationFile
	if err := yaml.Load(b, &f, yaml.WithKnownFields()); err != nil {
		return CalibrationFile{}, err
	}
	if f.Version != 1 {
		return CalibrationFile{}, fmt.Errorf("unsupported calibration version %d", f.Version)
	}
	if f.Threshold == 0 {
		f.Threshold = 0.5
	}
	return f, nil
}

// Calibrate computes Cohen's kappa between human labels and thresholded judge scores.
func Calibrate(f CalibrationFile) (CalibrationResult, error) {
	if len(f.Examples) == 0 {
		return CalibrationResult{}, fmt.Errorf("calibration file has no examples")
	}
	human := make([]bool, len(f.Examples))
	judge := make([]bool, len(f.Examples))
	agree := 0
	th := f.Threshold
	if th == 0 {
		th = 0.5
	}
	for i, ex := range f.Examples {
		human[i] = ex.Human
		judge[i] = ex.Judge >= th
		if human[i] == judge[i] {
			agree++
		}
	}
	k, err := CohenKappa(human, judge)
	if err != nil {
		return CalibrationResult{}, err
	}
	res := CalibrationResult{N: len(f.Examples), Kappa: k, Agree: agree}
	if k < 0.4 {
		res.Warning = "judge agreement is poor (kappa < 0.4); treat judge metrics as untrustworthy"
	} else if len(f.Examples) < 20 {
		res.Warning = "calibration sample is smaller than 20; kappa is noisy"
	}
	return res, nil
}

// FormatCalibration renders a calibration result.
func FormatCalibration(res CalibrationResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "n=%d agree=%d kappa=%.3f\n", res.N, res.Agree, res.Kappa)
	if res.Warning != "" {
		fmt.Fprintf(&b, "WARNING: %s\n", res.Warning)
	}
	return b.String()
}
