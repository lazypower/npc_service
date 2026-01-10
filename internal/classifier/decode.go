package classifier

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func DecodePreClassification(data []byte) (PreClassification, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var classification PreClassification
	if err := decoder.Decode(&classification); err != nil {
		return PreClassification{}, fmt.Errorf("decode pre classification: %w", err)
	}
	if decoder.More() {
		return PreClassification{}, fmt.Errorf("extra data after pre classification")
	}
	if err := classification.Validate(); err != nil {
		return PreClassification{}, err
	}
	return classification, nil
}

func DecodePostClassification(data []byte) (PostClassification, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var classification PostClassification
	if err := decoder.Decode(&classification); err != nil {
		return PostClassification{}, fmt.Errorf("decode post classification: %w", err)
	}
	if decoder.More() {
		return PostClassification{}, fmt.Errorf("extra data after post classification")
	}
	if err := classification.Validate(); err != nil {
		return PostClassification{}, err
	}
	return classification, nil
}
