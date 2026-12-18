// Package assets holds the icon assets of the app. The images the
// desktop app shows at runtime are embedded here; the images the packaging
// reads live in the same directory. See README.md for how they are made.
package assets

import (
	_ "embed"
	"runtime"
)

// AppIcon is the icon of the app on Windows and Linux.
//
//go:embed icons/icon-256.png
var appIcon []byte

// AppIconMacOS is the icon of the app on macOS, which keeps the transparent
// border the master draws around the artwork.
//
//go:embed icons/icon-256-macos.png
var appIconMacOS []byte

// TrayIcon is the tray icon on Windows and Linux.
//
//go:embed icons/tray-32.png
var trayIcon []byte

// TrayIconTemplate is the tray icon on macOS. It is a template image: black
// on a transparent ground, so that macOS tints it to match the menu bar.
//
//go:embed icons/tray-44-template.png
var trayIconTemplate []byte

// App returns the icon of the app for the platform it runs on: the Dock icon
// on macOS, the window icon on Windows and Linux.
func App() []byte {
	if runtime.GOOS == "darwin" {
		return appIconMacOS
	}
	return appIcon
}

// Tray returns the tray icon for the platform the app runs on.
func Tray() []byte {
	if runtime.GOOS == "darwin" {
		return trayIconTemplate
	}
	return trayIcon
}

// TrayIsTemplate tells whether the tray icon is a template image, which macOS
// tints to match the menu bar it draws the icon in.
func TrayIsTemplate() bool {
	return runtime.GOOS == "darwin"
}
