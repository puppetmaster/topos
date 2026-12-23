//go:build !darwin && !windows

package main

// osLangs : sous Linux, la locale vient des variables d'environnement (systemLang).
func osLangs() []string { return nil }
