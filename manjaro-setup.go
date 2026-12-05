
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	userJSURL = "https://raw.githubusercontent.com/wnz3171357/settings_backup___wnz317/refs/heads/main/user.js"

	configURL = "https://raw.githubusercontent.com/wnz3171357/settings_backup___wnz317/refs/heads/main/config.jsonc"

	fontURL = "https://github.com/subframe7536/maple-font/releases/download/v8.0-beta.4/MapleMonoNLNR-NF-TC-unhinted.zip"
)

var client = &http.Client{
	Timeout: 5 * time.Minute,
}

func log(message string) {
	fmt.Println("\n[INFO] " + message)
}

func runCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// Download a file using HTTP.
func download(url string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status: %s", resp.Status)
	}

	return io.ReadAll(resp.Body)
}

// Download a file and save it, replacing any existing file.
func downloadToFile(url, path string) error {
	data, err := download(url)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	tmp := path + ".tmp"

	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}

	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}

	return nil
}

// Parse Firefox profiles.ini files.
func parseProfilesINI(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	baseDir := filepath.Dir(path)

	var profiles []string
	var current map[string]string

	scanner := bufio.NewScanner(file)

	saveProfile := func() {
		if current == nil {
			return
		}

		if !strings.HasPrefix(current["section"], "Profile") {
			return
		}

		profilePath := current["Path"]
		if profilePath == "" {
			return
		}

		if current["IsRelative"] == "1" {
			profilePath = filepath.Join(baseDir, profilePath)
		}

		abs, err := filepath.Abs(profilePath)
		if err == nil {
			profiles = append(profiles, abs)
		}
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			saveProfile()
			current = make(map[string]string)
			current["section"] = strings.Trim(line, "[]")
			continue
		}

		if current != nil {
			key, value, found := strings.Cut(line, "=")
			if found {
				current[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}

	saveProfile()

	return profiles, scanner.Err()
}

// Find all Firefox profiles.ini files (excluding .mozilla and Flatpak).
func findFirefoxProfiles(home string) ([]string, error) {
	var profiles []string

	root := filepath.Join(home, ".config", "mozilla", "firefox")

	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return profiles, nil
		}
		return nil, err
	}

	seen := make(map[string]bool)

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		if entry.IsDir() {
			if path != root && entry.Name() == "cache" {
				return filepath.SkipDir
			}
			return nil
		}

		if entry.Name() != "profiles.ini" {
			return nil
		}

		found, err := parseProfilesINI(path)
		if err != nil {
			fmt.Printf("[WARN] Cannot read %s: %v\n", path, err)
			return nil
		}

		for _, profile := range found {
			if !seen[profile] {
				seen[profile] = true
				profiles = append(profiles, profile)
			}
		}

		return nil
	})

	if err != nil {
		return profiles, err
	}

	return profiles, nil
}

// Extract all TTF files from ZIP into the font directory.
func installFonts(zipData []byte, fontDir string) error {
	reader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return err
	}

	if err := os.MkdirAll(fontDir, 0755); err != nil {
		return err
	}

	count := 0

	for _, file := range reader.File {
		if !strings.EqualFold(filepath.Ext(file.Name), ".ttf") {
			continue
		}

		// Ignore paths and retain only the filename.
		name := filepath.Base(file.Name)

		if name == "." || name == string(filepath.Separator) {
			continue
		}

		src, err := file.Open()
		if err != nil {
			return err
		}

		dstPath := filepath.Join(fontDir, name)

		dst, err := os.Create(dstPath)
		if err != nil {
			src.Close()
			return err
		}

		_, copyErr := io.Copy(dst, src)
		closeDstErr := dst.Close()
		closeSrcErr := src.Close()

		if copyErr != nil {
			return copyErr
		}
		if closeDstErr != nil {
			return closeDstErr
		}
		if closeSrcErr != nil {
			return closeSrcErr
		}

		count++
		fmt.Printf("[INFO] Installed font: %s\n", name)
	}

	if count == 0 {
		return fmt.Errorf("no TTF files found in ZIP")
	}

	fmt.Printf("[INFO] Installed %d TTF files.\n", count)

	return nil
}

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	// 1. Install system packages.
	log("Installing pacman packages...")

	if err := runCommand("sudo", "pacman", "-S", "--needed",
		"yay",
		"tela-circle-icon-theme-manjaro",
		"tela-circle-icon-theme-standard",
	); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	// 2. Install AUR packages.
	log("Installing AUR packages...")

	if err := runCommand("yay", "-S", "--needed",
		"brave-nightly-bin",
		"firefox-nightly-bin",
		"vivaldi-snapshot",
	); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	// 3. Find all Firefox profiles.
	log("Searching for Firefox profiles...")

	profiles, err := findFirefoxProfiles(home)
	if err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	if len(profiles) == 0 {
		fmt.Println("[WARN] No Firefox profiles.ini found.")
	} else {
		fmt.Printf("[INFO] Found %d Firefox profiles.\n", len(profiles))

		for _, profile := range profiles {
			if _, err := os.Stat(profile); err != nil {
				fmt.Printf("[WARN] Profile does not exist: %s\n", profile)
				continue
			}

			log("Installing user.js into " + profile)

			if err := downloadToFile(userJSURL,
				filepath.Join(profile, "user.js")); err != nil {
				fmt.Printf("[ERROR] %s: %v\n", profile, err)
			}
		}
	}

	// 4. Install fastfetch.
	log("Installing fastfetch...")

	if err := runCommand("sudo", "pacman", "-S", "--needed", "fastfetch"); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	// 5. Download fastfetch configuration.
	log("Installing fastfetch configuration...")

	configPath := filepath.Join(home, ".config", "fastfetch", "config.jsonc")

	if err := downloadToFile(configURL, configPath); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	// 6. Download Maple Mono font archive.
	log("Downloading Maple Mono font archive...")

	fontData, err := download(fontURL)
	if err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	// 7. Install TTF files.
	fontDir := filepath.Join(home, ".local", "share", "fonts")

	log("Installing Maple Mono fonts...")

	if err := installFonts(fontData, fontDir); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	// 8. Update font cache.
	log("Updating font cache...")

	if err := runCommand("fc-cache", "-f"); err != nil {
		fmt.Println("[WARN] Could not update font cache:", err)
	}

	log("All tasks completed!")
}
