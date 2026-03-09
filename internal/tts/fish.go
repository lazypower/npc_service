package tts

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"npc_service/internal/config"
	"npc_service/internal/tts/prosody"
	"npc_service/internal/tts/voices"
)

// Fish Speech errors
var (
	ErrFishTimeout     = errors.New("fish speech tts timeout")
	ErrFishUnavailable = errors.New("fish speech service unavailable")
	ErrVoiceNotFound   = errors.New("voice not found in library")
)

// FishAdapter implements TTSAdapter for Fish Speech voice-cloning TTS.
// It sends reference audio + text to the Fish Speech API for zero-shot voice cloning.
type FishAdapter struct {
	client     *http.Client
	library    *voices.Library
	backendURL string
	voice      string
	speed      float64
}

// fishRequest is the JSON request body sent to Fish Speech API.
type fishRequest struct {
	Text       string          `json:"text"`
	References []fishReference `json:"references"`
	Speed      float64         `json:"speed"`
	Seed       int             `json:"seed"`
}

// fishReference is a voice reference sample.
type fishReference struct {
	Audio string `json:"audio"` // base64-encoded WAV
	Text  string `json:"text"`  // transcript of the reference audio
}

// NewFishAdapter creates a new Fish Speech TTS adapter.
func NewFishAdapter(cfg config.TTSConfig, library *voices.Library) *FishAdapter {
	timeout := 30 * time.Second
	if cfg.Fish.TimeoutS > 0 {
		timeout = time.Duration(cfg.Fish.TimeoutS) * time.Second
	}

	speed := 1.0
	if cfg.Fish.DefaultSpeed > 0 {
		speed = cfg.Fish.DefaultSpeed
	}

	backendURL := cfg.Fish.BackendURL
	if backendURL == "" {
		backendURL = "http://localhost:8080"
	}

	voiceName := cfg.Voice
	if voiceName == "" {
		voiceName = "default"
	}

	return &FishAdapter{
		client: &http.Client{
			Timeout: timeout,
		},
		library:    library,
		backendURL: strings.TrimRight(backendURL, "/"),
		voice:      voiceName,
		speed:      speed,
	}
}

// Synthesize converts text to speech using Fish Speech and returns the complete WAV audio.
// The text is cleaned, chunked into sentences, and each sentence is synthesized separately.
// WAV responses are concatenated (skipping headers after the first chunk).
func (f *FishAdapter) Synthesize(ctx context.Context, text string) ([]byte, error) {
	if text == "" {
		return nil, nil
	}

	voice, err := f.library.Get(f.voice)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrVoiceNotFound, f.voice)
	}

	// Clean and chunk the text
	cleaned := prosody.CleanForSpeech(text)
	chunks := chunkText(cleaned)
	if len(chunks) == 0 {
		return nil, nil
	}

	ref := fishReference{
		Audio: base64.StdEncoding.EncodeToString(voice.AudioData),
		Text:  voice.Transcript,
	}

	var result bytes.Buffer
	for i, chunk := range chunks {
		wavData, err := f.synthesizeChunk(ctx, chunk, ref)
		if err != nil {
			return nil, err
		}

		if i == 0 {
			// First chunk: include full WAV (header + data)
			result.Write(wavData)
		} else {
			// Subsequent chunks: skip the 44-byte WAV header
			if len(wavData) > 44 {
				result.Write(wavData[44:])
			}
		}
	}

	// Update the RIFF and data sizes in the header
	wavBytes := result.Bytes()
	if len(wavBytes) >= 44 {
		updateWAVSizes(wavBytes)
	}

	return wavBytes, nil
}

// Stream converts text to speech and sends WAV chunks on a channel.
// Each sentence is synthesized separately and sent as it completes.
func (f *FishAdapter) Stream(ctx context.Context, text string) (<-chan StreamChunk, error) {
	ch := make(chan StreamChunk, 8)

	if text == "" {
		close(ch)
		return ch, nil
	}

	voice, err := f.library.Get(f.voice)
	if err != nil {
		close(ch)
		return nil, fmt.Errorf("%w: %s", ErrVoiceNotFound, f.voice)
	}

	// Clean and chunk the text
	cleaned := prosody.CleanForSpeech(text)
	chunks := chunkText(cleaned)
	if len(chunks) == 0 {
		close(ch)
		return ch, nil
	}

	ref := fishReference{
		Audio: base64.StdEncoding.EncodeToString(voice.AudioData),
		Text:  voice.Transcript,
	}

	go func() {
		defer close(ch)

		for _, chunk := range chunks {
			select {
			case <-ctx.Done():
				ch <- StreamChunk{Err: ctx.Err()}
				return
			default:
			}

			wavData, err := f.synthesizeChunk(ctx, chunk, ref)
			if err != nil {
				ch <- StreamChunk{Err: err}
				return
			}

			ch <- StreamChunk{Data: wavData}
		}
	}()

	return ch, nil
}

// synthesizeChunk sends a single text chunk to Fish Speech and returns the WAV response.
func (f *FishAdapter) synthesizeChunk(ctx context.Context, text string, ref fishReference) ([]byte, error) {
	reqBody := fishRequest{
		Text:       text,
		References: []fishReference{ref},
		Speed:      f.speed,
		Seed:       0,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal fish request: %w", err)
	}

	url := f.backendURL + "/v1/tts"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create fish request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := f.client.Do(req)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, ErrFishTimeout
		}
		return nil, fmt.Errorf("%w: %v", ErrFishUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("fish speech returned status %d: %s", resp.StatusCode, string(body))
	}

	wavData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read fish response: %w", err)
	}

	if len(wavData) < 44 || string(wavData[0:4]) != "RIFF" {
		return nil, ErrInvalidWAV
	}

	return wavData, nil
}

// sentenceSplitter splits text on sentence-ending punctuation followed by whitespace.
var sentenceSplitter = regexp.MustCompile(`(?m)([.!?]+)\s+`)

// chunkText splits text into sentence-sized chunks suitable for TTS synthesis.
func chunkText(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	// Split on sentence boundaries
	parts := sentenceSplitter.Split(text, -1)
	ends := sentenceSplitter.FindAllStringSubmatch(text, -1)

	var chunks []string
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// Re-attach the sentence-ending punctuation
		if i < len(ends) {
			part += ends[i][1]
		}
		chunks = append(chunks, part)
	}

	if len(chunks) == 0 && text != "" {
		chunks = []string{text}
	}

	return chunks
}

// updateWAVSizes updates the RIFF file size and data chunk size fields
// in a WAV header to reflect the actual data length.
func updateWAVSizes(wav []byte) {
	if len(wav) < 44 {
		return
	}
	// RIFF chunk size = total file size - 8
	riffSize := uint32(len(wav) - 8)
	wav[4] = byte(riffSize)
	wav[5] = byte(riffSize >> 8)
	wav[6] = byte(riffSize >> 16)
	wav[7] = byte(riffSize >> 24)

	// data chunk size = total file size - 44 (header size)
	dataSize := uint32(len(wav) - 44)
	wav[40] = byte(dataSize)
	wav[41] = byte(dataSize >> 8)
	wav[42] = byte(dataSize >> 16)
	wav[43] = byte(dataSize >> 24)
}
