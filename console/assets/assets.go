// Package assets embarque les ressources de Géomètre : traductions, profils
// de bilans par défaut et modèles de la synthèse.
package assets

import "embed"

// FS contient i18n/*.json, profils/*.yaml et templates/*.
//
//go:embed i18n/*.json profils/*.yaml templates/*
var FS embed.FS
