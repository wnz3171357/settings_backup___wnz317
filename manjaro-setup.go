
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
	userJSURL = "https://cdn.statically.io/gh/wnz3171357/settings_backup___wnz317@main/user.js"

	configURL = "https://cdn.statically.io/gh/wnz3171357/settings_backup___wnz317@main/config.jsonc"

	uBlockURL = "https://cdn.statically.io/gh/wnz3171357/settings_backup___wnz317@main/my-ublock-backup_2026-11-28_04.20.32.txt"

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

	log("Installing pacman packages...")

	if err := runCommand("sudo", "pacman", "-S", "--needed",
		"yay",
		"tela-circle-icon-theme-manjaro",
		"tela-circle-icon-theme-standard",
	); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	log("Installing AUR packages...")

	if err := runCommand("yay", "-S", "--needed",
		"brave-nightly-bin",
		"firefox-nightly-bin",
		"vivaldi-snapshot",
	); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	log("Installing fastfetch...")

	if err := runCommand("sudo", "pacman", "-S", "--needed", "fastfetch"); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	log("Installing fastfetch configuration...")

	configPath := filepath.Join(home, ".config", "fastfetch", "config.jsonc")

	if err := downloadToFile(configURL, configPath); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	downloadDir := filepath.Join(home, "Downloads")

	log("Downloading user.js...")

	userJSPath := filepath.Join(downloadDir, "user.js")

	if err := downloadToFile(userJSURL, userJSPath); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	log("Downloading uBlock Origin backup...")

	uBlockPath := filepath.Join(downloadDir, "my-ublock-backup_2026-11-28_04.20.32.txt")

	if err := downloadToFile(uBlockURL, uBlockPath); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	log("Downloading Maple Mono font archive...")

	fontData, err := download(fontURL)
	if err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	fontDir := filepath.Join(home, ".local", "share", "fonts")

	log("Installing Maple Mono fonts...")

	if err := installFonts(fontData, fontDir); err != nil {
		fmt.Println("[ERROR]", err)
		os.Exit(1)
	}

	log("Updating font cache...")

	if err := runCommand("fc-cache", "-f"); err != nil {
		fmt.Println("[WARN] Could not update font cache:", err)
	}

	log("All tasks completed!")
}
