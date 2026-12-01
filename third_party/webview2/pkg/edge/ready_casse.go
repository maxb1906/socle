//go:build windows

package edge

// Ready indique si le contrôle WebView2 a été créé (ajout Casse : évite
// d'appeler NavigateToString sur un contrôle absent si l'environnement
// WebView2 n'a pas pu démarrer).
func (e *Chromium) Ready() bool { return e.webview != nil && e.controller != nil }
