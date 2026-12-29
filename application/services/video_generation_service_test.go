package services

import (
	"errors"
	"testing"
)

func TestProviderUsesPublicImageURL(t *testing.T) {
	publicURLProviders := []string{"json2video", "huggingface", "fal"}
	for _, p := range publicURLProviders {
		if !providerUsesPublicImageURL(p) {
			t.Errorf("expected provider %q to require public image URL", p)
		}
	}

	base64Providers := []string{"doubao", "volcengine", "volces", "openai", "minimax", "chatfire", "runway", "pika", "pollinations"}
	for _, p := range base64Providers {
		if providerUsesPublicImageURL(p) {
			t.Errorf("expected provider %q to allow base64 image input", p)
		}
	}
}

func TestIsPermanentVideoError(t *testing.T) {
	permanent := []error{
		errors.New("API error (status 400): bad request"),
		errors.New("API error (status 401): unauthorized"),
		errors.New("API error (status 402): payment required"),
		errors.New("API error (status 403): forbidden"),
		errors.New("API error (status 404): not found"),
		errors.New("API error (status 422): invalid input"),
		errors.New("polling not supported for Pollinations video generation"),
	}
	for _, err := range permanent {
		if !isPermanentVideoError(err) {
			t.Errorf("expected permanent error for %q", err)
		}
	}

	transient := []error{
		nil,
		errors.New("API error (status 500): internal error"),
		errors.New("API error (status 503): service unavailable"),
		errors.New("context deadline exceeded"),
	}
	for _, err := range transient {
		if isPermanentVideoError(err) {
			t.Errorf("expected transient error for %v", err)
		}
	}
}
