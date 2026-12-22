package novelai

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

// NovelAI Anlas pricing. One image of at most anlasFreePixels and
// anlasFreeSteps, img2img and inpainting included, costs nothing. Any other
// image costs ceil(2.951823174884865e-6*pixels + 5.753298233447344e-7*pixels*steps),
// scaled by the strength of an img2img or inpaint and at least
// anlasMinPaidImage. V5 costs 1.5 times that, except V5 Full img2img, which
// costs no Anlas. Each precise (director) reference adds anlasPreciseReference
// per image, and each raw vibe image NovelAI has to encode adds
// anlasVibeEncoding once per request; already encoded vibes cost nothing.
const (
	anlasFreePixels       = 1024 * 1024
	anlasFreeSteps        = 28
	anlasDefaultSteps     = 28
	anlasMinPaidImage     = 2
	anlasV5Multiplier     = 1.5
	anlasPreciseReference = 5
	anlasVibeEncoding     = 2
	maxVibeReferences     = 4
)

// Anlas is the Anlas a NovelAI generation bills: PerImage for every image
// and PerRequest once.
type Anlas struct {
	PerImage   int
	PerRequest int
}

// Units is the Anlas billed when the request yields the given image count.
func (a Anlas) Units(images int) int {
	return a.PerImage*images + a.PerRequest
}

// EstimateAnlas prices the generation body sent upstream, after channel
// overrides, for imageCount images. It rejects a body whose dimensions,
// steps, strength or vibe references cannot be priced, and a total above the
// billable tool count.
func EstimateAnlas(body []byte, imageCount int) (Anlas, error) {
	var request struct {
		Model      string `json:"model"`
		Action     string `json:"action"`
		Parameters struct {
			Width             *float64          `json:"width"`
			Height            *float64          `json:"height"`
			Steps             *float64          `json:"steps"`
			Strength          *float64          `json:"strength"`
			VibeReferences    []json.RawMessage `json:"reference_image_multiple"`
			PreciseReferences []json.RawMessage `json:"director_reference_images"`
		} `json:"parameters"`
	}
	if err := common.Unmarshal(body, &request); err != nil {
		return Anlas{}, fmt.Errorf("invalid NovelAI image parameters: %w", err)
	}
	parameters := request.Parameters
	if parameters.Width == nil || parameters.Height == nil || !isPositiveWhole(*parameters.Width) || !isPositiveWhole(*parameters.Height) {
		return Anlas{}, errors.New("parameters.width and parameters.height must be positive integers")
	}
	steps := float64(anlasDefaultSteps)
	if parameters.Steps != nil {
		steps = *parameters.Steps
		if !isPositiveWhole(steps) {
			return Anlas{}, errors.New("parameters.steps must be a positive integer")
		}
	}
	if len(parameters.VibeReferences) > maxVibeReferences {
		return Anlas{}, fmt.Errorf("parameters.reference_image_multiple accepts at most %d images", maxVibeReferences)
	}

	pixels := *parameters.Width * *parameters.Height
	var generation float64
	switch {
	case strings.HasPrefix(request.Model, "nai-diffusion-5-full") && request.Action == "img2img":
	case imageCount == 1 && pixels <= anlasFreePixels && steps <= anlasFreeSteps:
	default:
		generation = math.Ceil(2.951823174884865e-6*pixels + 5.753298233447344e-7*pixels*steps)
		if request.Action == "img2img" || request.Action == "infill" {
			strength := 1.0
			if parameters.Strength != nil {
				strength = *parameters.Strength
			}
			if !(strength > 0 && strength <= 1) {
				return Anlas{}, errors.New("parameters.strength must be greater than 0 and at most 1")
			}
			generation = math.Ceil(generation * strength)
		}
		generation = max(generation, anlasMinPaidImage)
		if strings.HasPrefix(request.Model, "nai-diffusion-5-") {
			generation = math.Ceil(generation * anlasV5Multiplier)
		}
	}

	encodings := 0
	for _, reference := range parameters.VibeReferences {
		var encoded string
		if common.Unmarshal(reference, &encoded) != nil {
			continue
		}
		if header, data, found := strings.Cut(encoded, ","); found && strings.HasPrefix(header, "data:") {
			encoded = data
		}
		// 24 base64 characters decode to the 18 bytes image sniffing needs.
		// Only formats with long signatures count, so an encoded vibe is
		// never mistaken for an upload.
		head, err := base64.StdEncoding.DecodeString(encoded[:min(len(encoded), 24)])
		if err != nil {
			continue
		}
		switch http.DetectContentType(head) {
		case "image/png", "image/jpeg", "image/webp", "image/gif":
			encodings++
		}
	}

	perImage := generation + anlasPreciseReference*float64(len(parameters.PreciseReferences))
	perRequest := float64(anlasVibeEncoding * encodings)
	if total := perImage*float64(imageCount) + perRequest; !(total <= relaycommon.MaxBillableToolCallCount) {
		return Anlas{}, fmt.Errorf("NovelAI request costs more than %d Anlas", relaycommon.MaxBillableToolCallCount)
	}
	return Anlas{PerImage: int(perImage), PerRequest: int(perRequest)}, nil
}

func isPositiveWhole(value float64) bool {
	return value >= 1 && value == math.Trunc(value) && !math.IsInf(value, 0)
}
