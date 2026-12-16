package constant

import (
	"net/url"
	"slices"
	"strings"
)

const (
	RelayModeUnknown = iota
	RelayModeChatCompletions
	RelayModeCompletions
	RelayModeEmbeddings
	RelayModeModerations
	RelayModeImagesGenerations
	RelayModeImagesEdits
	RelayModeEdits

	RelayModeMidjourneyImagine
	RelayModeMidjourneyDescribe
	RelayModeMidjourneyBlend
	RelayModeMidjourneyChange
	RelayModeMidjourneySimpleChange
	RelayModeMidjourneyNotify
	RelayModeMidjourneyTaskFetch
	RelayModeMidjourneyTaskImageSeed
	RelayModeMidjourneyTaskFetchByCondition
	RelayModeMidjourneyAction
	RelayModeMidjourneyModal
	RelayModeMidjourneyShorten
	RelayModeSwapFace
	RelayModeMidjourneyUpload
	RelayModeMidjourneyVideo
	RelayModeMidjourneyEdits

	RelayModeAudioSpeech        // tts
	RelayModeAudioTranscription // whisper
	RelayModeAudioTranslation   // whisper
	RelayModeAudioSpeechTaskSubmit
	RelayModeAudioSpeechTaskFetchByID
	RelayModeAudioSpeechWebSocket

	RelayModeVideoFetchByID
	RelayModeVideoSubmit
	RelayModeThreeDFetchByID
	RelayModeThreeDSubmit

	RelayModeRerank

	RelayModeResponses

	RelayModeRealtime

	RelayModeGemini

	RelayModeResponsesCompact

	RelayModeAlphaSearch
	RelayModeSystemOne

	RelayModeToolsSearch
	RelayModeToolsFetch
	RelayModeToolsOCR
	RelayModeToolsASR
	RelayModeToolsTTS
	RelayModeNvidiaNIM
)

// NvidiaNIMPaths contains only the new native endpoints. Shared OpenAI,
// System One and 3D routes retain their own authentication and dispatch.
var NvidiaNIMPaths = []string{
	"/v1/predictions", "/v1/ocr", "/v1/parse", "/v1/layout", "/v1/cuopt", "/v1/translate", "/v1/audio/enhance",
}

func IsNvidiaNIMPath(path string) bool { return slices.Contains(NvidiaNIMPaths, path) }

