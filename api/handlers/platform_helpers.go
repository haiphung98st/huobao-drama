package handlers

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// findVenvPython resolves the TTS Python executable across Windows, macOS, and Linux.
func findVenvPython(cwd string) string {
	if envPy := os.Getenv("EDGE_TTS_PYTHON"); envPy != "" {
		return envPy
	}
	candidates := []string{
		filepath.Join(cwd, ".venv-tts", "Scripts", "python.exe"),
		filepath.Join(cwd, ".venv-tts", "bin", "python"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("python"); err == nil {
			return p
		}
		if p, err := exec.LookPath("py"); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("python3"); err == nil {
		return p
	}
	return "python"
}

// findCppCompiler resolves clang++ or g++ across Windows, macOS, and Linux.
func findCppCompiler() (string, error) {
	if p, err := exec.LookPath("clang++"); err == nil {
		return p, nil
	}
	return exec.LookPath("g++")
}
