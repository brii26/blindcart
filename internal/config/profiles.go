package config

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
	"gopkg.in/yaml.v3"
)

const defaultProfilesFile = "config/profiles.yaml"

// Profile describes one CKKS parameter set and the supported magnitude.
type Profile struct {
	Name            string  `yaml:"-"`
	LogN            int     `yaml:"log_n"`
	LogQ            []int   `yaml:"log_q"`
	LogP            []int   `yaml:"log_p"`
	LogDefaultScale int     `yaml:"log_default_scale"`
	MaxAbsValue     float64 `yaml:"max_abs_value"`
}

type profileFile struct {
	FormatVersion  int                `yaml:"format_version"`
	DefaultProfile string             `yaml:"default_profile"`
	Profiles       map[string]Profile `yaml:"profiles"`
}

// Literal uses the standard ring and Lattigo's default secret and error distributions.
func (p Profile) Literal() ckks.ParametersLiteral {
	return ckks.ParametersLiteral{
		LogN: p.LogN, LogQ: slices.Clone(p.LogQ), LogP: slices.Clone(p.LogP),
		LogDefaultScale: p.LogDefaultScale,
	}
}

// Params constructs and validates CKKS parameters for this profile.
func (p Profile) Params() (ckks.Parameters, error) {
	var empty ckks.Parameters
	// Homomorphic Encryption Standard v1.1, 128-bit classical security,
	// uniform ternary. For log_n 16 use the conservative log_n 15 cap.
	var maxLogQP float64
	switch p.LogN {
	case 14:
		maxLogQP = 438
	case 15, 16:
		maxLogQP = 881
	default:
		return empty, fmt.Errorf("log_n must be between 14 and 16, got %d", p.LogN)
	}
	if p.LogDefaultScale <= 0 || p.LogDefaultScale > 128 {
		return empty, errors.New("log_default_scale must be between 1 and 128")
	}
	if p.MaxAbsValue <= 0 || math.IsNaN(p.MaxAbsValue) || math.IsInf(p.MaxAbsValue, 0) {
		return empty, errors.New("max_abs_value must be finite and positive")
	}
	if len(p.LogQ) < 3 {
		return empty, errors.New("log_q must support at least two rescalings")
	}

	params, err := ckks.NewParametersFromLiteral(p.Literal())
	if err != nil {
		return empty, err
	}
	if params.LogQP() > maxLogQP {
		return empty, fmt.Errorf("log_q + log_p: log(QP) %.2f exceeds the %.0f-bit limit for log_n %d", params.LogQP(), maxLogQP, p.LogN)
	}
	if params.MaxLevel()/params.LevelsConsumedPerRescaling() < 2 {
		return empty, errors.New("log_q must support at least two rescalings at log_default_scale")
	}
	requiredBits := p.LogDefaultScale + int(math.Ceil(math.Log2(p.MaxAbsValue))) + 1
	if p.LogQ[0] < requiredBits || math.Ldexp(p.MaxAbsValue, p.LogDefaultScale+1) >= float64(params.Q()[0]) {
		return empty, fmt.Errorf("log_q[0] has insufficient headroom for log_default_scale %d and max_abs_value %g", p.LogDefaultScale, p.MaxAbsValue)
	}
	return params, nil
}

// LoadProfiles loads and validates the complete profile whitelist.
func LoadProfiles(path string) (map[string]Profile, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", fmt.Errorf("profiles: %w", err)
	}
	defer func() { _ = f.Close() }()

	decoder := yaml.NewDecoder(f)
	decoder.KnownFields(true)
	var file profileFile
	if err := decoder.Decode(&file); err != nil {
		return nil, "", fmt.Errorf("profiles: %s: %w", path, err)
	}
	var trailing yaml.Node
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("expected one YAML document")
		}
		return nil, "", fmt.Errorf("profiles: %s: %w", path, err)
	}
	if file.FormatVersion != 1 {
		return nil, "", fmt.Errorf("profiles: %s: unsupported format_version %d", path, file.FormatVersion)
	}
	if _, ok := file.Profiles[file.DefaultProfile]; !ok || file.DefaultProfile == "" {
		return nil, "", fmt.Errorf("profiles: %s: default_profile %q is not in profiles", path, file.DefaultProfile)
	}
	for name, profile := range file.Profiles {
		if name == "" || strings.TrimSpace(name) != name {
			return nil, "", fmt.Errorf("profiles: %s: invalid profile name %q", path, name)
		}
		profile.Name = name
		if _, err := profile.Params(); err != nil {
			return nil, "", fmt.Errorf("profiles: %s: %s: %w", path, name, err)
		}
		file.Profiles[name] = profile
	}
	return file.Profiles, file.DefaultProfile, nil
}

// LoadConfiguredProfiles applies the environment overrides to the file and selected profile.
func LoadConfiguredProfiles() (map[string]Profile, string, error) {
	path := os.Getenv("BLINDCART_PROFILES_FILE")
	if path == "" {
		path = defaultProfilesFile
	}
	profiles, selected, err := LoadProfiles(path)
	if err != nil {
		return nil, "", err
	}
	if override := os.Getenv("BLINDCART_PROFILE"); override != "" {
		if _, ok := profiles[override]; !ok {
			return nil, "", fmt.Errorf("profiles: %s: BLINDCART_PROFILE %q is not in profiles", path, override)
		}
		selected = override
	}
	return profiles, selected, nil
}