func Path2RelayMode(path string) int {
	if strings.HasPrefix(path, "/pg/") {
		path = "/v1/" + strings.TrimPrefix(path, "/pg/")
	}
	if parsed, err := url.Parse(path); err == nil {
		path = parsed.Path
	}
	if IsNvidiaNIMPath(path) {
		return RelayModeNvidiaNIM
	}
	relayMode := RelayModeUnknown
	if path == "/v1/systemone" {
		relayMode = RelayModeSystemOne
	} else if strings.HasPrefix(path, "/v1/chat/completions") {
		relayMode = RelayModeChatCompletions
	} else if strings.HasPrefix(path, "/v1/completions") {
		relayMode = RelayModeCompletions
	} else if strings.HasPrefix(path, "/v1/embeddings") {
		relayMode = RelayModeEmbeddings
	} else if strings.HasSuffix(path, "embeddings") {
		relayMode = RelayModeEmbeddings
	} else if strings.HasPrefix(path, "/v1/moderations") {
		relayMode = RelayModeModerations
	} else if path == "/v1/ai/generate-image" || path == "/v1/ai/generate-image-stream" {
		relayMode = RelayModeImagesGenerations
	} else if strings.HasPrefix(path, "/v1/images/generations") {
		relayMode = RelayModeImagesGenerations
	} else if strings.HasPrefix(path, "/v1/images/edits") {
		relayMode = RelayModeImagesEdits
	} else if strings.HasPrefix(path, "/v1/edits") {
		relayMode = RelayModeEdits
	} else if strings.HasPrefix(path, "/v1/responses/compact") {
		relayMode = RelayModeResponsesCompact
	} else if strings.HasPrefix(path, "/v1/responses") {
		relayMode = RelayModeResponses
	} else if strings.HasPrefix(path, "/v1/audio/speech/websocket") {
		relayMode = RelayModeAudioSpeechWebSocket
	} else if path == "/v1/audio/speech/tasks" {
		relayMode = RelayModeAudioSpeechTaskSubmit
	} else if strings.HasPrefix(path, "/v1/audio/speech/tasks/") {
		relayMode = RelayModeAudioSpeechTaskFetchByID
	} else if strings.HasPrefix(path, "/v1/alpha/search") {
		relayMode = RelayModeAlphaSearch
	} else if strings.HasPrefix(path, "/v1/tools/search") {
		relayMode = RelayModeToolsSearch
	} else if strings.HasPrefix(path, "/v1/tools/fetch") {
		relayMode = RelayModeToolsFetch
	} else if strings.HasPrefix(path, "/v1/tools/ocr") {
		relayMode = RelayModeToolsOCR
	} else if strings.HasPrefix(path, "/v1/tools/asr") {
		relayMode = RelayModeToolsASR
	} else if strings.HasPrefix(path, "/v1/tools/tts") {
		relayMode = RelayModeToolsTTS
	} else if strings.HasPrefix(path, "/v1/audio/speech") {
		relayMode = RelayModeAudioSpeech
	} else if strings.HasPrefix(path, "/v1/audio/transcriptions") {
		relayMode = RelayModeAudioTranscription
	} else if strings.HasPrefix(path, "/v1/audio/translations") {
		relayMode = RelayModeAudioTranslation
	} else if strings.HasPrefix(path, "/v1/rerank") {
		relayMode = RelayModeRerank
	} else if strings.HasPrefix(path, "/v1/realtime") {
		relayMode = RelayModeRealtime
	} else if path == "/v1/videos" {
		relayMode = RelayModeVideoSubmit
	} else if strings.HasPrefix(path, "/v1/videos/") {
		relayMode = RelayModeVideoFetchByID
	} else if strings.HasPrefix(path, "/v1/3d/") {
		relayMode = RelayModeThreeDFetchByID
	} else if path == "/v1/3d" {
		relayMode = RelayModeThreeDSubmit
	} else if strings.HasPrefix(path, "/v1beta/models") || strings.HasPrefix(path, "/v1/models") {
		relayMode = RelayModeGemini
	} else if strings.HasPrefix(path, "/mj") {
		relayMode = Path2RelayModeMidjourney(path)
	}
	return relayMode
}

func Path2RelayModeMidjourney(path string) int {
	relayMode := RelayModeUnknown
	if strings.HasSuffix(path, "/mj/submit/action") {
		// midjourney plus
		relayMode = RelayModeMidjourneyAction
	} else if strings.HasSuffix(path, "/mj/submit/modal") {
		// midjourney plus
		relayMode = RelayModeMidjourneyModal
	} else if strings.HasSuffix(path, "/mj/submit/shorten") {
		// midjourney plus
		relayMode = RelayModeMidjourneyShorten
	} else if strings.HasSuffix(path, "/mj/insight-face/swap") {
		// midjourney plus
		relayMode = RelayModeSwapFace
	} else if strings.HasSuffix(path, "/submit/upload-discord-images") {
		// midjourney plus
		relayMode = RelayModeMidjourneyUpload
	} else if strings.HasSuffix(path, "/mj/submit/imagine") {
		relayMode = RelayModeMidjourneyImagine
	} else if strings.HasSuffix(path, "/mj/submit/video") {
		relayMode = RelayModeMidjourneyVideo
	} else if strings.HasSuffix(path, "/mj/submit/edits") {
		relayMode = RelayModeMidjourneyEdits
	} else if strings.HasSuffix(path, "/mj/submit/blend") {
		relayMode = RelayModeMidjourneyBlend
	} else if strings.HasSuffix(path, "/mj/submit/describe") {
		relayMode = RelayModeMidjourneyDescribe
	} else if strings.HasSuffix(path, "/mj/notify") {
		relayMode = RelayModeMidjourneyNotify
	} else if strings.HasSuffix(path, "/mj/submit/change") {
		relayMode = RelayModeMidjourneyChange
	} else if strings.HasSuffix(path, "/mj/submit/simple-change") {
		relayMode = RelayModeMidjourneyChange
	} else if strings.HasSuffix(path, "/fetch") {
		relayMode = RelayModeMidjourneyTaskFetch
	} else if strings.HasSuffix(path, "/image-seed") {
		relayMode = RelayModeMidjourneyTaskImageSeed
	} else if strings.HasSuffix(path, "/list-by-condition") {
		relayMode = RelayModeMidjourneyTaskFetchByCondition
	}
	return relayMode
}
