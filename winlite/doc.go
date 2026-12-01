// Package winlite est un sous-ensemble minimal de l'API Windows construit
// uniquement sur la bibliothèque standard « syscall ». Il remplace
// golang.org/x/sys/windows dans Feuillet, car ce dernier importe « net »
// (types_windows.go), ce qui violerait la garantie « zéro réseau ».
// Les noms reprennent ceux de x/sys/windows pour faciliter la substitution.
package winlite
